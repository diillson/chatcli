package catalog

import (
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/diillson/chatcli/config"
)

// mu protects the registry for concurrent read/write access.
var mu sync.RWMutex

// Provider names (alinhado com o restante do projeto)
const (
	ProviderOpenAI          = "OPENAI"
	ProviderOpenAIAssistant = "OPENAI_ASSISTANT"
	ProviderClaudeAI        = "CLAUDEAI"
	ProviderStackSpot       = "STACKSPOT"
	ProviderGoogleAI        = "GOOGLEAI"
	ProviderXAI             = "XAI"
	ProviderZAI             = "ZAI"
	ProviderMiniMax         = "MINIMAX"
	ProviderMoonshot        = "MOONSHOT"
	ProviderOllama          = "OLLAMA"
	ProviderCopilot         = "COPILOT"
	ProviderOpenRouter      = "OPENROUTER"
	ProviderBedrock         = "BEDROCK"
	ProviderDevin           = "DEVIN"
	ProviderNvidia          = "NVIDIA"
)

// PreferredAPI define qual API é preferida para o modelo
// - "chat_completions": OpenAI Chat Completions
// - "responses": OpenAI Responses API
// - "assistants": OpenAI Assistants API
// - "anthropic_messages": Anthropic Messages API
type PreferredAPI string

const (
	APIChatCompletions   PreferredAPI = "chat_completions"
	APIResponses         PreferredAPI = "responses"
	APIAssistants        PreferredAPI = "assistants"
	APIAnthropicMessages PreferredAPI = "anthropic_messages"
	// APIGemini is the Gemini generateContent API (Google AI and any
	// provider plugin speaking its dialect).
	APIGemini PreferredAPI = "gemini_api"
)

// ModelMeta guarda metadados estáticos e seguros
type ModelMeta struct {
	ID              string       // ID oficial ou base
	Aliases         []string     // apelidos/variações aceitas (prefixos, variantes com datas)
	DisplayName     string       // Nome legível para UI
	Provider        string       // OPENAI, CLAUDEAI, etc.
	ContextWindow   int          // tokens de contexto (se conhecido; usar valor conservador caso contrário)
	MaxOutputTokens int          // limite recomendado de output (para chunking/limites)
	PreferredAPI    PreferredAPI // API preferida
	APIVersion      string       // versão de API (Anthropic), se aplicável
	Capabilities    []string     // ex.: ["tools","vision","json_mode"]
	// CompactRatio, when set, is the share of ContextWindow at which the
	// history compactor fires for this model (0 = mode default; the
	// session's /autocompact override always wins).
	CompactRatio float64
	// CapabilitiesUnknown marks an entry registered from a provider's live
	// model listing that did not say what the model takes as input: the
	// missing "vision" means "not reported", not "blind". Vision for such
	// an entry is learned from the model itself (cli/vision_probe.go).
	CapabilitiesUnknown bool
}

// CapabilityNoExplicitCache marks a model that serves implicit prompt
// caching only: a request to create an explicit cache resource for it
// (Gemini cachedContents) is refused, so the client never attempts one.
const CapabilityNoExplicitCache = "no_explicit_cache"

