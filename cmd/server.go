/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"

	"strings"

	"github.com/diillson/chatcli/cli"
	"github.com/diillson/chatcli/cli/mcp"
	"github.com/diillson/chatcli/cli/plugins"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/k8s"
	"github.com/diillson/chatcli/llm/fallback"
	"github.com/diillson/chatcli/llm/manager"
	"github.com/diillson/chatcli/llm/providerhost"
	"github.com/diillson/chatcli/metrics"
	"github.com/diillson/chatcli/pkg/persona"
	"github.com/diillson/chatcli/server"
	"go.uber.org/zap"
)

// ServerOptions holds the flags for the 'server' subcommand.
type ServerOptions struct {
	Port         int
	Token        string
	CertFile     string
	KeyFile      string
	ClientCAFile string
	Provider     string
	Model        string
	MetricsPort  int

	// ShutdownDelay is how long the server keeps serving after SIGTERM,
	// health already NOT_SERVING, before it stops (0 = at once).
	ShutdownDelay time.Duration

	// EnableReflection registers gRPC server reflection. It defaults to
	// CHATCLI_GRPC_REFLECTION=true, the switch the Helm chart and the
	// Instance CRD set, which otherwise had no flag to pair with.
	EnableReflection bool

	// Fallback chain (optional)
	FallbackProviders    string
	FallbackMaxRetries   int
	FallbackCooldownBase time.Duration
	FallbackCooldownMax  time.Duration

	// MCP (optional)
	MCPConfigPath string

	// K8s watcher integration (optional)
	WatchDeployment string
	WatchNamespace  string
	WatchInterval   time.Duration
	WatchWindow     time.Duration
	WatchMaxLogs    int
	WatchKubeconfig string
	WatchConfig     string // path to multi-target watch config YAML
}

// RunServer executes the 'chatcli server' subcommand.
func RunServer(args []string, llmMgr manager.LLMManager, logger *zap.Logger) error {
	opts := &ServerOptions{}
	fs := serverFlagSet(opts)
	if err := fs.Parse(args); err != nil {
		return err
	}
	return startServer(opts, llmMgr, logger)
}

