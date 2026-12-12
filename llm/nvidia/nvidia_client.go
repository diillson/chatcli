/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package nvidia

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/diillson/chatcli/auth"
	"github.com/diillson/chatcli/config"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/llm/catalog"
	"github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/llm/internal/visionwire"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/utils"
	"go.uber.org/zap"
)

// NvidiaClient talks to the NVIDIA API catalog (build.nvidia.com), the
// hosted endpoint behind integrate.api.nvidia.com that serves Nemotron and
// partner models. The API is OpenAI-compatible (chat/completions), and a
// self-hosted NIM speaks the same format: NVIDIA_API_URL points the client
// at one.
//
// Default model: nvidia/nemotron-3-ultra-550b-a55b.
type NvidiaClient struct {
	provider    auth.TokenProvider
	model       string
	logger      *zap.Logger
	client      *http.Client
	maxAttempts int
	backoff     time.Duration
	apiURL      string
	// thinkingMode is NVIDIA_THINKING: "" or "auto" leaves the model's
	// default, "enabled"/"disabled" set it explicitly.
	thinkingMode string
	usageState   client.UsageState
}

// LastUsage returns the token usage from the most recent API call.
func (c *NvidiaClient) LastUsage() *models.UsageInfo { return c.usageState.LastUsage() }

// LastStopReason returns the stop reason from the most recent API call.
func (c *NvidiaClient) LastStopReason() string { return c.usageState.LastStopReason() }

// NewNvidiaClient creates a client for model. A catalog alias
// ("nemotron-ultra") becomes the id the API serves; any other id is sent as
// given, because a self-hosted NIM may serve ids that are not lower case.
func NewNvidiaClient(provider auth.TokenProvider, model string, logger *zap.Logger, maxAttempts int, backoff time.Duration) *NvidiaClient {
	httpClient := utils.NewHTTPClient(logger, 900*time.Second)
	return &NvidiaClient{
		provider:     provider,
		model:        wireModel(model),
		logger:       logger,
		client:       httpClient,
		maxAttempts:  maxAttempts,
		backoff:      backoff,
		apiURL:       config.NvidiaAPIURL,
		thinkingMode: strings.ToLower(strings.TrimSpace(os.Getenv("NVIDIA_THINKING"))),
	}
}

// wireModel maps an exact catalog alias to the id the API serves. Only the
// exact pass is used: a loose match would rewrite an id the catalog does
// not know into its nearest relative.
func wireModel(model string) string {
	model = strings.TrimSpace(model)
	if meta, ok := catalog.ResolveExact(catalog.ProviderNvidia, model); ok && meta.ID != "" {
		return meta.ID
	}
	return model
}

// GetModelName returns the model's display name: the catalog's when it
// knows the model, a readable form of the id otherwise.
func (c *NvidiaClient) GetModelName() string {
	if meta, ok := catalog.Resolve(catalog.ProviderNvidia, c.model); ok && meta.DisplayName != "" {
		return meta.DisplayName
	}
	return DisplayName(c.model)
}

func (c *NvidiaClient) getMaxTokens() int {
	if tokenStr := os.Getenv("NVIDIA_MAX_TOKENS"); tokenStr != "" {
		if parsedTokens, err := strconv.Atoi(tokenStr); err == nil && parsedTokens > 0 {
			c.logger.Debug(i18n.T("llm.info.using_custom_max_tokens", "NVIDIA_MAX_TOKENS"), zap.Int("max_tokens", parsedTokens))
			return parsedTokens
		}
	}
	return catalog.GetMaxTokens(catalog.ProviderNvidia, c.model, 0)
}

// supportsThinking reports whether the catalog lists the model with a
// reasoning toggle.
func (c *NvidiaClient) supportsThinking() bool {
	if meta, ok := catalog.Resolve(catalog.ProviderNvidia, c.model); ok {
		for _, capability := range meta.Capabilities {
			if capability == "thinking" {
				return true
			}
		}
	}
	return false
}

// applyThinking sets chat_template_kwargs.enable_thinking, the switch the
// Nemotron model cards document, when NVIDIA_THINKING asks for an explicit
// mode and the model has the toggle. "auto" leaves the payload untouched,
// so the model's own default applies.
func (c *NvidiaClient) applyThinking(payload map[string]interface{}) {
	if !c.supportsThinking() {
		return
	}
	switch c.thinkingMode {
	case "enabled", "on", "true":
		payload["chat_template_kwargs"] = map[string]interface{}{"enable_thinking": true}
	case "disabled", "off", "false":
		payload["chat_template_kwargs"] = map[string]interface{}{"enable_thinking": false}
	}
}

// nonEmptyContentModels lists the models whose card asks agents that call
// tools to send chat_template_kwargs.force_nonempty_content: without it a
// turn that only calls tools can come back with the reasoning and the tool
// calls parsed wrong. Source: the Nemotron 3 Ultra model card (Dec 2026).
var nonEmptyContentModels = map[string]bool{
	"nvidia/nemotron-3-ultra-550b-a55b": true,
}