// registry: lista plana para facilitar matching por provedor + id/alias
//
// IMPORTANT ordering rule: newer entries MUST be declared BEFORE older
// ones whose aliases share a prefix. Resolve() walks the registry in
// order and the first exact-or-alias hit wins; an older entry placed
// first will silently shadow newer variants whose IDs happen to start
// with the older entry's alias prefix. The covered_by tests in
// catalog_test.go pin this contract for the Claude Opus 4.x line and
// the same applies to GPT-5.x — gpt-5.6-* must be listed before gpt-5.5
// before gpt-5.4 before gpt-5.3-codex before gpt-5 (whose alias list
// includes "gpt-5.1" and other prefix-y strings). GPT-6 heads the OpenAI
// block for the same reason.
var registry = []ModelMeta{
	// ── OpenAI GPT-6 ─────────────────────────────────────────────────
	// gpt-6.2-astra and gpt-6.2-sol (Nov 17 2026, developers.openai.com/
	// api/docs/models/gpt-6.2-astra and /gpt-6.2-sol): the 6.2 refresh of
	// the top and mid tiers — no 6.2 Terra or Luna, no dated snapshots.
	// Both: 1,050,000 context (922K addressable as input), 128,000 max
	// output, text and image in. Astra lists at $8/$40 — below GPT-6
	// Astra's $10/$50 — and Sol at $2/$10; cached input is 5% of input and
	// a 30-minute cache write 1.25x; above 272K input the request bills 2x
	// input/cache and 1.5x output (llm/pricing models all three).
	// reasoning.effort takes low|medium|high|xhigh|max: the API answers
	// "none" and "minimal" with a 400 naming exactly those five (probed
	// Nov 19 2026). Chat Completions serves them without tools, so tool
	// calling needs the Responses API. From 6.2 on Responses appends a
	// top-level `instructions` AFTER `input`; the client sends the system
	// prompt as a leading developer message instead, which keeps it first
	// and cacheable (llm/openairesponses). Listed ahead of the 6.1 pair
	// and of Astra, whose loose "gpt-6" alias is a prefix of these ids.
	// gpt-6.3-astra (Dec 11 2026, developers.openai.com/api/docs/models/
	// gpt-6.3-astra): the 6.3 refresh of the top tier alone — no 6.3 Sol,
	// Terra or Luna, no dated snapshot. Same shape and price as 6.2 Astra:
	// 1,050,000 context (922K addressable as input), 128,000 max output,
	// $8/$40 with cached input at 5% and the 2x/1.5x tier above 272K
	// input. It adds audio input on the Responses API, which this client
	// does not send. Efforts low|medium|high|xhigh|max. Pro mode and the
	// Ultrafast tier of 6.2 are gone; neither was ever sent from here.
	// The effort probe of Nov 19 no longer tells models apart: on Dec 14
	// /v1/responses answered an invalid effort with the same seven-value
	// list for every id, o3 and gpt-4o included, so the documented set
	// stands. Ahead of the 6.2 pair and of Astra's loose "gpt-6" alias.
	{
		ID:              "gpt-6.3-astra",
		Aliases:         []string{"gpt-6.3-astra", "gpt-6-3-astra", "gpt-6.3"},
		DisplayName:     "GPT-6.3 Astra",
		Provider:        ProviderOpenAI,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIResponses,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "gpt-6.2-astra",
		Aliases:         []string{"gpt-6.2-astra", "gpt-6-2-astra"},
		DisplayName:     "GPT-6.2 Astra",
		Provider:        ProviderOpenAI,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIResponses,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "gpt-6.2-sol",
		Aliases:         []string{"gpt-6.2-sol", "gpt-6-2-sol", "gpt-6.2"},
		DisplayName:     "GPT-6.2 Sol",
		Provider:        ProviderOpenAI,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIResponses,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	// gpt-6.1-terra (Oct 26 2026, developers.openai.com/api/docs/models/
	// gpt-6.1-terra): the mid tier of the 6.1 refresh, at half of Sol's
	// price — $1/$5 with cached input at $0.05 (5%) and cache writes at
	// $1.25; above 272K input the request bills 2x input/cache and 1.5x
	// output (llm/pricing models both). 1,050,000 context (922K
	// addressable as input), 128,000 max output, Jun 1 2026 cutoff.
	// reasoning_effort takes none|low|medium(default)|high|xhigh|max —
	// unlike 6.1 Sol, "none" is accepted. Tool calling needs the Responses
	// API. MUST precede 6.1 Sol: Sol's loose "gpt-6.1" family alias is a
	// prefix of this id and would resolve a dated Terra snapshot to Sol.
	{
		ID:              "gpt-6.1-terra",
		Aliases:         []string{"gpt-6.1-terra", "gpt-6-1-terra"},
		DisplayName:     "GPT-6.1 Terra",
		Provider:        ProviderOpenAI,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIResponses,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	// gpt-6.1-sol (GA Sep 29 2026, developers.openai.com/api/docs/models/
	// gpt-6.1-sol): the refreshed Sol tier — there is no 6.1 Astra or
	// Luna (Terra followed on Oct 26), and no -pro on the platform API (the "-pro" slugs exist on
	// OpenRouter only). 1,050,000 context (922K addressable as input),
	// 128,000 max output, Apr 30 2026 cutoff. reasoning_effort takes low|
	// medium(default)|high|xhigh|max — "none" and "minimal" are gone, so
	// GPT-6 Sol's effort list does not carry over. Tool calling needs the
	// Responses API: Chat Completions serves the model without tools.
	// List price $2/$10 with cached input at $0.10 (5%, half of GPT-6
	// Sol's) and cache writes at $2.50; above 272K input the request
	// bills 2x input/cache and 1.5x output (llm/pricing models both).
	// MUST precede Astra: its loose "gpt-6" alias is a prefix of this id
	// and used to resolve gpt-6.1-sol to Astra.
	{
		ID:              "gpt-6.1-sol",
		Aliases:         []string{"gpt-6.1-sol", "gpt-6-1-sol", "gpt-6.1"},
		DisplayName:     "GPT-6.1 Sol",
		Provider:        ProviderOpenAI,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIResponses,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	// gpt-6-astra (GA Sep 3 2026): single model, no mini/pro/tier
	// fan-out. Platform API specs (developers.openai.com/api/docs/models
	// /gpt-6-astra): 1,050,000 context — 922,000 of it addressable as
	// input — with 128,000 max output and an Apr 30 2026 knowledge
	// cutoff. Serves Responses and Chat Completions; reasoning_effort
	// takes five levels (low/medium/high/xhigh/max), two more than the
	// 5.x line.
	//
	// The "gpt-6" alias is a family shorthand pointing at Astra, the way
	// "gpt-5.6" points at Sol. It is a loose (Contains) alias, so a
	// future gpt-6-mini would resolve here until it gets its own entry
	// listed ABOVE this one — same rule as the rest of the block.
	//
	// OAuth/Codex: the slug needs the originator + User-Agent pair that
	// config.OpenAICodex* already sends, and nothing more. codex-cli
	// only learned Astra in 0.153.1 while our pinned User-Agent still
	// says 0.144.0, but that version is NOT a gate here: it feeds
	// minimal_client_version on the /codex/models listing, which this
	// project never calls — /codex/responses only checks that the pair
	// is present and well-formed (see config/defaults.go). Bumping the
	// pin would be churn against an empirically verified constant.
	{
		ID:              "gpt-6-astra",
		Aliases:         []string{"gpt-6-astra", "gpt-6"},
		DisplayName:     "GPT-6 Astra",
		Provider:        ProviderOpenAI,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIResponses,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	// gpt-6-sol / gpt-6-luna (GA Sep 22 2026, developers.openai.com/api/
	// docs/models/gpt-6-sol and /gpt-6-luna): the two lower tiers of the
	// GPT-6 family (no Terra this generation). Same 1,050,000 / 128K
	// profile as Astra, reasoning_effort none|low|medium(default)|high|
	// xhigh|max, Responses API with the built-in tools; Chat Completions
	// does function calling only at reasoning_effort=none. List prices
	// $2/$10 (Sol, cached $0.20) and $0.10/$0.50 (Luna, cached $0.01);
	// above 272K input the whole request bills 2x input and 1.5x output —
	// the same tier as the 5.6 line, applied per call by
	// pricing.LongContextMultipliers. The bare "gpt-6"
	// alias stays on Astra (flagship).
	{
		ID:              "gpt-6-sol",
		Aliases:         []string{"gpt-6-sol"},
		DisplayName:     "GPT-6 Sol",
		Provider:        ProviderOpenAI,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIResponses,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "gpt-6-luna",
		Aliases:         []string{"gpt-6-luna"},
		DisplayName:     "GPT-6 Luna",
		Provider:        ProviderOpenAI,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIResponses,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},

	// ── OpenAI GPT-5 family ──────────────────────────────────────────
	// gpt-5.6 (GA Jul 9 2026): three named tiers — Sol (flagship), Terra
	// (balanced) and Luna (fast/affordable). Platform API specs: all three
	// tiers share a 1.05M-token context window with 128K max output (same
	// profile as 5.5). The Codex OAuth backend serves a smaller runtime
	// window (372K per /codex/models); the catalog follows the family
	// precedent and records the platform API limit. OAuth/Codex: all three
	// slugs require the originator + User-Agent headers
	// (config.OpenAICodex*) — without both, the backend 404s on Luna.
	{
		// The generic "gpt-5.6" alias points at Sol (flagship, priority 1
		// on Codex). The other tiers' exact IDs win in Resolve()'s tier-1
		// pass, so this loose alias cannot shadow them.
		ID:              "gpt-5.6-sol",
		Aliases:         []string{"gpt-5.6-sol", "gpt-5.6"},
		DisplayName:     "GPT-5.6 Sol",
		Provider:        ProviderOpenAI,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIResponses,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "gpt-5.6-terra",
		Aliases:         []string{"gpt-5.6-terra"},
		DisplayName:     "GPT-5.6 Terra",
		Provider:        ProviderOpenAI,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIResponses,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "gpt-5.6-luna",
		Aliases:         []string{"gpt-5.6-luna"},
		DisplayName:     "GPT-5.6 Luna",
		Provider:        ProviderOpenAI,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIResponses,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		// gpt-5.5 — released Apr 23, 2026. 1,050,000-token context with
		// 128,000 max output, Responses + Chat Completions + Assistants.
		// Capabilities: vision (input), function calling, structured
		// outputs. The codex/pro/mini/nano fan-out the previous
		// generations had is replaced by the single base model + a
		// distinct gpt-5.5-pro entry; OpenAI did not publish mini/nano
		// variants for 5.5 at launch.
		ID:              "gpt-5.5",
		Aliases:         []string{"gpt-5.5"},
		DisplayName:     "GPT-5.5",
		Provider:        ProviderOpenAI,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIResponses,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		// gpt-5.5-pro — same window/output ceiling as 5.5 but no
		// streaming; intended for the highest-quality, batch-style
		// responses. Function calling and structured outputs are still
		// supported, vision is input-only.
		ID:              "gpt-5.5-pro",
		Aliases:         []string{"gpt-5.5-pro"},
		DisplayName:     "GPT-5.5 Pro",
		Provider:        ProviderOpenAI,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIResponses,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	// gpt-5.4 family — specs re-verified on developers.openai.com/api/docs/
	// models (Sep 2026): the base model runs the same 1,050,000 / 128K
	// profile as 5.5/5.6 (plus gpt-5.4-pro, Responses-only, $30/$180),
	// while mini and nano sit on the 400K / 128K profile — so the tiers
	// need their own entry. The mini entry MUST precede the base one:
	// "gpt-5.4" is a prefix of "gpt-5.4-mini" and would swallow it in the
	// tier-2 alias pass. The previous 200K / 100K values were guesses
	// inherited from the o-series and undersized every 5.x request.
	{
		ID:              "gpt-5.4-mini",
		Aliases:         []string{"gpt-5.4-mini", "gpt-5.4-nano"},
		DisplayName:     "GPT-5.4 mini",
		Provider:        ProviderOpenAI,
		ContextWindow:   400000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIResponses,
		Capabilities:    []string{"vision", "json_mode", "tools"},
	},
	{
		ID:              "gpt-5.4",
		Aliases:         []string{"gpt-5.4", "gpt-5.4-pro"},
		DisplayName:     "GPT-5.4",
		Provider:        ProviderOpenAI,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIResponses,
		Capabilities:    []string{"vision", "json_mode", "tools"},
	},
	{
		// gpt-5.3-codex: 400K context (272K max input) / 128K output,
		// Responses-only. The bare "gpt-5.3" / "-mini" / "-nano" aliases
		// were dropped: no such models exist on the API (404 on the model
		// docs, absent from /models/all). gpt-5.3-codex-spark was removed
		// for the same reason — it is a Codex-app-only model
		// ("API Access: false"), never a platform id. Deprecated Oct 1 2026
		// (developers.openai.com/api/docs/deprecations): shuts down Apr 1
		// 2027, alongside gpt-5.1 and gpt-5.4-nano — migrate to gpt-6.1-sol.
		ID:              "gpt-5.3-codex",
		Aliases:         []string{"gpt-5.3-codex"},
		DisplayName:     "GPT-5.3 Codex",
		Provider:        ProviderOpenAI,
		ContextWindow:   400000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIResponses,
		Capabilities:    []string{"vision", "json_mode", "tools"},
	},
	{
		// gpt-5.2 (Dec 11 2025): 400K context / 128K output, Chat
		// Completions + Responses. gpt-5.2-pro shares the window
		// (Responses-only, $21/$168). No mini/nano tier was ever
		// published for 5.2 — those aliases were removed.
		ID:              "gpt-5.2",
		Aliases:         []string{"gpt-5.2", "gpt-5.2-pro"},
		DisplayName:     "GPT-5.2",
		Provider:        ProviderOpenAI,
		ContextWindow:   400000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIResponses,
		Capabilities:    []string{"vision", "json_mode", "tools"},
	},
	{
		// The GPT-5 generation profile: 400K context, 128K max output.
		// gpt-5, gpt-5-mini, gpt-5-nano and gpt-5-pro were shut down on
		// Dec 11 2026 (developers.openai.com/api/docs/deprecations; /v1/
		// models stopped listing them). The entry stays for gpt-5.1, which
		// serves until Apr 1 2027, and for the 5.x ids without an entry of
		// their own (gpt-5.2-pro, gpt-5.3-codex), which ride it by prefix.
		ID:              "gpt-5",
		Aliases:         []string{"gpt-5", "gpt-5.1", "gpt-5-mini", "gpt-5-nano", "gpt-5-pro"},
		DisplayName:     "GPT-5",
		Provider:        ProviderOpenAI,
		ContextWindow:   400000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIResponses,
		Capabilities:    []string{"json_mode", "tools", "vision"},
	},
	// ── OpenAI o-series reasoning models ──────────────────────────
	// The o-series is gone from the catalog: o3-mini, o4-mini and
	// gpt-4.1-nano were shut down by OpenAI on Oct 23 2026, o3 and o3-pro
	// on Dec 11 2026 (developers.openai.com/api/docs/deprecations; /v1/
	// models stopped listing o3). llm/pricing keeps their rates so old
	// session logs still price. The remaining GPT-4o / GPT-4.1 snapshots
	// follow on Jan 14 2027 — those stay until the date passes: removing
	// a model that still serves would only mis-size live calls.
	// ── OpenAI GPT-4.1 family ─────────────────────────────────────
	{
		ID:              "gpt-4.1",
		Aliases:         []string{"gpt-4.1"},
		DisplayName:     "GPT-4.1",
		Provider:        ProviderOpenAI,
		ContextWindow:   1047576,
		MaxOutputTokens: 32768,
		PreferredAPI:    APIResponses,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "gpt-4.1-mini",
		Aliases:         []string{"gpt-4.1-mini"},
		DisplayName:     "GPT-4.1 mini",
		Provider:        ProviderOpenAI,
		ContextWindow:   1047576,
		MaxOutputTokens: 32768,
		PreferredAPI:    APIResponses,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	// ── OpenAI GPT-4o family (legacy, Chat Completions) ───────────
	{
		ID:              "gpt-4o",
		Aliases:         []string{"gpt-4o"},
		DisplayName:     "GPT-4o",
		Provider:        ProviderOpenAI,
		ContextWindow:   128000,
		MaxOutputTokens: 16384,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "gpt-4o-mini",
		Aliases:         []string{"gpt-4o-mini"},
		DisplayName:     "GPT-4o mini",
		Provider:        ProviderOpenAI,
		ContextWindow:   128000,
		MaxOutputTokens: 16384,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	// Claude 4 e 4.1 (sonnet/opus). Specs grounded in Anthropic's official
	// models page (platform.claude.com/docs/en/docs/about-claude/models/overview).
	// Retired on the Claude API (platform.claude.com/docs/en/about-claude/
	// model-deprecations, checked Sep 2 2026) and therefore removed from
	// the first-party block: Sonnet 4 and Opus 4 (Jun 15 2026), Opus 4.1
	// (Aug 5 2026) and every 3.x model (Sonnet 3.5 Oct 2025, Opus 3 Jan
	// 2026, Sonnet 3.7 / Haiku 3.5 Feb 2026, Haiku 3 Apr 2026). Requests
	// naming them fail server-side, so a catalog entry only misleads
	// sizing. Bedrock keeps its own lifecycle — the ones AWS still serves
	// stay in the ProviderBedrock block.
	{
		// Sonnet 4.6: 1M context, 128K max output on the synchronous
		// Messages API (platform.claude.com/docs/en/models/sonnet-4-6/
		// overview, Sep 2026; 300K on Batch with the output-300k beta).
		// The earlier 64K value was the pre-Mar-2026 limit and throttled
		// long agent turns for no reason.
		ID:              "claude-sonnet-4-6",
		Aliases:         []string{"claude-4-6-sonnet", "sonnet-4-6", "claude-4-6-sonnet-", "claude-sonnet-4-6-"},
		DisplayName:     "Claude sonnet 4.6 (1M context)",
		Provider:        ProviderClaudeAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		APIVersion:      config.ClaudeAIAPIVersionDefault,
		Capabilities:    []string{"vision", "json_mode", "tools", "extended_thinking"},
	},
	{
		// Haiku 4.5 (claude-haiku-4-5-20251001): 200K context, 64K max
		// output. Newest haiku in the GA matrix; was missing from the
		// ProviderClaudeAI side of the registry (only Bedrock had it).
		ID:              "claude-haiku-4-5-20251001",
		Aliases:         []string{"claude-haiku-4-5", "haiku-4-5", "claude-4-5-haiku"},
		DisplayName:     "Claude haiku 4.5",
		Provider:        ProviderClaudeAI,
		ContextWindow:   200000,
		MaxOutputTokens: 64000,
		PreferredAPI:    APIAnthropicMessages,
		APIVersion:      config.ClaudeAIAPIVersionDefault,
		Capabilities:    []string{"vision", "json_mode", "tools"},
	},
	// NOTE: Claude 5.x/4.x entries are ordered newest-first below. The
	// Resolve() tier-2 alias match iterates the registry in order and
	// returns on the first prefix/contains hit, so an older entry whose
	// alias is a prefix of a newer id ("fable-5" ⊂ "fable-5-1") MUST come
	// after the newer one. Reversing this order silently resolves
	// "fable-5-1" to the Fable 5 entry (wrong cache price, wrong
	// capability flags).
	{
		// Sonnet 5.6 (claude-sonnet-5-6, Dec 21 2026; platform.claude.com/
		// docs/en/models/sonnet-5-6/migration-guide): successor to Sonnet
		// 5.5 at the same $2/$10 per MTok with cache reads at $0.10 (5% —
		// llm/pricing carries the explicit case). 1M context, 128K max
		// output; the output-300k batch beta is gone. Thinking can no
		// longer be turned off at all: {type:"between_tools"} now returns
		// 400 like "disabled" and budget_tokens — this client never sent
		// it. Server-side effort default drops from high to medium. Forced
		// tool_choice and non-default sampling still return 400. With a
		// strict tool or an output schema a turn can end as HTTP 200 with
		// stop_reason "schema_enforcement_failed"; this client sends
		// neither. The thinking prefix check applies to every account
		// (client.StaleThinking.Heal) and its blocks are read by Opus 5.6
		// only. Safety classifiers add a "cryptanalysis" category. No
		// 30-day retention requirement, unlike Opus 5.6. Answered live on
		// the OAuth surface with the Claude Code 2.1.322 fingerprint (Dec
		// 22 2026). MUST precede Sonnet 5.5 and Sonnet 5, whose aliases
		// are prefixes of nothing here but share the "sonnet-5" stem.
		ID:              "claude-sonnet-5-6",
		Aliases:         []string{"claude-sonnet-5-6", "sonnet-5-6", "claude-sonnet-5.6", "sonnet-5.6", "claude-5.6-sonnet"},
		DisplayName:     "Claude Sonnet 5.6 (1M context)",
		Provider:        ProviderClaudeAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		APIVersion:      config.ClaudeAIAPIVersionDefault,
		Capabilities: []string{
			"vision",
			"json_mode", "tools",
			"adaptive_thinking", "output_effort", "task_budget", "mid_conversation_system",
		},
	},
	{
		// Sonnet 5.5 (claude-sonnet-5-5, Sep 28 2026; platform.claude.com/
		// docs/en/models/sonnet-5-5/overview + whats-new-sonnet-5-5): the
		// Sonnet-tier successor to Sonnet 5 at the same $2/$10 per MTok, but
		// cache reads at $0.10 — 5% of input, like Opus 5.5 (llm/pricing
		// needs the explicit case: "sonnet-5" is a substring of this id).
		// 1M context, 128K max output (300K on Batch with the output-300k
		// beta), Jun 2026 cutoff, 512-token cacheable minimum. Adaptive
		// thinking is ON by default and CANNOT be disabled —
		// thinking:{type:"disabled"} and budget_tokens return 400; the
		// claudeai client omits the field unless effort routing fires,
		// which sends {type:"adaptive"}. Effort low..max, default "high"
		// (recalibrated vs Sonnet 5). Forced tool_choice ("any"/"tool")
		// returns 400, count_tokens included — this client only sends auto.
		// temperature/top_p/top_k at non-default values return 400.
		// Text the model writes BETWEEN tool calls now comes back as
		// thinking blocks (display defaults to "omitted"), so interleaved
		// narration is not shown; the final answer stays a text block.
		// Thinking blocks are bound to model+account+conversation: Sonnet
		// 5.5 cannot read Opus 5/5.5, Fable or Mythos blocks. Unlike Sonnet
		// 5 it serves task budgets (beta) and mid-conversation system
		// messages. Refusals: stop_reason "refusal" + stop_details
		// (server-side fallback to Sonnet 5 for cyber/frontier_llm only).
		// Claude Code >= 2.1.284 on the OAuth surface. MUST precede Sonnet
		// 5: "sonnet-5" is a prefix of "sonnet-5-5" and used to resolve
		// this id to the Sonnet 5 entry.
		ID:              "claude-sonnet-5-5",
		Aliases:         []string{"claude-sonnet-5-5", "sonnet-5-5", "claude-sonnet-5.5", "sonnet-5.5", "claude-5.5-sonnet"},
		DisplayName:     "Claude Sonnet 5.5 (1M context)",
		Provider:        ProviderClaudeAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		APIVersion:      config.ClaudeAIAPIVersionDefault,
		Capabilities: []string{
			"vision",
			"json_mode", "tools",
			"adaptive_thinking", "output_effort", "task_budget", "mid_conversation_system",
		},
	},
	{
		// Haiku 5.5 (claude-haiku-5-5, Oct 7 2026; platform.claude.com/docs/
		// en/models/haiku-5-5/overview + migration-guide): the first Haiku
		// on the 5 line and the newer tokenizer (~30% more tokens than
		// Haiku 4.5 for the same text). 1M context, 128K max output, Jun
		// 2026 cutoff, 512-token cacheable minimum. Priced by PROMPT
		// LENGTH — the only 4.6+ Claude with a long-context tier: $0.10/
		// $0.50 per MTok up to 100,000 prompt tokens, $0.50/$2.50 (5x on
		// every line, cache included) above it; cache reads at the standard
		// 10%. llm/pricing prices the base tier and LongContextMultipliers
		// applies the 5x. Adaptive thinking on by default; unlike Sonnet
		// 5.5, thinking:{type:"disabled"} is accepted at effort high or
		// below (400 at xhigh/max). budget_tokens returns 400. Effort
		// low..max, default "medium". Forced tool_choice IS accepted (the
		// response then starts with the tool call, no thinking block).
		// Sampling: temperature must be 1 and top_p 0.99 if sent, top_k
		// and the pair together return 400 — this client sends neither on
		// Haiku (the OAuth title request pins claude-haiku-4-5). Assistant
		// prefill returns 400. Serves task budgets and mid-conversation
		// system messages; no fast mode, no Priority Tier. Claude Code >=
		// 2.1.293 on the OAuth surface.
		ID:              "claude-haiku-5-5",
		Aliases:         []string{"claude-haiku-5-5", "haiku-5-5", "claude-haiku-5.5", "haiku-5.5", "claude-5.5-haiku"},
		DisplayName:     "Claude Haiku 5.5 (1M context)",
		Provider:        ProviderClaudeAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		APIVersion:      config.ClaudeAIAPIVersionDefault,
		Capabilities: []string{
			"vision",
			"json_mode", "tools",
			"adaptive_thinking", "output_effort", "task_budget", "mid_conversation_system",
		},
	},
	{
		// Mythos 5.2 / 5.1 / 5 (platform.claude.com/docs/en/models/overview,
		// checked Nov 19 2026): the Mythos line is the same underlying model
		// as the Fable of the same version, served to organizations in
		// Anthropic's verification program (any other key gets a 403/404).
		// Each mirrors its Fable sibling's surface and price: 1M context,
		// 128K max output, adaptive thinking always on (disabled and
		// budget_tokens return 400), effort low..max with API default high,
		// 30-day data retention. Mythos 5.2 (Nov 9 2026): $8/$40, cache read
		// 2.5% of input, fast mode $16/$80, the thinking prefix check on every
		// account (client.StaleThinking.Heal). Mythos 5.1 (Sep 1 2026):
		// $10/$50, cache read 2.5%. Mythos 5 (Jun 9 2026): $10/$50, cache read
		// 10%. claude-mythos-preview is deprecated and has no entry. Newest
		// first: "mythos-5" is a prefix of the other two ids; the bare
		// "mythos" shortcut tracks the newest.
		ID:              "claude-mythos-5-2",
		Aliases:         []string{"claude-mythos-5-2", "mythos-5-2", "claude-mythos-5.2", "mythos-5.2", "mythos"},
		DisplayName:     "Claude Mythos 5.2 (1M context)",
		Provider:        ProviderClaudeAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		APIVersion:      config.ClaudeAIAPIVersionDefault,
		Capabilities:    []string{"vision", "json_mode", "tools", "adaptive_thinking", "output_effort", "task_budget", "fast_mode", "mid_conversation_system"},
	},
	{
		ID:              "claude-mythos-5-1",
		Aliases:         []string{"claude-mythos-5-1", "mythos-5-1", "claude-mythos-5.1", "mythos-5.1"},
		DisplayName:     "Claude Mythos 5.1 (1M context)",
		Provider:        ProviderClaudeAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		APIVersion:      config.ClaudeAIAPIVersionDefault,
		Capabilities:    []string{"vision", "json_mode", "tools", "adaptive_thinking", "output_effort", "task_budget", "mid_conversation_system"},
	},
	{
		ID:              "claude-mythos-5",
		Aliases:         []string{"claude-mythos-5", "mythos-5"},
		DisplayName:     "Claude Mythos 5 (1M context)",
		Provider:        ProviderClaudeAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		APIVersion:      config.ClaudeAIAPIVersionDefault,
		Capabilities:    []string{"vision", "json_mode", "tools", "adaptive_thinking", "output_effort", "task_budget", "mid_conversation_system"},
	},
	{
		// Fable 5.2 (claude-fable-5-2, Nov 9 2026; platform.claude.com/docs/
		// en/models/fable-5-2/overview + whats-new-fable-5-2 + migration-
		// guide): successor to Fable 5.1 and the first Fable cheaper than
		// its predecessor — $8/$40 per MTok, cache reads at $0.20 (the same
		// 2.5% of input as 5.1), writes $10 (5m) / $16 (1h). 1M context,
		// 128K max output, Jun 2026 cutoff, 512-token cacheable minimum.
		// Same surface as 5.1: adaptive thinking always on (disabled and
		// budget_tokens return 400), effort low..max with API default high,
		// forced tool_choice returns 400, no temperature/top_p/top_k,
		// task_budget in beta, 30-day data retention required. fast_mode is
		// served ($16/$80, speed:"fast", no beta header). What changed:
		// the thinking-block prefix check now applies to EVERY account — a
		// replayed block whose preceding system/tools/messages changed is a
		// 400 ("bound to a different conversation"); the clients drop the
		// refused blocks and resend (client.StaleThinking.Heal). 5.2
		// blocks are readable only by Fable/Mythos 5.2. Through OAuth it
		// needs Claude Code >= 2.1.321 (auth.ClaudeCodeVersion).
		// Listed BEFORE Fable 5.1 and Fable 5 — "fable-5" is a prefix of
		// this id. The bare "fable" shortcut tracks the newest Fable.
		ID:              "claude-fable-5-2",
		Aliases:         []string{"claude-fable-5-2", "fable-5-2", "claude-fable-5.2", "fable-5.2", "fable"},
		DisplayName:     "Claude Fable 5.2 (1M context)",
		Provider:        ProviderClaudeAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		APIVersion:      config.ClaudeAIAPIVersionDefault,
		Capabilities: []string{
			"vision",
			"json_mode", "tools",
			"adaptive_thinking", "output_effort", "task_budget", "fast_mode", "mid_conversation_system",
		},
	},
	{
		// Fable 5.1 (claude-fable-5-1, Sep 1 2026): successor to Fable 5 in
		// the same tier above Opus, same $10/$50 per MTok, but cache reads
		// at $0.25/MTok (2.5% of input instead of the usual 10% — see
		// cli/cost_tracker.go getCachePricing). 1M context, 128K max
		// output, thinking ALWAYS on (adaptive; an explicit
		// thinking:{type:"disabled"} or budget_tokens returns 400 — the
		// claudeai client omits the field unless effort routing fires).
		// Three breaking changes vs Fable 5 (platform.claude.com/docs/en/
		// models/fable-5-1/whats-new-fable-5-1): forced tool_choice
		// ("any"/"tool") returns 400 — this client only ever sends
		// tool_choice auto; thinking blocks are bound to the producing
		// model (other models drop them silently); editing earlier turns
		// invalidates thinking blocks. mid_conversation_system is served
		// (same as Fable 5 / Opus 5). No fast_mode, no Priority Tier.
		// Requires 30-day data retention (ZDR orgs get 400).
		// Legacy since Fable 5.2 (Nov 9 2026), which took the bare "fable"
		// shortcut; retirement not before Sep 1 2027.
		ID:              "claude-fable-5-1",
		Aliases:         []string{"claude-fable-5-1", "fable-5-1", "claude-fable-5.1", "fable-5.1"},
		DisplayName:     "Claude Fable 5.1 (1M context)",
		Provider:        ProviderClaudeAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		APIVersion:      config.ClaudeAIAPIVersionDefault,
		Capabilities: []string{
			"vision",
			"json_mode", "tools",
			"adaptive_thinking", "output_effort", "task_budget", "mid_conversation_system",
		},
	},
	{
		// Fable 5 (claude-fable-5, Jun 9 2026): legacy since Fable 5.1
		// shipped, still served (retirement not before Jun 9 2027). Same
		// tier above Opus: 1M context, 128K max output, $10/$50 per MTok
		// (see cli/cost_tracker.go claudePricing). Same API surface as
		// Opus 4.7/4.8 (no temperature/top_p/top_k; adaptive thinking only —
		// budgeted thinking returns 400) with one extra constraint: an
		// explicit thinking:{type:"disabled"} ALSO returns 400 — the field
		// must be omitted to run without thinking. The claudeai client
		// already complies: it only attaches a thinking block when effort
		// routing fires, and adaptive_thinking routes that to
		// {type:"adaptive"}. No fast_mode: the speed parameter is not
		// documented for Fable 5. "fable-5" stays pinned here; the bare
		// "fable" shortcut tracks the newest Fable (5.2).
		ID:              "claude-fable-5",
		Aliases:         []string{"claude-fable-5", "fable-5"},
		DisplayName:     "Claude Fable 5 (1M context)",
		Provider:        ProviderClaudeAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		APIVersion:      config.ClaudeAIAPIVersionDefault,
		Capabilities: []string{
			"vision",
			"json_mode", "tools",
			"adaptive_thinking", "output_effort", "task_budget", "mid_conversation_system",
		},
	},
	{
		// Opus 5.6 (claude-opus-5-6, Dec 21 2026; platform.claude.com/docs/
		// en/models/opus-5-6/migration-guide): successor to Opus 5.5 at the
		// same $4/$20 per MTok with cache reads at $0.20 (5%); the two
		// share one rate limit. 1M context, 128K max output. Same surface
		// as 5.5 — thinking always on (disabled and budget_tokens return
		// 400), server-side effort default medium, forced tool_choice and
		// sampling parameters refused — with these differences: it
		// REQUIRES 30-day data retention (a ZDR organization gets a 400
		// unless Anthropic authorized it; Opus 5.5 stays the choice
		// there), the thinking prefix check applies to every account
		// (client.StaleThinking.Heal), no earlier model reads its thinking
		// blocks, and there is NO fast mode (speed:"fast" is not served,
		// so no fast_mode capability), no 300K batch output and no
		// computer_20251124. A strict tool or output schema can end a turn
		// with stop_reason "schema_enforcement_failed"; this client sends
		// neither. Classifiers cover cyber, bio, cryptanalysis and some
		// LLM-development topics. Answered live on the OAuth surface with
		// the Claude Code 2.1.322 fingerprint (Dec 22 2026). Listed BEFORE
		// Opus 5.5 and Opus 5, newest first.
		ID:              "claude-opus-5-6",
		Aliases:         []string{"claude-opus-5-6", "opus-5-6", "claude-opus-5.6", "opus-5.6", "claude-5.6-opus"},
		DisplayName:     "Claude Opus 5.6 (1M context)",
		Provider:        ProviderClaudeAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		APIVersion:      config.ClaudeAIAPIVersionDefault,
		Capabilities: []string{
			"vision",
			"json_mode", "tools",
			"adaptive_thinking", "output_effort", "task_budget",
			"mid_conversation_system",
		},
	},
	{
		// Opus 5.5 (claude-opus-5-5, Sep 22 2026): successor to Opus 5 in the
		// Opus line at a LOWER price — $4/$20 per MTok, cache reads at
		// $0.20 (5% of input, not the usual 10%; see cli/cost_tracker.go
		// claudePricing + getCachePricing, both need the explicit case
		// because the "opus-5" substring also matches this id). 1M
		// context, 128K max output, same tokenizer as Opus 5. Thinking
		// CANNOT be disabled (thinking:{type:"disabled"} and budget_tokens
		// return 400 at every effort level — adaptive only, as on Fable);
		// server-side effort default is "medium", one level below Opus 5.
		// Forced tool_choice ("any"/"tool") returns 400 — this client only
		// sends auto. Thinking blocks are bound to the model (a fallback
		// model runs without them). fast_mode is served (research
		// preview, $8/$40 — 2x standard) and mid_conversation_system too.
		// Runs cyber AND bio classifiers plus reasoning_extraction: a
		// refusal comes back as HTTP 200 with stop_reason "refusal" and
		// stop_details.category — surfaced by client.EmptyResponseError.
		// Requires Claude Code >= 2.1.280 on the OAuth surface
		// (auth.ClaudeCodeVersion) — older fingerprints get
		// claude_code_version_too_old. Listed BEFORE Opus 5 because
		// "opus-5" is a prefix of "opus-5-5"; the exact-alias pass keeps
		// "opus-5" on Opus 5.
		ID:              "claude-opus-5-5",
		Aliases:         []string{"claude-opus-5-5", "opus-5-5", "claude-opus-5.5", "opus-5.5", "claude-5.5-opus"},
		DisplayName:     "Claude Opus 5.5 (1M context)",
		Provider:        ProviderClaudeAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		APIVersion:      config.ClaudeAIAPIVersionDefault,
		Capabilities: []string{
			"vision",
			"json_mode", "tools",
			"adaptive_thinking", "output_effort", "task_budget", "fast_mode",
			"mid_conversation_system",
		},
	},
	{
		// Opus 5 (claude-opus-5, Jul 2026): the Opus-tier successor to 4.8,
		// positioned for complex agentic coding and enterprise work (Fable 5
		// remains the tier above). 1M context, 128K max output, $5/$25 per
		// MTok — same price as Opus 4.5-4.8 (see cli/cost_tracker.go
		// claudePricing, which needs the explicit opus-5 case to avoid the
		// legacy $15/$75 generic-opus fallthrough). Same API surface as
		// Opus 4.8: adaptive thinking only (budgeted thinking returns 400),
		// no temperature/top_p/top_k; effort defaults to "high" server-side.
		// No fast_mode (not documented for Opus 5) and no
		// mid_conversation_system (documented for Opus 4.8 only). Dateless
		// pinned-snapshot ID per the Jul 2026 models overview.
		ID:              "claude-opus-5",
		Aliases:         []string{"claude-opus-5", "opus-5", "claude-5-opus"},
		DisplayName:     "Claude Opus 5 (1M context)",
		Provider:        ProviderClaudeAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		APIVersion:      config.ClaudeAIAPIVersionDefault,
		Capabilities:    []string{"vision", "json_mode", "tools", "adaptive_thinking", "output_effort", "task_budget", "mid_conversation_system"},
	},
	{
		// Sonnet 5 (claude-sonnet-5, Jun 2026): the Sonnet-tier successor —
		// Anthropic skipped a "Sonnet 4.7"/"4.8" and jumped straight to 5.
		// 1M context, 128K max output, adaptive thinking (effort defaults to
		// "high" server-side on the Claude API). $2/$10 per MTok: the
		// launch "introductory" rate became the permanent list price —
		// Anthropic cancelled the Sep 1 2026 increase to $3/$15
		// (platform.claude.com/docs/en/about-claude/pricing), so
		// cost_tracker's claudePricing has an explicit sonnet-5 case.
		// No fast_mode (Opus-tier research preview only), no
		// mid_conversation_system, and NO task budgets: the task-budgets
		// feature-support table lists Sonnet 5 as "Not supported" (checked
		// Oct 8 2026), so the capability that used to sit here would have
		// attached output_config.task_budget to a model that rejects it
		// whenever the coder ran with a spending ceiling. Sonnet 5.5 has
		// it. Dateless pinned-snapshot ID per the Jun 2026 models overview.
		ID:              "claude-sonnet-5",
		Aliases:         []string{"claude-sonnet-5", "sonnet-5", "claude-5-sonnet"},
		DisplayName:     "Claude Sonnet 5 (1M context)",
		Provider:        ProviderClaudeAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		APIVersion:      config.ClaudeAIAPIVersionDefault,
		Capabilities:    []string{"vision", "json_mode", "tools", "adaptive_thinking", "output_effort"},
	},
	{
		// Opus 4.8 (claude-opus-4-8, May 28 2026): 1M context by default on
		// the Claude API, 128K max output. Same API constraints as 4.7
		// (no temperature/top_p/top_k; adaptive thinking only — extended
		// thinking budgets return 400). New capabilities at launch:
		//   - "adaptive_thinking", "output_effort", "task_budget": only supported thinking mode
		//   - "fast_mode": research-preview "speed":"fast" for ~2.5x output
		//     tokens per second at premium pricing
		//   - "mid_conversation_system": role:"system" messages accepted
		//     after the first user turn without breaking prompt cache
		//   - "low_cache_minimum": 1,024-token cacheable prompt floor
		//     (down from Opus 4.7).
		// Capability flags are read by the claudeai client + skill-router
		// to decide whether to emit `speed`, `thinking:{type:"adaptive"}`,
		// or mid-conversation system blocks.
		ID:              "claude-opus-4-8",
		Aliases:         []string{"claude-opus-4-8", "opus-4-8"},
		DisplayName:     "Claude opus 4.8 (1M context)",
		Provider:        ProviderClaudeAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		APIVersion:      config.ClaudeAIAPIVersionDefault,
		Capabilities: []string{
			"vision",
			"json_mode", "tools",
			"adaptive_thinking", "output_effort", "task_budget", "fast_mode",
			"mid_conversation_system", "low_cache_minimum",
		},
	},
	{
		// Opus 4.7: 1M context, 128K max output. Same API constraints as
		// 4.8 (adaptive thinking only; no temp/top_p/top_k). Older catalog
		// did not flag adaptive_thinking explicitly — the claudeai client
		// now uses the capability flag to route between budgeted thinking
		// and the adaptive mode required by 4.7+.
		ID:              "claude-opus-4-7",
		Aliases:         []string{"claude-opus-4-7", "opus-4-7"},
		DisplayName:     "Claude opus 4.7 (1M context)",
		Provider:        ProviderClaudeAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		APIVersion:      config.ClaudeAIAPIVersionDefault,
		Capabilities:    []string{"vision", "json_mode", "tools", "adaptive_thinking", "output_effort", "task_budget"},
	},
	// There is no Sonnet 4.7: Anthropic went from Sonnet 4.6 straight to
	// Sonnet 5. The forward-projected placeholder that used to sit here
	// was removed once the Sep 2026 models overview confirmed it never
	// shipped — "sonnet-4-7" now resolves to nothing, as it should.
	{
		// Opus 4.6: 1M context, 128K max output (per Anthropic legacy
		// table). Previous 400K/64K underrepresented both dimensions.
		ID:              "claude-opus-4-6",
		Aliases:         []string{"claude-opus-4-6", "opus-4-6"},
		DisplayName:     "Claude opus 4.6 (1M context)",
		Provider:        ProviderClaudeAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		APIVersion:      config.ClaudeAIAPIVersionDefault,
		Capabilities:    []string{"vision", "json_mode", "tools", "extended_thinking"},
	},
	{
		// Opus 4.5 (claude-opus-4-5-20251101): 200K context, 64K max output.
		ID:              "claude-opus-4-5",
		Aliases:         []string{"claude-opus-4-5", "opus-4-5", "claude-opus-4-5-20251101"},
		DisplayName:     "Claude opus 4.5",
		Provider:        ProviderClaudeAI,
		ContextWindow:   200000,
		MaxOutputTokens: 64000,
		PreferredAPI:    APIAnthropicMessages,
		APIVersion:      config.ClaudeAIAPIVersionDefault,
		Capabilities:    []string{"vision", "json_mode", "tools", "extended_thinking"},
	},
	// Opus 4.1 (retired Aug 5 2026), Opus 4 (Jun 15 2026) and the whole
	// Claude 3.x line used to sit here — see the retirement note above
	// the Sonnet 4.5 entry.
	// Google Gemini Models. Specs from ai.google.dev model docs:
	// every Gemini 2.x/3.x exposes a 1,048,576-token input window with a
	// 65,536-token max output (8,192 on the older 2.0 generation). The
	// previous catalog set MaxOutputTokens equal to ContextWindow, which
	// is physically impossible — the API rejects requests with output
	// over the per-model cap.
	//
	// Gemini 3.x generation (re-verified per-model on ai.google.dev, Sep 2
	// 2026; 3.8-flash added Sep 24 2026): 3.7-flash (GA Aug
	// 13 2026), 3.6-flash (Jul 21 2026), 3.5-flash, 3.5-flash-lite and
	// 3.1-flash-lite stable; 3.1-pro-preview and 3-flash-preview in
	// preview. "gemini-3.1-pro" without -preview is NOT a real model code
	// (kept only as an alias). The whole generation shares the uniform
	// 1,048,576 / 65,536 profile. Newest first so generic alias prefixes
	// don't shadow the more specific ids.
	{
		// gemini-helium (Stable, Dec 18 2026, aistudio.google.com/docs/
		// models/gemini-helium + whats-new-gemini-helium): the fast,
		// high-volume Gemini 4 tier, successor to Hydrogen at the same
		// $1.50/$7.50 per MTok with cached input at $0.075 (5%), and the
		// model Google now recommends over the 3.x Flash line (3.8 Flash
		// moves to the same price on Jan 1 2027). Text, image, video,
		// audio and documents in; text out. The models API reports
		// inputTokenLimit 1,048,576 and outputTokenLimit 65,536 (Dec 22
		// 2026) and lists the same model as gemini-4-helium, a spelling
		// the docs do not mention — kept as an alias. Thinking levels
		// minimal|low|medium|high|xhigh, default high; "minimal" exists on
		// Helium only. Implicit caching only. Answered live on Dec 22 2026.
		ID:              "gemini-helium",
		Aliases:         []string{"gemini-helium", "gemini-4-helium"},
		DisplayName:     "Gemini Helium",
		Provider:        ProviderGoogleAI,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    "gemini_api",
		Capabilities:    []string{"vision", "tools", "json_mode", "code_execution", CapabilityNoExplicitCache},
	},
	{
		// gemini-4-neon (Stable, Nov 18 2026, aistudio.google.com/docs/
		// models/gemini-4-neon): the top Gemini 4 tier — $3/$15 per MTok,
		// cached input $0.15 (5%), no dated step and no >200K tier. Text,
		// image, video, audio and PDF in; text out. The models API reports
		// inputTokenLimit 1,048,576 and outputTokenLimit 65,536 (Nov 19
		// 2026). Thinking levels low|medium|high|xhigh, default high — there
		// is no "minimal", so thinking cannot be turned near-off. Implicit
		// caching only.
		ID:              "gemini-4-neon",
		Aliases:         []string{"gemini-4-neon"},
		DisplayName:     "Gemini 4 Neon",
		Provider:        ProviderGoogleAI,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    "gemini_api",
		Capabilities:    []string{"vision", "tools", "json_mode", "code_execution", CapabilityNoExplicitCache},
	},
	{
		// gemini-4-hydrogen (Stable, Nov 12 2026, aistudio.google.com/docs/
		// models/gemini-4-hydrogen): the lower-priced Gemini 4 tier and the
		// replacement GitHub names for Gemini 3.8 Flash — $1.50/$7.50 per
		// MTok, cached input $0.075 (5%), free tier available. Same profile
		// as Neon: 1,048,576 in / 65,536 out per the models API, thinking
		// levels low|medium|high|xhigh (default high), implicit caching only.
		ID:              "gemini-4-hydrogen",
		Aliases:         []string{"gemini-4-hydrogen"},
		DisplayName:     "Gemini 4 Hydrogen",
		Provider:        ProviderGoogleAI,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    "gemini_api",
		Capabilities:    []string{"vision", "tools", "json_mode", "code_execution", CapabilityNoExplicitCache},
	},
	{
		// gemini-4-carbon (Stable, Nov 10 2026, aistudio.google.com/docs/
		// models/gemini-4-carbon): the Gemini 4 model Google positions for
		// complex software engineering, multimodal and scientific work —
		// Argon is the faster, lower-spend sibling. Same profile as Argon:
		// text, image, video, audio and PDF in; text out; 1,048,576-token
		// window shared by input and output; thinking levels low|medium|
		// high (default medium); implicit caching only. Output cap: the
		// model page says 65,536 on a synchronous call, but the models API
		// reports outputTokenLimit 32,768 for this id (Nov 19 2026, against
		// 65,536 for Argon's siblings Hydrogen and Neon) — the API's own
		// figure is used, since a request above the cap is refused. Same
		// dated price as Argon: llm/pricing geminiArgonRates.
		ID:              "gemini-4-carbon",
		Aliases:         []string{"gemini-4-carbon"},
		DisplayName:     "Gemini 4 Carbon",
		Provider:        ProviderGoogleAI,
		ContextWindow:   1048576,
		MaxOutputTokens: 32768,
		PreferredAPI:    "gemini_api",
		Capabilities:    []string{"vision", "tools", "json_mode", "code_execution", CapabilityNoExplicitCache},
	},
	{
		// gemini-4-argon (Stable, Oct 2026, ai.google.dev/gemini-api/docs/
		// models/gemini-4-argon): Google's flagship reasoning model. Text,
		// image, video, audio and PDF in; text out. 1,048,576-token window
		// shared by input and output, 65,536 output tokens on a synchronous
		// call (long decode goes further). Thinking levels low|medium|high;
		// implicit caching only — explicit cachedContents is not supported,
		// so the client never creates one for it. Price is dated:
		// llm/pricing geminiArgonRates.
		ID:              "gemini-4-argon",
		Aliases:         []string{"gemini-4-argon"},
		DisplayName:     "Gemini 4 Argon",
		Provider:        ProviderGoogleAI,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    "gemini_api",
		Capabilities:    []string{"vision", "tools", "json_mode", "code_execution", CapabilityNoExplicitCache},
	},
	{
		// gemini-3.8-flash (GA Sep 2 2026, ai.google.dev/gemini-api/docs/
		// changelog; model card deepmind.google/models/model-cards/
		// gemini-3-8-flash): successor to 3.7 Flash for coding/agentic
		// work, same 1,048,576 / 65,536 profile, tunable thinking. Same
		// $0.75/$3.75 introductory rate as 3.7/3.6 (cached $0.075), which
		// Google holds until Dec 31 2026.
		ID:              "gemini-3.8-flash",
		Aliases:         []string{"gemini-3.8-flash", "gemini-3.8-flash-latest"},
		DisplayName:     "Gemini 3.8 Flash",
		Provider:        ProviderGoogleAI,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    "gemini_api",
		Capabilities:    []string{"vision", "tools", "json_mode", "code_execution"},
	},
	{
		ID:              "gemini-3.7-flash",
		Aliases:         []string{"gemini-3.7-flash", "gemini-3.7-flash-latest"},
		DisplayName:     "Gemini 3.7 Flash",
		Provider:        ProviderGoogleAI,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    "gemini_api",
		Capabilities:    []string{"vision", "tools", "json_mode", "code_execution"},
	},
	{
		ID:              "gemini-3.6-flash",
		Aliases:         []string{"gemini-3.6-flash", "gemini-3.6-flash-latest"},
		DisplayName:     "Gemini 3.6 Flash",
		Provider:        ProviderGoogleAI,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    "gemini_api",
		Capabilities:    []string{"vision", "tools", "json_mode", "code_execution"},
	},
	{
		ID:              "gemini-3.5-flash",
		Aliases:         []string{"gemini-3.5-flash", "gemini-3.5-flash-latest"},
		DisplayName:     "Gemini 3.5 Flash",
		Provider:        ProviderGoogleAI,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    "gemini_api",
		Capabilities:    []string{"vision", "tools", "json_mode", "code_execution"},
	},
	{
		ID:              "gemini-3.5-flash-lite",
		Aliases:         []string{"gemini-3.5-flash-lite"},
		DisplayName:     "Gemini 3.5 Flash Lite",
		Provider:        ProviderGoogleAI,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    "gemini_api",
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "gemini-3.1-pro-preview",
		Aliases:         []string{"gemini-3.1-pro-preview", "gemini-3.1-pro", "gemini-3.1-pro-preview-customtools"},
		DisplayName:     "Gemini 3.1 Pro (preview)",
		Provider:        ProviderGoogleAI,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    "gemini_api",
		Capabilities:    []string{"vision", "tools", "json_mode", "code_execution"},
	},
	{
		ID:              "gemini-3.1-flash-lite",
		Aliases:         []string{"gemini-3.1-flash-lite"},
		DisplayName:     "Gemini 3.1 Flash Lite",
		Provider:        ProviderGoogleAI,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    "gemini_api",
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "gemini-3-flash-preview",
		Aliases:         []string{"gemini-3-flash-preview"},
		DisplayName:     "Gemini 3 Flash (preview)",
		Provider:        ProviderGoogleAI,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    "gemini_api",
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "gemini-2.5-pro",
		Aliases:         []string{"gemini-2.5-pro", "gemini-2.5-pro-latest"},
		DisplayName:     "Gemini 2.5 Pro",
		Provider:        ProviderGoogleAI,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    "gemini_api",
		Capabilities:    []string{"vision", "tools", "json_mode", "code_execution"},
	},
	{
		ID:              "gemini-2.5-flash",
		Aliases:         []string{"gemini-2.5-flash"},
		DisplayName:     "Gemini 2.5 Flash",
		Provider:        ProviderGoogleAI,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    "gemini_api",
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "gemini-2.5-flash-lite",
		Aliases:         []string{"gemini-2.5-flash-lite", "gemini-2.5-flash-lite"},
		DisplayName:     "Gemini 2.5 Flash Lite",
		Provider:        ProviderGoogleAI,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    "gemini_api",
		Capabilities:    []string{"vision", "tools", "json_mode", "multimodal_live"},
	},
	// Shut down by Google (ai.google.dev/gemini-api/docs/deprecations,
	// checked Sep 2 2026) and removed from ProviderGoogleAI:
	// gemini-2.0-flash / gemini-2.0-flash-lite (Jun 1 2026) and
	// gemini-3-pro-preview (Mar 9 2026, replaced by gemini-3.1-pro-preview).
	// Next scheduled: gemini-3.1-flash-lite retires May 7 2027 → migrate
	// to gemini-3.5-flash-lite. Copilot follows GitHub's lifecycle, not
	// Google's — its gemini-2.0-flash entry left when GitHub retired it.
	// GitHub Copilot Models (accessible via Copilot subscription)
	{
		// GA in Copilot Sep 4 2026 (github.blog/changelog) for Pro+, Max,
		// Business and Enterprise; rollout is gradual per IDE and an
		// Enterprise/Business admin can disable it by model policy, so a
		// resolve here is not a promise the seat can actually select it.
		// Copilot serves the vendor slug unchanged, as it does for the
		// gpt-4o entries below. The docs advertise a 1M-token window;
		// the platform-API figure is kept for the same reason the
		// OPENAI entry keeps it — client-side sizing wants the ceiling,
		// and CHATCLI_CONTEXT_WINDOW overrides a tighter deployment.
		ID:              "gpt-6-astra",
		Aliases:         []string{"copilot-gpt-6-astra", "copilot-gpt-6"},
		DisplayName:     "GPT-6 Astra (Copilot)",
		Provider:        ProviderCopilot,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	// GA in Copilot Sep 22 2026 (github.blog/changelog): GPT-6 Sol and
	// Luna (Pro+, Max, Business, Enterprise) and Claude Opus 5.5 (same
	// plans, gradual rollout, model policy can disable it). Copilot
	// serves the vendor slugs unchanged; for Anthropic it spells the
	// version with a dot (claude-sonnet-4 above, claude-opus-4.5 before
	// it), so the dotted id is canonical here and the dashed one an
	// alias. Same sizing caveat as Astra: the platform-API ceiling is
	// kept, CHATCLI_CONTEXT_WINDOW narrows it.
	{
		ID:              "gpt-6-sol",
		Aliases:         []string{"copilot-gpt-6-sol"},
		DisplayName:     "GPT-6 Sol (Copilot)",
		Provider:        ProviderCopilot,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "gpt-6-luna",
		Aliases:         []string{"copilot-gpt-6-luna"},
		DisplayName:     "GPT-6 Luna (Copilot)",
		Provider:        ProviderCopilot,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	// GA in Copilot since the Nov 10 refresh (docs.github.com supported-
	// models + models-and-pricing and github.blog/changelog, checked Nov
	// 19 2026): GPT-6.2 Astra and Sol (Nov 17), Gemini 4 Neon (Nov 18),
	// Gemini 4 Hydrogen (Nov 13) and Gemini 4 Carbon (Nov 10) — Pro+,
	// Max, Business and Enterprise, gradual rollout, billed at the
	// provider's list price. GitHub still publishes display names only,
	// so the slugs follow the vendor-slug convention of the rows below.
	// On Dec 14 2026 GitHub retires Gemini 4 Argon (→ Carbon), Gemini 3.8
	// Flash (→ Hydrogen), Fable 5, Haiku 4.5, Grok 4.6 and Kimi K3.
	// GA in Copilot since Dec 15 2026 (github.blog/changelog 2026-12-15
	// kimi-k3-1-pro, 2026-12-18 gemini-helium, 2026-12-21 claude-opus-5-6-
	// and-claude-sonnet-5-6; docs.github.com supported-models, checked Dec
	// 22 2026): Claude Opus 5.6 (Pro+ and up) and Sonnet 5.6, Gemini
	// Helium and Kimi K3.1 Pro (Pro and up), every client, billed at the
	// provider's list price. GitHub still publishes display names only, so
	// the slugs follow the vendor-slug convention of the rows below.
	// The Dec 14 retirements were carried out (Gemini 4 Argon → Carbon,
	// Gemini 3.8 Flash → Hydrogen, Fable 5, Grok 4.6) and Kimi K3 followed
	// on Dec 18, so the Argon row is gone.
	{
		ID:              "claude-opus-5.6",
		Aliases:         []string{"copilot-claude-opus-5.6", "copilot-claude-opus-5-6", "claude-opus-5-6"},
		DisplayName:     "Claude Opus 5.6 (Copilot)",
		Provider:        ProviderCopilot,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode", "adaptive_thinking"},
	},
	{
		ID:              "claude-sonnet-5.6",
		Aliases:         []string{"copilot-claude-sonnet-5.6", "copilot-claude-sonnet-5-6", "claude-sonnet-5-6"},
		DisplayName:     "Claude Sonnet 5.6 (Copilot)",
		Provider:        ProviderCopilot,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode", "adaptive_thinking"},
	},
	{
		ID:              "gemini-helium",
		Aliases:         []string{"copilot-gemini-helium", "gemini-4-helium"},
		DisplayName:     "Gemini Helium (Copilot)",
		Provider:        ProviderCopilot,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "kimi-k3.1-pro",
		Aliases:         []string{"copilot-kimi-k3.1-pro", "copilot-kimi-k3-1-pro", "kimi-k3-1-pro"},
		DisplayName:     "Kimi K3.1 Pro (Copilot)",
		Provider:        ProviderCopilot,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		// GPT-6.3 Astra (GA in Copilot Dec 11 2026, github.blog/changelog/
		// 2026-12-11-gpt-6-3-astra-in-github-copilot): Pro+, Max, Business
		// and Enterprise, billed at the provider's list price.
		ID:              "gpt-6.3-astra",
		Aliases:         []string{"copilot-gpt-6.3-astra", "copilot-gpt-6-3-astra", "gpt-6-3-astra"},
		DisplayName:     "GPT-6.3 Astra (Copilot)",
		Provider:        ProviderCopilot,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "gpt-6.2-astra",
		Aliases:         []string{"copilot-gpt-6.2-astra", "copilot-gpt-6-2-astra", "gpt-6-2-astra"},
		DisplayName:     "GPT-6.2 Astra (Copilot)",
		Provider:        ProviderCopilot,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "gpt-6.2-sol",
		Aliases:         []string{"copilot-gpt-6.2-sol", "copilot-gpt-6-2-sol", "gpt-6-2-sol"},
		DisplayName:     "GPT-6.2 Sol (Copilot)",
		Provider:        ProviderCopilot,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "gemini-4-neon",
		Aliases:         []string{"copilot-gemini-4-neon"},
		DisplayName:     "Gemini 4 Neon (Copilot)",
		Provider:        ProviderCopilot,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "gemini-4-hydrogen",
		Aliases:         []string{"copilot-gemini-4-hydrogen"},
		DisplayName:     "Gemini 4 Hydrogen (Copilot)",
		Provider:        ProviderCopilot,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "gemini-4-carbon",
		Aliases:         []string{"copilot-gemini-4-carbon"},
		DisplayName:     "Gemini 4 Carbon (Copilot)",
		Provider:        ProviderCopilot,
		ContextWindow:   1048576,
		MaxOutputTokens: 32768,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	// GA in Copilot since the Oct 8 refresh (github/docs data tables
	// model-release-status / models-and-pricing, checked Nov 10 2026):
	// Claude Fable 5.2 (Nov 9; Pro+, Max, Business, Enterprise — policy
	// off by default), GPT-6.1 Terra (Oct 26; every paid plan) and Gemini
	// 4 Argon (Oct 13; Pro+ and up). New models bill at the provider's
	// list price under usage-based billing — no premium multiplier.
	// GitHub publishes display names only; the slugs follow the vendor-
	// slug convention of the entries below. Fable 5.2 precedes nothing it
	// could shadow (Copilot has no other Fable row here).
	{
		ID:              "claude-fable-5.2",
		Aliases:         []string{"copilot-claude-fable-5.2", "copilot-claude-fable-5-2", "claude-fable-5-2"},
		DisplayName:     "Claude Fable 5.2 (Copilot)",
		Provider:        ProviderCopilot,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode", "adaptive_thinking"},
	},
	{
		ID:              "gpt-6.1-terra",
		Aliases:         []string{"copilot-gpt-6.1-terra", "copilot-gpt-6-1-terra", "gpt-6-1-terra"},
		DisplayName:     "GPT-6.1 Terra (Copilot)",
		Provider:        ProviderCopilot,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	// GA in Copilot (github/docs model-release-status, checked Oct 8
	// 2026): GPT-6.1 Sol (Sep 29 2026), Claude Sonnet 5.5 and Claude Haiku
	// 5.5 — Pro+, Max, Business and Enterprise, model policy can disable
	// them. GitHub publishes display names only; the slugs follow the
	// vendor-slug convention the entries above already rely on (dotted
	// version for Anthropic), with the dashed spelling as an alias.
	{
		ID:              "gpt-6.1-sol",
		Aliases:         []string{"copilot-gpt-6.1-sol", "copilot-gpt-6-1-sol", "gpt-6-1-sol"},
		DisplayName:     "GPT-6.1 Sol (Copilot)",
		Provider:        ProviderCopilot,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "claude-sonnet-5.5",
		Aliases:         []string{"copilot-claude-sonnet-5.5", "copilot-claude-sonnet-5-5", "claude-sonnet-5-5"},
		DisplayName:     "Claude Sonnet 5.5 (Copilot)",
		Provider:        ProviderCopilot,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode", "adaptive_thinking"},
	},
	{
		ID:              "claude-haiku-5.5",
		Aliases:         []string{"copilot-claude-haiku-5.5", "copilot-claude-haiku-5-5", "claude-haiku-5-5"},
		DisplayName:     "Claude Haiku 5.5 (Copilot)",
		Provider:        ProviderCopilot,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode", "adaptive_thinking"},
	},
	{
		ID:              "claude-opus-5.5",
		Aliases:         []string{"copilot-claude-opus-5.5", "copilot-claude-opus-5-5", "claude-opus-5-5"},
		DisplayName:     "Claude Opus 5.5 (Copilot)",
		Provider:        ProviderCopilot,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode", "adaptive_thinking"},
	},
	{
		ID:              "gpt-4o",
		Aliases:         []string{"copilot-gpt-4o"},
		DisplayName:     "GPT-4o (Copilot)",
		Provider:        ProviderCopilot,
		ContextWindow:   128000,
		MaxOutputTokens: 16384,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "gpt-4o-mini",
		Aliases:         []string{"copilot-gpt-4o-mini"},
		DisplayName:     "GPT-4o mini (Copilot)",
		Provider:        ProviderCopilot,
		ContextWindow:   128000,
		MaxOutputTokens: 16384,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	// Retired from Copilot and removed here (github/docs
	// model-deprecation-history, checked Oct 8 2026): claude-sonnet-4
	// (May 1 2026) and gemini-2.0-flash (Oct 23 2025). GitHub's Sep 18
	// changelog also schedules GPT-5.5, GPT-5.4, GPT-5.4 mini, GPT-5 mini,
	// Gemini 3.7 Flash and Grok 4.5 for Oct 19 2026. gpt-4o / gpt-4o-mini
	// no longer appear in GitHub's model tables but have no published
	// retirement date, so they stay until GitHub dates them; gpt-4o is no
	// longer config.DefaultCopilotModel (now gpt-6.2-sol).
	// GitHub Models (models.inference.ai.azure.com) was fully retired on
	// Jul 30 2026 — playground, catalog, inference API and BYOK all went
	// away for every customer, and the endpoint now answers
	// "github_models_retirement_brownout". Its nine entries and the whole
	// GITHUB_MODELS provider were removed rather than left resolving to a
	// dead host. GitHub Copilot (above) is a different product and stays.

	// xAI (Grok) Models. Specs from xAI's published model docs and the
	// OpenRouter mirror (which xAI also publishes against). Aliases were
	// previously written as a single comma-joined string instead of
	// separate entries — Resolve() never matched them. Fixed here.
	//
	// 2026 generation (context windows per docs.x.ai/developers/models,
	// Aug 2026): grok-4.6 500K (flagship, Aug 12 2026), grok-4.5 500K,
	// grok-4.3 1M, the grok-4.20 family 1M, grok-build 256K. xAI still
	// documents no separate output cap — the 16K ceiling below follows
	// the same convention as the older entries. Newest first; the entry
	// carrying the generic "grok-4.20" alias sits after the more specific
	// 4.20 variants so it cannot shadow them. The announced "fast"
	// variant of 4.6 has no published model id yet — do not add it until
	// docs.x.ai lists one.
	{
		// grok-4.7 (Sep 21 2026, docs.x.ai/developers/grok-4-7): new
		// flagship, 500K context, reasoning effort low|medium|high|xhigh,
		// same $2/$6 tier as 4.6/4.5 with cached input at $0.50 (25%);
		// from 200K of prompt the request bills 2x ($4/$12), applied per
		// call by pricing.LongContextMultipliers. The "grok-4.7-fast" variant is
		// Cursor/Grok-Build only — not on the public API, not listed.
		ID:              "grok-4.7",
		Aliases:         []string{"grok-4.7", "grok-4.7-latest"},
		DisplayName:     "Grok-4.7",
		Provider:        ProviderXAI,
		ContextWindow:   500000,
		MaxOutputTokens: 16384,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "grok-4.6",
		Aliases:         []string{"grok-4.6", "grok-4.6-latest"},
		DisplayName:     "Grok-4.6",
		Provider:        ProviderXAI,
		ContextWindow:   500000,
		MaxOutputTokens: 16384,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "grok-4.5",
		Aliases:         []string{"grok-4.5", "grok-4.5-latest", "grok-build-latest"},
		DisplayName:     "Grok-4.5",
		Provider:        ProviderXAI,
		ContextWindow:   500000,
		MaxOutputTokens: 16384,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "grok-4.3",
		Aliases:         []string{"grok-4.3", "grok-4.3-latest"},
		DisplayName:     "Grok-4.3",
		Provider:        ProviderXAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 16384,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "grok-4.20-multi-agent-0309",
		Aliases:         []string{"grok-4.20-multi-agent-0309", "grok-4.20-multi-agent"},
		DisplayName:     "Grok-4.20 Multi-Agent",
		Provider:        ProviderXAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 16384,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "grok-4.20-0309-non-reasoning",
		Aliases:         []string{"grok-4.20-0309-non-reasoning", "grok-4.20-non-reasoning"},
		DisplayName:     "Grok-4.20 (non-reasoning)",
		Provider:        ProviderXAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 16384,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "grok-4.20-0309-reasoning",
		Aliases:         []string{"grok-4.20-0309-reasoning", "grok-4.20-reasoning", "grok-4.20"},
		DisplayName:     "Grok-4.20 (reasoning)",
		Provider:        ProviderXAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 16384,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	// Retired by xAI on May 15 2026 (docs.x.ai/developers/migration/
	// may-15-retirement) and removed from ProviderXAI: grok-3, grok-3-mini,
	// grok-4-0709, grok-4-fast-* and grok-4-1-fast-* (the API now redirects
	// those slugs to grok-4.3 and bills grok-4.3 rates) and grok-code-fast-1
	// (redirected to grok-build-0.1). grok-build-0.1 itself was an early-
	// access id that never reached the models or pricing page; the API
	// answers it 404 "does not exist or your team does not have access"
	// (probed Nov 19 2026), so its entry is gone too — grok-build-latest
	// is the served build alias and resolves to grok-4.5 above. None of them has a model page or a
	// pricing row anymore.

	// ZAI (Zhipu AI / z.ai) Models
	// GLM-5 family. All entries below verified against Z.AI's per-model
	// docs (docs.z.ai/guides/llm/glm-*). Ordering rule: newest IDs first
	// so generic alias prefixes ("glm-5") don't shadow the more specific
	// "glm-5.1" / "glm-5-turbo" tags.
	{
		// GLM-5.4 (listed by the API since Nov 23 2026, docs.z.ai/guides/
		// llm/glm-5.4): 1M context, 128K max output; text, image, video
		// and file in. It always thinks: thinking.type=disabled is a 400
		// (code 1210, seen live Dec 14 2026 — the client drops a disabled
		// ZAI_THINKING for it) and reasoning_effort takes low|high|max,
		// default max. Tool calling and JSON output. $1.40/$4.40 per MTok,
		// cached input $0.26 — GLM-5.3's price. No variants yet.
		ID:              "glm-5.4",
		Aliases:         []string{"glm-5.4", "glm-5-4"},
		DisplayName:     "GLM-5.4 (1M context)",
		Provider:        ProviderZAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "json_mode", "vision"},
	},
	{
		// GLM-5.3-FlashX-Legal (listed Nov 2026, docs.z.ai/guides/vlm/
		// glm-5.3-flash "Model Code" + pricing page): the legal-domain
		// variant of FlashX, same 1M / 128K profile and the same price
		// ($0.37/$1.25, cached $0.075). Ahead of glm-5.3-flashx, which is
		// its prefix.
		ID:              "glm-5.3-flashx-legal",
		Aliases:         []string{"glm-5.3-flashx-legal", "glm-5-3-flashx-legal"},
		DisplayName:     "GLM-5.3 FlashX Legal",
		Provider:        ProviderZAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "json_mode", "vision"},
	},
	{
		// GLM-5.3-FlashX (Sep 18 2026, docs.z.ai/guides/overview/pricing):
		// the high-speed serving tier of GLM-5.3-Flash — same weights, same
		// 1M / 128K profile and multimodal input, ~2.5x the price
		// ($0.37/$1.25, cached $0.075). MUST sit ahead of glm-5.3-flash:
		// "glm-5.3-flash" is a prefix of this id and the shorter entry
		// would otherwise swallow it in the contains pass.
		ID:              "glm-5.3-flashx",
		Aliases:         []string{"glm-5.3-flashx", "glm-5-3-flashx"},
		DisplayName:     "GLM-5.3 FlashX",
		Provider:        ProviderZAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "json_mode", "vision"},
	},
	{
		// GLM-5.3-Flash (Aug 26 2026): 1M-token context, 128K max output
		// (docs.z.ai/guides/llm/glm-5.3-flash). Natively multimodal
		// (images/videos/files), MIT license, thinking cannot be disabled.
		// Must sit ahead of glm-5.3 so the "-flash" tag is never shadowed
		// by the shorter alias in tier-2 (contains) matching.
		ID:              "glm-5.3-flash",
		Aliases:         []string{"glm-5.3-flash", "glm-5-3-flash"},
		DisplayName:     "GLM-5.3 Flash",
		Provider:        ProviderZAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "json_mode", "vision"},
	},
	{
		// GLM-5.3 (Aug 18 2026): 1M-token context, 128K max output
		// (docs.z.ai/guides/llm/glm-5.3). Same base model as GLM-5.2 with
		// scaled-up post-training (coding/agentic focus). Text-only input;
		// reasoning always on. Tool calling and structured output.
		ID:              "glm-5.3",
		Aliases:         []string{"glm-5.3", "glm-5-3"},
		DisplayName:     "GLM-5.3 (1M context)",
		Provider:        ProviderZAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "json_mode"},
	},
	{
		// GLM-5.2 (Jun 13 2026): 1M-token context, 128K max output
		// (docs.z.ai/guides/llm/glm-5.2). Open-weight MoE, MIT license,
		// tuned for coding/agentic workloads with thinking mode, function
		// calling and structured output.
		ID:              "glm-5.2",
		Aliases:         []string{"glm-5.2", "glm-5-2"},
		DisplayName:     "GLM-5.2 (1M context)",
		Provider:        ProviderZAI,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "json_mode"},
	},
	{
		// GLM-5.1: 200K / 128K (docs.z.ai/guides/llm/glm-5.1).
		ID:              "glm-5.1",
		Aliases:         []string{"glm-5.1", "glm-5-1"},
		DisplayName:     "GLM-5.1",
		Provider:        ProviderZAI,
		ContextWindow:   200000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision"},
	},
	{
		// GLM-5-Turbo: 200K / 128K (docs.z.ai/guides/llm/glm-5-turbo).
		ID:              "glm-5-turbo",
		Aliases:         []string{"glm-5-turbo", "glm5-turbo"},
		DisplayName:     "GLM-5 Turbo",
		Provider:        ProviderZAI,
		ContextWindow:   200000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision"},
	},
	{
		// GLM-5: 200K / 128K (docs.z.ai/guides/llm/glm-5).
		ID:              "glm-5",
		Aliases:         []string{"glm-5"},
		DisplayName:     "GLM-5",
		Provider:        ProviderZAI,
		ContextWindow:   200000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision"},
	},
	{
		// GLM-4.7: 200K / 128K (docs.z.ai/guides/llm/glm-4.7).
		ID:              "glm-4.7",
		Aliases:         []string{"glm-4.7"},
		DisplayName:     "GLM-4.7",
		Provider:        ProviderZAI,
		ContextWindow:   200000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools"},
	},
	{
		// GLM-4.6: 200K / 128K (docs.z.ai/guides/llm/glm-4.6).
		ID:              "glm-4.6",
		Aliases:         []string{"glm-4.6", "glm-4-6"},
		DisplayName:     "GLM-4.6",
		Provider:        ProviderZAI,
		ContextWindow:   200000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools"},
	},
	{
		// GLM-4.5: 128K context, 96K max output.
		ID:              "glm-4.5",
		Aliases:         []string{"glm-4.5"},
		DisplayName:     "GLM-4.5",
		Provider:        ProviderZAI,
		ContextWindow:   128000,
		MaxOutputTokens: 96000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools"},
	},
	{
		ID:              "glm-4.5-flash",
		Aliases:         []string{"glm-4.5-flash", "glm-4-flash"},
		DisplayName:     "GLM-4.5 Flash",
		Provider:        ProviderZAI,
		ContextWindow:   128000,
		MaxOutputTokens: 16384,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools"},
	},
	{
		ID:              "glm-5v-turbo",
		Aliases:         []string{"glm-5v-turbo"},
		DisplayName:     "GLM-5V Turbo",
		Provider:        ProviderZAI,
		ContextWindow:   128000,
		MaxOutputTokens: 16384,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision"},
	},
	{
		ID:              "glm-4.5v",
		Aliases:         []string{"glm-4.5v", "glm-4-5v"},
		DisplayName:     "GLM-4.5V",
		Provider:        ProviderZAI,
		ContextWindow:   128000,
		MaxOutputTokens: 16384,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision"},
	},
	// codegeex-4 was removed: it is not served by the Z.AI international
	// API anymore (no pricing row, no model page — docs.z.ai 404s, Sep
	// 2026). GLM-4.x variants without an entry (glm-4.7-flash/-flashx,
	// glm-4.5-air/-airx/-x) resolve by prefix to their family entry
	// above, which already carries the right window.

	// MiniMax Models
	{
		// MiniMax-M4-Highspeed (listed Dec 8 2026, platform.minimax.io
		// guides/text-models-matrix + pricing-paygo): M4 at 2-3x the output
		// speed and twice the price — $1.60/$6.20 per MTok, cache reads
		// $0.10; pay-as-you-go only. Ahead of M4, a prefix of this id.
		ID:              "MiniMax-M4-Highspeed",
		Aliases:         []string{"minimax-m4-highspeed", "m4-highspeed"},
		DisplayName:     "MiniMax M4 Highspeed",
		Provider:        ProviderMiniMax,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision"},
	},
	{
		// MiniMax-M4 (Dec 3 2026, platform.minimax.io release notes): the
		// current flagship. 1,000,000 context; output 128,000 by default
		// (ceiling 256,000). Text, image and video in. It always thinks
		// (adaptive, default effort max; disabling is a 400) and takes no
		// temperature, top_p or service_tier — this client sends none of
		// them. Flat $0.80/$3.10 per MTok, cache reads $0.05, no
		// long-context tier. The account had no balance on Dec 14 2026, so
		// the direct endpoint was not exercised; the model answered through
		// OpenRouter.
		ID:              "MiniMax-M4",
		Aliases:         []string{"minimax-m4", "m4"},
		DisplayName:     "MiniMax M4",
		Provider:        ProviderMiniMax,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision"},
	},
	{
		// DeepSeek-Flash (listed by MiniMax's /v1/models since Nov 30
		// 2026): DeepSeek V4.1 Flash served by MiniMax. 1M context; output
		// up to 64,000 with thinking on (its default), 8,000 with it off.
		// Text and image in. $0.30/$1.20 per MTok at peak hours (half
		// off-peak; the peak price is the one accounted), cache reads
		// $0.006.
		ID:              "DeepSeek-Flash",
		Aliases:         []string{"deepseek-flash"},
		DisplayName:     "DeepSeek Flash (MiniMax)",
		Provider:        ProviderMiniMax,
		ContextWindow:   1000000,
		MaxOutputTokens: 64000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision"},
	},
	{
		// MiniMax-M3.1-Flash (Oct 19 2026, platform.minimax.io release
		// notes + guides/text-generation): the fast open-weight tier and
		// MiniMax's own replacement for M2.5/M2.7, which retire on Nov 18
		// 2026 (plan requests for them already route here). 1,000,000
		// context; max_completion_tokens recommended 131,072 (ceiling
		// 524,288). Text, image and video in. It always thinks —
		// thinking.type=disabled and reasoning_effort=none return 400 (this
		// client sends neither); effort low..max, default max. Flat
		// $0.15/$0.60 per MTok, cache reads $0.015, no long-context tier.
		// Ahead of MiniMax-M3: "minimax-m3" is a prefix of this id.
		ID:              "MiniMax-M3.1-Flash",
		Aliases:         []string{"minimax-m3.1-flash", "minimax-m3-1-flash", "m3.1-flash", "m3.1"},
		DisplayName:     "MiniMax M3.1 Flash",
		Provider:        ProviderMiniMax,
		ContextWindow:   1000000,
		MaxOutputTokens: 131072,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision"},
	},
	{
		// MiniMax-M3 (Jun 1 2026, platform.minimax.io release notes): the
		// current M-series flagship — agentic reasoning, tool use, coding,
		// multimodal chat input and long context (1,048,576 tokens;
		// max_completion_tokens recommended 131,072, ceiling 524,288 per
		// api-reference/text-chat-openai). Pay-as-you-go $0.30/$1.20 per MTok up to 512K of context
		// (2x above), cache reads $0.06. Was missing from the catalog
		// since launch — an M3 session sized at the M2.x window.
		ID:              "MiniMax-M3",
		Aliases:         []string{"minimax-m3", "m3"},
		DisplayName:     "MiniMax M3",
		Provider:        ProviderMiniMax,
		ContextWindow:   1048576,
		MaxOutputTokens: 131072,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision"},
	},
	// Retired by MiniMax and removed from ProviderMiniMax: MiniMax-M2.7,
	// M2.7-highspeed, M2.5 and M2.5-highspeed on Nov 18 2026 (platform.
	// minimax.io/docs/faq/models) and MiniMax-Text-01, which left the
	// model tables without a notice. A pay-as-you-go request for any of
	// them now answers code 2069 "The model ... is no longer available"
	// (probed Nov 19 2026), although /v1/models still lists the M2 ids;
	// plan keys are routed to M3.1 Flash by MiniMax. Pricing rows stay in
	// llm/pricing so old session logs still price.

	// ── NVIDIA API catalog (build.nvidia.com) ────────────────────────
	// Nemotron models served by integrate.api.nvidia.com (listed by
	// /v1/models on Dec 12 2026). Windows, output limits and modalities
	// come from each model card (build.nvidia.com/nvidia/<model>) and,
	// where NVIDIA publishes one, the request schema
	// (docs.api.nvidia.com/nim/reference/<model>-infer). "thinking" marks a
	// model whose card documents chat_template_kwargs.enable_thinking, the
	// switch NVIDIA_THINKING drives. A card that gives no output limit
	// leaves MaxOutputTokens unset, so the provider fallback applies
	// instead of a guess. Models the API serves that are not listed here
	// still come from the live listing.
	{
		// Card: "up to 1M" context; schema: max_tokens up to 32768.
		ID:              "nvidia/nemotron-3-ultra-550b-a55b",
		Aliases:         []string{"nvidia/nemotron-3-ultra-550b-a55b", "nemotron-3-ultra-550b-a55b", "nemotron-3-ultra", "nemotron-ultra"},
		DisplayName:     "Nemotron 3 Ultra",
		Provider:        ProviderNvidia,
		ContextWindow:   1048576,
		MaxOutputTokens: 32768,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "thinking"},
	},
	{
		// Card: 262,144 context, image/video/audio in; schema: max_tokens
		// up to 65536.
		ID:              "nvidia/nemotron-3-nano-omni-30b-a3b-reasoning",
		Aliases:         []string{"nvidia/nemotron-3-nano-omni-30b-a3b-reasoning", "nemotron-3-nano-omni-30b-a3b-reasoning", "nemotron-3-nano-omni", "nemotron-nano-omni"},
		DisplayName:     "Nemotron 3 Nano Omni",
		Provider:        ProviderNvidia,
		ContextWindow:   262144,
		MaxOutputTokens: 65536,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "thinking"},
	},
	{
		// Card: 1,048,576 context, text only.
		ID:            "nvidia/nemotron-3.5-lightning-30b-a3b",
		Aliases:       []string{"nvidia/nemotron-3.5-lightning-30b-a3b", "nemotron-3.5-lightning-30b-a3b", "nemotron-3.5-lightning", "nemotron-lightning"},
		DisplayName:   "Nemotron 3.5 Lightning",
		Provider:      ProviderNvidia,
		ContextWindow: 1048576,
		PreferredAPI:  APIChatCompletions,
		Capabilities:  []string{"tools", "thinking"},
	},
	{
		// The card's specification table says 262,144 and its summary "up
		// to 1M": the smaller figure is used. Image and video in.
		ID:            "nvidia/nemotron-3.5-super-vl-120b-a12b",
		Aliases:       []string{"nvidia/nemotron-3.5-super-vl-120b-a12b", "nemotron-3.5-super-vl-120b-a12b", "nemotron-3.5-super-vl", "nemotron-super-vl"},
		DisplayName:   "Nemotron 3.5 Super VL",
		Provider:      ProviderNvidia,
		ContextWindow: 262144,
		PreferredAPI:  APIChatCompletions,
		Capabilities:  []string{"tools", "vision", "thinking"},
	},
	{
		// Card: "up to 64K" on this endpoint. The card says text only, but
		// the live endpoint reads images (Dec 12 2026). It documents
		// reasoning but no switch, so no "thinking" toggle is declared.
		ID:            "nvidia/nemotron-3.5-bolt-e4b",
		Aliases:       []string{"nvidia/nemotron-3.5-bolt-e4b", "nemotron-3.5-bolt-e4b", "nemotron-3.5-bolt", "nemotron-bolt"},
		DisplayName:   "Nemotron 3.5 Bolt",
		Provider:      ProviderNvidia,
		ContextWindow: 65536,
		PreferredAPI:  APIChatCompletions,
		Capabilities:  []string{"tools", "vision"},
	},
	// Partner and other chat models on the same endpoint, from their NVIDIA
	// model cards and request schemas (Dec 2026), checked against the live
	// endpoints. Where card and schema disagree the smaller figure is used,
	// and a capability is declared only if the schema has it or the live
	// endpoint was seen honoring it.
	// google/gemma-3-* and nvidia/cosmos-reason2-8b have no card of their
	// own, so they stay with the live listing.
	{
		// Card: 1,048,576 context; schema: max_tokens up to 65536, tools,
		// image parts.
		ID:              "moonshotai/kimi-k3.1-pro",
		Aliases:         []string{"moonshotai/kimi-k3.1-pro", "kimi-k3.1-pro", "kimi-k3.1"},
		DisplayName:     "Kimi K3.1 Pro",
		Provider:        ProviderNvidia,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision"},
	},
	{
		// The card's specification table says 262,144 and its prose 1,000,000:
		// the smaller figure is used. Schema: max_tokens up to 65536, tools,
		// image and video parts.
		ID:              "minimaxai/minimax-m3.1-flash",
		Aliases:         []string{"minimaxai/minimax-m3.1-flash", "minimax-m3.1-flash", "minimax-m3.1"},
		DisplayName:     "MiniMax M3.1 Flash",
		Provider:        ProviderNvidia,
		ContextWindow:   262144,
		MaxOutputTokens: 65536,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision"},
	},
	// mistralai/mistral-large-4-1t-a52b is gone: the endpoint answers 410
	// "reached its end of life on 2026-12-15T09:00:00Z" and /v1/models no
	// longer lists it (probed Dec 22 2026).
	{
		// qwen/qwen4-35b-a3b (build.nvidia.com/qwen/qwen4-35b-a3b, listed
		// by /v1/models): 1,048,576 context shared by input, reasoning and
		// output; the card states no separate output cap, so none is
		// declared. Text and image in. A tool call came back as
		// finish_reason "tool_calls" on Dec 22 2026.
		ID:            "qwen/qwen4-35b-a3b",
		Aliases:       []string{"qwen/qwen4-35b-a3b", "qwen4-35b-a3b", "qwen4-35b"},
		DisplayName:   "Qwen4 35B",
		Provider:      ProviderNvidia,
		ContextWindow: 1048576,
		PreferredAPI:  APIChatCompletions,
		Capabilities:  []string{"tools", "vision"},
	},
	{
		// Card: 1,048,576 context; the schema lets max_tokens reach the whole
		// window, so no output cap is declared. Reasoning cannot be turned
		// off on this endpoint.
		ID:            "stepfun-ai/step-5-preview",
		Aliases:       []string{"stepfun-ai/step-5-preview", "step-5-preview", "step-5"},
		DisplayName:   "Step 5 Preview",
		Provider:      ProviderNvidia,
		ContextWindow: 1048576,
		PreferredAPI:  APIChatCompletions,
		Capabilities:  []string{"tools", "vision"},
	},
	{
		// Card: 1,048,576 context; schema: max_tokens up to 131072, tools,
		// image parts.
		ID:              "thinkingmachines/inkling-2-small",
		Aliases:         []string{"thinkingmachines/inkling-2-small", "inkling-2-small"},
		DisplayName:     "Inkling 2 Small",
		Provider:        ProviderNvidia,
		ContextWindow:   1048576,
		MaxOutputTokens: 131072,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision"},
	},
	{
		// Card: 1,048,576 context; the schema states no max_tokens maximum.
		ID:            "thinkingmachines/inkling-2-mini",
		Aliases:       []string{"thinkingmachines/inkling-2-mini", "inkling-2-mini"},
		DisplayName:   "Inkling 2 Mini",
		Provider:      ProviderNvidia,
		ContextWindow: 1048576,
		PreferredAPI:  APIChatCompletions,
		Capabilities:  []string{"tools", "vision"},
	},
	{
		// Card: 1,048,576 context. The published request schema has no
		// tools field, but the live endpoint takes tools and answers with
		// tool calls (Dec 12 2026). Image input is on the card only and was
		// not seen working, so it is not declared.
		ID:            "z-ai/glm-5.3-flash",
		Aliases:       []string{"z-ai/glm-5.3-flash", "glm-5.3-flash", "glm-5.3"},
		DisplayName:   "GLM-5.3 Flash",
		Provider:      ProviderNvidia,
		ContextWindow: 1048576,
		PreferredAPI:  APIChatCompletions,
		Capabilities:  []string{"tools"},
	},
	{
		// Card: 262,144 context; schema: max_tokens up to 16384. The
		// published request schema has no tools field, but the live endpoint
		// takes tools and answers with tool calls (Dec 12 2026). It refuses
		// image input.
		ID:              "poolside/laguna-xs-2.1",
		Aliases:         []string{"poolside/laguna-xs-2.1", "laguna-xs-2.1", "laguna-xs"},
		DisplayName:     "Laguna XS 2.1",
		Provider:        ProviderNvidia,
		ContextWindow:   262144,
		MaxOutputTokens: 16384,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools"},
	},
	{
		// Card: 262,144 context, image input, no function calling; schema:
		// max_tokens up to 32768.
		ID:              "nvidia/ising-calibration-1.5-31b",
		Aliases:         []string{"nvidia/ising-calibration-1.5-31b", "ising-calibration-1.5-31b", "ising-calibration"},
		DisplayName:     "Ising Calibration 1.5",
		Provider:        ProviderNvidia,
		ContextWindow:   262144,
		MaxOutputTokens: 32768,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision"},
	},
	{
		// Translation model on the chat endpoint. Card: "8K" context, no
		// function calling; schema: max_tokens up to 4096.
		ID:              "nvidia/riva-translate-4b-instruct-v2",
		Aliases:         []string{"nvidia/riva-translate-4b-instruct-v2", "riva-translate-4b-instruct-v2", "riva-translate"},
		DisplayName:     "Riva Translate 4B Instruct v2",
		Provider:        ProviderNvidia,
		ContextWindow:   8000,
		MaxOutputTokens: 4096,
		PreferredAPI:    APIChatCompletions,
	},

	// Moonshot (Kimi) Models.
	// Native multimodal MoE family from Moonshot AI. K3 is the flagship
	// (released Jul 2026): 2.8T total / 104B active params, 1M context via
	// Kimi Delta Attention, text+image+video input. Output stays at the
	// K2.x 128K cap — aggregator listings that show output = context are an
	// unbounded-listing artifact, not a real per-request cap. The
	// kimi-k2.7-code line (Jun 2026) is the coding-tuned K2.x: 256K
	// context, 32,768 default output per platform.kimi.ai/docs/pricing.
	// K2.6 (Apr 2026, 1T/32B, 256K) remains supported. Sunsets announced
	// on platform.kimi.ai/docs/models (Aug 2026): kimi-k2.5 and the
	// moonshot-v1-* series retire 2026-08-31, kimi-latest deprecated since
	// 2026-01-28 — entries stay until the dates pass so pinned configs
	// keep resolving.
	// Ordering: newest IDs first so generic aliases don't shadow specific
	// tags — "kimi-k2.7-code-highspeed" MUST precede "kimi-k2.7-code",
	// whose alias set would otherwise swallow it (Resolve matches aliases
	// by prefix/contains in registry order).
	// Kimi K3.1 Pro (Oct 2026, platform.kimi.ai/docs/models + guide/
	// kimi-k3-1-pro-quickstart): the current flagship, cheaper than K3 —
	// $2/$10 with cached input at $0.20; the highspeed tier ("same
	// intelligence, 2-3x the speed") is $4/$20 with the same $0.20 cached
	// input. There is no plain "kimi-k3.1" id. 1,048,576 context;
	// max_completion_tokens defaults to 131,072. Thinking is always on
	// (reasoning_effort low|high|max, default max) — hence no "thinking"
	// capability, which is the on/off toggle MOONSHOT_THINKING drives and
	// K3.1 has none of; image and video in;
	// temperature/top_p are fixed and must be omitted (this client sends
	// neither). Both MUST precede kimi-k3, whose "kimi-k3"/"k3" aliases
	// are substrings of these ids; highspeed first for the same reason.
	// The whole K2 line is closed to accounts created from Nov 1 2026 and
	// retires at the end of Dec 2026.
	{
		ID:              "kimi-k3.1-pro-highspeed",
		Aliases:         []string{"kimi-k3.1-pro-highspeed", "kimi-k3-1-pro-highspeed"},
		DisplayName:     "Kimi K3.1 Pro (highspeed)",
		Provider:        ProviderMoonshot,
		ContextWindow:   1048576,
		MaxOutputTokens: 131072,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "json_mode"},
	},
	{
		ID:              "kimi-k3.1-pro",
		Aliases:         []string{"kimi-k3.1-pro", "kimi-k3-1-pro", "kimi-k3.1", "kimi-k3-1", "k3.1", "k3-1"},
		DisplayName:     "Kimi K3.1 Pro",
		Provider:        ProviderMoonshot,
		ContextWindow:   1048576,
		MaxOutputTokens: 131072,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "json_mode"},
	},
	{
		ID:              "kimi-k3",
		Aliases:         []string{"kimi-k3", "kimi-k-3", "k3", "k-3"},
		DisplayName:     "Kimi K3",
		Provider:        ProviderMoonshot,
		ContextWindow:   1048576,
		MaxOutputTokens: 131072,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "thinking", "json_mode"},
	},
	{
		ID:              "kimi-k2.7-code-highspeed",
		Aliases:         []string{"kimi-k2.7-code-highspeed", "kimi-k2-7-code-highspeed"},
		DisplayName:     "Kimi K2.7 Code (highspeed)",
		Provider:        ProviderMoonshot,
		ContextWindow:   262144,
		MaxOutputTokens: 32768,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "thinking", "json_mode"},
	},
	{
		ID:              "kimi-k2.7-code",
		Aliases:         []string{"kimi-k2.7-code", "kimi-k2-7-code", "kimi-k2.7", "kimi-k2-7", "k2.7", "k2-7"},
		DisplayName:     "Kimi K2.7 Code",
		Provider:        ProviderMoonshot,
		ContextWindow:   262144,
		MaxOutputTokens: 32768,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "thinking", "json_mode"},
	},
	{
		ID:              "kimi-k2.6",
		Aliases:         []string{"kimi-k2.6", "kimi-k2-6", "k2.6", "k2-6"},
		DisplayName:     "Kimi K2.6",
		Provider:        ProviderMoonshot,
		ContextWindow:   262144,
		MaxOutputTokens: 131072,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "thinking", "json_mode"},
	},
	// Retired by Moonshot (platform.kimi.ai/docs/models, platform
	// changelog — checked Sep 2 2026) and removed from ProviderMoonshot:
	// kimi-k2.5 and the whole moonshot-v1-* series (Aug 31 2026, now 404
	// "model not found"), kimi-k2-turbo-preview and the other K2
	// previews (May 25 2026), kimi-latest (Jan 28 2026) and
	// kimi-thinking-preview (Nov 11 2025). Migration target for all of
	// them is kimi-k3. Closes the dated follow-up in issue #1344.

	// OpenRouter Models (multi-provider gateway)
	// Models use provider/model-name format. Only popular defaults are listed;
	// the full catalog is fetched dynamically via ListModels.
	// Listed on OpenRouter since the Oct 8 refresh (openrouter.ai/api/v1/
	// models, Nov 10 2026). Prices are OpenRouter's (it bills usage.cost
	// itself); the ":batch" and "-pro" siblings stay out. Listing max
	// outputs of 0.9x the context are an artifact — the vendor cap is used.
	{
		// openai/gpt-6.3-astra (listed Dec 11 2026, openrouter.ai/api/v1/
		// models): 1.05M ctx, 128K out, $8/$40 with cache read $0.40 and
		// write $10. Answered a live call on Dec 14 2026.
		ID:              "openai/gpt-6.3-astra",
		Aliases:         []string{"openrouter-gpt-6.3-astra", "openrouter-gpt-6-3-astra", "openai/gpt-6-3-astra"},
		DisplayName:     "GPT-6.3 Astra (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		// z-ai/glm-5.4 (listed Dec 2 2026): 1,048,576 ctx, $1.40/$4.40
		// with cache read $0.26; text, image and video in; reasoning is
		// always on. Z.AI's 128K output cap is used, not the listing's
		// 0.9x-of-context artifact. Answered a live call on Dec 14 2026.
		ID:              "z-ai/glm-5.4",
		Aliases:         []string{"openrouter-glm-5.4", "openrouter-glm-5-4", "z-ai/glm-5-4"},
		DisplayName:     "GLM-5.4 (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1048576,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		// minimax/minimax-m4 (listed Dec 3 2026): 1,000,000 ctx, $0.80/
		// $3.10 with cache read $0.05; text, image and video in; reasoning
		// is always on. MiniMax's 128K default output is used. Answered a
		// live call on Dec 14 2026.
		ID:              "minimax/minimax-m4",
		Aliases:         []string{"openrouter-minimax-m4"},
		DisplayName:     "MiniMax M4 (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools"},
	},
	{
		// openai/gpt-6.2-astra and openai/gpt-6.2-sol (listed Nov 17 2026,
		// openrouter.ai/api/v1/models): 1.05M ctx, 128K out; Astra $8/$40
		// with cache read $0.40 and write $10, Sol $2/$10 with $0.10 / $2.50.
		// Efforts low..max. The "-pro" and ":batch" siblings stay out.
		ID:              "openai/gpt-6.2-astra",
		Aliases:         []string{"openrouter-gpt-6.2-astra", "openrouter-gpt-6-2-astra", "openai/gpt-6-2-astra"},
		DisplayName:     "GPT-6.2 Astra (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "openai/gpt-6.2-sol",
		Aliases:         []string{"openrouter-gpt-6.2-sol", "openrouter-gpt-6-2-sol", "openai/gpt-6-2-sol"},
		DisplayName:     "GPT-6.2 Sol (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		// google/gemini-helium (listed Dec 18 2026): 1,048,576 ctx, 65,536
		// out, $1.50/$7.50 with cache read $0.075. Reasoning is mandatory.
		ID:              "google/gemini-helium",
		Aliases:         []string{"openrouter-gemini-helium", "google/gemini-4-helium"},
		DisplayName:     "Gemini Helium (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		// google/gemini-4-neon (Nov 18 2026) and google/gemini-4-hydrogen
		// (Nov 12 2026): 1,048,576 ctx; Neon $3/$15 with cache read $0.15,
		// Hydrogen $1.50/$7.50 with $0.075. Reasoning is mandatory on both.
		ID:              "google/gemini-4-neon",
		Aliases:         []string{"openrouter-gemini-4-neon"},
		DisplayName:     "Gemini 4 Neon (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "google/gemini-4-hydrogen",
		Aliases:         []string{"openrouter-gemini-4-hydrogen"},
		DisplayName:     "Gemini 4 Hydrogen (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		// anthropic/claude-fable-5.2 (Nov 9 2026): 1M ctx, 128K out, $8/$40,
		// cache read $0.20. Ahead of the Fable 5.1 and Fable 5 slugs, both
		// prefixes of nothing here but kept newest-first.
		ID:              "anthropic/claude-fable-5.2",
		Aliases:         []string{"openrouter-claude-fable-5.2", "openrouter-claude-fable-5-2", "anthropic/claude-fable-5-2"},
		DisplayName:     "Claude Fable 5.2 (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		// openai/gpt-6.1-terra (Oct 26 2026): 1.05M ctx, 128K out, $1/$5,
		// cache read $0.05, cache write $1.25.
		ID:              "openai/gpt-6.1-terra",
		Aliases:         []string{"openrouter-gpt-6.1-terra", "openrouter-gpt-6-1-terra", "openai/gpt-6-1-terra"},
		DisplayName:     "GPT-6.1 Terra (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		// google/gemini-4-carbon (Nov 10 2026) and google/gemini-4-argon
		// (Oct 13 2026): 1,048,576 ctx, $2/$10, cache read $0.10.
		ID:              "google/gemini-4-carbon",
		Aliases:         []string{"openrouter-gemini-4-carbon"},
		DisplayName:     "Gemini 4 Carbon (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "google/gemini-4-argon",
		Aliases:         []string{"openrouter-gemini-4-argon"},
		DisplayName:     "Gemini 4 Argon (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		// moonshotai/kimi-k3.1-pro (Oct 23 2026): 1,048,576 ctx, $2/$10,
		// cache read $0.20; highspeed is an endpoint tag, not a slug.
		ID:              "moonshotai/kimi-k3.1-pro",
		Aliases:         []string{"openrouter-kimi-k3.1-pro", "openrouter-kimi-k3-1-pro"},
		DisplayName:     "Kimi K3.1 Pro (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1048576,
		MaxOutputTokens: 131072,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		// minimax/minimax-m3.1-flash (Oct 19 2026): 1,048,576 ctx on the
		// listing, MiniMax's 131,072 recommended output.
		ID:              "minimax/minimax-m3.1-flash",
		Aliases:         []string{"openrouter-minimax-m3.1-flash", "openrouter-minimax-m3-1-flash"},
		DisplayName:     "MiniMax M3.1 Flash (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1048576,
		MaxOutputTokens: 131072,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools"},
	},
	{
		// openrouter.ai/openai/gpt-6.1-sol (listed Sep 29 2026: 1.05M ctx,
		// 128K out, $2/$10, cache read $0.10, cache write $2.50). The
		// "-pro" sibling OpenRouter also lists has no platform-API
		// counterpart and stays out, like the 6.0 "-pro" slugs.
		ID:              "openai/gpt-6.1-sol",
		Aliases:         []string{"openrouter-gpt-6.1-sol", "openrouter-gpt-6-1-sol", "openai/gpt-6-1-sol"},
		DisplayName:     "GPT-6.1 Sol (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		// openrouter.ai/openai/gpt-6-astra — served by OpenAI and Azure
		// (US) upstreams, 1.05M context with 128K completions. Listed for
		// the same reason as the Anthropic 5-family below: until the
		// dynamic ListModels catalog loads, an uncataloged slug sizes at
		// the 50K default and compacts constantly.
		ID:              "openai/gpt-6-astra",
		Aliases:         []string{"openrouter-gpt-6-astra", "openrouter-gpt-6"},
		DisplayName:     "GPT-6 Astra (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	// openai/gpt-6-sol and openai/gpt-6-luna (listed Sep 22 2026,
	// openrouter.ai/api/v1/models: 1,050,000 ctx, 128K out, $2/$10 and
	// $0.10/$0.50 — the vendor list price passed through).
	{
		ID:              "openai/gpt-6-sol",
		Aliases:         []string{"openrouter-gpt-6-sol"},
		DisplayName:     "GPT-6 Sol (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "openai/gpt-6-luna",
		Aliases:         []string{"openrouter-gpt-6-luna"},
		DisplayName:     "GPT-6 Luna (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "openai/gpt-4o",
		Aliases:         []string{"openrouter-gpt-4o"},
		DisplayName:     "GPT-4o (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   128000,
		MaxOutputTokens: 16384,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "openai/gpt-4o-mini",
		Aliases:         []string{"openrouter-gpt-4o-mini"},
		DisplayName:     "GPT-4o mini (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   128000,
		MaxOutputTokens: 16384,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	// Anthropic 5-family on OpenRouter (dateless slugs, 1M context). Listed
	// here so context-window sizing is right even before the dynamic
	// ListModels catalog loads — an uncataloged model falls back to the
	// 50K default and compacts constantly.
	{
		// Opus 5.6 and Sonnet 5.6 (both listed Dec 21 2026: 1M ctx, 128K
		// out; Opus $4/$20, Sonnet $2/$10 — the 5.5 prices). Dotted slugs,
		// ahead of the 5.5 and 5 slugs that share their stem.
		ID:              "anthropic/claude-opus-5.6",
		Aliases:         []string{"openrouter-claude-opus-5.6", "openrouter-claude-opus-5-6", "anthropic/claude-opus-5-6"},
		DisplayName:     "Claude Opus 5.6 (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "anthropic/claude-sonnet-5.6",
		Aliases:         []string{"openrouter-claude-sonnet-5.6", "openrouter-claude-sonnet-5-6", "anthropic/claude-sonnet-5-6"},
		DisplayName:     "Claude Sonnet 5.6 (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		// Sonnet 5.5 (listed Sep 28 2026: 1M ctx, 128K out, $2/$10, cache
		// read $0.10) and Haiku 5.5 (Oct 7 2026: 1M/128K, $0.10/$0.50 up
		// to 100K prompt tokens, $0.50/$2.50 above — OpenRouter carries
		// the same tier as a min_prompt_tokens override). Dotted slugs;
		// Sonnet 5.5 precedes the Sonnet 5 slug, which is its prefix.
		ID:              "anthropic/claude-sonnet-5.5",
		Aliases:         []string{"openrouter-claude-sonnet-5.5", "openrouter-claude-sonnet-5-5", "anthropic/claude-sonnet-5-5"},
		DisplayName:     "Claude Sonnet 5.5 (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "anthropic/claude-haiku-5.5",
		Aliases:         []string{"openrouter-claude-haiku-5.5", "openrouter-claude-haiku-5-5", "anthropic/claude-haiku-5-5"},
		DisplayName:     "Claude Haiku 5.5 (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		// OpenRouter spells the 5.5 slug with a dot (anthropic/claude-opus-5.5,
		// listed Sep 22 2026: 1M ctx, 128K out, $4/$20, cache read $0.20).
		// Listed before the Opus 5 slug, which is its prefix.
		ID:              "anthropic/claude-opus-5.5",
		Aliases:         []string{"openrouter-claude-opus-5.5", "openrouter-claude-opus-5-5", "anthropic/claude-opus-5-5"},
		DisplayName:     "Claude Opus 5.5 (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "anthropic/claude-opus-5",
		Aliases:         []string{"openrouter-claude-opus-5"},
		DisplayName:     "Claude Opus 5 (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "anthropic/claude-sonnet-5",
		Aliases:         []string{"openrouter-claude-sonnet-5"},
		DisplayName:     "Claude Sonnet 5 (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		// OpenRouter spells the 5.1 slug with a dot; listed before the
		// Fable 5 slug because "anthropic/claude-fable-5" is its prefix.
		ID:              "anthropic/claude-fable-5.1",
		Aliases:         []string{"openrouter-claude-fable-5.1", "openrouter-claude-fable-5-1", "anthropic/claude-fable-5-1"},
		DisplayName:     "Claude Fable 5.1 (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	{
		ID:              "anthropic/claude-fable-5",
		Aliases:         []string{"openrouter-claude-fable-5"},
		DisplayName:     "Claude Fable 5 (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools", "json_mode"},
	},
	// Removed on Nov 10 2026: anthropic/claude-sonnet-4, anthropic/
	// claude-opus-4 and deepseek/deepseek-r1 — OpenRouter answers 404
	// "no longer available on OpenRouter: no provider serves this model
	// anymore" for all three (only deepseek/deepseek-r1-0528 remains).
	{
		ID:              "meta-llama/llama-4-maverick",
		Aliases:         []string{"openrouter-llama-4-maverick"},
		DisplayName:     "Llama 4 Maverick (OpenRouter)",
		Provider:        ProviderOpenRouter,
		ContextWindow:   1048576,
		MaxOutputTokens: 65536,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"vision", "tools"},
	},

	// ── AWS Bedrock — Anthropic Claude ───────────────────────────────
	// Modelos recentes (3.7, 4.x, 4.5, 4.6) NÃO aceitam invocação on-demand
	// pelo ID base — exigem um inference profile ID ("global.", "us.", "eu.",
	// "apac."). Por isso os IDs primários abaixo já vêm com o prefixo de
	// profile. Os IDs base ficam como aliases para ressolução por prefixo.
	// A listagem dinâmica via `bedrock:ListInferenceProfiles` complementa
	// este catálogo com o que a conta AWS realmente tem acesso.

	// NOTE (capabilities on Bedrock mirrors): fast_mode is a first-party
	// research preview and may not appear on ProviderBedrock entries, or
	// the client would emit a parameter AWS rejects.
	// mid_conversation_system is a different case: it was excluded here as
	// unsupported, and the platform-availability matrix lists the Claude
	// API, Amazon Bedrock and Google Cloud for it — and the same three for
	// the clear_at beta on the same models. It belongs on the mirrors of
	// the models that have it. Per-block prompt caching (cache_control) IS
	// supported for Claude on Bedrock; only the top-level automatic cache
	// parameter is first-party-only, and this client never emits it.
	// task_budget is NOT on any ProviderBedrock entry: the task-budgets
	// page lists the Claude API, Claude Platform on AWS (a separate,
	// Anthropic-operated product), Google Cloud and Microsoft Foundry —
	// Amazon Bedrock is absent, runtime and Mantle alike (platform.claude.
	// com/docs/en/build-with-claude/task-budgets, read Nov 19 2026). The
	// mirrors used to advertise it, so a coder run under a spending
	// ceiling sent output_config.task_budget and the beta flag to an
	// endpoint that does not serve the feature. The Bedrock client still
	// keys on the capability, so the day AWS serves it the change is one
	// word per entry.

	// Mythos 5.2 / 5.1 / 5 on Bedrock (model ids per platform.claude.com/
	// docs/en/models/mythos-5-2/overview and the 5.1 / 5 pages, Nov 19
	// 2026; gated behind Anthropic's verification program). Each takes
	// the routing of its Fable sibling below: 5.2 is bedrock-runtime only
	// on the global. profile, 5.1 and 5 are Mantle-routed dateless ids.
	// Only the Bedrock-prefixed spellings are aliases — a bare
	// "claude-mythos-5-2" on Bedrock is normalized through them. Not
	// verified against a live AWS account. Newest first: "mythos-5" is a
	// prefix of the other two.
	{
		ID:              "global.anthropic.claude-mythos-5-2",
		Aliases:         []string{"bedrock-mythos-5-2", "bedrock-mythos-5.2", "anthropic.claude-mythos-5-2", "us.anthropic.claude-mythos-5-2", "claude-mythos-5-2", "mythos-5-2", "claude-mythos-5.2", "mythos-5.2"},
		DisplayName:     "Claude Mythos 5.2 (Bedrock, 1M ctx)",
		Provider:        ProviderBedrock,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		Capabilities:    []string{"tools", "vision", "json_mode", "adaptive_thinking", "output_effort", "mid_conversation_system"},
	},
	{
		ID:              "anthropic.claude-mythos-5-1",
		Aliases:         []string{"bedrock-mythos-5-1", "global.anthropic.claude-mythos-5-1", "us.anthropic.claude-mythos-5-1", "claude-mythos-5-1", "mythos-5-1", "claude-mythos-5.1", "mythos-5.1"},
		DisplayName:     "Claude Mythos 5.1 (Bedrock, 1M ctx)",
		Provider:        ProviderBedrock,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		Capabilities:    []string{"tools", "vision", "json_mode", "adaptive_thinking", "output_effort", "mid_conversation_system", "bedrock_mantle_only"},
	},
	{
		ID:              "anthropic.claude-mythos-5",
		Aliases:         []string{"bedrock-mythos-5", "global.anthropic.claude-mythos-5", "us.anthropic.claude-mythos-5", "claude-mythos-5", "mythos-5"},
		DisplayName:     "Claude Mythos 5 (Bedrock, 1M ctx)",
		Provider:        ProviderBedrock,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		Capabilities:    []string{"tools", "vision", "json_mode", "adaptive_thinking", "output_effort", "mid_conversation_system", "bedrock_mantle_only"},
	},
	// Fable 5.2 (Nov 9 2026, Bedrock model card anthropic-claude-fable-5-2
	// + AWS ML blog "Introducing Claude Fable 5.2 on AWS"). Unlike Fable 5
	// and 5.1, the card lists bedrock-runtime only (Messages via Invoke,
	// plus Converse) — no Mantle row — so no bedrock_mantle_only here.
	// US Geo and Global cross-region profiles only, no In-Region option,
	// which is why the canonical id is the global. profile (the bare
	// anthropic.claude-fable-5-2 id and the first-party spellings stay as
	// aliases, as on Sonnet 5.5). The account must set the aws_review
	// data-retention mode before invoking. 1M / 128K, $8/$40 with $0.20
	// cache reads on global (US profile +10%), cache TTL 5m and 1h;
	// adaptive thinking always on, temperature 1.0 or unset. task_budget
	// and fast mode are not served on Bedrock. The thinking prefix check
	// applies here too (client.StaleThinking.Heal). MUST precede the
	// Fable 5.1 and Fable 5 entries: "claude-fable-5" is a prefix of this
	// id in the tier-2 alias pass, and both of those are Mantle-routed.
	{
		ID:              "global.anthropic.claude-fable-5-2",
		Aliases:         []string{"bedrock-fable-5-2", "bedrock-fable-5.2", "anthropic.claude-fable-5-2", "us.anthropic.claude-fable-5-2", "claude-fable-5-2", "fable-5-2", "claude-fable-5.2", "fable-5.2"},
		DisplayName:     "Claude Fable 5.2 (Bedrock, 1M ctx)",
		Provider:        ProviderBedrock,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		Capabilities:    []string{"tools", "vision", "json_mode", "adaptive_thinking", "output_effort", "mid_conversation_system"},
	},
	// Fable 5.1 (Sep 1 2026, AWS what's-new 2026/09 + Bedrock model card
	// anthropic-claude-fable-5-1). Same shape as Fable 5: dateless id,
	// us./global. profiles only, 1M / 128K, $10/$50 with $0.25 cache
	// reads, mandatory 30-day (aws_review) data retention — so the same
	// bedrock_mantle_only routing applies (InvokeModel under default
	// retention answers the same ValidationException Fable 5 does; the
	// Mantle→runtime fallback still covers accounts that opted in). MUST
	// precede the Fable 5 entry: "claude-fable-5" is a prefix of
	// "claude-fable-5-1" in the tier-2 alias pass.
	{
		ID:              "anthropic.claude-fable-5-1",
		Aliases:         []string{"bedrock-fable-5-1", "global.anthropic.claude-fable-5-1", "us.anthropic.claude-fable-5-1", "claude-fable-5-1", "fable-5-1", "claude-fable-5.1", "fable-5.1"},
		DisplayName:     "Claude Fable 5.1 (Bedrock, 1M ctx)",
		Provider:        ProviderBedrock,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		Capabilities:    []string{"tools", "vision", "json_mode", "adaptive_thinking", "output_effort", "bedrock_mantle_only", "mid_conversation_system"},
	},
	// Fable 5 (Jun 9 2026). Dateless ID per Anthropic's Bedrock docs —
	// Fable 5, Opus 4.8 and Opus 4.7 have NO ARN-versioned model IDs on
	// Bedrock. Fable 5 is served EXCLUSIVELY by the Claude-in-Amazon-
	// Bedrock Messages endpoint: it requires 30-day data retention, which
	// only that agreement provides — legacy InvokeModel runs under the
	// account's default retention mode and answers 400 ValidationException
	// "data retention mode 'default' is not available for this model",
	// whatever profile prefix (us./global.) the caller uses. The
	// bedrock_mantle_only capability routes it through the Mantle path,
	// same as Sonnet 5.
	{
		ID:              "anthropic.claude-fable-5",
		Aliases:         []string{"bedrock-fable-5", "global.anthropic.claude-fable-5", "us.anthropic.claude-fable-5", "claude-fable-5", "fable-5"},
		DisplayName:     "Claude Fable 5 (Bedrock, 1M ctx)",
		Provider:        ProviderBedrock,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		Capabilities:    []string{"tools", "vision", "json_mode", "adaptive_thinking", "output_effort", "bedrock_mantle_only", "mid_conversation_system"},
	},
	// Opus 5.6 and Sonnet 5.6 (Bedrock Dec 21 2026, model cards
	// model-card-anthropic-claude-opus-5-6 / -sonnet-5-6 + AWS what's-new
	// 2026/12 claude-sonnet-opus-5-6-aws). Both are bedrock-runtime only
	// (Messages via Invoke, Converse) — no Mantle row, so no
	// bedrock_mantle_only, unlike Opus 5.5. No In-Region option and no
	// eu. profile: Opus 5.6 has us. and global., Sonnet 5.6 us., in. and
	// global., which is why the canonical id is the global. profile. 1M /
	// 128K, adaptive thinking always on, effort default medium,
	// tool_choice auto or none only, 512-token cache minimum, TTL 5m and
	// 1h. Opus 5.6 needs the account's 30-day data-retention mode. Not
	// invoked from here: no AWS session on Dec 22 2026. MUST precede the
	// 5.5 and 5 entries that share the "claude-opus-5" / "claude-sonnet-5"
	// stem, both Mantle-routed.
	{
		ID:              "global.anthropic.claude-opus-5-6",
		Aliases:         []string{"bedrock-opus-5-6", "bedrock-opus-5.6", "anthropic.claude-opus-5-6", "us.anthropic.claude-opus-5-6", "claude-opus-5-6", "opus-5-6", "claude-opus-5.6", "opus-5.6"},
		DisplayName:     "Claude Opus 5.6 (Bedrock, 1M ctx)",
		Provider:        ProviderBedrock,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		Capabilities:    []string{"tools", "vision", "json_mode", "adaptive_thinking", "output_effort", "mid_conversation_system"},
	},
	{
		ID:              "global.anthropic.claude-sonnet-5-6",
		Aliases:         []string{"bedrock-sonnet-5-6", "bedrock-sonnet-5.6", "anthropic.claude-sonnet-5-6", "us.anthropic.claude-sonnet-5-6", "in.anthropic.claude-sonnet-5-6", "claude-sonnet-5-6", "sonnet-5-6", "claude-sonnet-5.6", "sonnet-5.6"},
		DisplayName:     "Claude Sonnet 5.6 (Bedrock, 1M ctx)",
		Provider:        ProviderBedrock,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		Capabilities:    []string{"tools", "vision", "json_mode", "adaptive_thinking", "output_effort", "mid_conversation_system"},
	},
	// Sonnet 5.5 (Sep 28 2026) and Haiku 5.5 (Oct 7 2026), Bedrock model
	// cards model-card-anthropic-claude-sonnet-5-5 / -haiku-5-5. Unlike
	// the rest of the 5 line these are NOT Mantle-only: bedrock-runtime
	// serves them through Messages, Converse and InvokeModel, while the
	// Mantle endpoint lists only us-gov-west-1 — so no bedrock_mantle_only
	// here. Neither has an In-Region option on bedrock-runtime, which is
	// why the canonical id is the global. profile (the bare
	// anthropic.claude-*-5-5 id and the first-party spelling stay as
	// aliases; normalizeBedrockModelID upgrades them to the profile).
	// Profiles: Sonnet 5.5 global./us./eu. (no au./jp.); Haiku 5.5
	// global./us./eu./au./jp. 1M / 128K, 512-token cache minimum,
	// adaptive thinking, mid-conversation system messages on Bedrock.
	// Per-message effort (mid-conversation-output-config) is NOT served
	// for them on Bedrock — this client does not send it. Both listed
	// before Opus 5.5 / Sonnet 5: "claude-sonnet-5" and "sonnet-5" are
	// prefixes of the Sonnet 5.5 spellings, and the Sonnet 5 entry is
	// bedrock_mantle_only, which used to route Sonnet 5.5 to Mantle.
	{
		ID:              "global.anthropic.claude-sonnet-5-5",
		Aliases:         []string{"bedrock-sonnet-5-5", "bedrock-sonnet-5.5", "anthropic.claude-sonnet-5-5", "us.anthropic.claude-sonnet-5-5", "eu.anthropic.claude-sonnet-5-5", "claude-sonnet-5-5", "sonnet-5-5", "claude-sonnet-5.5", "sonnet-5.5"},
		DisplayName:     "Claude Sonnet 5.5 (Bedrock, 1M ctx)",
		Provider:        ProviderBedrock,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		Capabilities:    []string{"tools", "vision", "json_mode", "adaptive_thinking", "output_effort", "mid_conversation_system"},
	},
	{
		ID:              "global.anthropic.claude-haiku-5-5",
		Aliases:         []string{"bedrock-haiku-5-5", "bedrock-haiku-5.5", "anthropic.claude-haiku-5-5", "us.anthropic.claude-haiku-5-5", "eu.anthropic.claude-haiku-5-5", "au.anthropic.claude-haiku-5-5", "jp.anthropic.claude-haiku-5-5", "claude-haiku-5-5", "haiku-5-5", "claude-haiku-5.5", "haiku-5.5"},
		DisplayName:     "Claude Haiku 5.5 (Bedrock, 1M ctx)",
		Provider:        ProviderBedrock,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		Capabilities:    []string{"tools", "vision", "json_mode", "adaptive_thinking", "output_effort", "mid_conversation_system"},
	},
	// Opus 5.5 (GA on Bedrock Sep 22 2026, model card
	// model-card-anthropic-claude-opus-5-5): dateless id with the us./eu./
	// au./global. inference profiles, served through the Messages
	// endpoint like Opus 5 (bedrock_mantle_only; the InvokeModel fallback
	// still covers it). Listed before Opus 5, whose id is its prefix.
	{
		ID:              "anthropic.claude-opus-5-5",
		Aliases:         []string{"bedrock-opus-5-5", "bedrock-opus-5.5", "global.anthropic.claude-opus-5-5", "us.anthropic.claude-opus-5-5", "eu.anthropic.claude-opus-5-5", "au.anthropic.claude-opus-5-5", "claude-opus-5-5", "opus-5-5", "claude-opus-5.5", "opus-5.5"},
		DisplayName:     "Claude Opus 5.5 (Bedrock, 1M ctx)",
		Provider:        ProviderBedrock,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		Capabilities:    []string{"tools", "vision", "json_mode", "adaptive_thinking", "output_effort", "bedrock_mantle_only", "mid_conversation_system"},
	},
	// Opus 5 (Jul 2026). Like Sonnet 5 and Fable 5, served through the
	// Claude-in-Amazon-Bedrock Messages endpoint (the models overview lists
	// the Bedrock id anthropic.claude-opus-5 with the Messages-API Bedrock
	// endpoint footnote) — bedrock_mantle_only routes it down the Mantle
	// path instead of InvokeModel.
	{
		ID:              "anthropic.claude-opus-5",
		Aliases:         []string{"bedrock-opus-5", "global.anthropic.claude-opus-5", "us.anthropic.claude-opus-5", "eu.anthropic.claude-opus-5", "au.anthropic.claude-opus-5", "claude-opus-5", "opus-5"},
		DisplayName:     "Claude Opus 5 (Bedrock, 1M ctx)",
		Provider:        ProviderBedrock,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		Capabilities:    []string{"tools", "vision", "json_mode", "adaptive_thinking", "output_effort", "bedrock_mantle_only", "mid_conversation_system"},
	},
	// Sonnet 5 (Jun 2026). Served EXCLUSIVELY by the Claude-in-Amazon-
	// Bedrock Messages endpoint (bedrock-mantle.{region}.api.aws) — it has
	// no InvokeModel surface. The bedrock_mantle_only capability tells the
	// Bedrock client to route the request through the Mantle path; sending
	// this id to InvokeModel would return a ValidationException.
	{
		ID:              "anthropic.claude-sonnet-5",
		Aliases:         []string{"bedrock-sonnet-5", "global.anthropic.claude-sonnet-5", "us.anthropic.claude-sonnet-5", "eu.anthropic.claude-sonnet-5", "au.anthropic.claude-sonnet-5", "claude-sonnet-5", "sonnet-5"},
		DisplayName:     "Claude Sonnet 5 (Bedrock, 1M ctx)",
		Provider:        ProviderBedrock,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		// No task_budget: Sonnet 5 is "Not supported" in the task-budgets
		// feature table (same correction as the CLAUDEAI entry).
		Capabilities: []string{"tools", "vision", "json_mode", "adaptive_thinking", "output_effort", "bedrock_mantle_only"},
	},
	// Claude 4.8 (May 28 2026). Opus 4.8 = 1M / 128K per Anthropic.
	// Canonical id is the global. inference profile: the bare dateless id
	// has no on-demand surface — InvokeModel answers ValidationException
	// "retry with the ID or ARN of an inference profile", same pattern as
	// Opus 4.6. The previously-shipped dated profile IDs (…-20260528-v1:0)
	// never existed on AWS; they stay as aliases so pinned configs keep
	// resolving.
	{
		ID: "global.anthropic.claude-opus-4-8",
		Aliases: []string{
			"bedrock-opus-4-8", "anthropic.claude-opus-4-8",
			"global.anthropic.claude-opus-4-8-20260528-v1:0",
			"anthropic.claude-opus-4-8-20260528-v1:0", "claude-opus-4-8",
		},
		DisplayName:     "Claude Opus 4.8 (Bedrock, global, 1M ctx)",
		Provider:        ProviderBedrock,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		Capabilities: []string{
			"tools", "vision", "json_mode",
			"adaptive_thinking", "output_effort", "low_cache_minimum",
			"mid_conversation_system",
		},
	},

	// Claude 4.7: Opus only — there is no Sonnet 4.7 on Bedrock (absent
	// from the model-cards index and from Anthropic's pricing table); the
	// forward-projected placeholder was dropped. Opus 4.7 = 1M / 128K
	// per Anthropic (dateless id, same rule as 4.8).
	{
		ID: "global.anthropic.claude-opus-4-7",
		Aliases: []string{
			"bedrock-opus-4-7", "anthropic.claude-opus-4-7",
			"global.anthropic.claude-opus-4-7-20260401-v1:0",
			"anthropic.claude-opus-4-7-20260401-v1:0", "claude-opus-4-7",
		},
		DisplayName:     "Claude Opus 4.7 (Bedrock, global, 1M ctx)",
		Provider:        ProviderBedrock,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		Capabilities:    []string{"tools", "vision", "json_mode", "adaptive_thinking", "output_effort"},
	},

	// Claude 4.6 (abr 2026). Bedrock specs follow the AWS model cards:
	// Sonnet 4.6 = 1M / 64K ON BEDROCK (the first-party API raised it to
	// 128K in Mar 2026 but the Bedrock card still lists 64K — do not
	// mirror the CLAUDEAI value here), Opus 4.6 = 1M / 128K. Real Bedrock IDs
	// per the docs: anthropic.claude-sonnet-4-6 and
	// anthropic.claude-opus-4-6-v1 behind a global. inference profile.
	// The previously-shipped dated IDs (…-20260115-v1:0) never existed on
	// AWS; kept as aliases for pinned configs.
	{
		ID: "global.anthropic.claude-sonnet-4-6",
		Aliases: []string{
			"bedrock-sonnet-4-6", "anthropic.claude-sonnet-4-6",
			"global.anthropic.claude-sonnet-4-6-20260115-v1:0",
			"anthropic.claude-sonnet-4-6-20260115-v1:0", "claude-sonnet-4-6",
		},
		DisplayName:     "Claude Sonnet 4.6 (Bedrock, global, 1M ctx)",
		Provider:        ProviderBedrock,
		ContextWindow:   1000000,
		MaxOutputTokens: 64000,
		PreferredAPI:    APIAnthropicMessages,
		Capabilities:    []string{"tools", "vision", "json_mode", "extended_thinking"},
	},
	{
		ID: "global.anthropic.claude-opus-4-6-v1",
		Aliases: []string{
			"bedrock-opus-4-6", "anthropic.claude-opus-4-6-v1",
			"global.anthropic.claude-opus-4-6-20260115-v1:0",
			"anthropic.claude-opus-4-6-20260115-v1:0", "claude-opus-4-6",
		},
		DisplayName:     "Claude Opus 4.6 (Bedrock, global, 1M ctx)",
		Provider:        ProviderBedrock,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIAnthropicMessages,
		Capabilities:    []string{"tools", "vision", "json_mode", "extended_thinking"},
	},
	{
		ID:              "global.anthropic.claude-haiku-4-5-20251001-v1:0",
		Aliases:         []string{"bedrock-haiku-4-5", "anthropic.claude-haiku-4-5-20251001-v1:0", "claude-haiku-4-5"},
		DisplayName:     "Claude Haiku 4.5 (Bedrock, global)",
		Provider:        ProviderBedrock,
		ContextWindow:   200000,
		MaxOutputTokens: 64000,
		PreferredAPI:    APIAnthropicMessages,
		Capabilities:    []string{"tools", "vision", "json_mode"},
	},

	// Claude 4.5
	{
		ID:              "global.anthropic.claude-sonnet-4-5-20250929-v1:0",
		Aliases:         []string{"bedrock-sonnet-4-5", "anthropic.claude-sonnet-4-5-20250929-v1:0", "claude-sonnet-4-5"},
		DisplayName:     "Claude Sonnet 4.5 (Bedrock, global)",
		Provider:        ProviderBedrock,
		ContextWindow:   200000,
		MaxOutputTokens: 64000,
		PreferredAPI:    APIAnthropicMessages,
		Capabilities:    []string{"tools", "vision", "json_mode", "extended_thinking"},
	},
	{
		ID:              "us.anthropic.claude-sonnet-4-5-20250929-v1:0",
		Aliases:         []string{"bedrock-sonnet-4-5-us"},
		DisplayName:     "Claude Sonnet 4.5 (Bedrock, us)",
		Provider:        ProviderBedrock,
		ContextWindow:   200000,
		MaxOutputTokens: 64000,
		PreferredAPI:    APIAnthropicMessages,
		Capabilities:    []string{"tools", "vision", "json_mode", "extended_thinking"},
	},
	{
		// Opus 4.5 snapshot date is 20251101 (Bedrock model card and the
		// Anthropic overview). The previously shipped 20251001 spelling
		// never existed on AWS; it stays as an alias for pinned configs.
		ID:              "global.anthropic.claude-opus-4-5-20251101-v1:0",
		Aliases:         []string{"bedrock-opus-4-5", "anthropic.claude-opus-4-5-20251101-v1:0", "global.anthropic.claude-opus-4-5-20251001-v1:0", "anthropic.claude-opus-4-5-20251001-v1:0", "claude-opus-4-5"},
		DisplayName:     "Claude Opus 4.5 (Bedrock, global)",
		Provider:        ProviderBedrock,
		ContextWindow:   200000,
		MaxOutputTokens: 64000,
		PreferredAPI:    APIAnthropicMessages,
		Capabilities:    []string{"tools", "vision", "json_mode", "extended_thinking"},
	},

	// Claude 4.1. Opus 4.1 has NO global profile on AWS — us. remains the
	// broadest invokable spelling for it.
	// Bedrock lifecycle (docs.aws.amazon.com/bedrock/latest/userguide/
	// model-lifecycle-legacy.html, Nov 10 2026): Opus 4.1 is in extended
	// access with EOL Jan 8 2027 — still invokable, so it stays. Sonnet 4
	// reached EOL on Oct 14 2026 (its global./us./eu. entries were removed
	// on Nov 10 2026) and Opus 4 was retired earlier. Sonnet 4.5 is Legacy
	// since Oct 8 2026 with EOL Apr 8 2027.
	{
		ID:              "us.anthropic.claude-opus-4-1-20250805-v1:0",
		Aliases:         []string{"bedrock-opus-4-1", "anthropic.claude-opus-4-1-20250805-v1:0", "claude-opus-4-1"},
		DisplayName:     "Claude Opus 4.1 (Bedrock, us)",
		Provider:        ProviderBedrock,
		ContextWindow:   200000,
		MaxOutputTokens: 32000,
		PreferredAPI:    APIAnthropicMessages,
		Capabilities:    []string{"tools", "vision", "json_mode", "extended_thinking"},
	},

	// Claude 3.x on Bedrock — all gone (model-cards index + lifecycle
	// table, Sep 2 2026): Sonnet 3.7 and Opus 3 retired, Haiku 3.5 past
	// its Jun 19 2026 EOL, Sonnet 3.5 v1/v2 off the cards (only a
	// "public extended access" pricing row remains), Haiku 3 EOL Sep 10
	// 2026. Their entries were removed; a stray 3.x id now falls back to
	// bedrockFallbackMaxTokens (64K for anthropic ids), which AWS rejects
	// with a clear ValidationException instead of silently sizing wrong.

	// ── AWS Bedrock — OpenAI GPT-OSS (open-weights) ──────────────────
	// Modelos OpenAI open-weights hospedados no Bedrock. Usam schema
	// OpenAI Chat Completions (distinto do Anthropic Messages).
	// O ChatCLI auto-detecta pelo prefixo "openai." do model id, ou
	// força via BEDROCK_PROVIDER=openai.
	{
		ID:              "openai.gpt-oss-120b-1:0",
		Aliases:         []string{"bedrock-gpt-oss-120b", "gpt-oss-120b"},
		DisplayName:     "GPT-OSS 120B (Bedrock)",
		Provider:        ProviderBedrock,
		ContextWindow:   128000,
		MaxOutputTokens: 16384,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "json_mode"},
	},
	{
		ID:              "openai.gpt-oss-20b-1:0",
		Aliases:         []string{"bedrock-gpt-oss-20b", "gpt-oss-20b"},
		DisplayName:     "GPT-OSS 20B (Bedrock)",
		Provider:        ProviderBedrock,
		ContextWindow:   128000,
		MaxOutputTokens: 16384,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "json_mode"},
	},

	// ── AWS Bedrock — OpenAI GPT-6 (frontier, Sep 2026) ──────────────
	// ⚠️ Added AHEAD of AWS documentation: at the time of writing the
	// "models at a glance" index still stops at the 5.6 line, so there is
	// no Bedrock model card for Astra to cite. The ID comes from OpenAI's
	// own shipping client — codex-rs/model-provider-info pins
	// AMAZON_BEDROCK_GPT_6_ASTRA_MODEL_ID = "openai.gpt-6-astra" and the
	// Codex Bedrock catalog lists it beside the three 5.6 tiers — and the
	// launch coverage put Bedrock in the rollout. Same shape as its
	// siblings below: inference-profile IDs and bedrock_converse_only, so
	// resolveFamily does not send the "openai." prefix down the gpt-oss
	// InvokeModel path. NOT verified against a live AWS account; if the
	// card lands with a different profile set, fix the aliases here.
	//
	// Note Codex sizes these at a 272,000-token window on Bedrock rather
	// than the platform API's 1.05M. That is its own client-side choice
	// (it matches OpenAI's short-context pricing tier, not an AWS limit),
	// so this entry keeps the family convention the 5.6 rows established.
	{
		// GPT-6.2 Astra and Sol (GA on Bedrock Nov 17 2026, model-card-openai-
		// gpt-6-2-astra / -sol + aws.amazon.com/about-aws/whats-new/2026/11/
		// openai-gpt-6-2-astra-sol-amazon-bedrock): same shape as the 6.1
		// pair — bedrock-runtime only through the us./global. profiles, the
		// bare openai.gpt-6.2-* id being the Mantle in-region form in
		// us-east-1. 1,050,000 context, 128,000 max output. Global profile:
		// Astra $8/$40 with cache write $10 and read $0.40, Sol $2/$10 with
		// $2.50 / $0.10 (US profile +10%), 2x/1.5x above 272K input. Converse
		// takes text and image blocks only (document blocks and images in a
		// toolResult are a ValidationException). Not verified against a live
		// AWS account.
		ID:              "global.openai.gpt-6.2-astra",
		Aliases:         []string{"bedrock-gpt-6.2-astra", "bedrock-gpt-6-2-astra", "openai.gpt-6.2-astra", "us.openai.gpt-6.2-astra"},
		DisplayName:     "GPT-6.2 Astra (Bedrock, global)",
		Provider:        ProviderBedrock,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "json_mode", "bedrock_converse_only"},
	},
	{
		ID:              "global.openai.gpt-6.2-sol",
		Aliases:         []string{"bedrock-gpt-6.2-sol", "bedrock-gpt-6-2-sol", "openai.gpt-6.2-sol", "us.openai.gpt-6.2-sol"},
		DisplayName:     "GPT-6.2 Sol (Bedrock, global)",
		Provider:        ProviderBedrock,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "json_mode", "bedrock_converse_only"},
	},
	{
		// GPT-6.1 Terra (Oct 26 2026, model-card-openai-gpt-6-1-terra):
		// same shape as 6.1 Sol — runtime through the us./global. profiles
		// only, the bare openai.gpt-6.1-terra id is the Mantle in-region
		// form. 1,050,000 context, 128,000 max output; $1/$5 with cache
		// write $1.25 and read $0.05 on global (US profile +10%), 2x/1.5x
		// above 272K input. Converse takes text and image blocks only.
		ID:              "global.openai.gpt-6.1-terra",
		Aliases:         []string{"bedrock-gpt-6.1-terra", "bedrock-gpt-6-1-terra", "openai.gpt-6.1-terra", "us.openai.gpt-6.1-terra"},
		DisplayName:     "GPT-6.1 Terra (Bedrock, global)",
		Provider:        ProviderBedrock,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "json_mode", "bedrock_converse_only"},
	},
	{
		// GPT-6.1 Sol (Sep 29 2026) is the first GPT-6.x with a published
		// Bedrock card (model-card-openai-gpt-6-1-sol): runtime only through
		// the us./global. profiles (Responses, Chat Completions, Converse,
		// InvokeModel — no Messages); the bare openai.gpt-6.1-sol id is the
		// Mantle in-region form in us-east-1. 1M context, 131,072 max
		// output; $2/$10 with cache write $2.50 and read $0.10 on global
		// (US profile +10%), 2x/1.5x above 272K input. Listed first: no
		// shared prefix with the 6.0 ids, but it keeps the family
		// newest-first.
		ID:              "global.openai.gpt-6.1-sol",
		Aliases:         []string{"bedrock-gpt-6.1-sol", "bedrock-gpt-6-1-sol", "openai.gpt-6.1-sol", "us.openai.gpt-6.1-sol"},
		DisplayName:     "GPT-6.1 Sol (Bedrock, global)",
		Provider:        ProviderBedrock,
		ContextWindow:   1050000,
		MaxOutputTokens: 131072,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "json_mode", "bedrock_converse_only"},
	},
	{
		ID:              "global.openai.gpt-6-astra",
		Aliases:         []string{"bedrock-gpt-6-astra", "openai.gpt-6-astra", "us.openai.gpt-6-astra"},
		DisplayName:     "GPT-6 Astra (Bedrock, global)",
		Provider:        ProviderBedrock,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "json_mode", "bedrock_converse_only"},
	},
	// GPT-6 Sol and Luna on Bedrock (GA Sep 22 2026, aws.amazon.com/
	// about-aws/whats-new/2026/09/openai-gpt-6-sol-luna-on-amazon-bedrock).
	// Ids from the Codex source (codex-rs model-provider-info:
	// AMAZON_BEDROCK_GPT_6_SOL_MODEL_ID = "openai.gpt-6-sol", ..._LUNA_...
	// = "openai.gpt-6-luna") behind the same global. profile as Astra;
	// Converse-only like the rest of the OpenAI block.
	{
		ID:              "global.openai.gpt-6-sol",
		Aliases:         []string{"bedrock-gpt-6-sol", "openai.gpt-6-sol", "us.openai.gpt-6-sol"},
		DisplayName:     "GPT-6 Sol (Bedrock, global)",
		Provider:        ProviderBedrock,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "json_mode", "bedrock_converse_only"},
	},
	{
		ID:              "global.openai.gpt-6-luna",
		Aliases:         []string{"bedrock-gpt-6-luna", "openai.gpt-6-luna", "us.openai.gpt-6-luna"},
		DisplayName:     "GPT-6 Luna (Bedrock, global)",
		Provider:        ProviderBedrock,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "json_mode", "bedrock_converse_only"},
	},

	// ── AWS Bedrock — OpenAI GPT-5.6 (frontier, Jul 13 2026) ──────────
	// Sol/Terra/Luna on Bedrock (model cards openai-gpt-5-6-*) speak
	// Converse, Responses and Chat Completions but NOT InvokeModel, and
	// are served only through inference profiles (Sol: us./global.;
	// Terra/Luna: us./in./global.). The "openai." vendor prefix would
	// normally send them down the gpt-oss InvokeModel path, so these
	// entries carry bedrock_converse_only, which resolveFamily honors
	// ahead of the vendor sniff. 1,050,000 context / 128K output as on
	// the platform API (AWS lists "1M" and no output cap); prices per
	// card: Sol $4/$20, Terra $2/$12, Luna $0.20/$1.20 (global, ≤272K).
	{
		ID:              "global.openai.gpt-5.6-sol",
		Aliases:         []string{"bedrock-gpt-5.6-sol", "openai.gpt-5.6-sol", "us.openai.gpt-5.6-sol"},
		DisplayName:     "GPT-5.6 Sol (Bedrock, global)",
		Provider:        ProviderBedrock,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "json_mode", "bedrock_converse_only"},
	},
	{
		ID:              "global.openai.gpt-5.6-terra",
		Aliases:         []string{"bedrock-gpt-5.6-terra", "openai.gpt-5.6-terra", "us.openai.gpt-5.6-terra", "in.openai.gpt-5.6-terra"},
		DisplayName:     "GPT-5.6 Terra (Bedrock, global)",
		Provider:        ProviderBedrock,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "json_mode", "bedrock_converse_only"},
	},
	{
		ID:              "global.openai.gpt-5.6-luna",
		Aliases:         []string{"bedrock-gpt-5.6-luna", "openai.gpt-5.6-luna", "us.openai.gpt-5.6-luna", "in.openai.gpt-5.6-luna"},
		DisplayName:     "GPT-5.6 Luna (Bedrock, global)",
		Provider:        ProviderBedrock,
		ContextWindow:   1050000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "json_mode", "bedrock_converse_only"},
	},

	// ── AWS Bedrock — Amazon Nova ────────────────────────────────────
	// Família nativa da AWS, roteada pela Converse API (que normaliza no
	// shape chat-completions). Os IDs primários usam o prefixo de
	// inference profile "us." (exigido para invocação on-demand na
	// maioria das regiões); os IDs base ficam como aliases. Sem estas
	// entradas as janelas de 300K/1M caíam no fallback genérico do
	// provider e a compactação disparava cedo demais. MaxOutputTokens
	// segue o teto documentado de 5K da família; BEDROCK_MAX_TOKENS
	// cobre deployments que exponham mais.
	{
		ID:              "us.amazon.nova-micro-v1:0",
		Aliases:         []string{"bedrock-nova-micro", "amazon.nova-micro-v1:0", "nova-micro"},
		DisplayName:     "Amazon Nova Micro (Bedrock)",
		Provider:        ProviderBedrock,
		ContextWindow:   128000,
		MaxOutputTokens: 5120,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "json_mode"},
	},
	{
		ID:              "us.amazon.nova-lite-v1:0",
		Aliases:         []string{"bedrock-nova-lite", "amazon.nova-lite-v1:0", "nova-lite"},
		DisplayName:     "Amazon Nova Lite (Bedrock)",
		Provider:        ProviderBedrock,
		ContextWindow:   300000,
		MaxOutputTokens: 5120,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "json_mode"},
	},
	{
		ID:              "us.amazon.nova-pro-v1:0",
		Aliases:         []string{"bedrock-nova-pro", "amazon.nova-pro-v1:0", "nova-pro"},
		DisplayName:     "Amazon Nova Pro (Bedrock)",
		Provider:        ProviderBedrock,
		ContextWindow:   300000,
		MaxOutputTokens: 5120,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "json_mode"},
	},
	// Nova Premier (us.amazon.nova-premier-v1:0) is Legacy since Mar 13
	// 2026 with EOL Sep 14 2026 — removed. Its successor on Bedrock is
	// Nova 2 Lite (model card amazon-nova-2-lite, Dec 2025): 1M context,
	// 64K max output, Converse + InvokeModel, served ONLY through
	// inference profiles (us./eu./jp./global. — no bare in-region id), so
	// the canonical spelling carries the global. prefix. Nova 2 Pro/Omni
	// are not on Bedrock (Nova Forge preview only) and stay out.
	{
		ID:              "global.amazon.nova-2-lite-v1:0",
		Aliases:         []string{"bedrock-nova-2-lite", "amazon.nova-2-lite-v1:0", "us.amazon.nova-2-lite-v1:0", "eu.amazon.nova-2-lite-v1:0", "jp.amazon.nova-2-lite-v1:0", "nova-2-lite"},
		DisplayName:     "Amazon Nova 2 Lite (Bedrock, global, 1M ctx)",
		Provider:        ProviderBedrock,
		ContextWindow:   1000000,
		MaxOutputTokens: 65536,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "json_mode"},
	},

	// ── AWS Bedrock — xAI Grok ────────────────────────────────────────
	// Grok 4.6 landed on Bedrock on Aug 18 2026 (model card xai-grok-4-6):
	// Converse + InvokeModel + Responses, served only through us./global.
	// inference profiles. The "xai." vendor is not a Converse-only
	// vendor string, but resolveFamily already routes every non-Anthropic,
	// non-OpenAI id through Converse, which is the surface AWS documents
	// for it. 500K context; xAI publishes no output cap, so the 16K
	// convention from the ProviderXAI block applies.
	{
		// Grok 4.7 (Bedrock Sep 28 2026, model card xai-grok-4-7): same
		// shape as 4.6 — us./global. profiles, Converse/InvokeModel/
		// Responses, 500K context, reasoning effort low..xhigh; $2/$6 with
		// $0.50 cache reads on global (geo +10%). Listed first so the
		// family stays newest-first.
		ID:              "global.xai.grok-4.7",
		Aliases:         []string{"bedrock-grok-4.7", "xai.grok-4.7", "us.xai.grok-4.7", "bedrock-grok-4-7"},
		DisplayName:     "Grok 4.7 (Bedrock, global)",
		Provider:        ProviderBedrock,
		ContextWindow:   500000,
		MaxOutputTokens: 16384,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "json_mode"},
	},
	{
		ID:              "global.xai.grok-4.6",
		Aliases:         []string{"bedrock-grok-4.6", "xai.grok-4.6", "us.xai.grok-4.6", "bedrock-grok-4-6"},
		DisplayName:     "Grok 4.6 (Bedrock, global)",
		Provider:        ProviderBedrock,
		ContextWindow:   500000,
		MaxOutputTokens: 16384,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "json_mode"},
	},

	// ── AWS Bedrock — Moonshot Kimi / Z.AI GLM ───────────────────────
	// Kimi K3 (Sep 18 2026, model card moonshot-ai-kimi-k3) and GLM-5.3
	// (Oct 5 2026, model card zai-glm-5-3): cross-region profiles only
	// (us./global., plus in. for Kimi since Oct 6), no in-region access.
	// Both go down the generic Converse path like the xAI ids. Kimi K3 on
	// Converse fails a multi-turn request that replays earlier reasoning
	// blocks (InternalServerException); this client never replays them,
	// so Converse is safe here. Kimi K3: 1M context, image input (no video
	// on Bedrock), $3/$15 with $0.30 cache reads on global (US/India
	// +10%). GLM-5.3: 1M / 128K, text only; the card publishes no price,
	// so llm/pricing falls back to Z.AI's list rate. Both launched under
	// AWS's post-Sep-7 lifecycle policy, which allows a 45-day legacy
	// notice — re-check the lifecycle page on each refresh.
	{
		// Kimi K3.1 Pro - Highspeed (Nov 4 2026, model card
		// moonshot-ai-kimi-k3-1-highspeed): Bedrock serves only the
		// highspeed variant, under the id "moonshotai.kimi-k3.1" —
		// us./in./global. profiles, no in-region access. 1M context (the
		// card states no output cap; the K3 family's 131,072 is used).
		// $4/$20 with $0.20 cache reads and $5 cache writes on global
		// (US/India +10%). Images in, no video; Converse rejects PDF/HTML
		// documents and, like K3, fails when earlier reasoning blocks are
		// replayed — this client never replays them on Converse. MUST
		// precede Kimi K3: "moonshotai.kimi-k3" is a prefix of this id.
		ID:              "global.moonshotai.kimi-k3.1",
		Aliases:         []string{"bedrock-kimi-k3.1", "bedrock-kimi-k3-1", "moonshotai.kimi-k3.1", "us.moonshotai.kimi-k3.1", "in.moonshotai.kimi-k3.1"},
		DisplayName:     "Kimi K3.1 Pro Highspeed (Bedrock, global)",
		Provider:        ProviderBedrock,
		ContextWindow:   1048576,
		MaxOutputTokens: 131072,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "json_mode"},
	},
	{
		ID:              "global.moonshotai.kimi-k3",
		Aliases:         []string{"bedrock-kimi-k3", "moonshotai.kimi-k3", "us.moonshotai.kimi-k3", "in.moonshotai.kimi-k3"},
		DisplayName:     "Kimi K3 (Bedrock, global)",
		Provider:        ProviderBedrock,
		ContextWindow:   1048576,
		MaxOutputTokens: 131072,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "vision", "json_mode"},
	},
	{
		ID:              "global.zai.glm-5.3",
		Aliases:         []string{"bedrock-glm-5.3", "bedrock-glm-5-3", "zai.glm-5.3", "us.zai.glm-5.3"},
		DisplayName:     "GLM-5.3 (Bedrock, global)",
		Provider:        ProviderBedrock,
		ContextWindow:   1000000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools", "json_mode"},
	},

	// ── StackSpot AI ─────────────────────────────────────────────────
	{
		// StackSpot's agent chat API does not accept max_tokens — the
		// platform decides output limits server-side based on the agent's
		// underlying foundation model. These values therefore only drive
		// client-side bookkeeping (compaction budget, ctx% footer,
		// /metrics); without this entry both fell back to the generic
		// 50K default, which made history compaction fire far too early.
		ID:              "StackSpotAI",
		Aliases:         []string{"stackspot"},
		DisplayName:     "StackSpot AI",
		Provider:        ProviderStackSpot,
		ContextWindow:   128000,
		MaxOutputTokens: 128000,
		PreferredAPI:    APIChatCompletions,
		Capabilities:    []string{"tools"},
		// The agent runs on whatever model it was created with, so
		// whether it sees is asked (the vision probe), not assumed.
		CapabilitiesUnknown: true,
	},
}

