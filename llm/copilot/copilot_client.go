/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package copilot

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
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/llm/catalog"
	"github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/llm/internal/visionwire"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/utils"
	"github.com/diillson/chatcli/version"
	"go.uber.org/zap"
)

const (
	// CopilotAPIBaseURL is the base URL for the GitHub Copilot Chat API.
	CopilotAPIBaseURL = "https://api.githubcopilot.com"

	// CopilotChatCompletionsPath is the chat completions endpoint.
	CopilotChatCompletionsPath = "/chat/completions"

	// CopilotModelsPath is the models listing endpoint.
	CopilotModelsPath = "/models"
)

// Client implements the LLMClient interface for GitHub Copilot.
type Client struct {
	provider    auth.TokenProvider
	model       string
	logger      *zap.Logger
	client      *http.Client
	maxAttempts int
	backoff     time.Duration
	baseURL     string
	usageState  client.UsageState
}

// LastUsage returns the token usage from the most recent API call.
func (c *Client) LastUsage() *models.UsageInfo { return c.usageState.LastUsage() }

// LastStopReason returns the stop reason from the most recent API call.
func (c *Client) LastStopReason() string { return c.usageState.LastStopReason() }

// NewClient creates a new GitHub Copilot client.
func NewClient(provider auth.TokenProvider, model string, logger *zap.Logger, maxAttempts int, backoff time.Duration) *Client {
	httpClient := utils.NewHTTPClient(logger, 900*time.Second)

	baseURL := CopilotAPIBaseURL
	if env := os.Getenv("COPILOT_API_BASE_URL"); env != "" {
		baseURL = strings.TrimRight(env, "/")
	}

	return &Client{
		provider:    provider,
		model:       strings.ToLower(model),
		logger:      logger,
		client:      httpClient,
		maxAttempts: maxAttempts,
		backoff:     backoff,
		baseURL:     baseURL,
	}
}

// GetModelName returns the friendly display name for the model via catalog.
func (c *Client) GetModelName() string {
	return catalog.GetDisplayName(catalog.ProviderCopilot, c.model)
}

func (c *Client) getMaxTokens() int {
	if tokenStr := os.Getenv("COPILOT_MAX_TOKENS"); tokenStr != "" {
		if parsedTokens, err := strconv.Atoi(tokenStr); err == nil && parsedTokens > 0 {
			return parsedTokens
		}
	}
	return catalog.GetMaxTokens(catalog.ProviderCopilot, c.model, 0)
}

// SendPrompt sends a prompt to the GitHub Copilot API and returns the response.
func (c *Client) SendPrompt(ctx context.Context, prompt string, history []models.Message, maxTokens int) (string, error) {
	// A response without a usage block must not re-book the previous
	// call's tokens as this call's: reset before the request.
	c.usageState.StoreUsage(nil)
	effectiveMaxTokens := maxTokens
	if effectiveMaxTokens <= 0 {
		effectiveMaxTokens = c.getMaxTokens()
	}

	messages := make([]map[string]interface{}, 0, len(history)+1)
	for _, msg := range history {
		role := strings.ToLower(strings.TrimSpace(msg.Role))
		switch role {
		case "system", "user", "assistant":
			// valid
		default:
			role = "user"
		}
		messages = append(messages, map[string]interface{}{
			"role":    role,
			"content": visionwire.OpenAIMessageContent(catalog.ProviderCopilot, c.model, msg),
		})
	}

	// Append the current prompt if not already the last message
	if len(history) == 0 || history[len(history)-1].Role != "user" || history[len(history)-1].Content != prompt {
		if strings.TrimSpace(prompt) != "" {
			messages = append(messages, map[string]interface{}{
				"role":    "user",
				"content": prompt,
			})
		}
	}

	payload := map[string]interface{}{
		"model":    c.model,
		"messages": messages,
		"stream":   false,
		"store":    false, // Copilot API: don't store conversations
	}

	// Per-turn effort: same chat schema as OpenAI, same field.
	if eff := client.OpenAIReasoningEffort(c.model, client.EffortFromContext(ctx)); eff != "" {
		payload["reasoning_effort"] = eff
	}

	// Automatic prompt caching routing hint on OpenAI-compatible upstreams
	// (ignored by those that do not route on it). See client.PromptCacheKey.
	if key := client.PromptCacheKey(history); key != "" {
		payload["prompt_cache_key"] = key
	}

	// Copilot API: do NOT send max_tokens / maxOutputTokens
	// as per the API contract. The API manages token limits internally.
	// Only set if user explicitly configured it.
	if os.Getenv("COPILOT_MAX_TOKENS") != "" {
		payload["max_tokens"] = effectiveMaxTokens
	}

	jsonValue, err := json.Marshal(payload)
	if err != nil {
		c.logger.Error(i18n.T("llm.copilot.marshal_failed"), zap.Error(err))
		return "", fmt.Errorf("%s: %w", i18n.T("llm.copilot.prepare_request_failed"), err)
	}

	hasImages := visionwire.AnyImages(history)
	start := time.Now()
	client.LogRequestStart(c.logger, "COPILOT", c.model, client.CallerField(ctx),
		zap.Int("payload_bytes", len(jsonValue)),
		zap.Int("history_len", len(history)),
		zap.Int("max_tokens", effectiveMaxTokens),
	)

	response, err := utils.Retry(ctx, c.logger, c.maxAttempts, c.backoff, func(ctx context.Context) (string, error) {
		resp, err := auth.DoWithRefresh(ctx, c.provider, func(token string) (*http.Response, error) {
			return c.sendRequest(ctx, jsonValue, hasImages, token)
		})
		if err != nil {
			return "", err
		}
		defer func() { _ = resp.Body.Close() }()
		return c.processResponse(resp)
	})
	if err != nil {
		client.LogRequestFinish(c.logger, "COPILOT", c.model, "error", time.Since(start), client.CallerField(ctx))
		return response, err
	}
	client.LogRequestFinish(c.logger, "COPILOT", c.model, "success", time.Since(start), client.CallerField(ctx),
		zap.Int("response_chars", len(response)),
	)
	return response, nil
}