// serverFlagSet defines the `chatcli server` flags into opts, each one
// defaulting to its CHATCLI_* variable. `chatcli healthcheck` parses a
// running server's arguments with it, so the two never disagree about the
// port or the TLS files.
func serverFlagSet(opts *ServerOptions) *flag.FlagSet {
	fs := flag.NewFlagSet("server", flag.ContinueOnError)
	fs.IntVar(&opts.Port, "port", getEnvInt("CHATCLI_SERVER_PORT", 50051), "gRPC server port")
	fs.StringVar(&opts.Token, "token", os.Getenv("CHATCLI_SERVER_TOKEN"), "Authentication token (empty = no auth, accepted only on a loopback bind address; any other bind requires a credential)")
	fs.StringVar(&opts.CertFile, "tls-cert", os.Getenv("CHATCLI_SERVER_TLS_CERT"), "TLS certificate file path")
	fs.StringVar(&opts.KeyFile, "tls-key", os.Getenv("CHATCLI_SERVER_TLS_KEY"), "TLS key file path")
	fs.StringVar(&opts.ClientCAFile, "tls-client-ca", os.Getenv("CHATCLI_SERVER_TLS_CLIENT_CA"), "CA bundle that client certificates are verified against (enables mTLS)")
	fs.StringVar(&opts.Provider, "provider", os.Getenv("LLM_PROVIDER"), "Default LLM provider")
	fs.StringVar(&opts.Model, "model", "", "Default LLM model")
	fs.IntVar(&opts.MetricsPort, "metrics-port", getEnvInt("CHATCLI_METRICS_PORT", 9090), "Prometheus metrics HTTP port (0 = disabled)")
	fs.DurationVar(&opts.ShutdownDelay, "shutdown-delay", getEnvDuration("CHATCLI_SERVER_SHUTDOWN_DELAY", 0), "Keep serving this long after SIGTERM, health NOT_SERVING, before stopping (0 = stop at once)")
	fs.BoolVar(&opts.EnableReflection, "enable-reflection", strings.EqualFold(os.Getenv("CHATCLI_GRPC_REFLECTION"), "true"), "Register gRPC server reflection (also CHATCLI_GRPC_REFLECTION=true; keep off in production)")

	// Fallback chain flags
	fs.StringVar(&opts.FallbackProviders, "fallback-providers", os.Getenv("CHATCLI_FALLBACK_PROVIDERS"), "Comma-separated fallback providers (e.g. OPENAI,CLAUDEAI,GOOGLEAI,ZAI,MINIMAX)")
	fs.IntVar(&opts.FallbackMaxRetries, "fallback-max-retries", getEnvInt("CHATCLI_FALLBACK_MAX_RETRIES", 2), "Max retries per provider before fallback")
	fs.DurationVar(&opts.FallbackCooldownBase, "fallback-cooldown-base", getEnvDuration("CHATCLI_FALLBACK_COOLDOWN_BASE", 30*time.Second), "Base cooldown duration after provider failure")
	fs.DurationVar(&opts.FallbackCooldownMax, "fallback-cooldown-max", getEnvDuration("CHATCLI_FALLBACK_COOLDOWN_MAX", 5*time.Minute), "Maximum cooldown duration")

	// MCP flags
	fs.StringVar(&opts.MCPConfigPath, "mcp-config", os.Getenv("CHATCLI_MCP_CONFIG"), "Path to MCP servers config JSON")

	// K8s watcher flags
	fs.StringVar(&opts.WatchDeployment, "watch-deployment", os.Getenv("CHATCLI_WATCH_DEPLOYMENT"), "K8s deployment to monitor (enables watcher)")
	fs.StringVar(&opts.WatchNamespace, "watch-namespace", getEnvOrDefault("CHATCLI_WATCH_NAMESPACE", "default"), "K8s namespace for watcher")
	fs.DurationVar(&opts.WatchInterval, "watch-interval", getEnvDuration("CHATCLI_WATCH_INTERVAL", 30*time.Second), "Watcher collection interval")
	fs.DurationVar(&opts.WatchWindow, "watch-window", getEnvDuration("CHATCLI_WATCH_WINDOW", 2*time.Hour), "Watcher observation window")
	fs.IntVar(&opts.WatchMaxLogs, "watch-max-log-lines", getEnvInt("CHATCLI_WATCH_MAX_LOG_LINES", 100), "Max log lines per pod")
	fs.StringVar(&opts.WatchKubeconfig, "watch-kubeconfig", os.Getenv("CHATCLI_KUBECONFIG"), "Path to kubeconfig for watcher")
	fs.StringVar(&opts.WatchConfig, "watch-config", os.Getenv("CHATCLI_WATCH_CONFIG"), "Path to multi-target watch config YAML")
	return fs
}