// Resolve procura metadados por provedor e string de modelo (case-insensitive),
// aceitando match exato, por prefixo ou por aliases.
func Resolve(provider, model string) (ModelMeta, bool) {
	if model == "" {
		return ModelMeta{}, false
	}
	mu.RLock()
	defer mu.RUnlock()
	m := strings.ToLower(model)
	p := strings.ToUpper(provider)

	// 1) match por provedor + id exato (normalizado)
	for _, meta := range registry {
		if meta.Provider != "" && meta.Provider != p {
			continue
		}
		if strings.EqualFold(meta.ID, model) {
			return meta, true
		}
	}

	// 2a) match por provedor + alias EXATO. Roda antes do passe frouxo
	// para que um apelido curto de uma entrada anterior ("fable" na
	// Fable 5.1, que precisa vir antes da Fable 5) nunca engula, por
	// Contains, o apelido exato de outra entrada ("fable-5").
	for _, meta := range registry {
		if meta.Provider != "" && meta.Provider != p {
			continue
		}
		for _, alias := range meta.Aliases {
			if m == strings.ToLower(alias) {
				return meta, true
			}
		}
	}

	// 2b) match por provedor + id ou alias contido no id pedido. O nome
	// MAIS LONGO vence — é o mais específico: "claude-fable-5-1-20260901"
	// contém o atalho "fable" (da Fable mais nova) e também
	// "claude-fable-5-1", e é este que diz de qual modelo se trata. No
	// empate vale a ordem do registro (mais novo primeiro), como antes.
	var best ModelMeta
	bestLen := 0
	for _, meta := range registry {
		if meta.Provider != "" && meta.Provider != p {
			continue
		}
		for _, name := range append([]string{meta.ID}, meta.Aliases...) {
			if len(name) > bestLen && containsName(m, strings.ToLower(name)) {
				best, bestLen = meta, len(name)
			}
		}
	}
	if bestLen > 0 {
		return best, true
	}

	// 3) match por provedor + prefixo do ID
	for _, meta := range registry {
		if meta.Provider != "" && meta.Provider != p {
			continue
		}
		if strings.HasPrefix(m, strings.ToLower(meta.ID)) {
			return meta, true
		}
	}

	return ModelMeta{}, false
}

