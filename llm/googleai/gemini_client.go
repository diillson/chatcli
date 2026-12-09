/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package googleai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/diillson/chatcli/auth"
	"github.com/diillson/chatcli/config"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/llm/catalog"
	"github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/llm/internal/visionwire"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/pkg/textfold"
	"github.com/diillson/chatcli/utils"
	"go.uber.org/zap"
)

// GeminiClient implementa o cliente para interagir com a API do Google Gemini
type GeminiClient struct {
	provider    auth.TokenProvider
	model       string
	logger      *zap.Logger
	client      *http.Client
	maxAttempts int
	backoff     time.Duration
	baseURL     string
	usageState  client.UsageState

	// catalogProvider is set for provider plugins in dialect mode (see
	// ClientOptions); empty for the built-in provider.
	catalogProvider string

	// explicit is the cachedContents state (explicit_cache.go); lazily
	// built so clients that never opt in pay nothing.
	explicit     *explicitCache
	explicitOnce sync.Once

	// thinking holds the thought parts of the most recent response so the
	// next request can resend them verbatim, which the stateless path
	// requires to keep the model's reasoning continuous. Behind a pointer:
	// client.ThinkingState carries a slice and would make GeminiClient
	// incomparable.
	thinking *client.ThinkingState
}

// LastThinking implements client.ThinkingAwareClient.
func (c *GeminiClient) LastThinking() []models.ThinkingBlock {
	if c.thinking == nil {
		return nil
	}
	return c.thinking.LastThinking()
}

// LastThinkingModel implements client.ThinkingAwareClient.
func (c *GeminiClient) LastThinkingModel() string {
	if c.thinking == nil {
		return ""
	}
	return c.thinking.LastThinkingModel()
}

func (c *GeminiClient) storeThinking(blocks []models.ThinkingBlock) {
	if c.thinking == nil {
		return
	}
	c.thinking.StoreThinking(c.model, blocks)
}

// LastUsage returns the token usage from the most recent API call.
func (c *GeminiClient) LastUsage() *models.UsageInfo { return c.usageState.LastUsage() }

// LastStopReason returns the stop reason from the most recent API call.
func (c *GeminiClient) LastStopReason() string { return c.usageState.LastStopReason() }

// NewGeminiClient cria uma nova instância de GeminiClient.
// Agora sem fallback interno: usa apenas os params passados (vindos do manager/ENVs).
func NewGeminiClient(provider auth.TokenProvider, model string, logger *zap.Logger, maxAttempts int, backoff time.Duration) *GeminiClient {
	httpClient := utils.NewHTTPClient(logger, config.DefaultGoogleAITimeout)

	if model == "" {
		model = config.DefaultGoogleAIModel
	}

	// Log de inicialização
	logger.Info(i18n.T("llm.info.initializing_client", "Google AI (Gemini)"),
		zap.String("model", model),
		zap.Int("max_attempts", maxAttempts),
		zap.Duration("backoff", backoff),
		zap.String("base_url", config.GoogleAIAPIURL),
		zap.Bool("api_key_configured", true))

	return &GeminiClient{
		provider:    provider,
		model:       strings.ToLower(model),
		logger:      logger,
		client:      httpClient,
		maxAttempts: maxAttempts,
		backoff:     backoff,
		baseURL:     config.GoogleAIAPIURL,
		thinking:    &client.ThinkingState{},
	}
}

// ClientOptions points a GeminiClient at a Gemini API-compatible endpoint
// other than Google's — a provider plugin in dialect mode. The zero value
// reproduces NewGeminiClient.
type ClientOptions struct {
	// BaseURL is the API root ("…/v1beta"); empty keeps Google's.
	BaseURL string
	// WrapTransport wraps the network transport below the request logger,
	// so headers it injects never appear in the HTTP log.
	WrapTransport func(http.RoundTripper) http.RoundTripper
	// WrapRequest wraps the whole transport, above the request logger: the
	// URL and body it rewrites are the ones the HTTP log shows.
	WrapRequest func(http.RoundTripper) http.RoundTripper
	// CatalogProvider names the catalog provider for display names and
	// max-tokens sizing (with its *_MAX_TOKENS override); empty means
	// GOOGLEAI.
	CatalogProvider string
}