// startServer starts the server with parsed options.
func startServer(opts *ServerOptions, llmMgr manager.LLMManager, logger *zap.Logger) error {
	// A certificate without its key (or the reverse) used to fall through
	// to a plaintext listener without a word. Refuse it before anything
	// starts; stderr as well as the error, because the logger may not flush
	// before the process exits in a container.
	if err := validateTLSPair(opts.CertFile, opts.KeyFile); err != nil {
		fmt.Fprintln(os.Stderr, "FATAL: "+err.Error())
		return err
	}

	// The encryption-at-rest key from a Kubernetes Secret, before any
	// store opens, so the rest of the process sees CHATCLI_ENCRYPTION_KEY
	// exactly as if it had been injected.
	if err := ensureServerAtrestKey(context.Background(), logger, defaultAtrestKeyDeps()); err != nil {
		fmt.Fprintln(os.Stderr, "FATAL: "+err.Error())
		return err
	}

	// Provider plugins register before the provider is resolved, so
	// --provider / LLM_PROVIDER (and the fallback chain) can name one.
	providerPlugins := cli.LoadProviderPlugins(context.Background(), llmMgr, logger)
	defer providerPlugins.Close(context.Background())
	pluginCtx := cli.WithProviderPlugins(context.Background(), providerPlugins)
	logProviderPlugins(providerPlugins, logger)

	// Resolve provider if not set
	if opts.Provider == "" {
		available := llmMgr.GetAvailableProviders()
		if len(available) > 0 {
			opts.Provider = available[0]
		}
	}

	applyProviderPluginDefaultModel(pluginCtx, providerPlugins, opts)

	// Resolve model name from the client if possible
	if opts.Model == "" && opts.Provider != "" {
		if c, err := llmMgr.GetClient(opts.Provider, ""); err == nil {
			opts.Model = c.GetModelName()
		}
	}

	// Session stores for server-side persistence: the shared legacy
	// namespace (admin only) and one store per authenticated principal.
	sessionStore, principalSessions := serverSessionStores(logger)

	cfg := server.Config{
		Port:            opts.Port,
		Token:           opts.Token,
		TLSCertFile:     opts.CertFile,
		TLSKeyFile:      opts.KeyFile,
		TLSClientCAFile: opts.ClientCAFile,
		Provider:        opts.Provider,
		Model:           opts.Model,
		MetricsPort:     opts.MetricsPort,
		ShutdownDelay:   opts.ShutdownDelay,

		EnableReflection: opts.EnableReflection,
	}

	srv := server.New(cfg, llmMgr, sessionStore, logger)
	srv.SetPrincipalSessionStores(principalSessions)
	srv.SetPrincipalSessionStoreProbe(serverPrincipalStoreProbe())

	// Initialize plugin manager for remote discovery and execution
	pluginMgr, pluginErr := plugins.NewManager(logger)
	if pluginErr != nil {
		logger.Warn(i18n.T("cmd.server.plugin_init_failed"), zap.Error(pluginErr))
	} else {
		pluginMgr.RegisterBuiltinPlugin(plugins.NewBuiltinCoderPlugin())
		srv.SetPluginManager(pluginMgr)
		defer pluginMgr.Close()
		logger.Info(i18n.T("cmd.server.plugin_init_success"),
			zap.Int("plugins", len(pluginMgr.GetPlugins())),
			zap.String("dir", pluginMgr.PluginsDir()),
		)
	}

	// Initialize persona loader for remote agent/skill discovery
	personaLoader := persona.NewLoader(logger)
	srv.SetPersonaLoader(personaLoader)
	if agents, err := personaLoader.ListAgents(); err == nil {
		logger.Info(i18n.T("cmd.server.persona_init_success"),
			zap.Int("agents", len(agents)),
		)
	}

	// Skill auto-activation for server-side prompts: remote SendPrompt/
	// StreamPrompt/InteractiveSession turns and the operator's analysis RPCs
	// get the same trigger/path skill matching the interactive surfaces have.
	srv.SetPersonaManager(persona.NewManager(logger))

	// Initialize fallback chain if configured.
	initFallbackChain(opts, llmMgr, srv, logger)

	// Initialize MCP manager if configured. The helper returns a
	// stop closure (nil when MCP did not come up) that the caller
	// defers so the server-mode shutdown path stays a one-liner.
	if stopMCP := initMCPManager(opts, srv, logger); stopMCP != nil {
		defer stopMCP()
	}

	// Start K8s watcher(s) if configured
	if opts.WatchConfig != "" || opts.WatchDeployment != "" {
		var multiCfg k8s.MultiWatchConfig

		if opts.WatchConfig != "" {
			mcfg, err := k8s.LoadMultiWatchConfig(opts.WatchConfig)
			if err != nil {
				return fmt.Errorf("%s: %w", i18n.T("cmd.server.watch_config_failed"), err)
			}
			if opts.WatchKubeconfig != "" {
				mcfg.Kubeconfig = opts.WatchKubeconfig
			}
			multiCfg = *mcfg
		} else {
			// Legacy single-target mode (backwards compatible)
			watchCfg := k8s.WatchConfig{
				Deployment:  opts.WatchDeployment,
				Namespace:   opts.WatchNamespace,
				Interval:    opts.WatchInterval,
				Window:      opts.WatchWindow,
				MaxLogLines: opts.WatchMaxLogs,
				Kubeconfig:  opts.WatchKubeconfig,
			}
			multiCfg = k8s.SingleTargetToMulti(watchCfg)
		}

		mw, err := k8s.NewMultiWatcher(multiCfg, logger)
		if err != nil {
			return fmt.Errorf("%s: %w", i18n.T("cmd.server.watch_create_failed"), err)
		}

		// Wire watcher Prometheus metrics if metrics are enabled
		if opts.MetricsPort > 0 {
			wm := metrics.NewWatcherMetrics()
			wm.TargetsMonitored.Set(float64(mw.TargetCount()))
			mw.SetMetrics(wm.Recorder())
		}

		stores := mw.GetStores()
		multiSum := k8s.NewMultiSummarizer(stores, multiCfg.MaxContextChars)

		// Every store reports new alerts to one broadcaster so StreamAlerts
		// pushes them the moment the watcher raises them.
		alertStream := server.NewAlertBroadcaster()
		for key, store := range stores {
			ns, deploy := splitStoreKey(key)
			store.SetAlertHook(func(a k8s.Alert) {
				alertStream.Publish(alertInfoFrom(a, ns, deploy))
			})
		}

		srv.SetWatcher(server.WatcherConfig{
			ContextFunc: multiSum.GenerateContext,
			StatusFunc:  multiSum.GenerateStatusSummary,
			StatsFunc: func() (int, int, int) {
				totalAlerts, totalSnapshots, totalPods := 0, 0, 0
				for _, store := range stores {
					stats := store.Stats()
					totalAlerts += stats.AlertCount
					totalSnapshots += stats.SnapshotCount
					if snap, ok := store.LatestSnapshot(); ok {
						totalPods += len(snap.Pods)
					}
				}
				return totalAlerts, totalSnapshots, totalPods
			},
			AlertsFunc: func() []server.AlertInfo {
				var all []server.AlertInfo
				for key, store := range stores {
					ns, deploy := splitStoreKey(key)
					for _, a := range store.GetAlerts() {
						all = append(all, alertInfoFrom(a, ns, deploy))
					}
				}
				return all
			},
			AlertStream: alertStream,
			Deployment:  fmt.Sprintf("%d targets", mw.TargetCount()),
			Namespace:   "multi",
		})

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		go func() {
			logger.Info(i18n.T("cmd.server.watch_starting"),
				zap.Int("targets", mw.TargetCount()),
				zap.Duration("interval", multiCfg.Interval),
			)
			if err := mw.Start(ctx); err != nil && !errors.Is(err, context.Canceled) {
				logger.Error(i18n.T("cmd.server.watch_error"), zap.Error(err))
			}
		}()

		fmt.Println(i18n.T("cmd.server.watch_active", mw.TargetCount(), multiCfg.Interval))
	}

	// Co-locate the messaging gateway in this process when requested, sharing
	// the server's hub broker for real-time cross-channel push.
	stopGW := startColocatedGateway(pluginCtx, llmMgr, srv, logger)
	if stopGW != nil {
		defer stopGW()
	}

	// Full turn engine over gRPC (opt-in): ChatTurn, RunCoder, RunAgent
	// and tool RPCs on a ChatCLI hosted in this process.
	stopPipeline := initPipelineBackend(llmMgr, srv, logger)
	if stopPipeline != nil {
		defer stopPipeline()
	}

	if stopPulse := startServerPulse(stopGW != nil || stopPipeline != nil, logger); stopPulse != nil {
		defer stopPulse()
	}

	return srv.Start()
}

