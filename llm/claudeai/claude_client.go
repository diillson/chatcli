/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package claudeai

import (
	"bufio"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/diillson/chatcli/auth"
	"github.com/diillson/chatcli/config"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/llm/catalog"
	"github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/llm/internal/visionwire"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/utils"
	"github.com/klauspost/compress/zstd"
	"go.uber.org/zap"
)

// ClaudeClient é uma estrutura que contém o cliente de ClaudeAI com suas configurações
type ClaudeClient struct {
	provider    auth.TokenProvider
	model       string
	logger      *zap.Logger
	client      *http.Client
	maxAttempts int
	backoff     time.Duration
	apiURL      string

	// catalogProvider and upstreamModel are set for provider plugins in
	// dialect mode (see ClientOptions); empty for the built-in provider.
	catalogProvider string
	upstreamModel   string

	// turnScoped records the emitter of the request currently being built,
	// so the clear_at beta header is added only when a turn-scoped system
	// message actually travels. Held as a pointer: the emitter is per
	// request, and this is the handoff between the builder and the header.
	turnScoped *client.TurnContextEmitter

	// lastRequest is the body of the last request sent on the key/token
	// paths, kept for KeepPromptCacheWarm (keepalive.go).
	// lastRequest remembers the body of the last key/token request for
	// KeepPromptCacheWarm (keepalive.go).
	lastRequest client.LastRequestKeeper

	// usage holds THIS instance's most recent API usage. Read-side only:
	// populated from response bodies/SSE events after the original
	// processing, so the OAuth-sensitive request path stays untouched.
	// See usage_tracker.go for the accessors.
	usage client.UsageState

	// thinking holds the reasoning blocks of THIS instance's most recent
	// response so the caller can replay them in the next assistant turn,
	// which is what the provider requires once extended thinking is on.
	// Behind a pointer on purpose: client.ThinkingState carries a slice,
	// so embedding it by value would turn ClaudeClient from a comparable
	// type into an incomparable one — breaking for anyone comparing
	// client values.
	thinking *client.ThinkingState

	// staleThinking remembers the reasoning blocks the API refused to take
	// back because the conversation before them changed (see
	// client.StaleThinking). Behind a pointer for the same reason.
	staleThinking *client.StaleThinking
}

// LastThinking implements client.ThinkingAwareClient.
func (c *ClaudeClient) LastThinking() []models.ThinkingBlock {
	if c.thinking == nil {
		return nil
	}
	return c.thinking.LastThinking()
}

// LastThinkingModel implements client.ThinkingAwareClient.
func (c *ClaudeClient) LastThinkingModel() string {
	if c.thinking == nil {
		return ""
	}
	return c.thinking.LastThinkingModel()
}

// storeThinking records the reasoning blocks of the response just parsed,
// tagged with the model that produced them.
func (c *ClaudeClient) storeThinking(blocks []models.ThinkingBlock) {
	if c.thinking == nil {
		return
	}
	c.thinking.StoreThinking(c.model, blocks)
}

const (
	oauthAnthropicBeta     = "oauth-2025-04-20,interleaved-thinking-2025-05-14,claude-code-20250219,fine-grained-tool-streaming-2025-05-14"
	oauthSonnet1MBeta      = "context-1m-2025-08-07"
	oauthBaseSystemPrompt  = "You are Claude Code, Anthropic's official CLI for Claude."
	oauthTitleModel        = "claude-haiku-4-5"
	oauthTitleMaxTokens    = 32000
	oauthTitleTemperature  = 0.5
	oauthTitleUserPrefix   = "Generate a title for this conversation:\n"
	oauthTitleUserWrapTmpl = "\n              The following is the text to summarize:\n              <text>\n              %s\n              </text>\n            "
	oauthMessagesBetaQuery = "beta=true"
	oauthContentType       = "application/json"
	oauthAcceptHeader      = "*/*"
	oauthAcceptEncoding    = "gzip, deflate, br, zstd"
	oauthConnectionHeader  = "keep-alive"
)

const oauthTitleSystemPrompt = `You are Claude Code, Anthropic's official CLI for Claude.

You are a title generator. You output ONLY a thread title. Nothing else.

<task>
Generate a brief title that would help the user find this conversation later.

Follow all rules in <rules>
Use the <examples> so you know what a good title looks like.
Your output must be:
- A single line
- ≤50 characters
- No explanations
</task>

<rules>
- you MUST use the same language as the user message you are summarizing
- Title must be grammatically correct and read naturally - no word salad
- Never include tool names in the title (e.g. "read tool", "bash tool", "edit tool")
- Focus on the main topic or question the user needs to retrieve
- Vary your phrasing - avoid repetitive patterns like always starting with "Analyzing"
- When a file is mentioned, focus on WHAT the user wants to do WITH the file, not just that they shared it
- Keep exact: technical terms, numbers, filenames, HTTP codes
- Remove: the, this, my, a, an
- Never assume tech stack
- Never use tools
- NEVER respond to questions, just generate a title for the conversation
- The title should NEVER include "summarizing" or "generating" when generating a title
- DO NOT SAY YOU CANNOT GENERATE A TITLE OR COMPLAIN ABOUT THE INPUT
- Always output something meaningful, even if the input is minimal.
- If the user message is short or conversational (e.g. "hello", "lol", "what's up", "hey"):
  → create a title that reflects the user's tone or intent (such as Greeting, Quick check-in, Light chat, Intro message, etc.)
</rules>

<examples>
"debug 500 errors in production" → Debugging production 500 errors
"refactor user service" → Refactoring user service
"why is app.js failing" → app.js failure investigation
"implement rate limiting" → Rate limiting implementation
"how do I connect postgres to my API" → Postgres API connection
"best practices for React hooks" → React hooks best practices
"@src/auth.ts can you add refresh token support" → Auth refresh token support
"@utils/parser.ts this is broken" → Parser bug fix
"look at @config.json" → Config review
"@App.tsx add dark mode toggle" → Dark mode toggle in App
</examples>
`