// NewGeminiClientWithOptions is NewGeminiClient with endpoint overrides.
func NewGeminiClientWithOptions(provider auth.TokenProvider, model string, logger *zap.Logger, maxAttempts int, backoff time.Duration, opts ClientOptions) *GeminiClient {
	c := NewGeminiClient(provider, model, logger, maxAttempts, backoff)
	if u := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/"); u != "" {
		c.baseURL = u
	}
	if opts.WrapTransport != nil {
		c.client = utils.NewHTTPClientWithTransport(logger, config.DefaultGoogleAITimeout, opts.WrapTransport(utils.NewDefaultTransport()))
	}
	if opts.WrapRequest != nil {
		c.client.Transport = opts.WrapRequest(c.client.Transport)
	}
	c.catalogProvider = strings.ToUpper(strings.TrimSpace(opts.CatalogProvider))
	return c
}

func (c *GeminiClient) catalogName() string {
	if c.catalogProvider != "" {
		return c.catalogProvider
	}
	return catalog.ProviderGoogleAI
}

// GetModelName retorna o nome amigável do modelo Gemini
func (c *GeminiClient) GetModelName() string {
	return catalog.GetDisplayName(c.catalogName(), c.model)
}

// SendPrompt envia um prompt para o Gemini e retorna a resposta
func (c *GeminiClient) SendPrompt(ctx context.Context, prompt string, history []models.Message, maxTokens int) (string, error) {
	// A response without a usage block must not re-book the previous
	// call's tokens as this call's: reset before the request.
	c.usageState.StoreUsage(nil)
	effectiveMaxTokens := maxTokens
	if effectiveMaxTokens <= 0 {
		effectiveMaxTokens = c.getMaxTokens() // Fallback para a lógica antiga se nada for passado
	}

	// ... (lógica de build do payload, logs, etc., permanece a mesma)
	c.logger.Info(i18n.T("llm.info.starting_request", "Google AI"),
		zap.String("model", c.model),
		zap.Int("history_length", len(history)),
		zap.Int("prompt_length", len(prompt)))

	contents, systemInstruction, systemParts := c.buildContentsAndSystem(history, prompt)

	if len(contents) == 0 && strings.TrimSpace(prompt) != "" {
		contents = []map[string]interface{}{
			{
				"role": "user",
				"parts": []map[string]string{
					{"text": prompt},
				},
			},
		}
	}

	generationConfig := map[string]interface{}{
		"temperature":     0.7,
		"topP":            0.95,
		"topK":            40,
		"maxOutputTokens": effectiveMaxTokens,
	}
	// Per-turn effort. Gemini takes a named level and rejects a request
	// that also carries the legacy token budget, so the level is the only
	// thinking knob this path sends.
	if lvl := client.GeminiThinkingLevel(client.EffortFromContext(ctx)); lvl != "" {
		generationConfig["thinkingConfig"] = map[string]interface{}{"thinkingLevel": lvl}
	}

	reqBody := map[string]interface{}{
		"contents":         contents,
		"generationConfig": generationConfig,
		"safetySettings":   c.getSafetySettings(),
	}
	// Explicit cache: when a cachedContents resource holds the system
	// instruction the request references it and omits the instruction;
	// otherwise the instruction travels inline as always.
	cacheName := ""
	if systemInstruction != nil {
		cacheName = c.explicitCacheFor(ctx, systemParts)
		if cacheName != "" {
			reqBody["cachedContent"] = cacheName
		} else {
			reqBody["system_instruction"] = systemInstruction
		}
	}

	jsonValue, err := json.Marshal(reqBody)
	if err != nil {
		c.logger.Error(i18n.T("llm.error.marshal_payload_for", "Google AI"), zap.Error(err), zap.String("model", c.model))
		return "", fmt.Errorf("%s: %w", i18n.T("llm.error.prepare_request"), err)
	}

	c.logger.Debug("Payload preparado", zap.Int("payload_size", len(jsonValue)), zap.String("model", c.model))

	start := time.Now()
	client.LogRequestStart(c.logger, "GOOGLEAI", c.model, client.CallerField(ctx),
		zap.Int("payload_bytes", len(jsonValue)),
		zap.Int("history_len", len(history)),
		zap.Int("max_tokens", effectiveMaxTokens),
	)

	// Agora use Retry para encapsular a lógica de requisição e parsing
	response, err := utils.Retry(ctx, c.logger, c.maxAttempts, c.backoff, func(ctx context.Context) (string, error) {
		response, err := c.executeRequest(ctx, jsonValue)
		if err != nil {
			return "", err
		}
		return response, nil
	})

	if err != nil && cacheName != "" && isExplicitCacheRejection(err) {
		// The resource is gone (expired, deleted, model changed): drop it
		// and send this very request with the instruction inline. The turn
		// must never fail because of a cache.
		c.logger.Warn("Gemini rejected the explicit cache; retrying with the system instruction inline",
			zap.String("cache", cacheName), zap.Error(err))
		c.invalidateExplicitCache(cacheName)
		delete(reqBody, "cachedContent")
		reqBody["system_instruction"] = systemInstruction
		if jsonValue, err = json.Marshal(reqBody); err == nil {
			response, err = utils.Retry(ctx, c.logger, c.maxAttempts, c.backoff, func(ctx context.Context) (string, error) {
				return c.executeRequest(ctx, jsonValue)
			})
		}
	}

	if err != nil {
		client.LogRequestFinish(c.logger, "GOOGLEAI", c.model, "error", time.Since(start), client.CallerField(ctx))
		c.logger.Error(i18n.T("llm.error.get_response_after_retries", "Google AI"), zap.Error(err))
		return "", err
	}

	client.LogRequestFinish(c.logger, "GOOGLEAI", c.model, "success", time.Since(start), client.CallerField(ctx),
		zap.Int("response_chars", len(response)),
	)
	c.logger.Info(i18n.T("llm.info.response_received", "Google AI"),
		zap.Int("response_length", len(response)))
	return response, nil
}