// startServerPulse starts live telemetry recording for a server that hosts no
// ChatCLI. A hosted ChatCLI (the co-located gateway, the pipeline backend)
// already records for the whole process, and a second recorder on the same
// bus would spool every event twice; without either, nothing would record and
// the gRPC calls would never reach the dashboard. It returns the stop func to
// defer, or nil when the hosted ChatCLI records.
func startServerPulse(hostsChatCLI bool, logger *zap.Logger) func() {
	if hostsChatCLI {
		return nil
	}
	return cli.StartPulseRecorder(context.Background(), "server", logger)
}

// startColocatedGateway runs the messaging gateway inside the server process
// when CHATCLI_GATEWAY_IN_SERVER=true, sharing the server's in-memory hub
// broker so a Telegram/Slack message pushes to a connected notebook CLI in real
// time (cross-process deployments only sync on connect/resync). It returns a
// logProviderPlugins reports which provider plugins loaded, whether each
// has the credential it needs, and why any failed.
func logProviderPlugins(set *providerhost.Set, logger *zap.Logger) {
	for _, p := range set.List() {
		logger.Info(i18n.T("cmd.server.provider_plugin_loaded"),
			zap.String("provider", p.Name()), zap.Bool("available", p.Available()))
	}
	for _, e := range set.Errors() {
		logger.Warn(i18n.T("cmd.server.provider_plugin_failed"), zap.Error(e))
	}
}

