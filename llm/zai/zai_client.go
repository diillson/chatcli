/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package zai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/diillson/chatcli/auth"
	"github.com/diillson/chatcli/config"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/llm/catalog"
	"github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/llm/internal/visionwire"
	"github.com/diillson/chatcli/llm/zai/codingplan"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/utils"
	"go.uber.org/zap"
)

// ZAIClient implementa o cliente para interagir com a API da ZAI (Zhipu AI / z.ai).
// A API é compatível com o formato OpenAI (chat/completions).
type ZAIClient struct {
	provider     auth.TokenProvider
	model        string
	logger       *zap.Logger
	client       *http.Client
	maxAttempts  int
	backoff      time.Duration
	apiURL       string
	useJWT       bool
	jwtAuth      *jwtCache
	thinkingMode string // "" (backend default), "enabled", "disabled"
	usageState   client.UsageState
}

// ResolveAPIURL retorna o endpoint efetivo de chat completions da ZAI.
// Precedência: ZAI_API_URL explícita > ZAI_USE_CODING_PLAN (endpoint da
// assinatura GLM Coding Plan) > o fallback informado (endpoint oficial
// pay-as-you-go). A mesma key do platform vale nos dois endpoints; é o
// caminho /coding/ que decide se a request debita do plano ou dos créditos.
//
// A regra vive no pacote-folha llm/zai/codingplan para que o motor de
// preços (llm/pricing) a consulte sem importar este cliente inteiro.
func ResolveAPIURL(fallback string) string {
	return codingplan.ResolveAPIURL(fallback)
}

// CodingPlanActive reporta se as requests estão indo para um endpoint do GLM
// Coding Plan — seja via ZAI_USE_CODING_PLAN, seja via ZAI_API_URL apontando
// para um caminho /api/coding/ (api.z.ai ou open.bigmodel.cn). Tokens da
// assinatura não são faturados por token; o cost tracker usa isto para
// zerar a tarifa (mesmo curto-circuito do Devin/Ollama).
func CodingPlanActive() bool {
	return codingplan.Active()
}

// LastUsage returns the token usage from the most recent API call.
func (c *ZAIClient) LastUsage() *models.UsageInfo { return c.usageState.LastUsage() }

// LastStopReason returns the stop reason from the most recent API call.
func (c *ZAIClient) LastStopReason() string { return c.usageState.LastStopReason() }

// NewZAIClient cria uma nova instância de ZAIClient.
// ZAI doesn't use OAuth; the provider yields either a raw API key or an
// `id.secret` pair that the client compiles into a JWT on each request.
func NewZAIClient(ctx context.Context, provider auth.TokenProvider, model string, logger *zap.Logger, maxAttempts int, backoff time.Duration) *ZAIClient {
	httpClient := utils.NewHTTPClient(logger, 900*time.Second)
	c := &ZAIClient{
		provider:     provider,
		model:        strings.ToLower(model),
		logger:       logger,
		client:       httpClient,
		maxAttempts:  maxAttempts,
		backoff:      backoff,
		apiURL:       config.ZAIAPIURL,
		thinkingMode: normalizeThinkingMode(os.Getenv("ZAI_THINKING")),
	}

	// Detect the id.secret JWT format from the current token. ZAI keys are
	// static, so a one-shot probe is sufficient.
	probe, _ := provider.Token(ctx)
	if strings.Contains(probe, ".") {
		parts := strings.SplitN(probe, ".", 2)
		if len(parts) == 2 && parts[0] != "" && parts[1] != "" {
			c.useJWT = true
			c.jwtAuth = &jwtCache{}
		}
	}

	return c
}