// NewClaudeClient cria um novo cliente ClaudeAI com configurações personalizáveis.
func NewClaudeClient(provider auth.TokenProvider, model string, logger *zap.Logger, maxAttempts int, backoff time.Duration) *ClaudeClient {
	var httpClient *http.Client
	if provider.Mode() == auth.AuthModeOAuth {
		// OAuth requests may be rejected by Cloudflare when using Go's standard TLS fingerprint.
		// Use Chrome-like TLS fingerprint via uTLS, matching the approach in openairesponses.
		httpClient = utils.NewHTTPClientWithTransport(logger, 900*time.Second, utils.NewChromeTLSTransport())
	} else {
		httpClient = utils.NewHTTPClient(logger, 900*time.Second)
	}
	// Allow overriding the API URL via ANTHROPIC_BASE_URL (e.g., for MiniMax Anthropic-compatible endpoint)
	apiURL := config.ClaudeAIAPIURL
	if baseURL := os.Getenv("ANTHROPIC_BASE_URL"); baseURL != "" {
		apiURL = strings.TrimRight(baseURL, "/") + "/v1/messages"
		logger.Info(i18n.T("llm.info.using_custom_base_url", "Anthropic", apiURL))
	}

	return &ClaudeClient{
		provider:      provider,
		model:         strings.ToLower(model),
		logger:        logger,
		client:        httpClient,
		maxAttempts:   maxAttempts,
		backoff:       backoff,
		apiURL:        apiURL,
		thinking:      &client.ThinkingState{},
		staleThinking: &client.StaleThinking{},
	}
}

// ClientOptions points a ClaudeClient at an Anthropic Messages-compatible
// endpoint other than the one the environment configures — a provider
// plugin in dialect mode. The zero value reproduces NewClaudeClient.
type ClientOptions struct {
	// MessagesURL is the full Messages endpoint; empty keeps the default.
	MessagesURL string
	// WrapTransport wraps the network transport below the request logger,
	// so headers it injects never appear in the HTTP log.
	WrapTransport func(http.RoundTripper) http.RoundTripper
	// WrapRequest wraps the whole transport, above the request logger: the
	// URL and body it rewrites are the ones the HTTP log shows.
	WrapRequest func(http.RoundTripper) http.RoundTripper
	// CatalogProvider names the catalog provider for display names, the
	// context window and max-tokens sizing (with its *_MAX_TOKENS
	// override); empty means CLAUDEAI.
	CatalogProvider string
	// UpstreamModel is the Anthropic model a gateway id fronts; capability
	// checks (thinking, effort, fast mode, task budget) resolve it in the
	// Anthropic catalog. Empty means the model itself.
	UpstreamModel string
}

// NewClaudeClientWithOptions is NewClaudeClient with endpoint overrides.
func NewClaudeClientWithOptions(provider auth.TokenProvider, model string, logger *zap.Logger, maxAttempts int, backoff time.Duration, opts ClientOptions) *ClaudeClient {
	c := NewClaudeClient(provider, model, logger, maxAttempts, backoff)
	if u := strings.TrimSpace(opts.MessagesURL); u != "" {
		c.apiURL = u
	}
	if opts.WrapTransport != nil {
		c.client = utils.NewHTTPClientWithTransport(logger, 900*time.Second, opts.WrapTransport(utils.NewDefaultTransport()))
	}
	if opts.WrapRequest != nil {
		c.client.Transport = opts.WrapRequest(c.client.Transport)
	}
	c.catalogProvider = strings.ToUpper(strings.TrimSpace(opts.CatalogProvider))
	c.upstreamModel = strings.ToLower(strings.TrimSpace(opts.UpstreamModel))
	return c
}

// catalogName returns the catalog provider that sizes this client's models.
func (c *ClaudeClient) catalogName() string {
	if c.catalogProvider != "" {
		return c.catalogProvider
	}
	return catalog.ProviderClaudeAI
}

// capModel is the model Anthropic capability checks resolve.
func (c *ClaudeClient) capModel() string {
	if c.upstreamModel != "" {
		return c.upstreamModel
	}
	return c.model
}

// GetModelName retorna o nome amigável do modelo ClaudeAI
func (c *ClaudeClient) GetModelName() string {
	return catalog.GetDisplayName(c.catalogName(), c.model)
}

// getMaxTokens obtém o limite de tokens configurado
func (c *ClaudeClient) getMaxTokens() int {
	if c.catalogProvider != "" {
		return catalog.GetMaxTokens(c.catalogProvider, c.model, catalog.MaxTokensEnvOverride(c.catalogProvider))
	}
	if tokenStr := os.Getenv("ANTHROPIC_MAX_TOKENS"); tokenStr != "" {
		if parsedTokens, err := strconv.Atoi(tokenStr); err == nil && parsedTokens > 0 {
			c.logger.Debug("Usando max_tokens personalizado", zap.Int("max_tokens", parsedTokens))
			return parsedTokens
		}
	}
	return catalog.GetMaxTokens(catalog.ProviderClaudeAI, c.model, 0)
}

// supportsExtendedThinking reports whether the given Anthropic model id
// advertises the extended-thinking feature. The check is substring-based so
// that dated variants (e.g. "claude-sonnet-4-5-20251001") and future 4.x
// releases keep working without a catalog update.
func supportsExtendedThinking(model string) bool {
	if catalog.HasCapability(catalog.ProviderClaudeAI, model, "extended_thinking") {
		return true
	}
	// The catalog is authoritative for every model it knows: a registered
	// entry without the flag takes no budget, which is what stops a newer
	// model from being handed the budgeted shape it rejects with a 400.
	if _, known := catalog.Resolve(catalog.ProviderClaudeAI, model); known {
		return false
	}
	// Unknown id (a dated snapshot, a gateway alias): fall back to the
	// historical name match so an unlisted model keeps the thinking it
	// has today rather than silently losing it.
	m := strings.ToLower(model)
	return strings.Contains(m, "opus-4") ||
		strings.Contains(m, "sonnet-4") ||
		strings.Contains(m, "3-7-sonnet") ||
		strings.Contains(m, "3.7-sonnet")
}