// applyProviderPluginDefaultModel sets opts.Model, when empty, to the first
// model the provider lists if the provider is a usable plugin — a plugin
// has no catalog default.
func applyProviderPluginDefaultModel(ctx context.Context, set *providerhost.Set, opts *ServerOptions) {
	if opts.Model != "" || opts.Provider == "" {
		return
	}
	p, ok := set.Get(opts.Provider)
	if !ok || !p.Available() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if models, err := p.Models(ctx); err == nil && len(models) > 0 {
		opts.Model = models[0].ID
	}
}

// stop function to defer, or nil when co-location is disabled or unavailable.
func startColocatedGateway(ctx context.Context, llmMgr manager.LLMManager, srv *server.Server, logger *zap.Logger) func() {
	if !strings.EqualFold(os.Getenv("CHATCLI_GATEWAY_IN_SERVER"), "true") {
		return nil
	}
	broker := srv.Hub()
	if broker == nil {
		logger.Warn(i18n.T("cmd.server.gateway_hub_disabled"))
		return nil
	}
	gwCLI, err := cli.NewChatCLI(ctx, llmMgr, logger)
	if err != nil {
		logger.Warn(i18n.T("cmd.server.gateway_init_failed"), zap.Error(err))
		return nil
	}
	gwCLI.SetAuditSurface("gateway")
	ctx, cancel := context.WithCancel(ctx)
	go func() {
		if err := gwCLI.RunGatewayWithBroker(ctx, broker); err != nil && ctx.Err() == nil {
			logger.Error(i18n.T("cmd.server.gateway_stopped"), zap.Error(err))
		}
	}()
	logger.Info(i18n.T("cmd.server.gateway_colocated"))
	fmt.Println(i18n.T("cmd.server.gateway_colocated"))
	return cancel
}

// fallbackChainSink is the slice of server.Server's API that
// initFallbackChain actually needs. Narrowing the parameter type
// keeps the helper trivially mockable and documents that no other
// server method is touched here.
type fallbackChainSink interface {
	SetFallbackChain(chain *fallback.Chain)
}

// mcpSink is the slice of server.Server's API that initMCPManager
// uses. Same motivation as fallbackChainSink — accept the narrowest
// interface so the success/failure paths are exercised by tests
// without standing up a real *server.Server.
type mcpSink interface {
	SetMCPManager(mgr *mcp.Manager)
}

// fallbackModelFor picks the model a provider of the fallback chain runs:
// CHATCLI_FALLBACK_MODEL_<PROVIDER> when set; the server's model for the
// primary provider; otherwise that provider's own default (its model
// variable, then the built-in default). Handing the primary's model to
// another provider sent, say, a Claude model id to OpenAI, and the
// fallback failed exactly when it was needed.
func fallbackModelFor(provider string, opts *ServerOptions) string {
	if m := strings.TrimSpace(os.Getenv("CHATCLI_FALLBACK_MODEL_" + strings.ToUpper(provider))); m != "" {
		return m
	}
	if strings.EqualFold(strings.TrimSpace(provider), strings.TrimSpace(opts.Provider)) {
		return opts.Model
	}
	return cli.DefaultModelForProvider(provider)
}