// sendRequest sends the HTTP request to the Copilot API with required headers.
func (c *Client) sendRequest(ctx context.Context, jsonValue []byte, hasImages bool, token string) (*http.Response, error) {
	apiURL := c.baseURL + CopilotChatCompletionsPath

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, utils.NewJSONReader(jsonValue))
	if err != nil {
		c.logger.Error(i18n.T("llm.copilot.create_request_failed"), zap.Error(err))
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.copilot.create_request_failed"), err)
	}

	// Required headers for Copilot API
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Openai-Intent", "conversation-edits")
	req.Header.Set("X-Initiator", "user")
	if hasImages {
		// Without it a request with images is answered 400 "missing
		// required Copilot-Vision-Request header". Only then: vision
		// requests have a rate limit of their own.
		req.Header.Set("Copilot-Vision-Request", "true")
	}

	// User-Agent with version
	ver, _, _ := version.GetBuildInfo()
	req.Header.Set("User-Agent", "chatcli/"+ver)

	// Editor identification (required by some Copilot API versions)
	req.Header.Set("Editor-Version", "chatcli/"+ver)
	req.Header.Set("Editor-Plugin-Version", "chatcli/"+ver)

	return c.client.Do(req)
}

// processResponse processes the Copilot API response (OpenAI-compatible format).
func (c *Client) processResponse(resp *http.Response) (string, error) {
	defer func() { _ = resp.Body.Close() }()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		c.logger.Error(i18n.T("llm.copilot.read_response_failed"), zap.Error(err))
		return "", fmt.Errorf("%s: %w", i18n.T("llm.copilot.read_response_failed"), err)
	}

	if resp.StatusCode == http.StatusForbidden {
		return "", &utils.APIError{
			StatusCode: resp.StatusCode,
			Message:    i18n.T("llm.copilot.access_denied"),
		}
	}

	if resp.StatusCode != http.StatusOK {
		return "", &utils.APIError{
			StatusCode: resp.StatusCode,
			Message:    utils.SanitizeSensitiveText(string(bodyBytes)),
		}
	}

	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}

	if err := json.Unmarshal(bodyBytes, &result); err != nil {
		c.logger.Error(i18n.T("llm.copilot.decode_response_failed"), zap.Error(err))
		return "", fmt.Errorf("%s: %w", i18n.T("llm.copilot.decode_response_failed"), err)
	}

	// Extract usage and stop reason
	var rawResult map[string]interface{}
	if err := json.Unmarshal(bodyBytes, &rawResult); err == nil {
		if usage := client.ParseOpenAIUsage(rawResult); usage != nil {
			c.usageState.StoreUsage(usage)
		}
		c.usageState.StoreStopReason(client.ParseOpenAIFinishReason(rawResult))
	}

	if len(result.Choices) == 0 {
		c.logger.Error(i18n.T("llm.copilot.no_response"), zap.String("body", string(bodyBytes)))
		return "", errors.New(i18n.T("llm.copilot.no_response_error"))
	}

	return result.Choices[0].Message.Content, nil
}

