/*
 * ChatCLI - cmd/daemon.go
 *
 * "chatcli daemon {start|stop|status|ping}" subcommand. Manages the
 * scheduler as a background process bound to a UNIX socket. Daemons
 * are independent of any interactive session — a CLI started later
 * detects the daemon via the socket and becomes a thin client.
 */
package cmd

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/diillson/chatcli/cli"
	"github.com/diillson/chatcli/cli/scheduler"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/llm/manager"
	"go.uber.org/zap"
)

// RunDaemon dispatches the "daemon" subcommand. Returns a terminal
// error suitable for os.Exit mapping upstream.
func RunDaemon(ctx context.Context, args []string, logger *zap.Logger) error {
	return RunDaemonWith(ctx, args, logger, func() (manager.LLMManager, error) {
		return manager.NewLLMManager(logger)
	})
}

// RunDaemonWith is RunDaemon with the model manager's construction handed
// in. Only the foreground `start` calls newManager: the daemon runs agent
// tasks and prompts, so it boots the providers; stop, status, ping and
// install never do.
func RunDaemonWith(ctx context.Context, args []string, logger *zap.Logger, newManager func() (manager.LLMManager, error)) error {
	if len(args) == 0 {
		return daemonUsageError()
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "start":
		return daemonStart(ctx, rest, logger, newManager)
	case "stop":
		return daemonStop(rest, logger)
	case "status":
		return daemonStatus(ctx, rest)
	case "ping":
		return daemonPing(rest)
	case "install":
		return daemonInstall(rest, logger)
	case "help", "-h", "--help":
		return daemonUsageError()
	}
	return fmt.Errorf("daemon: unknown subcommand %q\n%s", sub, daemonUsageText())
}

// ─── start ─────────────────────────────────────────────────────

func daemonStart(ctx context.Context, args []string, logger *zap.Logger, newManager func() (manager.LLMManager, error)) error {
	fs := flag.NewFlagSet("daemon start", flag.ContinueOnError)
	detach := fs.Bool("detach", false, "fork and detach from terminal")
	socket := fs.String("socket", "", "override socket path")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg := scheduler.LoadConfigFromEnv()
	if *socket != "" {
		cfg.DaemonSocket = *socket
	}
	resolvedSocket := scheduler.DefaultSocketPath(cfg)
	if err := scheduler.CheckDaemon(resolvedSocket); err == nil {
		return fmt.Errorf("%s", i18n.T("scheduler.daemon.already_running", resolvedSocket))
	}

	if *detach {
		return daemonStartDetached(resolvedSocket)
	}

	// Foreground: the daemon is a whole chatcli without a terminal, so a
	// job's agent task, prompt, shell command and slash command run here
	// as they do inside an open session.
	mgr, err := newManager()
	if err != nil {
		return fmt.Errorf("daemon: model manager: %w", err)
	}
	// Nothing animates into a log file.
	_ = os.Setenv("CHATCLI_NO_TYPEWRITER", "1")
	chatCLI, err := cli.NewChatCLI(cli.WithSchedulerDaemon(ctx), mgr, logger)
	if err != nil {
		return fmt.Errorf("daemon: boot session: %w", err)
	}
	chatCLI.SetAuditSurface("daemon")
	// Leave like every other surface does: spend saved, caches released,
	// telemetry flushed.
	defer chatCLI.FinalizeSpend(context.WithoutCancel(ctx))

	logger.Info("chatcli daemon starting", zap.String("socket", resolvedSocket))
	return chatCLI.RunSchedulerDaemon(ctx, resolvedSocket)
}

// daemonBootWait bounds how long `start --detach` waits for the socket:
// the daemon boots a whole session, and first waits for the open sessions
// to hand the jobs over.
const daemonBootWait = 90 * time.Second