// initFallbackChain wires the optional provider-fallback chain into
// the sink. Extracted from RunServer so the cyclo budget on the
// parent function stays in line with the project-wide gate.
func initFallbackChain(opts *ServerOptions, llmMgr manager.LLMManager, srv fallbackChainSink, logger *zap.Logger) {
	if opts.FallbackProviders == "" {
		return
	}
	providers := strings.Split(opts.FallbackProviders, ",")
	entries := make([]fallback.FallbackEntry, 0, len(providers))
	for i, p := range providers {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		model := fallbackModelFor(p, opts)
		c, err := llmMgr.GetClient(p, model)
		if err != nil {
			logger.Warn(i18n.T("cmd.server.fallback_unavailable"),
				zap.String("provider", p), zap.Error(err))
			continue
		}
		entries = append(entries, fallback.FallbackEntry{
			Provider: p,
			Model:    model,
			Client:   c,
			Priority: i,
		})
	}
	if len(entries) <= 1 {
		return
	}
	chain := fallback.NewChain(logger, entries,
		fallback.WithMaxRetries(opts.FallbackMaxRetries),
		fallback.WithCooldown(opts.FallbackCooldownBase, opts.FallbackCooldownMax, 2.0),
	)
	srv.SetFallbackChain(chain)
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Provider
	}
	logger.Info(i18n.T("cmd.server.fallback_init_success"),
		zap.Int("providers", len(entries)),
		zap.Strings("chain", names),
	)
}