// containsName reports whether the requested id m contains the catalog
// name (an id or alias, both lowercase) as a whole number: a name that ends
// in a digit does not match where another digit follows it.
// "claude-fable-5-20260101" is Fable 5 with a date stamp, not
// "claude-fable-5-2" followed by "0260101".
func containsName(m, name string) bool {
	if name == "" {
		return false
	}
	endsInDigit := isDigit(name[len(name)-1])
	for from := 0; ; {
		i := strings.Index(m[from:], name)
		if i < 0 {
			return false
		}
		end := from + i + len(name)
		if !endsInDigit || end == len(m) || !isDigit(m[end]) {
			return true
		}
		from += i + 1
	}
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// GetMaxTokens sugere maxTokens com prioridade:
// 1) override > 0
// 2) registry.MaxOutputTokens (se disponível)
// 3) fallback conservador por provedor/modelo
func GetMaxTokens(provider, model string, override int) int {
	if override > 0 {
		return override
	}
	if meta, ok := Resolve(provider, model); ok && meta.MaxOutputTokens > 0 {
		return meta.MaxOutputTokens
	}

	// Fallbacks por provedor para modelos que NÃO estão no registry. Os
	// valores foram revistos contra a documentação oficial de cada
	// provedor (Apr 2026). O critério é "menor MaxOutput observado entre
	// os modelos atuais do provedor" — alto o suficiente para não
	// estrangular saídas legítimas, baixo o suficiente para um modelo
	// desconhecido não estourar limites do servidor. Cada regra vive no
	// descritor do provedor (providers.go).
	if d, ok := LookupProvider(provider); ok {
		return d.maxTokensFor(model)
	}
	return defaultFallbackTokens
}

// bedrockFallbackMaxTokens escolhe o teto de saída para um modelo Bedrock
// que NÃO está no registry (application inference profiles com ARN opaco,
// marketplace, lançamento recém-anunciado). Converse/InvokeModel rejeitam
// maxTokens acima do cap real do modelo com ValidationException dura, então
// cada sniff de família assume o MENOR teto entre os modelos atuais daquela
// família; o default genérico cobre as famílias modernas (Llama, Mistral,
// Qwen — todas ≥8K) e as famílias com cap real menor (Nova, Titan, Cohere
// Command, AI21 Jamba) mantêm o próprio piso.
func bedrockFallbackMaxTokens(model string) int {
	m := strings.ToLower(model)
	switch {
	case strings.Contains(m, "anthropic") || strings.Contains(m, "claude"):
		// Claude desconhecido no Bedrock é lançamento novo com teto ≥64K —
		// os modelos 3.x de cap menor têm entrada própria no catálogo.
		return 64000
	case strings.Contains(m, "deepseek"):
		return 32768
	case strings.Contains(m, "openai") || strings.Contains(m, "gpt-oss"):
		return 16384
	case strings.Contains(m, "nova"):
		return 5120
	case strings.Contains(m, "titan-text-premier"):
		// Único da família Titan com cap real ABAIXO do antigo default de
		// 4096 — sem este sniff qualquer valor maior é erro duro.
		return 3072
	case strings.Contains(m, "titan-text-express"):
		return 8192
	case strings.Contains(m, "titan"):
		return 4096
	case strings.Contains(m, "cohere") || strings.Contains(m, "jamba") || strings.Contains(m, "ai21"):
		return 4096
	default:
		return 8192
	}
}

// GetContextWindow returns the context window size (in tokens) for the given
// provider+model. CHATCLI_CONTEXT_WINDOW, when set to a positive integer,
// overrides everything — the escape hatch for gateways/agents whose real
// window differs from the catalog (e.g. a StackSpot agent backed by a
// larger or smaller foundation model). Otherwise falls back to a
// conservative per-provider default when the model is not in the registry.
// GetCompactRatio returns the catalog's per-model auto-compact threshold as
// a share of the window, 0 when the entry sets none.
func GetCompactRatio(provider, model string) float64 {
	if meta, ok := Resolve(provider, model); ok && meta.CompactRatio > 0 && meta.CompactRatio <= 1 {
		return meta.CompactRatio
	}
	return 0
}

func GetContextWindow(provider, model string) int {
	if raw := os.Getenv("CHATCLI_CONTEXT_WINDOW"); raw != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && n > 0 {
			return n
		}
	}
	if meta, ok := Resolve(provider, model); ok && meta.ContextWindow > 0 {
		return meta.ContextWindow
	}
	if d, ok := LookupProvider(provider); ok {
		return d.contextWindowFor(model)
	}
	return defaultFallbackTokens
}