// getAuthToken returns the appropriate auth token for the Authorization header.
// If JWT auth is enabled, it returns a cached JWT or generates a new one.
// Otherwise, it returns the raw API key supplied by the TokenProvider.
func (c *ZAIClient) getAuthToken(ctx context.Context) string {
	raw, err := c.provider.Token(ctx)
	if err != nil {
		c.logger.Warn(i18n.T("llm.zai.jwt_invalid_key"), zap.Error(err))
		return ""
	}
	if !c.useJWT {
		return raw
	}

	// Check cache first (with 5-minute safety margin)
	if token := c.jwtAuth.getToken(5 * time.Minute); token != "" {
		c.logger.Debug(i18n.T("llm.zai.jwt_cached"))
		return token
	}

	// Generate new JWT
	token, expiresAt, err := generateZAIJWT(raw, config.DefaultZAIJWTTTL)
	if err != nil {
		c.logger.Warn(i18n.T("llm.zai.jwt_invalid_key"), zap.Error(err))
		return raw
	}

	c.jwtAuth.setToken(token, expiresAt)
	c.logger.Debug(i18n.T("llm.zai.jwt_generated"))
	return token
}

// normalizeThinkingMode reduz os aliases aceitos em ZAI_THINKING para os
// dois modos da API; qualquer outro valor (inclusive vazio/"auto") mantém
// o default do backend, sem injetar o campo.
func normalizeThinkingMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "enabled", "on", "true", "1":
		return "enabled"
	case "disabled", "off", "false", "0":
		return "disabled"
	}
	return ""
}

// applyThinking injeta o controle top-level `thinking` da API GLM quando o
// usuário pediu um modo explícito via ZAI_THINKING. clear_thinking=false
// preserva o reasoning intercalado entre turnos (o backend por default o
// descarta do contexto), essencial em sessões de coding longas.
func (c *ZAIClient) applyThinking(payload map[string]interface{}) {
	switch c.thinkingMode {
	case "enabled":
		payload["thinking"] = map[string]interface{}{"type": "enabled", "clear_thinking": false}
	case "disabled":
		if alwaysThinks(c.model) {
			// The API refuses the request outright (400, code 1210), so
			// the preference is dropped for these models instead of
			// failing every call.
			return
		}
		payload["thinking"] = map[string]interface{}{"type": "disabled"}
	}
}

// alwaysThinks reports whether a GLM model cannot have its reasoning turned
// off: the GLM-5.3 family and GLM-5.4 answer thinking.type=disabled with
// "This model always engages in thinking and cannot be disabled" (seen live
// on glm-5.3, glm-5.3-flash and glm-5.4, Dec 14 2026). Earlier models take
// it.
func alwaysThinks(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	if meta, ok := catalog.Resolve(catalog.ProviderZAI, m); ok {
		m = strings.ToLower(meta.ID)
	}
	return strings.HasPrefix(m, "glm-5.3") || strings.HasPrefix(m, "glm-5.4") ||
		strings.HasPrefix(m, "glm-5-3") || strings.HasPrefix(m, "glm-5-4")
}

// GetModelName retorna o nome amigável do modelo ZAI via catálogo.
func (c *ZAIClient) GetModelName() string {
	return catalog.GetDisplayName(catalog.ProviderZAI, c.model)
}

func (c *ZAIClient) getMaxTokens() int {
	if tokenStr := os.Getenv("ZAI_MAX_TOKENS"); tokenStr != "" {
		if parsedTokens, err := strconv.Atoi(tokenStr); err == nil && parsedTokens > 0 {
			c.logger.Debug(i18n.T("llm.info.using_custom_max_tokens", "ZAI_MAX_TOKENS"), zap.Int("max_tokens", parsedTokens))
			return parsedTokens
		}
	}
	return catalog.GetMaxTokens(catalog.ProviderZAI, c.model, 0)
}

