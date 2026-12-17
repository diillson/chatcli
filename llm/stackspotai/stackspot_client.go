/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package stackspotai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/diillson/chatcli/config"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/llm/internal/visionwire"
	"github.com/diillson/chatcli/llm/token"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/utils"
	"go.uber.org/zap"
)

// StackSpotClient implementa o cliente para interagir com a API de Agente da StackSpot
type StackSpotClient struct {
	tokenManager token.Manager
	agentID      string
	logger       *zap.Logger
	client       *http.Client
	maxAttempts  int
	backoff      time.Duration
	baseURL      string
	uploadClient *http.Client
	uploadURL    string
	usageState   client.UsageState
}

// LastUsage returns the token usage from the most recent API call.
func (c *StackSpotClient) LastUsage() *models.UsageInfo { return c.usageState.LastUsage() }

// LastStopReason returns the stop reason from the most recent API call.
func (c *StackSpotClient) LastStopReason() string { return c.usageState.LastStopReason() }

// NewStackSpotClient cria uma nova instância de StackSpotClient.
func NewStackSpotClient(tokenManager token.Manager, agentID string, logger *zap.Logger, maxAttempts int, backoff time.Duration) *StackSpotClient {
	httpClient := utils.NewHTTPClient(logger, 900*time.Second)
	return &StackSpotClient{
		tokenManager: tokenManager,
		agentID:      agentID,
		logger:       logger,
		client:       httpClient,
		maxAttempts:  maxAttempts,
		backoff:      backoff,
		baseURL:      config.StackSpotBaseURL,
		uploadClient: newUploadClient(),
		uploadURL:    config.StackSpotUploadBaseURL,
	}
}

// GetModelName retorna o nome do modelo de linguagem utilizado pelo cliente.
func (c *StackSpotClient) GetModelName() string {
	return config.StackSpotDefaultModel
}

// SendPrompt envia um prompt para o Agente e retorna a resposta direta.
func (c *StackSpotClient) SendPrompt(ctx context.Context, prompt string, history []models.Message, maxTokens int) (string, error) {
	conversationHistory := formatConversationHistory(history)
	fullPrompt := fmt.Sprintf("%sUsuário: %s", conversationHistory, prompt)

	start := time.Now()
	client.LogRequestStart(c.logger, "STACKSPOT", c.GetModelName(), client.CallerField(ctx),
		zap.Int("payload_bytes", len(fullPrompt)),
		zap.Int("history_len", len(history)),
		zap.Int("max_tokens", maxTokens),
	)

	uploadIDs, err := c.uploadImages(ctx, visionwire.ImageFiles(history))
	if err != nil {
		client.LogRequestFinish(c.logger, "STACKSPOT", c.GetModelName(), "error", time.Since(start), client.CallerField(ctx))
		return "", err
	}

	llmResponse, err := utils.Retry(ctx, c.logger, c.maxAttempts, c.backoff, func(ctx context.Context) (string, error) {
		return c.executeWithTokenRetry(ctx, func(token string) (string, error) {
			return c.sendChatRequest(ctx, fullPrompt, uploadIDs, token)
		})
	})

	if err != nil {
		client.LogRequestFinish(c.logger, "STACKSPOT", c.GetModelName(), "error", time.Since(start), client.CallerField(ctx))
		c.logger.Error(i18n.T("llm.stackspot.get_response_error"), zap.Error(err))
		return "", err
	}

	client.LogRequestFinish(c.logger, "STACKSPOT", c.GetModelName(), "success", time.Since(start), client.CallerField(ctx),
		zap.Int("response_chars", len(llmResponse)),
	)
	return llmResponse, nil
}