func (c *GeminiClient) buildContentsAndSystem(history []models.Message, prompt string) ([]map[string]interface{}, map[string]interface{}, []map[string]string) {
	var contents []map[string]interface{}
	var systemParts []map[string]string

	// Monta o turn-by-turn do histórico
	for _, msg := range history {
		switch strings.ToLower(msg.Role) {
		case "assistant":
			contents = append(contents, map[string]interface{}{
				"role":  "model",
				"parts": visionwire.GeminiMessageParts(catalog.ProviderGoogleAI, c.model, msg).PrependThought(msg.Thinking),
			})
		case "system":
			// Gemini v1beta aceita system_instruction como top-level.
			systemParts = append(systemParts, map[string]string{"text": msg.Content})
		default: // "user"
			contents = append(contents, map[string]interface{}{
				"role":  "user",
				"parts": visionwire.GeminiMessageParts(catalog.ProviderGoogleAI, c.model, msg),
			})
		}
	}

	var systemInstruction map[string]interface{}
	if len(systemParts) > 0 {
		systemInstruction = map[string]interface{}{
			"parts": systemParts,
		}
	}

	return contents, systemInstruction, systemParts
}

// executeRequest executa a requisição HTTP para a API do Gemini
func (c *GeminiClient) executeRequest(ctx context.Context, jsonValue []byte) (string, error) {
	url := fmt.Sprintf("%s/models/%s:generateContent", c.baseURL, c.model)

	c.logger.Debug("Enviando requisição POST para Google AI",
		zap.String("url", url),
		zap.String("model", c.model))

	token, err := c.provider.Token(ctx)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(string(jsonValue)))
	if err != nil {
		c.logger.Error(i18n.T("llm.error.create_request_for", "Google AI"),
			zap.Error(err),
			zap.String("model", c.model))
		return "", fmt.Errorf("%s: %w", i18n.T("llm.error.create_request"), err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", token)

	startTime := time.Now()
	resp, err := c.client.Do(req)
	duration := time.Since(startTime)

	if err != nil {
		c.logger.Error(i18n.T("llm.error.request_failed", "Google AI"),
			zap.Error(err),
			zap.Duration("duration", duration),
			zap.String("model", c.model))

		return "", fmt.Errorf("%s: %w", i18n.T("llm.error.request_failed", "Google AI"), err)
	}
	defer resp.Body.Close()

	c.logger.Debug("Resposta HTTP recebida",
		zap.Int("status_code", resp.StatusCode),
		zap.Duration("duration", duration),
		zap.String("model", c.model))

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		c.logger.Error(i18n.T("llm.error.read_body", "Google AI"),
			zap.Error(err),
			zap.String("model", c.model))
		return "", fmt.Errorf("%s: %w", i18n.T("llm.error.read_response"), err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", &utils.APIError{StatusCode: resp.StatusCode, Message: utils.SanitizeSensitiveText(string(bodyBytes))}
	}

	return c.parseResponse(bodyBytes)
}

// parseResponse extrai o texto da resposta do Gemini
func (c *GeminiClient) parseResponse(bodyBytes []byte) (string, error) {
	c.logger.Debug("Iniciando parse da resposta do Google AI",
		zap.Int("body_size", len(bodyBytes)),
		zap.String("model", c.model))

	var result struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
			FinishReason  string `json:"finishReason"`
			SafetyRatings []struct {
				Category    string `json:"category"`
				Probability string `json:"probability"`
			} `json:"safetyRatings"`
		} `json:"candidates"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
			TotalTokenCount      int `json:"totalTokenCount"`
			// Context-cache hits — a SUBSET of promptTokenCount, billed at
			// the discounted cache rate.
			CachedContentTokenCount int `json:"cachedContentTokenCount"`
			// Thinking tokens — billed as output, informational here.
			ThoughtsTokenCount int `json:"thoughtsTokenCount"`
		} `json:"usageMetadata"`
		Error struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Status  string `json:"status"`
		} `json:"error,omitempty"`
	}

	// Thought parts ride out through the instance: this path returns a
	// string, so the caller reads them back with LastThinking and attaches
	// them to the model turn it stores. Stored before the decode check so
	// a malformed body clears the previous turn's rather than replaying it.
	c.storeThinking(client.ParseGeminiThoughtBody(bodyBytes))

	if err := json.Unmarshal(bodyBytes, &result); err != nil {
		sanitizedResponse := c.sanitizeErrorResponse(string(bodyBytes))

		c.logger.Error(i18n.T("llm.googleai.decode_error"),
			zap.Error(err),
			zap.String("model", c.model),
			zap.String("raw_response", textfold.Cut(sanitizedResponse, 500)))
		return "", fmt.Errorf("%s: %w", i18n.T("llm.error.decode_response"), err)
	}

	// Verificar se há erro na resposta
	if result.Error.Code != 0 {
		c.logger.Error(i18n.T("llm.googleai.api_error"),
			zap.Int("error_code", result.Error.Code),
			zap.String("error_message", result.Error.Message),
			zap.String("error_status", result.Error.Status),
			zap.String("model", c.model))
		return "", fmt.Errorf("%s", i18n.T("llm.googleai.api_error_msg", result.Error.Message, result.Error.Code))
	}

	if len(result.Candidates) == 0 {
		c.logger.Error(i18n.T("llm.googleai.no_candidates"),
			zap.String("model", c.model))
		return "", fmt.Errorf("%s", i18n.T("llm.error.no_response", "Google AI"))
	}

	// Log detalhado de uso de tokens
	c.logger.Info(i18n.T("llm.info.token_usage_stats", "Google AI"),
		zap.Int("prompt_tokens", result.UsageMetadata.PromptTokenCount),
		zap.Int("response_tokens", result.UsageMetadata.CandidatesTokenCount),
		zap.Int("total_tokens", result.UsageMetadata.TotalTokenCount),
		zap.String("model", c.model))

	// Store usage info
	if result.UsageMetadata.TotalTokenCount > 0 || result.UsageMetadata.PromptTokenCount > 0 {
		usage := &models.UsageInfo{
			PromptTokens:         result.UsageMetadata.PromptTokenCount,
			CompletionTokens:     result.UsageMetadata.CandidatesTokenCount,
			TotalTokens:          result.UsageMetadata.TotalTokenCount,
			CacheReadInputTokens: result.UsageMetadata.CachedContentTokenCount,
			ReasoningTokens:      result.UsageMetadata.ThoughtsTokenCount,
			IsReal:               true,
		}
		// cachedContentTokenCount is the cached SHARE of promptTokenCount,
		// not an extra charge beside it.
		usage.Normalize(models.CacheSubset)
		c.usageState.StoreUsage(usage)
	}

	// Store stop reason
	if len(result.Candidates) > 0 && result.Candidates[0].FinishReason != "" {
		c.usageState.StoreStopReason(result.Candidates[0].FinishReason)
	}

	// Log do finish reason
	if len(result.Candidates) > 0 {
		c.logger.Debug("Razão de finalização da resposta",
			zap.String("finish_reason", result.Candidates[0].FinishReason),
			zap.String("model", c.model))

		// Log de safety ratings se disponível
		if len(result.Candidates[0].SafetyRatings) > 0 {
			for _, rating := range result.Candidates[0].SafetyRatings {
				c.logger.Debug("Safety rating",
					zap.String("category", rating.Category),
					zap.String("probability", rating.Probability),
					zap.String("model", c.model))
			}
		}
	}

	var responseText strings.Builder
	partsCount := 0
	for _, part := range result.Candidates[0].Content.Parts {
		responseText.WriteString(part.Text)
		partsCount++
	}

	c.logger.Debug("Resposta processada",
		zap.Int("parts_count", partsCount),
		zap.Int("total_length", responseText.Len()),
		zap.String("model", c.model))

	if responseText.Len() == 0 {
		c.logger.Error(i18n.T("llm.error.empty_response", "Google AI"),
			zap.String("model", c.model))
		return "", fmt.Errorf("%s", i18n.T("llm.error.empty_response", "Google AI"))
	}

	c.logger.Info(i18n.T("llm.info.parse_complete", "Google AI"),
		zap.Int("response_length", responseText.Len()),
		zap.String("model", c.model))

	return responseText.String(), nil
}

// sanitizeErrorResponse remove informações sensíveis de mensagens de erro
func (c *GeminiClient) sanitizeErrorResponse(response string) string {
	// Remover padrões de API key
	patterns := []struct {
		pattern     *regexp.Regexp
		replacement string
	}{
		{regexp.MustCompile(`key=[\w-]+`), "key=[REDACTED]"},
		{regexp.MustCompile(`API key.*?: [\w-]+`), "API key: [REDACTED]"},
		{regexp.MustCompile(`"api_key":\s*"[^"]+"`), `"api_key":"[REDACTED]"`},
		{regexp.MustCompile(`AIza[\w-]{35}`), "[REDACTED_API_KEY]"}, // Padrão de API key do Google
	}

	sanitized := response
	for _, p := range patterns {
		sanitized = p.pattern.ReplaceAllString(sanitized, p.replacement)
	}

	return sanitized
}