// SendPrompt envia um prompt para o modelo ZAI e retorna a resposta.
func (c *ZAIClient) SendPrompt(ctx context.Context, prompt string, history []models.Message, maxTokens int) (string, error) {
	effectiveMaxTokens := maxTokens
	if effectiveMaxTokens <= 0 {
		effectiveMaxTokens = c.getMaxTokens()
	}

	messages := []map[string]interface{}{}
	for _, msg := range history {
		role := strings.ToLower(strings.TrimSpace(msg.Role))
		if role != "system" && role != "user" && role != "assistant" {
			role = "user"
		}
		messages = append(messages, map[string]interface{}{"role": role, "content": visionwire.OpenAIMessageContent(catalog.ProviderZAI, c.model, msg)})
	}

	if len(history) == 0 || history[len(history)-1].Role != "user" || history[len(history)-1].Content != prompt {
		if strings.TrimSpace(prompt) != "" {
			messages = append(messages, map[string]interface{}{
				"role":    "user",
				"content": prompt,
			})
		}
	}

	payload := map[string]interface{}{
		"model":      c.model,
		"messages":   messages,
		"max_tokens": effectiveMaxTokens,
	}
	c.applyThinking(payload)

	// Automatic prompt caching routing hint on OpenAI-compatible upstreams
	// (ignored by those that do not route on it). See client.PromptCacheKey.
	if key := client.PromptCacheKey(history); key != "" {
		payload["prompt_cache_key"] = key
	}

	jsonValue, err := json.Marshal(payload)
	if err != nil {
		c.logger.Error(i18n.T("llm.error.marshal_payload_for", "ZAI"), zap.Error(err))
		return "", fmt.Errorf("%s: %w", i18n.T("llm.error.prepare_request"), err)
	}

	start := time.Now()
	client.LogRequestStart(c.logger, "ZAI", c.model, client.CallerField(ctx),
		zap.Int("payload_bytes", len(jsonValue)),
		zap.Int("history_len", len(history)),
		zap.Int("max_tokens", effectiveMaxTokens),
	)

	response, err := utils.Retry(ctx, c.logger, c.maxAttempts, c.backoff, func(ctx context.Context) (string, error) {
		resp, err := c.sendRequest(ctx, jsonValue)
		if err != nil {
			return "", err
		}
		defer func() { _ = resp.Body.Close() }()
		return c.processResponse(resp)
	})

	if err != nil {
		client.LogRequestFinish(c.logger, "ZAI", c.model, "error", time.Since(start), client.CallerField(ctx))
		c.logger.Error(i18n.T("llm.error.get_response_after_retries", "ZAI"), zap.Error(err))
		return "", err
	}

	client.LogRequestFinish(c.logger, "ZAI", c.model, "success", time.Since(start), client.CallerField(ctx),
		zap.Int("response_chars", len(response)),
	)
	return response, nil
}

// sendRequest envia a requisição para a API da ZAI.
func (c *ZAIClient) sendRequest(ctx context.Context, jsonValue []byte) (*http.Response, error) {
	apiURL := ResolveAPIURL(c.apiURL)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, utils.NewJSONReader(jsonValue))
	if err != nil {
		c.logger.Error(i18n.T("llm.error.create_request"), zap.Error(err))
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.error.create_request"), err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.getAuthToken(ctx))

	return c.client.Do(req)
}