// sendChatRequest envia uma requisição de chat para a API do Agente.
func (c *StackSpotClient) sendChatRequest(ctx context.Context, prompt string, uploadIDs []string, accessToken string) (string, error) {
	url := fmt.Sprintf("%s/agent/%s/chat", c.baseURL, c.agentID)

	requestBody := map[string]interface{}{
		"streaming":             false,
		"user_prompt":           prompt,
		"stackspot_knowledge":   true, // Habilitado conforme exemplo
		"return_ks_in_response": false,
	}
	if len(uploadIDs) > 0 {
		requestBody["upload_ids"] = uploadIDs
	}
	jsonValue, err := json.Marshal(requestBody)
	if err != nil {
		return "", fmt.Errorf("%s: %w", i18n.T("llm.stackspot.prepare_chat_request"), err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(string(jsonValue)))
	if err != nil {
		return "", fmt.Errorf("%s: %w", i18n.T("llm.stackspot.create_chat_request"), err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := c.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("%s: %w", i18n.T("llm.stackspot.do_chat_request"), err)
	}
	defer func() { _ = resp.Body.Close() }()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("%s: %w", i18n.T("llm.stackspot.read_chat_response"), err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", &utils.APIError{StatusCode: resp.StatusCode, Message: utils.SanitizeSensitiveText(string(bodyBytes))}
	}

	// **BLOCO CORRIGIDO COM BASE NA DOCUMENTAÇÃO**
	var response struct {
		Message    string `json:"message"`
		StopReason string `json:"stop_reason"`
		Tokens     struct {
			User       int `json:"user"`
			Enrichment int `json:"enrichment"`
			Output     int `json:"output"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(bodyBytes, &response); err != nil {
		return "", fmt.Errorf("%s: %w", i18n.T("llm.stackspot.decode_chat_response"), err)
	}

	// Log do consumo de tokens
	c.logger.Debug("Consumo de tokens da StackSpot API",
		zap.Int("user", response.Tokens.User),
		zap.Int("enrichment", response.Tokens.Enrichment),
		zap.Int("output", response.Tokens.Output),
	)

	// Store usage info (StackSpot custom format)
	promptTokens := response.Tokens.User + response.Tokens.Enrichment
	if promptTokens > 0 || response.Tokens.Output > 0 {
		usage := &models.UsageInfo{
			PromptTokens:     promptTokens,
			CompletionTokens: response.Tokens.Output,
			TotalTokens:      promptTokens + response.Tokens.Output,
			IsReal:           true,
		}
		// StackSpot reports user+enrichment as the whole input; no cache
		// split exists on this API.
		usage.Normalize(models.CacheSubset)
		c.usageState.StoreUsage(usage)
	}
	if response.StopReason != "" {
		c.usageState.StoreStopReason(response.StopReason)
	}

	if response.Message == "" {
		return "", fmt.Errorf("%s", i18n.T("llm.stackspot.empty_response", response.StopReason))
	}

	return response.Message, nil
}

func (c *StackSpotClient) executeWithTokenRetry(ctx context.Context, requestFunc func(string) (string, error)) (string, error) {
	token, err := c.tokenManager.GetAccessToken(ctx)
	if err != nil {
		return "", fmt.Errorf("%s: %w", i18n.T("llm.stackspot.get_token_error"), err)
	}

	response, err := requestFunc(token)
	if err != nil {
		var apiErr *utils.APIError
		if errors.As(err, &apiErr) && (apiErr.StatusCode == http.StatusUnauthorized || apiErr.StatusCode == http.StatusForbidden) {
			c.logger.Info(i18n.T("llm.stackspot.token_invalid_renewing"))
			newToken, tokenErr := c.tokenManager.RefreshToken(ctx)
			if tokenErr != nil {
				return "", fmt.Errorf("%s: %w", i18n.T("llm.stackspot.renew_token_error"), tokenErr)
			}
			return requestFunc(newToken)
		}
		return "", err
	}
	return response, nil
}

func formatConversationHistory(history []models.Message) string {
	var conversationBuilder strings.Builder
	for _, msg := range history {
		role := "Usuário"
		if msg.Role == "assistant" {
			role = "Assistente"
		}
		fmt.Fprintf(&conversationBuilder, "%s: %s%s\n", role, visionwire.TextWithDocuments(msg), visionwire.ImagePlaceholders(msg))
	}
	return conversationBuilder.String()
}