// applyToolTemplate adds force_nonempty_content to a request that carries
// tools, for the models that document it. It keeps an enable_thinking value
// applyThinking already set.
func (c *NvidiaClient) applyToolTemplate(payload map[string]interface{}) {
	if !nonEmptyContentModels[strings.ToLower(c.model)] {
		return
	}
	kwargs, ok := payload["chat_template_kwargs"].(map[string]interface{})
	if !ok {
		kwargs = map[string]interface{}{}
		payload["chat_template_kwargs"] = kwargs
	}
	kwargs["force_nonempty_content"] = true
}

// SendPrompt sends a prompt and returns the model's answer.
func (c *NvidiaClient) SendPrompt(ctx context.Context, prompt string, history []models.Message, maxTokens int) (string, error) {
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
		messages = append(messages, map[string]interface{}{"role": role, "content": visionwire.OpenAIMessageContent(catalog.ProviderNvidia, c.model, msg)})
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
	// No prompt_cache_key: the API caches prompt prefixes on its own and
	// reports the cached tokens without it, and several hosted models
	// (MiniMax, Inkling, Ising) answer 422 when the field is present
	// (seen live, Dec 12 2026).

	jsonValue, err := json.Marshal(payload)
	if err != nil {
		c.logger.Error(i18n.T("llm.error.marshal_payload_for", "NVIDIA"), zap.Error(err))
		return "", fmt.Errorf("%s: %w", i18n.T("llm.error.prepare_request"), err)
	}

	start := time.Now()
	client.LogRequestStart(c.logger, "NVIDIA", c.model, client.CallerField(ctx),
		zap.Int("payload_bytes", len(jsonValue)),
		zap.Int("history_len", len(history)),
		zap.Int("max_tokens", effectiveMaxTokens),
	)

	response, err := utils.Retry(ctx, c.logger, c.maxAttempts, c.backoff, func(ctx context.Context) (string, error) {
		//nolint:bodyclose // processResponse takes ownership of resp
		// and defers Body.Close(); closing here would double-close.
		resp, err := auth.DoWithRefresh(ctx, c.provider, func(token string) (*http.Response, error) {
			return c.sendRequest(ctx, jsonValue, token)
		})
		if err != nil {
			return "", err
		}
		return c.processResponse(resp)
	})

	if err != nil {
		client.LogRequestFinish(c.logger, "NVIDIA", c.model, "error", time.Since(start), client.CallerField(ctx))
		c.logger.Error(i18n.T("llm.error.get_response_after_retries", "NVIDIA"), zap.Error(err))
		return "", err
	}

	client.LogRequestFinish(c.logger, "NVIDIA", c.model, "success", time.Since(start), client.CallerField(ctx),
		zap.Int("response_chars", len(response)),
	)
	return response, nil
}

// sendRequest posts the payload to the chat completions endpoint.
func (c *NvidiaClient) sendRequest(ctx context.Context, jsonValue []byte, token string) (*http.Response, error) {
	apiURL := utils.GetEnvOrDefault("NVIDIA_API_URL", c.apiURL)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, utils.NewJSONReader(jsonValue))
	if err != nil {
		c.logger.Error(i18n.T("llm.error.create_request"), zap.Error(err))
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.error.create_request"), err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	return c.client.Do(req)
}

// processResponse reads a chat completions response.
func (c *NvidiaClient) processResponse(resp *http.Response) (string, error) {
	defer func() { _ = resp.Body.Close() }()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		c.logger.Error(i18n.T("llm.error.read_response_for", "NVIDIA"), zap.Error(err))
		return "", fmt.Errorf("%s: %w", i18n.T("llm.error.read_response_for", "NVIDIA"), err)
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
		c.logger.Error(i18n.T("llm.error.decode_response_json_for", "NVIDIA"), zap.Error(err), zap.Int("body_size", len(bodyBytes)))
		return "", fmt.Errorf("%s: %w", i18n.T("llm.error.decode_response_for", "NVIDIA"), err)
	}

	// Extract usage and stop reason for cost tracking.
	var rawResult map[string]interface{}
	if err := json.Unmarshal(bodyBytes, &rawResult); err == nil {
		if usage := client.ParseOpenAIUsage(rawResult); usage != nil {
			c.usageState.StoreUsage(usage)
		}
		c.usageState.StoreStopReason(client.ParseOpenAIFinishReason(rawResult))
	}

	if result.Error.Message != "" {
		c.logger.Error(i18n.T("llm.error.api_error_payload", "NVIDIA"), zap.String("error_message", result.Error.Message))
		return "", fmt.Errorf("%s", i18n.T("llm.error.api_error", "NVIDIA", result.Error.Message))
	}

	if len(result.Choices) == 0 {
		c.logger.Warn(i18n.T("llm.warn.empty_choices", "NVIDIA"), zap.Int("body_size", len(bodyBytes)))
		return "", errors.New(i18n.T("llm.error.no_choices", "NVIDIA"))
	}

	firstChoice := result.Choices[0]
	if firstChoice.Message.Content == "" {
		c.logger.Warn(i18n.T("llm.warn.empty_content", "NVIDIA"),
			zap.String("finish_reason", firstChoice.FinishReason),
			zap.Int("body_size", len(bodyBytes)))

		if firstChoice.FinishReason == "length" {
			return "", errors.New(i18n.T("llm.error.empty_response_max_tokens", "NVIDIA"))
		}
		return "", errors.New(i18n.T("llm.error.empty_response_unspecified", "NVIDIA"))
	}

	return firstChoice.Message.Content, nil
}