// getMaxTokens obtém o limite de tokens configurado
func (c *GeminiClient) getMaxTokens() int {
	if c.catalogProvider != "" {
		return catalog.GetMaxTokens(c.catalogProvider, c.model, catalog.MaxTokensEnvOverride(c.catalogProvider))
	}
	if tokenStr := os.Getenv("GOOGLEAI_MAX_TOKENS"); tokenStr != "" {
		if parsedTokens, err := strconv.Atoi(tokenStr); err == nil && parsedTokens > 0 {
			c.logger.Debug("Usando max_tokens personalizado", zap.Int("max_tokens", parsedTokens))
			return parsedTokens
		}
	}

	// Usar o catálogo para obter limite baseado no modelo
	return catalog.GetMaxTokens(catalog.ProviderGoogleAI, c.model, 0)
}

// ListModels fetches available models from the Google AI /v1beta/models endpoint.
// nonChatModelMarkers are the id fragments of Gemini API models that
// answer generateContent with something other than text: image, speech
// and music generators and the transcription model.
var nonChatModelMarkers = []string{"-image", "nano-banana", "-tts", "lyria", "-transcribe", "imagen", "veo-"}

// keepModel reports whether a model id from /models belongs in the chat
// listing. The official endpoint advertises generateContent on its image,
// speech and music models too, and a loose catalog match then dressed them
// as their text sibling — gemini-3.8-flash-tts was listed with the tools
// and vision of gemini-3.8-flash, the image models at a chat price. They
// have listings of their own (@image models, the TTS voices). A custom
// endpoint exposes whatever the gateway serves, so everything is kept.
func keepModel(id string, custom bool) bool {
	if custom {
		return true
	}
	id = strings.ToLower(id)
	for _, marker := range nonChatModelMarkers {
		if strings.Contains(id, marker) {
			return false
		}
	}
	return true
}