// daemonStartDetached re-exec's the current binary with the foreground
// `daemon start` subcommand in a detached child process and returns.
func daemonStartDetached(socket string) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("daemon: locate executable: %w", err)
	}
	logPath := filepath.Join(filepath.Dir(socket), "daemon.log")
	_ = os.MkdirAll(filepath.Dir(logPath), 0o750)
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600) // #nosec G304 -- daemon-scoped
	if err != nil {
		return fmt.Errorf("daemon: open log: %w", err)
	}
	cmd := exec.Command(exe, "daemon", "start", "--socket", socket) // #nosec G204 -- exe path is self, flags are operator-provided
	cmd.Stdin = nil
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = detachAttr()
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return fmt.Errorf("daemon: spawn detached: %w", err)
	}
	// Close parent's handle; child keeps its own.
	_ = logFile.Close()

	// A child that dies during boot is reported at once, with the reason
	// it logged, instead of after the whole wait.
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	deadline := time.Now().Add(daemonBootWait)
	for time.Now().Before(deadline) {
		if err := scheduler.CheckDaemon(socket); err == nil {
			_, _ = fmt.Fprintf(os.Stdout, "chatcli daemon started (pid=%d, socket=%s, log=%s)\n",
				cmd.Process.Pid, socket, logPath)
			return nil
		}
		select {
		case <-exited:
			return fmt.Errorf("daemon: exited during boot: %s (log: %s)", lastLogLine(logPath), logPath)
		case <-time.After(150 * time.Millisecond):
		}
	}
	return fmt.Errorf("daemon: started pid=%d but socket %s did not appear within %s (log: %s)",
		cmd.Process.Pid, socket, daemonBootWait, logPath)
}