// newAuthenticatedRequest creates an HTTP request with Copilot auth headers.
func (c *Client) newAuthenticatedRequest(ctx context.Context, method, path string, body io.Reader, token string) (*http.Request, error) {
	apiURL := c.baseURL + path
	req, err := http.NewRequestWithContext(ctx, method, apiURL, body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.copilot.create_request_failed"), err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Openai-Intent", "conversation-edits")
	req.Header.Set("X-Initiator", "user")
	ver, _, _ := version.GetBuildInfo()
	req.Header.Set("User-Agent", "chatcli/"+ver)
	req.Header.Set("Editor-Version", "chatcli/"+ver)
	req.Header.Set("Editor-Plugin-Version", "chatcli/"+ver)
	return req, nil
}

// ListModels fetches available models from the Copilot API's /models endpoint.
// It also dynamically registers discovered models in the catalog.
func (c *Client) ListModels(ctx context.Context) ([]client.ModelInfo, error) {
	resp, err := auth.DoWithRefresh(ctx, c.provider, func(token string) (*http.Response, error) {
		req, err := c.newAuthenticatedRequest(ctx, http.MethodGet, CopilotModelsPath, nil, token)
		if err != nil {
			return nil, err
		}
		return c.client.Do(req)
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.copilot.fetch_models_failed"), err)
	}
	defer func() { _ = resp.Body.Close() }()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.error.read_response_for", "Copilot"), err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s", i18n.T("llm.error.api_error_code", "Copilot", resp.StatusCode, utils.SanitizeSensitiveText(string(bodyBytes))))
	}

	// OpenAI-compatible format: {"data": [{"id": "...", "name": "...", ...}]}
	var result struct {
		Data []struct {
			ID                 string                 `json:"id"`
			Name               string                 `json:"name"`
			ModelPickerEnabled bool                   `json:"model_picker_enabled"`
			Capabilities       map[string]interface{} `json:"capabilities"`
		} `json:"data"`
	}

	if err := json.Unmarshal(bodyBytes, &result); err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.error.decode_response_for", "Copilot"), err)
	}

	modelInfos := make([]client.ModelInfo, 0, len(result.Data))
	for _, m := range result.Data {
		displayName := m.Name
		if displayName == "" {
			displayName = m.ID
		}

		modelInfos = append(modelInfos, client.ModelInfo{
			ID:          m.ID,
			DisplayName: displayName + " (Copilot)",
			Source:      client.ModelSourceAPI,
		})

		// Dynamically register in catalog if not already present
		if _, ok := catalog.Resolve(catalog.ProviderCopilot, m.ID); !ok {
			caps := []string{"tools"}
			vision, visionKnown := copilotSupportsVision(m.Capabilities)
			if vision {
				caps = append(caps, "vision")
			}
			catalog.Register(catalog.ModelMeta{
				ID:                  m.ID,
				Aliases:             []string{"copilot-" + m.ID},
				DisplayName:         displayName + " (Copilot)",
				Provider:            catalog.ProviderCopilot,
				ContextWindow:       128000,
				MaxOutputTokens:     16384,
				PreferredAPI:        catalog.APIChatCompletions,
				Capabilities:        caps,
				CapabilitiesUnknown: !visionKnown,
			})
		}
	}

	c.logger.Info(i18n.T("llm.info.fetched_models", "Copilot"), zap.Int("count", len(modelInfos)))
	return modelInfos, nil
}

// copilotSupportsVision reads capabilities.supports.vision from a /models
// entry; known=false when the entry does not say.
func copilotSupportsVision(capabilities map[string]interface{}) (vision, known bool) {
	supports, ok := capabilities["supports"].(map[string]interface{})
	if !ok {
		return false, false
	}
	v, ok := supports["vision"].(bool)
	return v, ok
}