func (c *GeminiClient) ListModels(ctx context.Context) ([]client.ModelInfo, error) {
	modelsURL := fmt.Sprintf("%s/models", c.baseURL)

	token, err := c.provider.Token(ctx)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.error.create_request"), err)
	}
	req.Header.Set("x-goog-api-key", token)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.error.request_failed", "Google AI"), err)
	}
	defer func() { _ = resp.Body.Close() }()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.error.read_response_for", "Google AI"), err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("listing Google AI models: HTTP %d: %s", resp.StatusCode, c.sanitizeErrorResponse(string(bodyBytes)))
	}

	var result struct {
		Models []struct {
			Name                       string   `json:"name"`
			DisplayName                string   `json:"displayName"`
			SupportedGenerationMethods []string `json:"supportedGenerationMethods"`
		} `json:"models"`
	}
	if err := json.Unmarshal(bodyBytes, &result); err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.error.decode_response_for", "Google AI"), err)
	}

	modelList := make([]client.ModelInfo, 0, len(result.Models))
	for _, m := range result.Models {
		// Filter to models that support generateContent
		supportsChat := false
		for _, method := range m.SupportedGenerationMethods {
			if method == "generateContent" {
				supportsChat = true
				break
			}
		}
		if !supportsChat {
			continue
		}

		// Name is like "models/gemini-2.0-flash", extract the model ID
		modelID := strings.TrimPrefix(m.Name, "models/")
		if !keepModel(modelID, c.baseURL != config.GoogleAIAPIURL) {
			continue
		}
		displayName := m.DisplayName
		if displayName == "" {
			displayName = modelID
		}

		modelList = append(modelList, client.ModelInfo{
			ID:          modelID,
			DisplayName: displayName,
			Source:      client.ModelSourceAPI,
		})

		if _, ok := catalog.Resolve(catalog.ProviderGoogleAI, modelID); !ok {
			catalog.Register(catalog.ModelMeta{
				ID:           modelID,
				Aliases:      []string{modelID},
				DisplayName:  displayName,
				Provider:     catalog.ProviderGoogleAI,
				PreferredAPI: "gemini_api",
				// The listing reports generation methods, not input
				// modalities: vision is learned from the model.
				CapabilitiesUnknown: true,
			})
		}
	}

	c.logger.Info(i18n.T("llm.info.fetched_models", "Google AI"), zap.Int("count", len(modelList)))
	return modelList, nil
}

// getSafetySettings retorna as configurações de segurança para o Gemini
func (c *GeminiClient) getSafetySettings() []map[string]string {
	// Configurações mais permissivas para uso em desenvolvimento
	return []map[string]string{
		{
			"category":  "HARM_CATEGORY_HARASSMENT",
			"threshold": "BLOCK_ONLY_HIGH",
		},
		{
			"category":  "HARM_CATEGORY_HATE_SPEECH",
			"threshold": "BLOCK_ONLY_HIGH",
		},
		{
			"category":  "HARM_CATEGORY_SEXUALLY_EXPLICIT",
			"threshold": "BLOCK_ONLY_HIGH",
		},
		{
			"category":  "HARM_CATEGORY_DANGEROUS_CONTENT",
			"threshold": "BLOCK_ONLY_HIGH",
		},
	}
}