// processResponse processa a resposta da API da ZAI.
func (c *ZAIClient) processResponse(resp *http.Response) (string, error) {
	defer func() { _ = resp.Body.Close() }()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		c.logger.Error(i18n.T("llm.error.read_response_for", "ZAI"), zap.Error(err))
		return "", fmt.Errorf("%s: %w", i18n.T("llm.error.read_response_for", "ZAI"), err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", &utils.APIError{StatusCode: resp.StatusCode, Message: utils.SanitizeSensitiveText(string(bodyBytes))}
	}

	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}

	if err := json.Unmarshal(bodyBytes, &result); err != nil {
		c.logger.Error(i18n.T("llm.error.decode_response_json_for", "ZAI"), zap.Error(err), zap.Int("body_size", len(bodyBytes)))
		return "", fmt.Errorf("%s: %w", i18n.T("llm.error.decode_response_for", "ZAI"), err)
	}

	// Extract usage and stop reason
	var rawResult map[string]interface{}
	if err := json.Unmarshal(bodyBytes, &rawResult); err == nil {
		if usage := client.ParseOpenAIUsage(rawResult); usage != nil {
			c.usageState.StoreUsage(usage)
		}
		c.usageState.StoreStopReason(client.ParseOpenAIFinishReason(rawResult))
	}

	if result.Error.Message != "" {
		c.logger.Error(i18n.T("llm.error.api_error_payload", "ZAI"), zap.String("error_message", result.Error.Message))
		return "", fmt.Errorf("%s", i18n.T("llm.error.api_error", "ZAI", result.Error.Message))
	}

	if len(result.Choices) == 0 {
		c.logger.Warn(i18n.T("llm.warn.empty_choices", "ZAI"), zap.Int("body_size", len(bodyBytes)))
		return "", errors.New(i18n.T("llm.error.no_choices", "ZAI"))
	}

	firstChoice := result.Choices[0]
	if firstChoice.Message.Content == "" {
		c.logger.Warn(i18n.T("llm.warn.empty_content", "ZAI"),
			zap.String("finish_reason", firstChoice.FinishReason),
			zap.Int("body_size", len(bodyBytes)))

		if firstChoice.FinishReason == "length" {
			return "", errors.New(i18n.T("llm.error.empty_response_max_tokens", "ZAI"))
		}
		return "", errors.New(i18n.T("llm.error.empty_response_unspecified", "ZAI"))
	}

	return firstChoice.Message.Content, nil
}

// keepModel reports whether a model id from /models should be listed.
// The official endpoint is filtered to known chat-capable families; a custom
// endpoint exposes whatever the gateway serves, so everything is kept.
func keepModel(id string, custom bool) bool {
	if custom {
		return true
	}
	id = strings.ToLower(id)
	return strings.HasPrefix(id, "glm-") || strings.HasPrefix(id, "codegeex") ||
		strings.HasPrefix(id, "cogview") || strings.HasPrefix(id, "charglm")
}

// ListModels fetches available models from the ZAI /models endpoint.
func (c *ZAIClient) ListModels(ctx context.Context) ([]client.ModelInfo, error) {
	apiURL := ResolveAPIURL(c.apiURL)
	modelsURL := strings.TrimSuffix(apiURL, "/chat/completions") + "/models"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.error.create_request"), err)
	}
	req.Header.Set("Authorization", "Bearer "+c.getAuthToken(ctx))

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.error.request_failed", "ZAI"), err)
	}
	defer func() { _ = resp.Body.Close() }()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.error.read_response_for", "ZAI"), err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %d: %s", i18n.T("llm.error.request_failed", "ZAI"), resp.StatusCode, utils.SanitizeSensitiveText(string(bodyBytes)))
	}

	var result struct {
		Data []struct {
			ID      string `json:"id"`
			OwnedBy string `json:"owned_by"`
		} `json:"data"`
	}
	if err := json.Unmarshal(bodyBytes, &result); err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.error.decode_response_for", "ZAI"), err)
	}

	custom := utils.IsCustomEndpoint(apiURL, config.ZAIAPIURL)
	modelsList := make([]client.ModelInfo, 0, len(result.Data))
	for _, m := range result.Data {
		if !keepModel(m.ID, custom) {
			continue
		}
		modelsList = append(modelsList, client.ModelInfo{
			ID:          m.ID,
			DisplayName: m.ID,
			Source:      client.ModelSourceAPI,
		})

		if _, ok := catalog.Resolve(catalog.ProviderZAI, m.ID); !ok {
			catalog.Register(catalog.ModelMeta{
				ID:           m.ID,
				Aliases:      []string{m.ID},
				DisplayName:  m.ID,
				Provider:     catalog.ProviderZAI,
				PreferredAPI: catalog.APIChatCompletions,
			})
		}
	}

	c.logger.Info(i18n.T("llm.info.fetched_models", "ZAI"), zap.Int("count", len(modelsList)))
	return modelsList, nil
}