// lastLogLine returns the last non-empty line of the daemon log: the
// reason a daemon that died during boot gave.
func lastLogLine(path string) string {
	data, err := os.ReadFile(path) // #nosec G304 -- the daemon's own log
	if err != nil {
		return err.Error()
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// ─── stop ──────────────────────────────────────────────────────

func daemonStop(args []string, logger *zap.Logger) error {
	fs := flag.NewFlagSet("daemon stop", flag.ContinueOnError)
	socket := fs.String("socket", "", "override socket path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg := scheduler.LoadConfigFromEnv()
	if *socket != "" {
		cfg.DaemonSocket = *socket
	}
	s := scheduler.DefaultSocketPath(cfg)
	if err := scheduler.CheckDaemon(s); err != nil {
		return fmt.Errorf("daemon: no reachable daemon at %s (%w)", s, err)
	}
	// We send SIGTERM to the PID referenced by <socket>.pid.
	data, err := os.ReadFile(s + ".pid") // #nosec G304 -- daemon-scoped
	if err != nil {
		return fmt.Errorf("daemon: read pid file: %w", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return fmt.Errorf("daemon: parse pid: %w", err)
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return fmt.Errorf("daemon: find process: %w", err)
	}
	if err := proc.Signal(syscall.SIGTERM); err != nil {
		return fmt.Errorf("daemon: send SIGTERM: %w", err)
	}
	// Wait for socket to disappear.
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if scheduler.CheckDaemon(s) != nil {
			_, _ = fmt.Fprintln(os.Stdout, "chatcli daemon stopped")
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	logger.Warn("daemon did not exit within 15s; forcing SIGKILL")
	_ = proc.Signal(syscall.SIGKILL)
	return nil
}

// ─── status / ping / install ──────────────────────────────────

func daemonStatus(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("daemon status", flag.ContinueOnError)
	socket := fs.String("socket", "", "override socket path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg := scheduler.LoadConfigFromEnv()
	if *socket != "" {
		cfg.DaemonSocket = *socket
	}
	sock := scheduler.DefaultSocketPath(cfg)
	if err := scheduler.CheckDaemon(sock); err != nil {
		_, _ = fmt.Fprintln(os.Stdout, "chatcli daemon: not running")
		return nil
	}
	c, err := scheduler.Dial(sock)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	stats, err := c.Stats(ctx)
	if err != nil {
		return err
	}
	model := "none (agent tasks and prompts cannot run)"
	if stats.Model != "" {
		model = stats.Provider + " / " + stats.Model
	}
	_, _ = fmt.Fprintf(os.Stdout, "chatcli daemon\n  socket   : %s\n  uptime   : %s\n  jobs     : %d active, queue=%d\n  wal segs : %d\n  clients  : %d\n  model    : %s\n",
		sock, stats.Uptime, stats.JobsActive, stats.QueueDepth, stats.WALSegments, stats.Connections, model)
	if stats.WantedModel != "" {
		why := "its client could not be built"
		if stats.WantedWhy == scheduler.ModelDriftProviderMissing {
			why = "that provider is not configured in the daemon"
		}
		_, _ = fmt.Fprintf(os.Stdout, "  wanted   : %s / %s (not adopted: %s; see /config or restart the daemon with that provider's credentials)\n",
			stats.WantedProvider, stats.WantedModel, why)
	}
	return nil
}

func daemonPing(args []string) error {
	fs := flag.NewFlagSet("daemon ping", flag.ContinueOnError)
	socket := fs.String("socket", "", "override socket path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg := scheduler.LoadConfigFromEnv()
	if *socket != "" {
		cfg.DaemonSocket = *socket
	}
	if err := scheduler.CheckDaemon(scheduler.DefaultSocketPath(cfg)); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(os.Stdout, "pong")
	return nil
}

// daemonInstall prints the unit that keeps the daemon running across
// logins and reboots, for this platform's init system. It prints and
// installs nothing: where a unit lives and who owns it is the operator's
// call.
func daemonInstall(args []string, logger *zap.Logger) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cfg := scheduler.LoadConfigFromEnv()
	sock := scheduler.DefaultSocketPath(cfg)
	fmt.Println(daemonUnitTemplate(runtime.GOOS, exe, sock, os.Getenv("USER")))
	logger.Info("daemon install: template printed", zap.String("socket", sock))
	_ = args
	return nil
}

// daemonUnitTemplate renders the service definition for goos: a launchd
// agent on macOS, a scheduled task on Windows, a systemd user unit
// elsewhere. The daemon runs as the user, never as root: it reads the
// user's chatcli state and runs the user's jobs.
func daemonUnitTemplate(goos, exe, sock, user string) string {
	switch goos {
	case "darwin":
		return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!-- chatcli scheduler daemon (launchd agent)
     Save as ~/Library/LaunchAgents/ai.chatcli.scheduler.plist, then:
       launchctl load -w ~/Library/LaunchAgents/ai.chatcli.scheduler.plist -->
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>ai.chatcli.scheduler</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>daemon</string>
    <string>start</string>
    <string>--socket</string>
    <string>%s</string>
  </array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
</dict>
</plist>`, exe, sock)
	case "windows":
		return fmt.Sprintf(`:: chatcli scheduler daemon (scheduled task, runs at logon)
schtasks /Create /TN "chatcli scheduler" /SC ONLOGON /RL LIMITED /TR "\"%s\" daemon start --socket \"%s\""`, exe, sock)
	}
	return fmt.Sprintf(`# chatcli scheduler daemon (systemd user unit)
# Save as ~/.config/systemd/user/chatcli-scheduler.service, then:
#   systemctl --user daemon-reload
#   systemctl --user enable --now chatcli-scheduler
# To keep it running while %s is logged out: loginctl enable-linger %s
[Unit]
Description=chatcli scheduler daemon
After=network-online.target

[Service]
Type=simple
ExecStart=%s daemon start --socket %s
Restart=on-failure
RestartSec=5

[Install]
WantedBy=default.target`, user, user, exe, sock)
}

// ─── helpers ──────────────────────────────────────────────────

func daemonUsageError() error {
	return fmt.Errorf("%s", daemonUsageText())
}

func daemonUsageText() string {
	return strings.Join([]string{
		"chatcli daemon {start|stop|status|ping|install} [--socket path] [--detach]",
		"",
		"Examples:",
		"  chatcli daemon start --detach",
		"  chatcli daemon status",
		"  chatcli daemon stop",
	}, "\n")
}