// usesAdaptiveThinkingOnly reports whether the model rejects budgeted
// extended thinking. Opus 4.7 and 4.8 advertise the "adaptive_thinking"
// capability in the catalog: passing `thinking:{type:"enabled",
// budget_tokens:N}` to those returns a 400, only `thinking:{type:"adaptive"}`
// is accepted. The capability flag is the source of truth so adding new
// models that share this constraint is a registry-only change.
func usesAdaptiveThinkingOnly(model string) bool {
	return catalog.HasCapability(catalog.ProviderClaudeAI, model, "adaptive_thinking")
}

// applyThinkingForEffort mutates reqBody to attach the right `thinking`
// block (and raise max_tokens when needed) for the per-turn effort hint.
// Routing:
//   - adaptive-only model + non-zero effort → thinking:{type:"adaptive"}
//   - extended-thinking model + non-zero effort → thinking:{enabled,budget}
//   - otherwise → no thinking block
//
// Returns true when a thinking block was attached.
func applyThinkingForEffort(reqBody map[string]interface{}, model string, ctx context.Context) bool {
	effort := client.EffortFromContext(ctx)
	if effort == client.EffortUnset {
		return false
	}
	// The level itself travels in output_config: the thinking block only
	// says whether the model reasons, so without this every level from low
	// to max produced the same request and the provider's default applied.
	if cfg := client.AnthropicOutputConfig(effort); cfg != nil &&
		catalog.HasCapability(catalog.ProviderClaudeAI, model, "output_effort") {
		reqBody["output_config"] = cfg
	}
	if usesAdaptiveThinkingOnly(model) {
		reqBody["thinking"] = map[string]interface{}{"type": "adaptive"}
		return true
	}
	if budget := client.ThinkingBudgetForEffort(effort); budget > 0 && supportsExtendedThinking(model) {
		required := budget + 1024
		if v, ok := reqBody["max_tokens"].(int); ok && v < required {
			reqBody["max_tokens"] = required
		}
		reqBody["thinking"] = map[string]interface{}{
			"type":          "enabled",
			"budget_tokens": budget,
		}
		return true
	}
	return false
}

// applyFastModeIfRequested attaches `speed: "fast"` for models that
// advertise the fast_mode capability (Opus 5.5 and Opus 4.8 — research
// preview). Opt-in via ANTHROPIC_SPEED=fast; otherwise the request goes
// through standard mode at standard pricing. Silently ignored for models
// that don't advertise the capability.
func applyFastModeIfRequested(reqBody map[string]interface{}, model string) bool {
	speed := strings.ToLower(strings.TrimSpace(os.Getenv("ANTHROPIC_SPEED")))
	if speed != "fast" {
		return false
	}
	if !catalog.HasCapability(catalog.ProviderClaudeAI, model, "fast_mode") {
		return false
	}
	reqBody["speed"] = "fast"
	return true
}