// nonConversational marks the families that share the /models listing but
// are not models to talk to: embeddings, CLIP, rerankers, safety
// classifiers and detectors. The listing has no capability field, so the
// id is all there is to go by.
var nonConversational = []string{"embed", "nvclip", "rerank", "guard", "safety", "detector", "gliner", "starcoder", "pplx-decider"}

// keepModel reports whether a model id from /models should be listed. The
// official endpoint is filtered to conversational models; a custom endpoint
// (a self-hosted NIM, a gateway) exposes whatever it serves, so everything
// is kept.
func keepModel(id string, custom bool) bool {
	if custom {
		return true
	}
	id = strings.ToLower(id)
	for _, marker := range nonConversational {
		if strings.Contains(id, marker) {
			return false
		}
	}
	return true
}

var (
	sizeToken = regexp.MustCompile(`^[ae]?\d+(\.\d+)?[bkmt]$`)
	acronyms  = map[string]string{
		"ai": "AI", "glm": "GLM", "it": "IT", "nv": "NV", "vl": "VL", "vlm": "VLM", "xs": "XS",
	}
)

// DisplayName turns a catalog id into a name for pickers and the status
// line: "nvidia/nemotron-3-ultra-550b-a55b" reads "Nemotron 3 Ultra 550B
// A55B". The owner prefix is dropped, size tokens are upper-cased and
// version suffixes (v2) are kept as they are.
func DisplayName(id string) string {
	name := id
	if i := strings.LastIndex(id, "/"); i >= 0 {
		name = id[i+1:]
	}
	words := strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '_' })
	if len(words) == 0 {
		return id
	}
	for i, w := range words {
		lower := strings.ToLower(w)
		switch {
		case acronyms[lower] != "":
			words[i] = acronyms[lower]
		case sizeToken.MatchString(lower):
			words[i] = strings.ToUpper(lower)
		case len(w) > 1 && lower[0] == 'v' && lower[1] >= '0' && lower[1] <= '9':
			words[i] = lower
		default:
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

// ListModels fetches the conversational models the endpoint serves — NVIDIA's
// own and the partner models alike — sorted by id.
// The listing is public and carries ids only, so a model the catalog does
// not know is registered with a readable name and no declared
// capabilities: vision is then learned from the model itself.
func (c *NvidiaClient) ListModels(ctx context.Context) ([]client.ModelInfo, error) {
	apiURL := utils.GetEnvOrDefault("NVIDIA_API_URL", c.apiURL)
	modelsURL := strings.TrimSuffix(strings.TrimSuffix(apiURL, "/"), "/chat/completions") + "/models"

	resp, err := auth.DoWithRefresh(ctx, c.provider, func(token string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsURL, nil)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", i18n.T("llm.error.create_request"), err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		return c.client.Do(req)
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.error.request_failed", "NVIDIA"), err)
	}
	defer func() { _ = resp.Body.Close() }()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.error.read_response_for", "NVIDIA"), err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %d: %s", i18n.T("llm.error.request_failed", "NVIDIA"), resp.StatusCode, utils.SanitizeSensitiveText(string(bodyBytes)))
	}

	var result struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(bodyBytes, &result); err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.error.decode_response_for", "NVIDIA"), err)
	}

	custom := utils.IsCustomEndpoint(apiURL, config.NvidiaAPIURL)
	seen := make(map[string]bool, len(result.Data))
	modelsList := make([]client.ModelInfo, 0, len(result.Data))
	for _, m := range result.Data {
		if m.ID == "" || seen[m.ID] || !keepModel(m.ID, custom) {
			continue
		}
		seen[m.ID] = true

		name := DisplayName(m.ID)
		if meta, ok := catalog.Resolve(catalog.ProviderNvidia, m.ID); ok {
			if meta.DisplayName != "" {
				name = meta.DisplayName
			}
		} else {
			catalog.Register(catalog.ModelMeta{
				ID:                  m.ID,
				Aliases:             []string{m.ID},
				DisplayName:         name,
				Provider:            catalog.ProviderNvidia,
				PreferredAPI:        catalog.APIChatCompletions,
				CapabilitiesUnknown: true,
			})
		}
		modelsList = append(modelsList, client.ModelInfo{
			ID:          m.ID,
			DisplayName: name,
			Source:      client.ModelSourceAPI,
		})
	}
	sort.SliceStable(modelsList, func(i, j int) bool { return modelsList[i].ID < modelsList[j].ID })

	c.logger.Info(i18n.T("llm.info.fetched_models", "NVIDIA"), zap.Int("count", len(modelsList)))
	return modelsList, nil
}