// initMCPManager wires the optional MCP subsystem into srv. Lives
// outside RunServer so the long flag-parsing function stays under
// the cyclo budget and so the success/failure ladder reads as a
// single sequence of guards instead of nested else-branches.
//
// Returns a stop closure to be deferred by the caller; nil when
// MCP was not configured or did not come up.
func initMCPManager(opts *ServerOptions, srv mcpSink, logger *zap.Logger) func() {
	if opts.MCPConfigPath == "" && os.Getenv("CHATCLI_MCP_ENABLED") != "true" {
		return nil
	}

	mcpMgr := mcp.NewManager(logger)
	configPath := opts.MCPConfigPath
	if configPath == "" {
		configPath = mcp.DefaultConfigPath()
	}
	if err := mcpMgr.LoadConfig(configPath); err != nil {
		logger.Warn(i18n.T("cmd.server.mcp_config_failed"),
			zap.String("config", configPath), zap.Error(err))
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	if err := mcpMgr.StartAll(ctx); err != nil {
		logger.Warn(i18n.T("cmd.server.mcp_start_failed"), zap.Error(err))
		cancel()
		return nil
	}

	srv.SetMCPManager(mcpMgr)
	logger.Info(i18n.T("cmd.server.mcp_init_success"),
		zap.Int("servers", len(mcpMgr.GetServerStatus())),
		zap.Int("tools", len(mcpMgr.GetTools())),
	)

	return func() {
		stopCtx, cancelStop := context.WithTimeout(context.Background(), 5*time.Second)
		mcpMgr.StopAll(stopCtx)
		cancelStop()
		cancel()
	}
}

func getEnvInt(key string, defaultVal int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return defaultVal
}

// validateTLSPair reports a half-configured TLS listener: TLS needs both
// the certificate and the key, and neither means plaintext on purpose.
func validateTLSPair(certFile, keyFile string) error {
	switch {
	case certFile != "" && keyFile == "":
		return fmt.Errorf("%s", i18n.T("cmd.server.tls_key_missing", certFile))
	case certFile == "" && keyFile != "":
		return fmt.Errorf("%s", i18n.T("cmd.server.tls_cert_missing", keyFile))
	}
	return nil
}

// PrintServerUsage prints help for the server subcommand.
func PrintServerUsage() {
	fmt.Println(`Usage: chatcli server [flags]

Start the ChatCLI gRPC server for remote access.

Flags:
  --port <int>        Server port (default: 50051, env: CHATCLI_SERVER_PORT)
  --token <string>    Authentication token (env: CHATCLI_SERVER_TOKEN). Without a token,
                      JWT or client CA the server refuses to start on a non-loopback address
  --tls-cert <path>   TLS certificate file (env: CHATCLI_SERVER_TLS_CERT)
  --tls-key <path>    TLS key file (env: CHATCLI_SERVER_TLS_KEY)
  --tls-client-ca <path>  CA bundle for client certificate verification, enables mTLS
                          (env: CHATCLI_SERVER_TLS_CLIENT_CA)
  --provider <name>   Default LLM provider (env: LLM_PROVIDER)
  --model <name>      Default LLM model
  --metrics-port <n>  Prometheus metrics HTTP port (default: 9090, 0=disabled, env: CHATCLI_METRICS_PORT)
  --shutdown-delay <dur>  Keep serving this long after SIGTERM, with health already NOT_SERVING,
                      before stopping, so a pod leaves the Service endpoints first
                      (default: 0, env: CHATCLI_SERVER_SHUTDOWN_DELAY)
  --enable-reflection Register gRPC server reflection (env: CHATCLI_GRPC_REFLECTION=true);
                      reflection calls still need the credential. Keep off in production

  K8s Watcher (optional, enables K8s context injection for all remote clients):
  --watch-config <path>       Multi-target watch config YAML (env: CHATCLI_WATCH_CONFIG)
  --watch-deployment <name>   Single deployment to monitor (env: CHATCLI_WATCH_DEPLOYMENT)
  --watch-namespace <ns>      Namespace (default: "default", env: CHATCLI_WATCH_NAMESPACE)
  --watch-interval <dur>      Collection interval (default: 30s, env: CHATCLI_WATCH_INTERVAL)
  --watch-window <dur>        Observation window (default: 2h, env: CHATCLI_WATCH_WINDOW)
  --watch-max-log-lines <n>   Max log lines per pod (default: 100, env: CHATCLI_WATCH_MAX_LOG_LINES)
  --watch-kubeconfig <path>   Path to kubeconfig (env: CHATCLI_KUBECONFIG)

  Provider Fallback Chain (optional, automatic failover between providers):
  --fallback-providers <list>   Comma-separated providers (env: CHATCLI_FALLBACK_PROVIDERS)
  --fallback-max-retries <n>    Max retries per provider (default: 2, env: CHATCLI_FALLBACK_MAX_RETRIES)
  --fallback-cooldown-base <d>  Base cooldown after failure (default: 30s, env: CHATCLI_FALLBACK_COOLDOWN_BASE)
  --fallback-cooldown-max <d>   Max cooldown duration (default: 5m, env: CHATCLI_FALLBACK_COOLDOWN_MAX)

  MCP (Model Context Protocol, optional):
  --mcp-config <path>           MCP servers config JSON (env: CHATCLI_MCP_CONFIG)

Examples:
  chatcli server
  chatcli server --port 8080 --token mysecret
  chatcli server --tls-cert cert.pem --tls-key key.pem   # both or neither

  # Server with provider fallback chain
  chatcli server --fallback-providers OPENAI,CLAUDEAI,GOOGLEAI,ZAI,MINIMAX,COPILOT

  # Server with MCP tools
  chatcli server --mcp-config ~/.chatcli/mcp_servers.json

  # Server with single-target K8s watcher
  chatcli server --watch-deployment myapp --watch-namespace production

  # Server with multi-target K8s watcher (config file)
  chatcli server --watch-config targets.yaml`)
}

// splitStoreKey parses a watcher store key. The format is
// "Kind/namespace/name" (for example "Deployment/production/api-gateway");
// the older "namespace/name" form is still accepted. The kind is not
// returned: alerts carry it in their Object field.
func splitStoreKey(key string) (namespace, deployment string) {
	parts := strings.SplitN(key, "/", 3)
	switch len(parts) {
	case 3:
		return parts[1], parts[2]
	case 2:
		return parts[0], parts[1]
	}
	return "", ""
}

// alertInfoFrom converts a watcher alert into the server's wire-neutral form.
func alertInfoFrom(a k8s.Alert, namespace, deployment string) server.AlertInfo {
	return server.AlertInfo{
		Type:       string(a.Type),
		Severity:   string(a.Severity),
		Message:    a.Message,
		Object:     a.Object,
		Namespace:  namespace,
		Deployment: deployment,
		Timestamp:  a.Timestamp,
	}
}