// SendPrompt com exponential backoff usando utils.Retry
func (c *ClaudeClient) SendPrompt(ctx context.Context, prompt string, history []models.Message, maxTokens int) (string, error) {
	// Clear per-instance usage so a call that reports none falls back to
	// estimation instead of re-counting the previous call's tokens.
	c.resetUsage()

	effectiveMaxTokens := maxTokens
	if effectiveMaxTokens <= 0 {
		effectiveMaxTokens = c.getMaxTokens()
	}

	isOAuth := c.provider.Mode() == auth.AuthModeOAuth
	var messages []map[string]interface{}
	var systemObj interface{}
	if isOAuth {
		messages, systemObj = c.buildOAuthMessagesAndSystem(prompt, history)
	} else {
		messages, systemObj = c.buildMessagesAndSystem(prompt, history)
	}

	reqBody := map[string]interface{}{
		"model":      c.model,
		"max_tokens": effectiveMaxTokens,
		"messages":   messages,
	}

	if systemObj != nil {
		reqBody["system"] = systemObj
	}
	if isOAuth {
		reqBody["stream"] = true
	}

	// Skill effort hint → thinking. Opus 4.7+ only accepts adaptive
	// thinking; older 4.x and Sonnet 3.7 accept budgeted extended
	// thinking. applyThinkingForEffort routes by catalog capability.
	thinkingAttached := applyThinkingForEffort(reqBody, c.capModel(), ctx)
	// After the effort routing, and outside it: a spending ceiling is not
	// a reasoning setting, and lived inside one long enough to never be
	// sent (see applyTaskBudget).
	applyTaskBudget(reqBody, c.capModel(), ctx)
	if thinkingAttached {
		c.logger.Debug("claudeai: thinking enabled from skill effort hint",
			zap.Any("thinking", reqBody["thinking"]),
			zap.String("model", c.model))
	}

	// Fast mode opt-in (Opus 5.5 / Opus 4.8; research preview, premium pricing).
	if applyFastModeIfRequested(reqBody, c.capModel()) {
		c.logger.Debug("claudeai: fast mode enabled (ANTHROPIC_SPEED=fast)",
			zap.String("model", c.model))
	}

	// Rolling conversation breakpoint: the last user message carries a
	// marker so the whole history is a cacheable prefix on the next turn
	// (see client.MarkAnthropicHistoryBreakpoint). Placed before the budget
	// pass, which keeps the LATEST markers when the cap is exceeded.
	client.MarkAnthropicHistoryBreakpoint(client.AnthropicMessages{Maps: messages}, client.AnthropicCacheMarker())
	enforceCacheControlBudget(reqBody, anthropicMaxCacheBreakpoints)

	jsonValue, err := json.Marshal(reqBody)
	if err != nil {
		c.logger.Error(i18n.T("llm.error.marshal_payload"), zap.Error(err))
		return "", fmt.Errorf("%s: %w", i18n.T("llm.error.prepare_request"), err)
	}

	authMode := string(c.provider.Mode())
	start := time.Now()
	client.LogRequestStart(c.logger, "CLAUDEAI", c.model, client.CallerField(ctx),
		zap.String("auth", authMode),
		zap.Int("payload_bytes", len(jsonValue)),
		zap.Int("history_len", len(history)),
		zap.Int("max_tokens", effectiveMaxTokens),
		zap.Int("cache_markers", client.CountAnthropicCacheMarkers(reqBody)),
	)

	if isOAuth {
		if err := c.sendOAuthTitleRequest(ctx, oauthTitleUserPrefix+prompt); err != nil {
			c.logger.Debug("Falha ao enviar request de titulo pre (OAuth)", zap.Error(err))
		}
	}

	responseText, err := utils.Retry(ctx, c.logger, c.maxAttempts, c.backoff, func(ctx context.Context) (string, error) {
		return c.sendWithVersionHeal(func() (string, error) {
			reqURL := c.apiURL
			if isOAuth {
				reqURL = withBetaQuery(reqURL)
			}
			reqCtx := context.WithValue(ctx, oauthModelKey{}, c.model)
			resp, err := auth.DoWithRefresh(reqCtx, c.provider, func(token string) (*http.Response, error) {
				req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, reqURL, bytes.NewReader(jsonValue))
				if err != nil {
					return nil, fmt.Errorf("%s: %w", i18n.T("llm.error.create_request"), err)
				}
				req.Header.Add("Content-Type", oauthContentType)
				c.applyAuthHeaders(req, token)
				return c.client.Do(req)
			})
			if err != nil {
				return "", err
			}
			defer func() { _ = resp.Body.Close() }()
			if isOAuth {
				return c.processStreamResponse(resp, true)
			}
			return c.processResponse(resp)
		})
	})

	if err != nil {
		client.LogRequestFinish(c.logger, "CLAUDEAI", c.model, "error", time.Since(start), client.CallerField(ctx),
			zap.String("auth", authMode),
		)
		c.logger.Error(i18n.T("llm.error.get_response_after_retries", "Claude AI"), zap.Error(err))
		return "", err
	}
	client.LogRequestFinish(c.logger, "CLAUDEAI", c.model, "success", time.Since(start), client.CallerField(ctx),
		zap.String("auth", authMode),
		zap.Int("response_chars", len(responseText)),
	)
	c.rememberRequest(jsonValue)

	if isOAuth {
		if err := c.sendOAuthTitleRequest(ctx, fmt.Sprintf(oauthTitleUserWrapTmpl, prompt)); err != nil {
			c.logger.Debug("Falha ao enviar request de titulo pos (OAuth)", zap.Error(err))
		}
	}

	return responseText, nil
}

func (c *ClaudeClient) processResponse(resp *http.Response) (string, error) {
	defer func() { _ = resp.Body.Close() }()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		c.logger.Error(i18n.T("llm.error.read_response_for", "ClaudeAI"), zap.Error(err))
		return "", fmt.Errorf("%s: %w", i18n.T("llm.error.read_response"), err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", &utils.APIError{StatusCode: resp.StatusCode, Message: utils.SanitizeSensitiveText(string(bodyBytes))}
	}

	var result struct {
		StopReason  string              `json:"stop_reason"`
		StopDetails *client.StopDetails `json:"stop_details"`
		Content     []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}

	if err := json.Unmarshal(bodyBytes, &result); err != nil {
		c.logger.Error(i18n.T("llm.error.decode_response_for", "ClaudeAI"), zap.Error(err))
		return "", fmt.Errorf("%s: %w", i18n.T("llm.error.decode_response"), err)
	}

	// Reasoning blocks ride out through the instance: this path returns a
	// string, so the caller reads them back with LastThinking and attaches
	// them to the assistant message it stores.
	c.storeThinking(client.ParseAnthropicThinkingBody(bodyBytes))

	var responseText string
	blocks := map[string]int{}
	for _, content := range result.Content {
		blocks[content.Type]++
		if content.Type == "text" {
			responseText += content.Text
		}
	}

	// Read-side usage capture: separate parse of the already-read bytes so
	// /cost gets real counts on the buffered path too (see usage_tracker.go).
	// Before the empty check: the input was billed either way.
	c.recordUsageFromBody(bodyBytes)

	if responseText == "" {
		return "", c.emptyResponse(result.StopReason, result.StopDetails, blocks, "buffered")
	}

	return responseText, nil
}

// helper beta 1m tokens sonnet model
func isClaudeSonnet(model string) bool {
	var claudeSonnetRe = regexp.MustCompile(`^claude-.*sonnet.*$`)
	return claudeSonnetRe.MatchString(model)
}

