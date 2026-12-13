/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/diillson/chatcli/cli"
	"github.com/diillson/chatcli/cli/plugins"
	"github.com/diillson/chatcli/cmd"
	"github.com/diillson/chatcli/config"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/llm/manager"
	"github.com/diillson/chatcli/pkg/workspacetrust"
	"github.com/diillson/chatcli/ui/theme"
	"github.com/diillson/chatcli/utils"
	"github.com/diillson/chatcli/version"
	"github.com/joho/godotenv"
	"go.uber.org/zap"
	"golang.org/x/term"
)

// browserReaperSubcommand is the hidden subcommand the headless browser
// watcher runs as. Not listed anywhere: only chatcli itself invokes it.
const browserReaperSubcommand = "__browser-reaper"

// isSubcommand reports whether arg is a recognized top-level subcommand and
// dispatches it. It returns true when a subcommand was handled.
func dispatchSubcommand() bool {
	if len(os.Args) <= 1 {
		return false
	}
	subcmd := os.Args[1]
	// The headless browser watcher (see plugins.EnableBrowserReaper): no
	// boot at all, it only waits on two processes.
	if subcmd == browserReaperSubcommand {
		os.Exit(plugins.RunBrowserReaper(os.Args[2:]))
	}
	// Subcommands with no usage text of their own (mcp-server, acp, gateway,
	// dash, tool) used to start their server, or misread "--help" as a tool
	// name, when asked for help; they answer from the subcommand registry.
	if sc, ok := cli.LookupSubcommand(subcmd); ok && !sc.OwnHelp && cli.IsHelpArg(os.Args[2:]) {
		_ = loadDotenvThenI18n()
		cli.PrintSubcommandUsage(os.Stdout, sc)
		return true
	}
	// `chatcli gateway status|platforms|stop` only reads or signals the
	// detached gateway; bare `chatcli gateway` is the gateway itself.
	if subcmd == "gateway" && len(os.Args) > 2 {
		runGatewayLightSubcommand(os.Args[2:])
		return true
	}
	switch subcmd {
	case "server", "serve", "connect", "watch", "mcp-server", "mcp-serve", "acp", "gateway", "tool", "web":
		runSubcommand(subcmd, os.Args[2:])
		return true
	case "daemon":
		runDaemonSubcommand(os.Args[2:])
		return true
	case "storage":
		runStorageSubcommand(os.Args[2:])
		return true
	case "healthcheck":
		// A container runtime runs this every few seconds on a read-only
		// filesystem: settings and translations, then one gRPC call.
		_ = loadDotenvThenI18n()
		os.Exit(cmd.RunHealthcheck(os.Args[2:], os.Stdout, os.Stderr))
	case "eval":
		runEvalSubcommand(os.Args[2:])
		return true
	case "dash":
		runDashSubcommand()
		return true
	case "mind":
		runMindSubcommand(os.Args[2:])
		return true
	case "update":
		runUpdateSubcommand(os.Args[2:])
		return true
	case "mcp":
		// Config-file management only (add/list/get/remove) — no LLM
		// manager, no full ChatCLI boot; mirrors `claude mcp add`.
		i18n.Init()
		if err := cmd.RunMCPConfig(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		return true
	case "trust":
		// Workspace trust for CI and scripts: it records consent, so it
		// loads no project file and boots no further than i18n.
		i18n.Init()
		os.Exit(workspacetrust.RunCLI(os.Args[2:], os.Stdout, os.Stderr))
	case "provider":
		// Provider-plugin tooling (install, login, list, conformance kit):
		// no LLM manager, no full ChatCLI boot. The environment file loads
		// as in a session, so a plugin sees the variables it declares — and
		// the plugin signature policy — exactly as it will when it serves.
		_ = loadDotenvThenI18n()
		os.Exit(cmd.RunProviderCLI(context.Background(), os.Args[2:], os.Stdout, os.Stderr))
	case "jwt":
		// Server token tooling (ML-DSA-87 keys and tokens): what an
		// operator or a CI job runs, so it boots no further than i18n.
		i18n.Init()
		if err := cmd.RunJWTCLI(os.Args[2:], os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		return true
	case "plugin":
		// Plugin supply chain (keygen/sign/verify/trust/quarantine) — key
		// management an operator or a CI job runs, so it boots no further
		// than `chatcli mcp` does.
		i18n.Init()
		if err := cmd.RunPluginCLI(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		return true
	}
	return false
}

// dotenvBootstrap carries the outcome of the pre-i18n environment load so
// entrypoints can defer user-facing warnings until translations are up.
type dotenvBootstrap struct {
	path       string
	expandErr  error
	loadErr    error
	managed    config.ManagedReport
	resolution config.DotenvResolution
	// stateDirIgnored is a CHATCLI_STATE_DIR an environment file tried to
	// set; only the process environment may move the state directory.
	stateDirIgnored string
}

// loadDotenvThenI18n resolves and loads the dotenv file and only then
// initializes i18n. Order matters: CHATCLI_LANG is documented as settable in
// .env and i18n.Init latches the language once (sync.Once) — the old
// init-first order silently ignored a dotenv-only CHATCLI_LANG, masked on
// Unix by LANG but pinning Windows cmd/PowerShell (no LANG) to English.
func loadDotenvThenI18n() dotenvBootstrap {
	return bootstrapEnvironment(nil)
}

// trustPrompt is the terminal an interactive REPL boot asks on.
type trustPrompt struct {
	in  io.Reader
	out io.Writer
}

// bootstrapEnvironment is loadDotenvThenI18n with the workspace trust
// decision in front of it. Covered project files (./.env, hooks, the coder
// policy) of an untrusted working directory never load: with a terminal
// (prompt != nil) the user is asked once, before anything is read; every
// other surface skips them and says so on stderr.
func bootstrapEnvironment(prompt *trustPrompt) dotenvBootstrap {
	// Snapshot what the shell — or the editor/MCP client's env block — gave
	// us, BEFORE the file is loaded: /reload restores from it so a
	// client-provided variable is not lost when the file does not repeat it.
	config.CaptureBootEnv()
	ws, wsErr := workspacetrust.Inspect(".")
	if wsErr == nil && ws.NeedsDecision() && prompt != nil {
		initI18nForTrustPrompt()
		workspacetrust.Ask(ws, prompt.in, prompt.out)
	}
	b := loadDotenvAndI18n()
	if wsErr == nil && ws.NeedsDecision() && prompt == nil {
		workspacetrust.Warn(os.Stderr, ws)
	}
	return b
}

// initI18nForTrustPrompt latches the language before the dotenv load, so the
// trust prompt speaks the user's language. A CHATCLI_LANG kept only in the
// user's own environment file is honored by reading it from the file that
// would load without the project one; it is removed again so the regular
// load sets it as usual.
func initI18nForTrustPrompt() {
	if _, set := os.LookupEnv("CHATCLI_LANG"); !set {
		if res := config.ResolveDotenv(); res.Exists {
			if vals, err := godotenv.Read(res.Path); err == nil && vals["CHATCLI_LANG"] != "" {
				_ = os.Setenv("CHATCLI_LANG", vals["CHATCLI_LANG"])
				defer func() { _ = os.Unsetenv("CHATCLI_LANG") }()
			}
		}
	}
	i18n.Init()
}

// loadDotenvAndI18n loads the environment file, the managed configuration
// and then i18n.
func loadDotenvAndI18n() dotenvBootstrap {
	// config.ResolveDotenv is the single discovery rule shared by every
	// entrypoint: $CHATCLI_DOTENV, else ./.env, ~/.chatcli/.env, ~/.env.
	// The home fallbacks are what keep `chatcli acp` / `mcp-server` working
	// when an editor spawns them without the user's shell environment.
	res := config.ResolveDotenv()
	config.SetActiveDotenv(res)
	b := dotenvBootstrap{path: res.Path, expandErr: res.ExpandErr, resolution: res}
	keepStateDir := config.KeepStateDir()
	b.loadErr = godotenv.Load(b.path)
	// Organization-managed defaults and locked policies (config/managed.go):
	// after the user's .env so defaults fill only what is unset, and before
	// i18n so a managed CHATCLI_LANG is honored too.
	b.managed = config.ApplyManaged()
	b.stateDirIgnored = keepStateDir()
	i18n.Init()
	return b
}

// replTrustPrompt returns the terminal for the workspace trust question, or
// nil when this run is not an interactive REPL: -p, piped stdin, --version,
// --help or no terminal never prompt.
func replTrustPrompt(opts *cli.Options) *trustPrompt {
	if opts.PromptFlagUsed || opts.Version || opts.Help || cli.HasStdin() ||
		!term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return nil
	}
	return &trustPrompt{in: os.Stdin, out: os.Stdout}
}

// reportDotenvBootstrap prints the deferred bootstrap warnings now that
// i18n is initialized (a missing default .env is not an error).
func reportDotenvBootstrap(b dotenvBootstrap) {
	if b.expandErr != nil {
		fmt.Println(i18n.T("main.warn_expand_path", b.path, b.expandErr))
	}
	if b.loadErr != nil && !os.IsNotExist(b.loadErr) {
		fmt.Println(i18n.T("main.error_dotenv_not_found", b.path))
	}
	if b.managed.Err != nil {
		fmt.Println(i18n.T("main.warn_managed_config", b.managed.Path, b.managed.Err))
	}
	if b.stateDirIgnored != "" {
		fmt.Println(i18n.T("main.warn_state_dir_from_file", b.stateDirIgnored))
	}
}

// logDotenvResolution records which environment file the process actually
// loaded, plus the candidates considered when none was found. It is the
// first thing to check when an editor-spawned `acp`/`mcp-server` disagrees
// with the terminal about available providers or the AWS profile in use.
func logDotenvResolution(logger *zap.Logger) {
	res := config.ActiveDotenv()
	fields := make([]zap.Field, 0, 4)
	fields = append(fields,
		zap.String("path", res.Path),
		zap.String("origin", string(res.Origin)),
		zap.Bool("exists", res.Exists),
	)
	if res.Exists {
		logger.Info("dotenv loaded", fields...)
		return
	}
	logger.Warn("no dotenv file found; only the process environment is in effect",
		append(fields, zap.Strings("candidates", res.Candidates))...)
}

// printVersionInfo prints version details (including update check) and is used
// for the -version flag. Shares the exact same card as the /version command.
func printVersionInfo() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	fmt.Println(cli.FormatVersionReport(version.GetReport(ctx)))
}

// applyStackSpotFlags applies StackSpot realm/agent overrides when the target
// provider is StackSpot.
func applyStackSpotFlags(llmManager manager.LLMManager, targetProvider string, opts *cli.Options, logger *zap.Logger) {
	if strings.ToUpper(targetProvider) != "STACKSPOT" {
		return
	}
	if opts.Realm != "" {
		llmManager.SetStackSpotRealm(opts.Realm)
		logger.Info("Realm/Tenant do StackSpot sobrescrito via flag", zap.String("realm", opts.Realm))
	}
	if opts.AgentID != "" {
		llmManager.SetStackSpotAgentID(opts.AgentID)
		logger.Info("Agent ID do StackSpot sobrescrito via flag", zap.String("agent-id", opts.AgentID))
	}
}

// installSignalHandlers wires process signals to the correct cancellation
// scope. It is the SINGLE handler for SIGINT and SIGTERM — having two
// independent handlers is exactly what caused the coder/agent re-entry bug
// (see below).
//
//   - SIGTERM is always a shutdown request → cancel the root context.
//   - SIGINT (Ctrl+C) cancels the in-flight operation when one is running
//     (the interactive "interrupt this, keep the session" semantics), and only
//     shuts the session down when idle at the prompt.
//
// CRITICAL: a SIGINT delivered WHILE a coder/agent operation runs must NOT
// cancel the root context. During a security confirmation the TTY is in cooked
// mode, so Ctrl+C arrives as a real signal (not a go-prompt key). If that
// cancels the root context, every later coder/agent run — which derives its
// context from root — is born already-cancelled and "doesn't fire", while chat
// keeps working on a fresh background context. The only recovery was restarting
// the process. Cancelling just the operation is the correct response; the root
// context stays alive for the rest of the session.
//
// On a clean shutdown the root cancel lets chatCLI.Start() return so the
// deferred cli.cleanup() runs (stopping MCP child processes, draining the
// scheduler, flushing history) — os.Exit() would skip every defer and orphan
// the npx-spawned MCP servers.
func installSignalHandlers(isExecuting func() bool, cancelOperation, cancelRoot func(), logger *zap.Logger) {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	// The terminal as the process found it, restored on a forced exit (the
	// REPL may hold it in raw mode).
	var ttyState *term.State
	if fd := int(os.Stdin.Fd()); term.IsTerminal(fd) { //#nosec G115 -- a file descriptor fits in int
		ttyState, _ = term.GetState(fd)
	}

	go func() {
		shuttingDown := false
		for sig := range sigChan {
			if sig == syscall.SIGINT && isExecuting() && !shuttingDown {
				logger.Info("Cancelando operação em andamento (SIGINT)")
				cancelOperation()
				continue
			}
			if shuttingDown {
				// A second termination signal: the user wants out now.
				forceExit(logger, ttyState, "second signal "+sig.String())
			}
			shuttingDown = true
			logger.Info("Encerrando aplicação", zap.String("signal", sig.String()))
			cancelRoot()
			// Cancellation is cooperative: a call that ignores its context
			// would keep the process alive forever after the signal.
			time.AfterFunc(shutdownGrace, func() { forceExit(logger, ttyState, "shutdown grace period elapsed") })
		}
	}()
}

// shutdownGrace is how long a cancelled process may take to wind down
// before it is ended.
const shutdownGrace = 10 * time.Second

// forceExit ends a process whose shutdown stalled, logging every goroutine's
// stack first so the call that ignored cancellation can be found.
func forceExit(logger *zap.Logger, tty *term.State, reason string) {
	buf := make([]byte, 256<<10)
	buf = buf[:runtime.Stack(buf, true)]
	logger.Warn("Encerramento forçado: o processo não terminou após o cancelamento",
		zap.String("reason", reason), zap.ByteString("goroutines", buf))
	_ = logger.Sync()
	if tty != nil {
		_ = term.Restore(int(os.Stdin.Fd()), tty) //#nosec G115 -- a file descriptor fits in int
	}
	os.Exit(143)
}

func main() {
	// Registered first so it runs last: after every other deferred shutdown
	// step, /restart replaces this process with the installed chatcli.
	defer cli.ExecPendingRestart()

	// Opt the legacy Windows console into ANSI/VT processing before anything
	// prints (spinners, colors, \r repaints). No-op elsewhere and on handles
	// that are not a console.
	utils.EnableVirtualTerminal()

	// Create ~/.chatcli owner-only, and repair modes older versions left
	// open, before anything writes there: the logger creates its directory
	// (lumberjack uses 0755) and every store below follows. A failure is
	// reported once translations are loaded; it never blocks the start.
	stateRootErr := utils.EnsureStateRoot()

	// A headless browser launched for a JS-rendered fetch is closed on a
	// clean exit here, and by its watcher when this process ends any other
	// way (os.Exit, a crash, a kill).
	plugins.EnableBrowserReaper(browserReaperSubcommand)
	defer plugins.ShutdownRenderBrowser()

	installAtRestKeyProvider(os.Args[1:])

	// Check for subcommands (server, connect) before processing standard flags.
	// These subcommands have their own flag sets and should not go through cli.Parse().
	if dispatchSubcommand() {
		return
	}

	args := cli.PreprocessArgs(os.Args[1:])
	opts, err := cli.Parse(args)
	if err != nil {
		_ = loadDotenvThenI18n()
		fmt.Fprintln(os.Stderr, err)
		fmt.Fprintln(os.Stderr, i18n.T("help.usage.parse_error_hint"))
		os.Exit(2)
	}

	reportDotenvBootstrap(bootstrapEnvironment(replTrustPrompt(opts)))
	if stateRootErr != nil {
		fmt.Fprintln(os.Stderr, i18n.T("state.root.repair_failed", stateRootErr))
	}

	if opts.Version {
		printVersionInfo()
		return
	}
	if opts.Help {
		cli.PrintUsage(os.Stdout)
		return
	}

	// Resolve the UI theme now that .env is loaded (CHATCLI_THEME may live
	// only in the dotenv file, after the theme package's own init ran).
	theme.InitFromEnv()

	logger, err := utils.InitializeLogger()
	if err != nil {
		// CORREÇÃO: Usar Println com i18n.T
		fmt.Println(i18n.T("main.error_logger_init", err))
		os.Exit(1)
	}

	// Silence Go's default logger to prevent http2/net internal messages
	// (e.g. "RoundTrip retrying after failure") from leaking to stderr.
	log.SetOutput(io.Discard)

	config.InitGlobal(logger)
	config.Global.Load()
	logDotenvResolution(logger)
	utils.ApplyGlobalTLSTrust(logger)
	utils.LogStartupInfo(logger)

	defer func() {
		if err := logger.Sync(); err != nil {
			// On Windows, syncing stdout/stderr returns "invalid handle" error.
			// This is a known zap issue; ignore it safely.
			msg := err.Error()
			if !strings.Contains(msg, "/dev/stdout") &&
				!strings.Contains(msg, "/dev/stderr") &&
				!strings.Contains(msg, "invalid argument") &&
				!strings.Contains(msg, "inappropriate ioctl") {
				fmt.Fprintf(os.Stderr, "Erro ao fechar logger: %v\n", err)
			}
		}
	}()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	llmManager, err := manager.NewLLMManager(logger)
	if err != nil {
		logger.Fatal("Erro ao inicializar o LLMManager", zap.Error(err))
	}

	availableProviders := llmManager.GetAvailableProviders()
	if len(availableProviders) == 0 && (opts.PromptFlagUsed || cli.HasStdin()) {
		logger.Warn("Nenhum provedor LLM configurado via .env, dependendo de flags para funcionar.")
	} else if len(availableProviders) == 0 {
		fmt.Println(i18n.T("main.error_no_provider"))
		fmt.Println("Tip: use /auth login anthropic | openai-codex to authenticate via OAuth.")
	}

	chatCLI, err := cli.NewChatCLI(ctx, llmManager, logger)
	if err != nil {
		logger.Fatal("Erro ao inicializar o ChatCLI", zap.Error(err))
	}

	chatCLI.UserMaxTokens = opts.MaxTokens

	targetProvider := opts.Provider
	if targetProvider == "" {
		targetProvider = chatCLI.Provider
	}

	applyStackSpotFlags(llmManager, targetProvider, opts, logger)

	if err := chatCLI.ApplyOverrides(ctx, llmManager, opts.Provider, opts.Model); err != nil {
		// CORREÇÃO: Usar Fprintln com i18n.T
		fmt.Fprintln(os.Stderr, i18n.T("main.error_apply_overrides", err))
		logger.Error("Erro fatal ao aplicar overrides de provider/model via flags", zap.Error(err))
		os.Exit(1)
	}

	installSignalHandlers(chatCLI.CanInterrupt, chatCLI.CancelOperation, cancel, logger)

	if chatCLI.HandleOneShotOrFatal(ctx, opts) {
		return
	}

	chatCLI.Start(ctx)
}

// runSubcommand handles the 'server' and 'connect' subcommands.
// These have their own initialization flow separate from the standard CLI.
func runSubcommand(subcmd string, args []string) {
	_ = loadDotenvThenI18n()
	theme.InitFromEnv()

	// Long-running services also log to stderr in a container, where
	// nobody reads the rotated file (see utils.InitializeServiceLogger).
	initLogger := utils.InitializeLogger
	switch subcmd {
	case "server", "serve", "gateway":
		initLogger = utils.InitializeServiceLogger
	}
	logger, err := initLogger()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}

	config.InitGlobal(logger)
	config.Global.Load()
	// stdout carries the JSON-RPC protocol on `acp`/`mcp-server`: the dotenv
	// outcome goes to the log, never to the wire.
	logDotenvResolution(logger)
	utils.ApplyGlobalTLSTrust(logger)

	defer func() {
		if err := logger.Sync(); err != nil {
			msg := err.Error()
			if !strings.Contains(msg, "/dev/stdout") &&
				!strings.Contains(msg, "/dev/stderr") &&
				!strings.Contains(msg, "invalid argument") &&
				!strings.Contains(msg, "inappropriate ioctl") {
				fmt.Fprintf(os.Stderr, "Error closing logger: %v\n", err)
			}
		}
	}()

	llmMgr, err := manager.NewLLMManager(logger)
	if err != nil {
		logger.Fatal("Failed to initialize LLMManager", zap.Error(err))
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	switch subcmd {
	case "server", "serve":
		if err := cmd.RunServer(args, llmMgr, logger); err != nil && !helpRequested(err) {
			logger.Fatal("Server failed", zap.Error(err))
		}
	case "connect":
		if err := cmd.RunConnect(ctx, args, llmMgr, logger); err != nil && !helpRequested(err) {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "watch":
		if err := cmd.RunWatch(ctx, args, llmMgr, logger); err != nil && !helpRequested(err) {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "mcp-server", "mcp-serve": // mcp-serve kept as a back-compat alias
		if err := cmd.RunMCPServe(args, llmMgr, logger); err != nil {
			logger.Fatal("MCP server failed", zap.Error(err))
		}
	case "acp":
		if err := cmd.RunACP(args, llmMgr, logger); err != nil {
			logger.Fatal("ACP server failed", zap.Error(err))
		}
	case "gateway":
		if err := cmd.RunGateway(args, llmMgr, logger); err != nil {
			logger.Fatal("Gateway failed", zap.Error(err))
		}
	case "tool":
		if err := cmd.RunTool(ctx, args, llmMgr, logger); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "web":
		if err := cmd.RunWeb(args, llmMgr, logger); err != nil && !helpRequested(err) {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	}
}

// helpRequested reports a flag set's answer to -h/--help: its usage is
// already printed, so the subcommand exits successfully instead of failing.
func helpRequested(err error) bool { return errors.Is(err, flag.ErrHelp) }

// runUpdateSubcommand handles `chatcli update [check]` — a superfície
// one-shot do /update para scripts e automação. Boot e contrato de exit code
// vivem em cli.UpdateSubcommandMain (testável); aqui resta só o os.Exit.
func runUpdateSubcommand(args []string) {
	if code := cli.UpdateSubcommandMain(args); code != 0 {
		os.Exit(code)
	}
}

// runStorageSubcommand runs `chatcli storage` without booting a provider:
// the store inventory and curation need the environment (state root,
// TTLs) and the logger, nothing else.
func runStorageSubcommand(args []string) {
	_ = loadDotenvThenI18n()
	theme.InitFromEnv()

	logger, err := utils.InitializeLogger()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = logger.Sync() }()

	config.InitGlobal(logger)
	config.Global.Load()
	logDotenvResolution(logger)

	if err := cmd.RunStorage(context.Background(), args, logger); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

// runEvalSubcommand runs `chatcli eval`: the offline evaluation harness.
// Only `eval run` boots an LLM manager, and only for the judge — the
// candidate runs as a subprocess of this same binary. Ctrl+C stops
// scheduling new trials and kills the ones running.
func runEvalSubcommand(args []string) {
	_ = loadDotenvThenI18n()
	theme.InitFromEnv()

	logger, err := utils.InitializeLogger()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}

	config.InitGlobal(logger)
	config.Global.Load()
	logDotenvResolution(logger)
	utils.ApplyGlobalTLSTrust(logger)

	var llmMgr manager.LLMManager
	if cmd.EvalNeedsLLM(args) {
		if llmMgr, err = manager.NewLLMManager(logger); err != nil {
			fmt.Fprintln(os.Stderr, i18n.T("evals.cmd.judge_boot", err))
			os.Exit(cmd.EvalExitUsage)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := cmd.RunEval(ctx, args, llmMgr, logger, os.Stdout, os.Stderr)
	stop()
	_ = logger.Sync()
	os.Exit(code)
}

// runDashSubcommand runs `chatcli dash`: the live telemetry dashboard served
// from a terminal of its own. It boots no provider — it only reads the spool
// the other chatcli processes write, and needs the locale and the theme to
// dress the page.
func runDashSubcommand() {
	_ = loadDotenvThenI18n()
	theme.InitFromEnv()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := cli.RunDashForeground(ctx); err != nil {
		fmt.Fprintln(os.Stderr, i18n.T("dash.cli.failed", err))
		os.Exit(1)
	}
}

// runMindSubcommand serves the decisions page from a terminal of its own.
// --thoughts is the only argument: reasoning text is content, so it is
// asked for by name and never by default.
func runMindSubcommand(args []string) {
	_ = loadDotenvThenI18n()
	theme.InitFromEnv()
	thoughts := false
	for _, arg := range args {
		switch arg {
		case "--thoughts", "-thoughts":
			thoughts = true
		case "-h", "--help", "help":
			fmt.Println(i18n.T("mind.cli.usage"))
			return
		default:
			fmt.Fprintln(os.Stderr, i18n.T("mind.cli.usage"))
			os.Exit(2)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := cli.RunMindForeground(ctx, thoughts); err != nil {
		fmt.Fprintln(os.Stderr, i18n.T("mind.cli.failed", err))
		os.Exit(1)
	}
}

// runGatewayLightSubcommand answers `chatcli gateway <sub>` without
// booting providers or a logger: nothing here runs a model. An argument
// it does not know is an error, never a gateway started by accident.
func runGatewayLightSubcommand(args []string) {
	_ = loadDotenvThenI18n()
	theme.InitFromEnv()
	if len(args) == 1 && cli.GatewayLightCommand(args[0]) {
		return
	}
	if sc, ok := cli.LookupSubcommand("gateway"); ok {
		cli.PrintSubcommandUsage(os.Stderr, sc)
	}
	os.Exit(2)
}

// runDaemonSubcommand handles the "daemon" subcommand. Only its foreground
// `start` boots the providers (the daemon runs agent tasks and prompts);
// stop, status, ping and install stay as light as before.
func runDaemonSubcommand(args []string) {
	_ = loadDotenvThenI18n()
	theme.InitFromEnv()

	logger, err := utils.InitializeLogger()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	defer func() {
		if err := logger.Sync(); err != nil {
			msg := err.Error()
			if !strings.Contains(msg, "/dev/stdout") &&
				!strings.Contains(msg, "/dev/stderr") &&
				!strings.Contains(msg, "invalid argument") &&
				!strings.Contains(msg, "inappropriate ioctl") {
				fmt.Fprintf(os.Stderr, "Error closing logger: %v\n", err)
			}
		}
	}()

	config.InitGlobal(logger)
	config.Global.Load()
	logDotenvResolution(logger)
	utils.ApplyGlobalTLSTrust(logger)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := cmd.RunDaemon(ctx, args, logger); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
