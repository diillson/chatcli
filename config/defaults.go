package config

import "time"

// Valores padrão para configuração da aplicação
const (
	// Valores padrão para StackSpot
	StackSpotBaseURL         = "https://genai-inference-app.stackspot.com/v1" // ATUALIZADO
	StackSpotUploadBaseURL   = "https://data-integration-api.stackspot.com/v2"
	StackSpotDefaultModel    = "StackSpotAI"
	StackSpotResponseTimeout = 2 * time.Second
	DefaultLogFile           = "~/.chatcli/app.log"
	DefaultStackSpotRealm    = "zup"
	DefaultStackSpotAgentID  = "default"

	// Valores padrão para OpenAI
	// gpt-6.2-sol (Nov 17 2026): the current mid-tier general model, at
	// the same $2/$10 as gpt-6.1-sol, the previous default. Served both on
	// the API and on the Codex backend that ChatGPT-plan logins use — chat
	// and a coder task answered there on Nov 19 2026. Older generations
	// are refused on that backend ("not supported when using Codex with a
	// ChatGPT account"), which is why the default tracks the newest Sol.
	DefaultOpenAIModel       = "gpt-6.2-sol"
	DefaultOpenAiAssistModel = "gpt-4o"
	OpenAIAPIURL             = "https://api.openai.com/v1/chat/completions"
	OpenAIResponsesAPIURL    = "https://api.openai.com/v1/responses"

	// OAuth (ChatGPT plan) endpoint — used when authenticated via OAuth instead of API key
	OpenAIOAuthResponsesURL = "https://chatgpt.com/backend-api/codex/responses"

	// Identificação de cliente exigida pelo backend Codex. O backend roteia
	// modelos por cliente: slugs novos (ex.: família gpt-5.6) retornam
	// 404 "Model not found" a menos que a request carregue AMBOS os headers
	// `originator` e um User-Agent no formato codex_cli_rs/<versão> —
	// qualquer um deles sozinho não destrava (verificado empiricamente,
	// Jul 2026). A versão precisa apenas existir no UA; o gate de
	// minimal_client_version se aplica à listagem /codex/models, não ao
	// /codex/responses.
	OpenAICodexOriginator = "codex_cli_rs"
	OpenAICodexUserAgent  = "codex_cli_rs/0.144.0"

	// Valores padrão para ClaudeAI
	// claude-sonnet-5-6 (Dec 21 2026): the current Sonnet, the mid tier
	// between Haiku and Opus, at the same $2/$10 as Sonnet 5.5, the
	// previous default, and as the OpenAI default. Answered on the API
	// and on the OAuth surface on Dec 22 2026.
	DefaultClaudeAIModel      = "claude-sonnet-5-6"
	ClaudeAIAPIURL            = "https://api.anthropic.com/v1/messages"
	ClaudeAIAPIVersionDefault = "2023-06-01" // Versão padrão da APIClaudeAI

	// Valores padrão para Google Gemini
	// gemini-helium (Dec 18 2026): the fast Gemini 4 tier and the model
	// Google's guide now recommends over the 3.x Flash line. The previous
	// default, gemini-3.8-flash, is legacy there and moves to Helium's
	// $1.50/$7.50 on Jan 1 2027. Answered live on Dec 22 2026.
	DefaultGoogleAIModel   = "gemini-helium"
	GoogleAIAPIURL         = "https://generativelanguage.googleapis.com/v1beta"
	DefaultGoogleAITimeout = 5 * time.Minute

	// Valores padrão para xAI
	// grok-4.3: xAI retired the grok-4-1-fast line on May 15 2026 and now
	// redirects those slugs to grok-4.3 (1M context, $1.25/$2.50) — the
	// default follows the redirect target instead of a dead id.
	DefaultXAIModel = "grok-4.3"
	XAIAPIURL       = "https://api.x.ai/v1/chat/completions"

	// Valores padrão para ZAI (Zhipu AI / z.ai)
	DefaultZAIModel = "glm-5"
	ZAIAPIURL       = "https://api.z.ai/api/paas/v4/chat/completions"
	// Endpoint do GLM Coding Plan (assinatura): mesma key do platform, mas o
	// caminho /coding/ é o que debita do plano em vez dos créditos da API.
	ZAICodingAPIURL  = "https://api.z.ai/api/coding/paas/v4/chat/completions"
	DefaultZAIJWTTTL = 30 * time.Minute // JWT token validity for ZAI auth

	// Valores padrão para MiniMax
	// MiniMax-M3.1-Flash: MiniMax retires the M2.5/M2.7 families on Nov 18
	// 2026 and already routes plan requests for them to M3.1 Flash, the
	// replacement it names (platform.minimax.io/docs/faq/models).
	DefaultMiniMaxModel    = "MiniMax-M3.1-Flash"
	MiniMaxAPIURL          = "https://api.minimax.io/v1/text/chatcompletion_v2"
	MiniMaxAnthropicAPIURL = "https://api.minimax.io/anthropic/v1/messages"

	// Valores padrão para Moonshot (Kimi)
	// kimi-k3.1-pro: the K2 line (the previous default was kimi-k2.6) is
	// closed to accounts created from Nov 1 2026 and retires at the end of
	// Dec 2026 (platform.kimi.ai/docs/models).
	DefaultMoonshotModel = "kimi-k3.1-pro"
	MoonshotAPIURL       = "https://api.moonshot.ai/v1/chat/completions"

	// Valores padrão para NVIDIA (API catalog, build.nvidia.com)
	// nvidia/nemotron-3-ultra-550b-a55b: the largest Nemotron served by
	// integrate.api.nvidia.com/v1/models (listed live on Dec 12 2026).
	DefaultNvidiaModel = "nvidia/nemotron-3-ultra-550b-a55b"
	NvidiaAPIURL       = "https://integrate.api.nvidia.com/v1/chat/completions"

	// Valores padrão para GitHub Copilot
	// gpt-6.2-sol, the same default as OpenAI: GitHub's supported-models
	// table lists GPT-6.2 Sol as GA since Nov 17 2026 (Pro+, Max, Business
	// and Enterprise, gradual rollout). A seat that does not have it yet
	// sets COPILOT_MODEL=gpt-6.1-sol.
	DefaultCopilotModel = "gpt-6.2-sol"
	CopilotAPIURL       = "https://api.githubcopilot.com/chat/completions"

	// Valores padrão para o provider DEVIN (wrapper do Devin CLI local).
	// O binário carrega a própria autenticação (devin auth login / SSO
	// da empresa); o ChatCLI nunca fala a API HTTP da Cognition.
	DefaultDevinModel             = "claude-sonnet-4.6"
	DevinCLIDefaultBinary         = "devin"
	DevinCLIDefaultPermissionMode = "auto"
	// Turns run in a throwaway temp directory that the CLI has never seen and
	// therefore does not trust, and --print has no way to raise the trust
	// prompt — so from the 3000.6 line onward it just fails there unless the
	// check is waived. Waiving it is honest here: the directory holds nothing
	// but the prompt file ChatCLI wrote moments earlier. Set
	// DEVIN_CLI_RESPECT_WORKSPACE_TRUST=true to restore the CLI's own default.
	DevinCLIDefaultRespectWorkspaceTrust = false
	// Turnos do CLI embutem o overhead do harness do Devin além da geração;
	// 10min cobre respostas longas sem segurar um turno travado para sempre.
	DevinCLIDefaultTimeout = 10 * time.Minute

	// Valores padrão para OpenRouter
	// openai/gpt-6.2-sol, the same model as the OpenAI default (listed by
	// openrouter.ai/api/v1/models since Nov 17 2026; answered live on Nov
	// 19 2026).
	DefaultOpenRouterModel = "openai/gpt-6.2-sol"
	OpenRouterAPIURL       = "https://openrouter.ai/api/v1/chat/completions"

	// Valores padrão para AWS Bedrock (modelos Anthropic Claude)
	// Model ids seguem o formato Bedrock (ex.: "global.anthropic.claude-sonnet-4-6").
	// Para inference profiles regionais, use o prefixo apropriado (ex.: "us.anthropic.claude-sonnet-4-20250514-v1:0").
	// Default usa inference profile global (exigido por modelos 3.7+ / 4.x+).
	// Sonnet 4.6 espelha o DefaultClaudeAIModel — mesmo tier de preço do
	// 4.5 ($3/$15), caminho InvokeModel estável (sem dependência do
	// endpoint Mantle).
	DefaultBedrockModel  = "global.anthropic.claude-sonnet-4-6"
	DefaultBedrockRegion = "us-east-1"

	// Valores padrão para Ollama
	DefaultOllamaModel          = "gpt-oss:20b"
	OllamaDefaultBaseURL        = "http://localhost:11434"
	OllamaFilterThinkingDefault = "true"

	// Provedor padrão
	DefaultLLMProvider = "OPENAI"

	// Definição do tamanho de historico. DefaultHistoryFile is the legacy
	// per-directory history name: the history now lives in
	// ~/.chatcli/history, and a ./.chatcli_history is only read, never
	// written (cli/history_manager.go).
	DefaultMaxHistorySize = 100 * 1024 * 1024 // 100MB
	DefaultHistoryFile    = ".chatcli_history"

	// Constantes para os possíveis valores do campo Status em ResponseData
	StatusProcessing = "processing"
	StatusCompleted  = "completed"
	StatusError      = "error"

	// Configurado MaxlogSize Default
	DefaultMaxLogSize = 100 // 100MB

	// Modos de processamento de arquivos
	ModeFull       = "full"    // Envia o conteúdo completo (comportamento atual)
	ModeSummary    = "summary" // Envia apenas uma descrição estrutural
	ModeChunked    = "chunked" // Divide em partes menores para processamento em sequência
	ModeSmartChunk = "smart"   // Seleciona partes relevantes com base na consulta do usuário

	// Configuração de retry
	DefaultMaxRetries     = 5               // Máximo de tentativas para retry
	DefaultInitialBackoff = 3 * time.Second // Backoff inicial para retry
	DefaultPluginTimeout  = 15 * time.Minute

	// Agent plugin max turns
	AgentPluginMaxTurnsEnv = "CHATCLI_AGENT_PLUGIN_MAX_TURNS"
	DefaultAgentMaxTurns   = 50
	MaxAgentMaxTurns       = 200 // limite de segurança

	// Memory system configuration
	DefaultMemoryMaxSize      = 32 * 1024 // 32KB max for MEMORY.md
	DefaultDailyNoteRetention = 30        // days to keep daily notes
	DefaultMaxFacts           = 500       // max facts in index
	DefaultRetrievalBudget    = 4000      // chars for system prompt memory section
	DefaultDecayHalfLife      = 30.0      // days for score decay half-life

	// Memory system environment variable overrides
	MemoryMaxSizeEnv      = "CHATCLI_MEMORY_MAX_SIZE"
	MemoryRetentionEnv    = "CHATCLI_MEMORY_RETENTION_DAYS"
	MemoryMaxFactsEnv     = "CHATCLI_MEMORY_MAX_FACTS"
	MemoryRetrievalEnv    = "CHATCLI_MEMORY_RETRIEVAL_BUDGET"
	MemoryCompactionHours = 24 // hours between compaction runs

	// Self-evolution engine: governs autonomous skill authoring driven by the
	// background extraction pass. Deliberately the ONLY new operator-facing
	// knob — cadence, cost budget and resilience are inherited from the memory
	// worker and the session budget rather than multiplying env vars.
	//   off     — never author or suggest skills (memory learning unaffected)
	//   suggest — detect and surface a one-line suggestion; never touch disk
	//   auto    — author/evolve engine-owned skills automatically (edit-safe)
	SelfEvolveModeEnv     = "CHATCLI_SELFEVOLVE_MODE"
	DefaultSelfEvolveMode = "auto"

	// Knowledge graph: inject the tiny deterministic map-of-content card into
	// the agent/coder prompt (like the memory index). On by default; set to a
	// falsey value to suppress it. Detail is always pullable via the @graph
	// tool regardless of this flag.
	GraphIndexEnv = "CHATCLI_GRAPH_INDEX"

	// Persisted memory graph: serve every graph consumer from the cached,
	// disk-persisted derivation (~/.chatcli/memory/graph.json) and expand
	// recall with graph neighborhoods. On by default; a falsey value
	// restores the legacy derive-per-call behavior with no recall
	// expansion. Deliberately distinct from GraphIndexEnv: that one gates
	// the per-turn CARD payload, this one gates the cache + recall
	// expansion — "card off, expansion on" is a valid lean-prompt setup.
	MemoryGraphEnv = "CHATCLI_MEMORY_GRAPH"

	// Memory vault: project the knowledge graph as an Obsidian vault — one
	// Markdown note per fact, topic, project, profile, episode, session,
	// skill, board card, context and context document, linked with
	// [[wikilinks]] — kept in sync in the background. On by default; a
	// falsey value stops generating it (an existing vault is left alone).
	// MemoryVaultDirEnv relocates it (default: "vault" next to the memory
	// directory, ~/.chatcli/vault). The vault is PLAINTEXT even when
	// encryption at rest is on; sensitive profile fields and secrets are masked.
	MemoryVaultEnv    = "CHATCLI_MEMORY_VAULT"
	MemoryVaultDirEnv = "CHATCLI_MEMORY_VAULT_DIR"

	// UI / theme configuration. ThemeEnv selects the color theme applied
	// across chat, coder and agent surfaces (cards, borders, markdown,
	// spinners). DefaultTheme is the value used when ThemeEnv is unset.
	ThemeEnv     = "CHATCLI_THEME"
	DefaultTheme = "dark"
)