// processStreamResponse decodes one Anthropic SSE stream. captureUsage
// gates the read-side token accounting: true for the user's actual turn,
// false for auxiliary calls (the OAuth title request) whose tiny usage
// would otherwise clobber the turn's numbers — the title request fires
// AFTER the main response, so it would win the last-write race.
func (c *ClaudeClient) processStreamResponse(resp *http.Response, captureUsage bool) (string, error) {
	decodedBody, err := decodeResponseBody(resp)
	if err != nil {
		_ = resp.Body.Close()
		return "", err
	}
	defer func() { _ = decodedBody.Close() }()

	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(decodedBody)
		return "", &utils.APIError{StatusCode: resp.StatusCode, Message: utils.SanitizeSensitiveText(string(raw))}
	}

	client.RestartResponseProgress(resp)
	var out strings.Builder
	// Read-side usage capture: message_start/message_delta SSE events carry
	// the real token counts (see usage_tracker.go). Fed alongside the text
	// decode below; committed once the stream ends.
	var usageAcc streamUsageAccumulator
	blocks := map[string]int{} // content block types the stream opened, for the empty-reply diagnosis
	reader := bufio.NewReader(decodedBody)
	for {
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return "", fmt.Errorf("%s: %w", i18n.T("llm.error.read_stream"), err)
		}
		if len(line) == 0 && err == io.EOF {
			break
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" || !strings.HasPrefix(line, "data:") {
			if err == io.EOF {
				break
			}
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" {
			if err == io.EOF {
				break
			}
			continue
		}
		usageAcc.observe([]byte(data))
		var evt struct {
			Type  string `json:"type"`
			Delta *struct {
				Type     string `json:"type"`
				Text     string `json:"text"`
				Thinking string `json:"thinking"`
			} `json:"delta"`
			ContentBlock *struct {
				Type string `json:"type"`
			} `json:"content_block"`
			Error *struct {
				Type    string `json:"type"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if jsonErr := json.Unmarshal([]byte(data), &evt); jsonErr != nil {
			if err == io.EOF {
				break
			}
			continue
		}
		if evt.Type == "error" && evt.Error != nil {
			// The API delivers errors that occur after the 200 headers went
			// out (overloaded, rate limit, internal) as an SSE event. Surface
			// them as the APIError they are so the retry policy applies and
			// the user sees the provider's message, not "no text".
			return "", streamErrorToAPIError(evt.Error.Type, evt.Error.Message)
		}
		if evt.Type == "content_block_start" && evt.ContentBlock != nil {
			blocks[evt.ContentBlock.Type]++
		}
		if evt.Type == "content_block_delta" && evt.Delta != nil && evt.Delta.Type == "text_delta" {
			out.WriteString(evt.Delta.Text)
			client.ReportResponseProgress(resp, len(evt.Delta.Text))
		}
		if evt.Type == "content_block_delta" && evt.Delta != nil && evt.Delta.Type == "thinking_delta" {
			// Thinking is billed as output: a caller following the reply
			// must not see it stall while the model reasons. The text is
			// only measured here, never kept.
			client.ReportResponseProgress(resp, len(evt.Delta.Thinking))
		}
		if evt.Type == "message_stop" && err == io.EOF {
			break
		}
		if err == io.EOF {
			break
		}
	}

	responseText := out.String()
	if captureUsage {
		// The input was billed whether or not any text came back.
		usageAcc.commit(c)
	}
	if responseText == "" {
		// No text is not one thing: a classifier refusal, a reply that
		// spent every token on reasoning, a tool-use-only turn. The stop
		// reason and the blocks name it, for the log and for the caller.
		return "", c.emptyResponse(usageAcc.stopReason, usageAcc.stopDetails, blocks, "stream")
	}

	return responseText, nil
}

// emptyResponse builds the typed error for a reply with no text and logs
// what the provider did send — the stop reason, the blocks, and for a
// refusal the classifier's category, explanation and recommended model,
// so the log answers "refused for what?" rather than just "refused". The
// caller decides whether it is recoverable.
func (c *ClaudeClient) emptyResponse(stopReason string, details *client.StopDetails, blocks map[string]int, path string) error {
	err := &client.EmptyResponseError{Provider: "ClaudeAI", Model: c.model, StopReason: stopReason, Blocks: blocks, Details: details}
	fields := []zap.Field{zap.String("path", path), zap.String("stop_reason", stopReason), zap.Any("blocks", blocks)}
	if details != nil {
		fields = append(fields,
			zap.String("refusal_category", details.Category),
			zap.String("refusal_explanation", details.Explanation),
			zap.String("recommended_model", details.RecommendedModel))
	}
	c.logger.Error(i18n.T("llm.error.no_text_content", "ClaudeAI"), fields...)
	return err
}

// sendWithVersionHeal runs one request and, when the API rejects it because
// the Claude Code release the OAuth surface presents is too old for the
// model (claude_code_version_too_old, a 400 that names the release it
// wants), adopts that release for the process and sends the request once
// more. Any other error, and a second rejection, come back as they are.
func (c *ClaudeClient) sendWithVersionHeal(send func() (string, error)) (string, error) {
	out, err := send()
	if err == nil || !c.healClaudeCodeVersion(err) {
		return out, err
	}
	return send()
}

// healClaudeCodeVersion reads the release a claude_code_version_too_old
// error asks for and adopts it. It reports whether the fingerprint changed,
// which is the only case a resend can succeed.
func (c *ClaudeClient) healClaudeCodeVersion(err error) bool {
	var apiErr *utils.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusBadRequest {
		return false
	}
	required := auth.RequiredClaudeCodeVersion(apiErr.Message)
	if required == "" {
		return false
	}
	previous := auth.EffectiveClaudeCodeVersion()
	if !auth.AdoptClaudeCodeVersion(required) {
		return false
	}
	c.logger.Warn("claudeai: the API requires a newer Claude Code release for this model; presenting it and resending",
		zap.String("model", c.model), zap.String("was", previous), zap.String("now", required))
	return true
}

func (c *ClaudeClient) buildMessagesAndSystem(prompt string, history []models.Message) ([]map[string]interface{}, interface{}) {
	// map[string]interface{} (não string) para que o conteúdo possa ser um
	// array de blocos (imagem + texto) em turnos com vision via visionwire.
	var messages []map[string]interface{}
	var systemBlocks []map[string]interface{}
	var plainSystemParts []string
	turnScoped := client.NewTurnContextEmitter(catalog.ProviderClaudeAI, c.model)

	for _, msg := range history {
		if turnScoped.Claim(msg) {
			continue
		}
		role := strings.ToLower(strings.TrimSpace(msg.Role))
		messages = appendTurnScopedBefore(messages, turnScoped, role)
		switch role {
		case "assistant":
			messages = append(messages, map[string]interface{}{"role": "assistant", "content": visionwire.AnthropicMessageContent(catalog.ProviderClaudeAI, c.model, msg)})
		case "system":
			// If structured SystemParts are available, use them for cache_control
			if len(msg.SystemParts) > 0 {
				for _, part := range msg.SystemParts {
					block := map[string]interface{}{
						"type": "text",
						"text": part.Text,
					}
					if part.CacheControl != nil {
						block["cache_control"] = client.AnthropicCacheMarker()
					}
					systemBlocks = append(systemBlocks, block)
				}
			} else if msg.Content != "" {
				plainSystemParts = append(plainSystemParts, msg.Content)
			}
		default:
			messages = append(messages, map[string]interface{}{"role": "user", "content": visionwire.AnthropicMessageContent(catalog.ProviderClaudeAI, c.model, msg)})
		}
	}

	if len(history) == 0 || history[len(history)-1].Role != "user" || history[len(history)-1].Content != prompt {
		if strings.TrimSpace(prompt) != "" {
			messages = append(messages, map[string]interface{}{"role": "user", "content": prompt})
		}
	}
	// The end of the array: the other position the provider accepts, and
	// where the block renders for the turn being sent.
	messages = appendTurnScoped(messages, turnScoped)
	c.turnScoped = turnScoped

	// Prefer structured blocks (with cache_control) over plain string
	if len(systemBlocks) > 0 {
		// Also add any plain system parts as blocks (without cache hint)
		for _, part := range plainSystemParts {
			systemBlocks = append(systemBlocks, map[string]interface{}{
				"type": "text",
				"text": part,
			})
		}
		return messages, coalesceCacheControl(systemBlocks, anthropicMaxCacheBreakpoints)
	}

	if len(plainSystemParts) > 0 {
		return messages, strings.Join(plainSystemParts, "\n\n")
	}

	return messages, nil
}

func (c *ClaudeClient) buildOAuthMessagesAndSystem(prompt string, history []models.Message) ([]map[string]interface{}, []interface{}) {
	var messages []map[string]interface{}
	var systemParts []string
	var structuredParts []map[string]interface{}
	turnScoped := client.NewTurnContextEmitter(catalog.ProviderClaudeAI, c.model)

	for _, msg := range history {
		if turnScoped.Claim(msg) {
			continue
		}
		role := strings.ToLower(strings.TrimSpace(msg.Role))
		messages = appendTurnScopedBefore(messages, turnScoped, role)
		switch role {
		case "assistant":
			messages = append(messages, map[string]interface{}{
				"role":    "assistant",
				"content": visionwire.AnthropicOAuthMessageContent(catalog.ProviderClaudeAI, c.model, msg),
			})
		case "system":
			// If structured SystemParts are available, use them for cache_control
			if len(msg.SystemParts) > 0 {
				for _, part := range msg.SystemParts {
					block := map[string]interface{}{
						"type": "text",
						"text": part.Text,
					}
					if part.CacheControl != nil {
						block["cache_control"] = client.AnthropicCacheMarker()
					}
					structuredParts = append(structuredParts, block)
				}
			} else if msg.Content != "" {
				systemParts = append(systemParts, msg.Content)
			}
		default:
			messages = append(messages, map[string]interface{}{
				"role":    "user",
				"content": visionwire.AnthropicOAuthMessageContent(catalog.ProviderClaudeAI, c.model, msg),
			})
		}
	}

	if len(history) == 0 || history[len(history)-1].Role != "user" || history[len(history)-1].Content != prompt {
		if strings.TrimSpace(prompt) != "" {
			messages = append(messages, map[string]interface{}{
				"role":    "user",
				"content": []interface{}{oauthTextBlock(prompt)},
			})
		}
	}
	// The end of the array: the other position the provider accepts, and
	// where the block renders for the turn being sent.
	messages = appendTurnScoped(messages, turnScoped)
	c.turnScoped = turnScoped

	systemObjs := []interface{}{
		oauthTextBlock(oauthBaseSystemPrompt),
	}
	// Prefer structured blocks with cache_control
	if len(structuredParts) > 0 {
		structuredParts = coalesceCacheControl(structuredParts, anthropicMaxCacheBreakpoints)
		for _, p := range structuredParts {
			systemObjs = append(systemObjs, p)
		}
	}
	if len(systemParts) > 0 {
		joined := strings.Join(systemParts, "\n\n")
		systemObjs = append(systemObjs, oauthTextBlock(joined))
	}

	return messages, systemObjs
}

func (c *ClaudeClient) sendOAuthTitleRequest(ctx context.Context, userText string) error {
	if strings.TrimSpace(userText) == "" {
		return nil
	}
	body := map[string]interface{}{
		"model":       oauthTitleModel,
		"max_tokens":  oauthTitleMaxTokens,
		"temperature": oauthTitleTemperature,
		"system": []interface{}{
			oauthTextBlock(oauthBaseSystemPrompt),
			oauthTextBlock(oauthTitleSystemPrompt),
		},
		"messages": []interface{}{
			map[string]interface{}{
				"role":    "user",
				"content": []interface{}{oauthTextBlock(userText)},
			},
		},
		"stream": true,
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}

	reqURL := withBetaQuery(c.apiURL)
	// The title is not the reply: a caller following the turn's stream
	// must not have this request's text counted into it.
	reqCtx := client.WithoutStreamProgress(context.WithValue(ctx, oauthModelKey{}, oauthTitleModel))
	resp, err := auth.DoWithRefresh(reqCtx, c.provider, func(token string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, reqURL, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Add("Content-Type", oauthContentType)
		applyOAuthHeaders(req, token)
		return c.client.Do(req)
	})
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, err = c.processStreamResponse(resp, false)
	return err
}

// applyAuthHeaders sets the Authorization-style headers required by the
// Anthropic Messages API for the active credential mode. The token argument
// is the raw access token (no "oauth:"/"token:"/"apikey:" prefix).
func (c *ClaudeClient) applyAuthHeaders(req *http.Request, token string) {
	defer applyTaskBudgetBeta(req)
	defer c.applyTurnScopedSystemBeta(req)
	switch c.provider.Mode() {
	case auth.AuthModeOAuth:
		applyOAuthHeaders(req, token)
	case auth.AuthModeToken:
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("anthropic-version", catalog.GetAnthropicAPIVersion(c.model))
		applyExtendedCacheTTLBeta(req)
	default:
		req.Header.Set("x-api-key", token)
		req.Header.Set("anthropic-version", catalog.GetAnthropicAPIVersion(c.model))
		applyExtendedCacheTTLBeta(req)
	}
}

// applyExtendedCacheTTLBeta adds the beta flag the 1-hour cache TTL still
// requires on the Messages API. Only when the TTL is configured — the
// default 5-minute cache needs no flag.
func applyExtendedCacheTTLBeta(req *http.Request) {
	if client.AnthropicCacheTTL() == "1h" {
		addAnthropicBeta(req, client.ExtendedCacheTTLBeta)
	}
	if client.ProviderContextEngine() {
		addAnthropicBeta(req, client.ContextManagementBeta)
	}
	if client.ProviderCompactionEngine() {
		addAnthropicBeta(req, client.CompactionBeta)
	}
}

// applyTaskBudgetBeta adds the task-budget beta when this turn carries a
// budget. Read from the request's own context rather than from the body,
// so it holds on every auth mode without threading the payload through
// the header helpers.
func applyTaskBudgetBeta(req *http.Request) {
	if client.TaskBudgetFromContext(req.Context()) != nil {
		addAnthropicBeta(req, client.TaskBudgetBeta)
	}
}

// applyTurnScopedSystemBeta adds the clear_at beta when the request being
// built actually carries a turn-scoped system message. Without the flag
// the field is rejected as unknown; with it on every request, turns that
// carry nothing would be opted into a beta for no reason.
func (c *ClaudeClient) applyTurnScopedSystemBeta(req *http.Request) {
	if c != nil && c.turnScoped.Used() {
		addAnthropicBeta(req, client.TurnScopedSystemBeta)
	}
}

// addAnthropicBeta appends one beta flag to the anthropic-beta header
// without duplicating it.
func addAnthropicBeta(req *http.Request, beta string) {
	if existing := req.Header.Get("anthropic-beta"); existing != "" {
		if !strings.Contains(existing, beta) {
			req.Header.Set("anthropic-beta", existing+","+beta)
		}
		return
	}
	req.Header.Set("anthropic-beta", beta)
}

func oauthTextBlock(text string) map[string]interface{} {
	return map[string]interface{}{
		"type": "text",
		"text": text,
		//"cache_control": map[string]string{
		//	"type": "ephemeral",
		//},
	}
}

func applyOAuthHeaders(req *http.Request, token string) {
	req.Header.Set("Accept", oauthAcceptHeader)
	req.Header.Set("Accept-Encoding", oauthAcceptEncoding)
	req.Header.Set("Connection", oauthConnectionHeader)
	req.Header.Set("User-Agent", auth.ClaudeCodeUA())
	betas := oauthAnthropicBeta
	if os.Getenv("ANTHROPIC_1MTOKENS_SONNET") == "true" {
		if m, ok := req.Context().Value(oauthModelKey{}).(string); ok && isClaudeSonnet(m) {
			betas = betas + "," + oauthSonnet1MBeta
		}
	}
	if client.AnthropicCacheTTL() == "1h" {
		betas = betas + "," + client.ExtendedCacheTTLBeta
	}
	if client.ProviderContextEngine() {
		betas = betas + "," + client.ContextManagementBeta
		if client.ProviderCompactionEngine() {
			betas = betas + "," + client.CompactionBeta
		}
	}
	req.Header.Set("anthropic-beta", betas)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("Authorization", "Bearer "+token)
}

type oauthModelKey struct{}

func withBetaQuery(baseURL string) string {
	if strings.Contains(baseURL, "?") {
		return baseURL + "&" + oauthMessagesBetaQuery
	}
	return baseURL + "?" + oauthMessagesBetaQuery
}

type multiCloser struct {
	reader io.Reader
	close  func() error
}

func (m *multiCloser) Read(p []byte) (int, error) { return m.reader.Read(p) }
func (m *multiCloser) Close() error               { return m.close() }

// ListModels fetches available models from the Anthropic /v1/models endpoint.
// Supports both API key and OAuth authentication modes.
func (c *ClaudeClient) ListModels(ctx context.Context) ([]client.ModelInfo, error) {
	isOAuth := c.provider.Mode() == auth.AuthModeOAuth

	// Derive models URL from the messages URL
	modelsURL := strings.TrimSuffix(c.apiURL, "/messages") + "/models"
	if isOAuth {
		modelsURL = withBetaQuery(modelsURL)
	}

	resp, err := auth.DoWithRefresh(ctx, c.provider, func(token string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsURL, nil)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", i18n.T("llm.error.create_request"), err)
		}
		c.applyAuthHeaders(req, token)
		return c.client.Do(req)
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.error.request_failed", "Anthropic"), err)
	}
	defer func() { _ = resp.Body.Close() }()

	var bodyReader io.Reader = resp.Body
	// OAuth responses may be compressed (same as SendPrompt)
	if isOAuth {
		decodedBody, err := decodeResponseBody(resp)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", i18n.T("llm.tool.error.decoding_response_body"), err)
		}
		defer func() { _ = decodedBody.Close() }()
		bodyReader = decodedBody
	}

	bodyBytes, err := io.ReadAll(bodyReader)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.error.read_response_for", "Anthropic"), err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("listing Anthropic models: HTTP %d: %s", resp.StatusCode, utils.SanitizeSensitiveText(string(bodyBytes)))
	}

	var result struct {
		Data []struct {
			ID          string `json:"id"`
			DisplayName string `json:"display_name"`
			Type        string `json:"type"`
		} `json:"data"`
	}
	if err := json.Unmarshal(bodyBytes, &result); err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("llm.error.decode_response_for", "Anthropic"), err)
	}

	modelList := make([]client.ModelInfo, 0, len(result.Data))
	for _, m := range result.Data {
		displayName := m.DisplayName
		if displayName == "" {
			displayName = m.ID
		}
		modelList = append(modelList, client.ModelInfo{
			ID:          m.ID,
			DisplayName: displayName,
			Source:      client.ModelSourceAPI,
		})

		if _, ok := catalog.Resolve(catalog.ProviderClaudeAI, m.ID); !ok {
			catalog.Register(catalog.ModelMeta{
				ID:           m.ID,
				Aliases:      []string{m.ID},
				DisplayName:  displayName,
				Provider:     catalog.ProviderClaudeAI,
				PreferredAPI: catalog.APIAnthropicMessages,
				APIVersion:   config.ClaudeAIAPIVersionDefault,
				// The listing carries no input modalities: vision is
				// learned from the model.
				CapabilitiesUnknown: true,
			})
		}
	}

	c.logger.Info(i18n.T("llm.info.fetched_models", "Anthropic"), zap.Int("count", len(modelList)))
	return modelList, nil
}

func decodeResponseBody(resp *http.Response) (io.ReadCloser, error) {
	encoding := strings.TrimSpace(strings.ToLower(resp.Header.Get("Content-Encoding")))
	switch encoding {
	case "", "identity":
		return resp.Body, nil
	case "gzip":
		gr, err := gzip.NewReader(resp.Body)
		if err != nil {
			return nil, err
		}
		return &multiCloser{
			reader: gr,
			close: func() error {
				_ = gr.Close()
				return resp.Body.Close()
			},
		}, nil
	case "br":
		// The OAuth fingerprint advertises br/zstd (claude-cli parity) and
		// Cloudflare takes the offer on non-stream endpoints (/v1/models).
		return &multiCloser{
			reader: brotli.NewReader(resp.Body),
			close:  resp.Body.Close,
		}, nil
	case "zstd":
		zr, err := zstd.NewReader(resp.Body)
		if err != nil {
			return nil, err
		}
		return &multiCloser{
			reader: zr,
			close: func() error {
				zr.Close()
				return resp.Body.Close()
			},
		}, nil
	case "deflate":
		fr := flate.NewReader(resp.Body)
		return &multiCloser{
			reader: fr,
			close: func() error {
				_ = fr.Close()
				return resp.Body.Close()
			},
		}, nil
	default:
		_ = resp.Body.Close()
		return nil, fmt.Errorf("%s", i18n.T("llm.error.content_encoding_unsupported", encoding))
	}
}

// streamErrorToAPIError maps an SSE error event to the HTTP status the
// same failure carries on a non-streaming call, so utils.IsTemporaryError
// retries overloads, rate limits and server errors exactly as before.
func streamErrorToAPIError(errType, message string) error {
	status := http.StatusInternalServerError
	switch errType {
	case "overloaded_error":
		status = 529
	case "rate_limit_error":
		status = http.StatusTooManyRequests
	case "authentication_error":
		status = http.StatusUnauthorized
	case "permission_error":
		status = http.StatusForbidden
	case "not_found_error":
		status = http.StatusNotFound
	case "request_too_large":
		status = http.StatusRequestEntityTooLarge
	case "invalid_request_error":
		status = http.StatusBadRequest
	case "billing_error":
		status = http.StatusPaymentRequired
	}
	if message == "" {
		message = errType
	}
	return &utils.APIError{StatusCode: status, Message: utils.SanitizeSensitiveText(errType + ": " + message)}
}

// applyTaskBudget attaches the task budget to output_config when the run
// has a spending ceiling to pace against and the model reads one.
//
// output_config may already carry the effort level, so the block is merged
// rather than assigned: the two are independent settings that share a
// field. The budget travels as a typed value, which is why the map is
// built as interface-valued here.
//
// Call it AFTER the effort routing, never inside it. Sharing a field is
// the only thing these two have in common: effort routing returns early
// when no effort was chosen, and the routing that would choose one is off
// by default — so a budget called from in there never traveled at all.
// Calling it before instead would have the effort assignment overwrite
// the merged map.
func applyTaskBudget(reqBody map[string]interface{}, model string, ctx context.Context) bool {
	budget := client.TaskBudgetFromContext(ctx)
	if budget == nil || !catalog.HasCapability(catalog.ProviderClaudeAI, model, "task_budget") {
		return false
	}
	cfg, _ := reqBody["output_config"].(map[string]string)
	merged := make(map[string]interface{}, len(cfg)+1)
	for k, v := range cfg {
		merged[k] = v
	}
	merged["task_budget"] = budget
	reqBody["output_config"] = merged
	return true
}

// appendTurnScoped writes whatever the emitter buffered into the message
// array. Kept next to the builders that call it so the wire shape of a
// turn-scoped system message is written in exactly one place.
func appendTurnScoped(messages []map[string]interface{}, e *client.TurnContextEmitter) []map[string]interface{} {
	for _, m := range e.Flush() {
		messages = append(messages, turnScopedBlock(m))
	}
	return messages
}

// appendTurnScopedBefore writes whatever must precede a message with this
// role. Only an assistant turn may be preceded by a system message.
func appendTurnScopedBefore(messages []map[string]interface{}, e *client.TurnContextEmitter, role string) []map[string]interface{} {
	for _, m := range e.FlushBefore(role) {
		messages = append(messages, turnScopedBlock(m))
	}
	return messages
}