// GetAnthropicAPIVersion retorna a versão da API para Anthropic (Claude),
// priorizando meta.APIVersion; se não houver, retorna o default configurado.
func GetAnthropicAPIVersion(model string) string {
	if meta, ok := Resolve(ProviderClaudeAI, model); ok && meta.APIVersion != "" {
		return meta.APIVersion
	}
	return config.ClaudeAIAPIVersionDefault
}

// GetDisplayName returns the friendly name of a model the registry knows
// by its exact id or alias, and the model id itself otherwise.
//
// A display name is a claim of identity, so only an exact match earns it.
// Resolve's loose passes exist to lend a sibling's limits and capabilities
// to an id the catalog does not list yet — a reasonable guess for sizing a
// request, a false statement as a label: before Fable 5.2 had its entry,
// "claude-fable-5-2" resolved loosely to Fable 5.1 and every reply was
// signed "Claude Fable 5.1". An unlisted id now shows as what it is.
func GetDisplayName(provider, model string) string {
	if meta, ok := ResolveExact(provider, model); ok && meta.DisplayName != "" {
		return meta.DisplayName
	}
	return model
}

// GetPreferredAPI expõe a API preferida (para uso futuro na Parte 3).
func GetPreferredAPI(provider, model string) PreferredAPI {
	if meta, ok := Resolve(provider, model); ok && meta.PreferredAPI != "" {
		return meta.PreferredAPI
	}
	if d, ok := LookupProvider(provider); ok {
		return d.preferredAPI()
	}
	return APIChatCompletions
}

