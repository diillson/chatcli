/*
 * ChatCLI - Native tool use for the NVIDIA API catalog
 * The NVIDIA API is OpenAI-compatible for tool calling.
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package nvidia

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/diillson/chatcli/auth"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/llm/catalog"
	"github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/llm/internal/visionwire"
	"github.com/diillson/chatcli/llm/toolshim"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/utils"
	"go.uber.org/zap"
)

// Ensure NvidiaClient implements ToolAwareClient.
var _ client.ToolAwareClient = (*NvidiaClient)(nil)

// SupportsNativeTools returns true: the API takes OpenAI-format tool
// definitions. A model that does not call tools answers in text, which the
// agent loop handles.
func (c *NvidiaClient) SupportsNativeTools() bool {
	return true
}

// SendPromptWithTools sends a prompt with tool definitions.
func (c *NvidiaClient) SendPromptWithTools(ctx context.Context, prompt string, history []models.Message, tools []models.ToolDefinition, maxTokens int) (*models.LLMResponse, error) {
	// Clear per-call usage so a call whose response carries no usage block
	// falls back to estimation instead of re-counting the previous call.
	c.usageState.StoreUsage(nil)

	effectiveMaxTokens := maxTokens
	if effectiveMaxTokens <= 0 {
		effectiveMaxTokens = c.getMaxTokens()
	}

	sortedTools := client.SortToolDefinitions(tools)
	messages := buildToolMessages(prompt, history, c.model)

	toolDefs := make([]map[string]interface{}, 0, len(sortedTools))
	for _, t := range sortedTools {
		toolDefs = append(toolDefs, map[string]interface{}{
			"type": "function",
			"function": map[string]interface{}{
				"name":        t.Function.Name,
				"description": t.Function.Description,
				"parameters":  t.Function.Parameters,
			},
		})
	}

	payload := map[string]interface{}{
		"model":      c.model,
		"messages":   messages,
		"max_tokens": effectiveMaxTokens,
	}
	if len(toolDefs) > 0 {
		payload["tools"] = toolDefs
	}
	c.applyThinking(payload)
	if len(toolDefs) > 0 {
		c.applyToolTemplate(payload)
	}
	// No prompt_cache_key: the API caches prompt prefixes on its own and
	// reports the cached tokens without it, and several hosted models
	// (MiniMax, Inkling, Ising) answer 422 when the field is present
	// (seen live, Dec 12 2026).

	jsonValue, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.tool.error.marshaling_payload"), err)
	}

	start := time.Now()
	client.LogRequestStart(c.logger, "NVIDIA", c.model, client.CallerField(ctx),
		zap.String("path", "tool_use"),
		zap.Int("payload_bytes", len(jsonValue)),
		zap.Int("history_len", len(history)),
		zap.Int("max_tokens", effectiveMaxTokens),
		zap.Int("tool_count", len(tools)),
	)

	resp, err := utils.Retry(ctx, c.logger, c.maxAttempts, c.backoff, func(ctx context.Context) (string, error) {
		httpResp, err := auth.DoWithRefresh(ctx, c.provider, func(token string) (*http.Response, error) {
			return c.sendRequest(ctx, jsonValue, token)
		})
		if err != nil {
			return "", err
		}
		defer func() { _ = httpResp.Body.Close() }()

		bodyBytes, err := io.ReadAll(httpResp.Body)
		if err != nil {
			return "", fmt.Errorf("%s: %w", i18n.T("llm.tool.error.reading_response"), err)
		}
		if httpResp.StatusCode != 200 {
			return "", &utils.APIError{StatusCode: httpResp.StatusCode, Message: utils.SanitizeSensitiveText(string(bodyBytes))}
		}
		return string(bodyBytes), nil
	})
	if err != nil {
		client.LogRequestFinish(c.logger, "NVIDIA", c.model, "error", time.Since(start), client.CallerField(ctx),
			zap.String("path", "tool_use"),
		)
		return nil, err
	}

	client.LogRequestFinish(c.logger, "NVIDIA", c.model, "success", time.Since(start), client.CallerField(ctx),
		zap.String("path", "tool_use"),
		zap.Int("response_chars", len(resp)),
	)
	response, err := parseToolResponse(resp, c.logger)
	if err == nil && response != nil && response.Usage != nil {
		// Mirror the tool-path usage into the client state so LastUsage()
		// reflects THIS call instead of a stale buffered one.
		c.usageState.StoreUsage(response.Usage)
	}
	return response, err
}

// buildToolMessages constructs the messages array supporting tool calls and results.
func buildToolMessages(prompt string, history []models.Message, model string) []interface{} {
	var messages []interface{}

	for _, msg := range history {
		role := strings.ToLower(strings.TrimSpace(msg.Role))

		switch role {
		case "tool":
			messages = append(messages, map[string]interface{}{
				"role":         "tool",
				"tool_call_id": msg.ToolCallID,
				"content":      toolshim.MarkOpenAICompatibleToolError(msg),
			})
		case "assistant":
			if len(msg.ToolCalls) > 0 {
				toolCalls := make([]map[string]interface{}, 0, len(msg.ToolCalls))
				for _, tc := range msg.ToolCalls {
					argsJSON := tc.ArgumentsJSON()
					toolCalls = append(toolCalls, map[string]interface{}{
						"id":   tc.ID,
						"type": "function",
						"function": map[string]interface{}{
							"name":      tc.Name,
							"arguments": argsJSON,
						},
					})
				}
				m := map[string]interface{}{
					"role":       "assistant",
					"tool_calls": toolCalls,
				}
				if msg.Content != "" {
					m["content"] = msg.Content
				}
				messages = append(messages, m)
			} else {
				messages = append(messages, map[string]interface{}{
					"role":    "assistant",
					"content": visionwire.OpenAIMessageContent(catalog.ProviderNvidia, model, msg),
				})
			}
		case "system", "user":
			messages = append(messages, map[string]interface{}{
				"role":    role,
				"content": visionwire.OpenAIMessageContent(catalog.ProviderNvidia, model, msg),
			})
		default:
			messages = append(messages, map[string]interface{}{
				"role":    "user",
				"content": visionwire.OpenAIMessageContent(catalog.ProviderNvidia, model, msg),
			})
		}
	}

	if len(history) == 0 || history[len(history)-1].Role != "user" || history[len(history)-1].Content != prompt {
		if strings.TrimSpace(prompt) != "" {
			messages = append(messages, map[string]interface{}{
				"role":    "user",
				"content": prompt,
			})
		}
	}

	return messages
}

// parseToolResponse parses a chat completions response with tool calls.
func parseToolResponse(body string, _ *zap.Logger) (*models.LLMResponse, error) {
	var result map[string]interface{}
	if err := json.Unmarshal([]byte(body), &result); err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.tool.error.decoding_response"), err)
	}

	choices, ok := result["choices"].([]interface{})
	if !ok || len(choices) == 0 {
		return nil, fmt.Errorf("%s", i18n.T("llm.tool.error.no_choices"))
	}

	firstChoice, ok := choices[0].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("%s", i18n.T("llm.tool.error.unexpected_choice_format"))
	}

	message, ok := firstChoice["message"].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("%s", i18n.T("llm.tool.error.no_message_in_choice"))
	}

	response := &models.LLMResponse{}

	if content, ok := message["content"].(string); ok {
		response.Content = content
	}

	if reason, ok := firstChoice["finish_reason"].(string); ok {
		response.StopReason = reason
	}

	if toolCallsRaw, ok := message["tool_calls"].([]interface{}); ok {
		for _, tcRaw := range toolCallsRaw {
			tc, ok := tcRaw.(map[string]interface{})
			if !ok {
				continue
			}

			toolCall := models.ToolCall{Type: "function"}

			if id, ok := tc["id"].(string); ok {
				toolCall.ID = id
			}

			if fn, ok := tc["function"].(map[string]interface{}); ok {
				if name, ok := fn["name"].(string); ok {
					toolCall.Name = name
				}
				if argsStr, ok := fn["arguments"].(string); ok {
					var args map[string]interface{}
					if err := json.Unmarshal([]byte(argsStr), &args); err == nil {
						toolCall.Arguments = args
					} else {
						toolCall.Arguments = map[string]interface{}{"raw": argsStr}
					}
				}
			}

			response.ToolCalls = append(response.ToolCalls, toolCall)
		}
	}

	// Shared OpenAI-compatible parser: marks the data as real API usage
	// (IsReal) and surfaces cached/reasoning token details — the hand-rolled
	// block it replaces silently dropped IsReal, making /cost label real
	// counts as "character estimate".
	response.Usage = client.ParseOpenAIUsage(result)

	return response, nil
}