// HasCapability verifica se o modelo anuncia determinada capacidade (best-effort).
func HasCapability(provider, model, capability string) bool {
	if meta, ok := Resolve(provider, model); ok {
		capLower := strings.ToLower(capability)
		for _, c := range meta.Capabilities {
			if strings.ToLower(c) == capLower {
				return true
			}
		}
	}
	return false
}

// ResolveExact is Resolve without the loose passes: the provider's entry
// whose ID or alias is exactly model. A listing id such as
// "gemini-2.5-pro-preview-tts" resolves loosely to "gemini-2.5-pro" and
// would inherit capabilities its own modality variant does not have.
func ResolveExact(provider, model string) (ModelMeta, bool) {
	if model == "" {
		return ModelMeta{}, false
	}
	mu.RLock()
	defer mu.RUnlock()
	p := strings.ToUpper(provider)
	for _, meta := range registry {
		if meta.Provider != "" && meta.Provider != p {
			continue
		}
		if strings.EqualFold(meta.ID, model) {
			return meta, true
		}
	}
	for _, meta := range registry {
		if meta.Provider != "" && meta.Provider != p {
			continue
		}
		for _, alias := range meta.Aliases {
			if strings.EqualFold(alias, model) {
				return meta, true
			}
		}
	}
	return ModelMeta{}, false
}

// Lista (best-effort) de todos ModelMeta cadastrados (pode ser útil para debug).
func ListAll() []ModelMeta {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]ModelMeta, len(registry))
	copy(out, registry)
	return out
}

// Register adds a ModelMeta to the registry. If a model with the same
// Provider+ID already exists, it is replaced (to support dynamic refresh).
func Register(meta ModelMeta) {
	mu.Lock()
	defer mu.Unlock()
	p := strings.ToUpper(meta.Provider)
	id := strings.ToLower(meta.ID)
	for i, existing := range registry {
		if strings.ToUpper(existing.Provider) == p && strings.ToLower(existing.ID) == id {
			registry[i] = meta
			return
		}
	}
	registry = append(registry, meta)
}

// ListByProvider returns all ModelMeta entries for a given provider.
func ListByProvider(provider string) []ModelMeta {
	mu.RLock()
	defer mu.RUnlock()
	p := strings.ToUpper(provider)
	var out []ModelMeta
	for _, meta := range registry {
		if strings.ToUpper(meta.Provider) == p {
			out = append(out, meta)
		}
	}
	return out
}
