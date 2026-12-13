/*
 * ChatCLI - Scheduler daemon: the detached process that runs the jobs
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * The scheduler daemon is a whole chatcli without a terminal: it boots the
 * same session a `chatcli gateway` does and runs the jobs with the real
 * bridge, so an agent task, a prompt to the model, a shell command and a
 * slash command fire there exactly as they do inside an open session.
 *
 * Only one process may run the jobs of the data directory. A session that
 * runs them itself yields when a daemon claims the store (see
 * scheduler.RegisterExecutor) and becomes its client; when the daemon goes
 * away the next scheduler command brings the in-process scheduler back.
 * The session's scheduler fields change only inside ensureSchedulerRoute,
 * on the goroutine that is about to use them.
 */
package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/diillson/chatcli/cli/scheduler"
	"github.com/diillson/chatcli/cli/scheduler/builtins"
	"github.com/diillson/chatcli/i18n"
	"go.uber.org/zap"
)

// Timings of the hand-over. Variables so tests can shorten them.
var (
	// schedulerHandoverPoll is how often a session that runs the jobs
	// looks for a daemon claiming the store.
	schedulerHandoverPoll = 2 * time.Second
	// schedulerHandoverTimeout is how long a starting daemon waits for the
	// sessions to yield: their poll, plus the drain of what is running.
	schedulerHandoverTimeout = 45 * time.Second
	// schedulerYieldDrain bounds the drain of a session's in-flight jobs
	// when it yields; what does not finish stays in the store and is
	// replayed by the daemon.
	schedulerYieldDrain = 15 * time.Second
	// schedulerDaemonBootWait is how long a session waits for the socket
	// of a daemon that has claimed the store but is still booting.
	schedulerDaemonBootWait = 10 * time.Second
)

type schedulerDaemonKey struct{}

// WithSchedulerDaemon marks ctx as the boot of the scheduler daemon:
// NewChatCLI then leaves the scheduler alone, and RunSchedulerDaemon
// builds it once the store is this process's alone.
func WithSchedulerDaemon(ctx context.Context) context.Context {
	return context.WithValue(ctx, schedulerDaemonKey{}, true)
}

func isSchedulerDaemonBoot(ctx context.Context) bool {
	v, _ := ctx.Value(schedulerDaemonKey{}).(bool)
	return v
}

// RunSchedulerDaemon runs the scheduler daemon on socket until ctx ends or
// the process is signaled. The ChatCLI must have been built with a
// WithSchedulerDaemon context.
func (cli *ChatCLI) RunSchedulerDaemon(ctx context.Context, socket string) error {
	cli.SetUnattended(true)
	cli.schedulerDaemon = true

	cfg := scheduler.LoadConfigFromEnv()
	cfg.Enabled = true
	if err := scheduler.CheckDaemon(socket); err == nil {
		return fmt.Errorf("%s", i18n.T("scheduler.daemon.already_running", socket))
	}

	release, err := scheduler.RegisterExecutor(cfg.DataDir, scheduler.ExecutorDaemon)
	if err != nil {
		return err
	}
	defer release()

	// Two daemons started together would each wait for the other: the
	// older claim wins and the newer one leaves.
	if older, ok := scheduler.ClaimingDaemon(cfg.DataDir); ok && older.PID != os.Getpid() {
		return fmt.Errorf("%s", i18n.T("scheduler.daemon.claimed", strconv.Itoa(older.PID)))
	}

	cli.logger.Info("scheduler daemon: waiting for open sessions to hand the jobs over",
		zap.String("data_dir", cfg.DataDir))
	waitCtx, cancel := context.WithTimeout(ctx, schedulerHandoverTimeout)
	remaining, err := scheduler.AwaitSoleExecutor(waitCtx, cfg.DataDir, 0)
	cancel()
	if err != nil {
		pids := make([]string, 0, len(remaining))
		for _, r := range remaining {
			pids = append(pids, strconv.Itoa(r.PID))
		}
		return fmt.Errorf("%s", i18n.T("scheduler.daemon.handover_timeout", strings.Join(pids, ", ")))
	}

	bridge := newSchedulerBridge(cli)
	s, err := scheduler.New(cfg, bridge, scheduler.SchedulerDeps{Hooks: cli.hookManager}, cli.logger)
	if err != nil {
		return fmt.Errorf("daemon: build scheduler: %w", err)
	}
	builtins.RegisterAll(s)
	cli.registerPluginSink()
	cli.scheduler = s
	cli.schedulerBridge = bridge
	// An agent run fired by a job can itself schedule, query and cancel.
	pluginsSetAdapter(&schedulerPluginAdapter{cli: cli})

	provider, model := bridge.ActiveModel()
	cli.logger.Info("scheduler daemon: running the jobs with the full session",
		zap.String("socket", socket), zap.String("provider", provider), zap.String("model", model))
	return scheduler.NewDaemon(s, socket, cli.logger).Run(ctx)
}

// ─── the session side: yielding to a daemon, and coming back ───────

// watchSchedulerHandover registers this session as the one running the
// jobs and yields the moment a daemon claims the store.
func (cli *ChatCLI) watchSchedulerHandover(ctx context.Context, s *scheduler.Scheduler, dataDir string) {
	release, err := scheduler.RegisterExecutor(dataDir, scheduler.ExecutorSession)
	if err != nil {
		// Without a record a daemon cannot see this session: say so, and
		// keep running the jobs as before.
		cli.logger.Warn("scheduler: could not record this session as the one running the jobs", zap.Error(err))
		return
	}
	cli.schedulerRelease = release
	// Read here, not in the goroutine: the timings are fixed for the life
	// of this watch.
	poll, drain := schedulerHandoverPoll, schedulerYieldDrain
	go func() {
		ticker := time.NewTicker(poll)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			daemon, ok := scheduler.ClaimingDaemon(dataDir)
			if !ok {
				continue
			}
			cli.logger.Info("scheduler: a daemon is taking the jobs over; this session becomes its client",
				zap.Int("daemon_pid", daemon.PID))
			// Draining closes the scheduler: from here every command sees
			// it closed and ensureSchedulerRoute connects to the daemon.
			s.DrainAndShutdown(drain)
			release()
			cli.markSchedulerDirty()
			return
		}
	}()
}

// ensureSchedulerRoute repairs the session's scheduler before a command
// uses it: a scheduler that yielded to a daemon, or a daemon connection
// that died, is replaced by whatever is right now — the daemon when one is
// up, the in-process scheduler otherwise. It is a pair of nil checks when
// nothing changed.
func (cli *ChatCLI) ensureSchedulerRoute() {
	if cli.schedulerDaemon {
		return
	}
	cli.schedulerRouteMu.Lock()
	defer cli.schedulerRouteMu.Unlock()

	stale := cli.schedulerPending
	if cli.schedulerRemote != nil && cli.schedulerRemote.Closed() {
		_ = cli.schedulerRemote.Close()
		cli.schedulerRemote = nil
		stale = true
	}
	if cli.scheduler != nil && cli.scheduler.IsClosed() {
		cli.scheduler = nil
		if cli.schedulerCancel != nil {
			cli.schedulerCancel()
			cli.schedulerCancel = nil
		}
		stale = true
	}
	if !stale || cli.scheduler != nil || cli.schedulerRemote != nil {
		return
	}
	// The scheduler outlives the command that found it missing: it is
	// rebuilt under the context of the session's first scheduler, which
	// every path that sets schedulerPending has already recorded.
	if cli.schedulerParent == nil {
		return
	}
	cli.schedulerPending = false
	cli.initScheduler(cli.schedulerParent)
}

// yieldSchedulerNow closes the in-process scheduler on the caller's
// goroutine, before it starts a daemon itself: the daemon then finds the
// store free instead of waiting for this session's poll.
func (cli *ChatCLI) yieldSchedulerNow() {
	cli.schedulerRouteMu.Lock()
	defer cli.schedulerRouteMu.Unlock()
	if cli.scheduler != nil {
		cli.scheduler.DrainAndShutdown(schedulerYieldDrain)
		cli.scheduler = nil
	}
	if cli.schedulerCancel != nil {
		cli.schedulerCancel()
		cli.schedulerCancel = nil
	}
	if cli.schedulerRelease != nil {
		cli.schedulerRelease()
		cli.schedulerRelease = nil
	}
	cli.schedulerPending = true
}

// awaitDaemonSocket waits for a booting daemon to answer on socket.
func awaitDaemonSocket(ctx context.Context, socket string, limit time.Duration) bool {
	deadline := time.Now().Add(limit)
	for {
		if scheduler.CheckDaemon(socket) == nil {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// ─── starting and stopping the daemon from inside a session ────────

// runDaemonSubcommand runs `chatcli daemon <args>` with this binary and
// returns what it printed. A variable so tests stand a daemon up in
// process instead of spawning the binary.
var runDaemonSubcommand = execDaemonSubcommand

func execDaemonSubcommand(ctx context.Context, args ...string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, exe, append([]string{"daemon"}, args...)...) // #nosec G204 -- exe is this binary, args are fixed subcommands and the configured socket
	cmd.Stdin = nil
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// SchedulerDaemonStatus describes the scheduler daemon as this session
// sees it.
type SchedulerDaemonStatus struct {
	Running bool   `json:"running"`
	Socket  string `json:"socket"`
	// InProcess is true when no daemon is up and this session runs the
	// jobs itself: they stop when the session closes.
	InProcess bool                   `json:"in_process"`
	Stats     *scheduler.DaemonStats `json:"stats,omitempty"`
}

func (cli *ChatCLI) schedulerSocketPath() string {
	if cli.schedulerSocket != "" {
		return cli.schedulerSocket
	}
	return scheduler.DefaultSocketPath(scheduler.LoadConfigFromEnv())
}

// schedulerDaemonState reports whether a daemon is up, with its figures.
func (cli *ChatCLI) schedulerDaemonState(ctx context.Context) SchedulerDaemonStatus {
	cli.ensureSchedulerRoute()
	st := SchedulerDaemonStatus{Socket: cli.schedulerSocketPath()}
	if c := cli.schedulerRemote; c != nil {
		st.Running = true
		callCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		if stats, err := c.Stats(callCtx); err == nil {
			st.Stats = &stats
		}
		return st
	}
	st.Running = scheduler.CheckDaemon(st.Socket) == nil
	st.InProcess = !st.Running && cli.scheduler != nil
	return st
}

// startSchedulerDaemon starts the detached daemon and moves this session
// onto it. The session's own scheduler yields first, so no job can fire in
// both; if the daemon does not come up the session runs the jobs again.
func (cli *ChatCLI) startSchedulerDaemon(ctx context.Context) (string, error) {
	cli.ensureSchedulerRoute()
	socket := cli.schedulerSocketPath()
	if scheduler.CheckDaemon(socket) == nil {
		return i18n.T("scheduler.daemon.already_running", socket), nil
	}
	// The daemon boots on the model this session is using right now.
	cli.writeRuntimeModelState()
	cli.yieldSchedulerNow()
	out, err := runDaemonSubcommand(ctx, "start", "--detach", "--socket", socket)
	cli.ensureSchedulerRoute()
	if err != nil {
		if out == "" {
			out = err.Error()
		}
		return "", fmt.Errorf("%s", i18n.T("scheduler.daemon.start_failed", out))
	}
	return i18n.T("scheduler.daemon.started", out), nil
}

// stopSchedulerDaemon stops the daemon; this session then runs the jobs
// itself again.
func (cli *ChatCLI) stopSchedulerDaemon(ctx context.Context) (string, error) {
	socket := cli.schedulerSocketPath()
	if scheduler.CheckDaemon(socket) != nil {
		return i18n.T("scheduler.daemon.not_running"), nil
	}
	out, err := runDaemonSubcommand(ctx, "stop", "--socket", socket)
	cli.schedulerRouteMu.Lock()
	cli.schedulerPending = true
	cli.schedulerRouteMu.Unlock()
	// The daemon closes the connection as it leaves; do not wait for the
	// read loop to notice before the next command.
	if c := cli.schedulerRemote; c != nil {
		_ = c.Close()
	}
	cli.ensureSchedulerRoute()
	if err != nil {
		if out == "" {
			out = err.Error()
		}
		return "", fmt.Errorf("%s", i18n.T("scheduler.daemon.stop_failed", out))
	}
	return i18n.T("scheduler.daemon.stopped"), nil
}

// DaemonControl implements plugins.SchedulerDaemonController: the agent
// reads, starts and stops the daemon with one call.
func (a *schedulerPluginAdapter) DaemonControl(ctx context.Context, action string) (string, error) {
	// Inside the daemon there is nothing to start, and stopping it would
	// end the very run that asked.
	if a.cli.schedulerDaemon && action != "status" {
		return "", fmt.Errorf("%s", i18n.T("scheduler.daemon.self_control"))
	}
	var msg string
	var err error
	switch action {
	case "start":
		msg, err = a.cli.startSchedulerDaemon(ctx)
	case "stop":
		msg, err = a.cli.stopSchedulerDaemon(ctx)
	case "restart":
		if _, err = a.cli.stopSchedulerDaemon(ctx); err == nil {
			msg, err = a.cli.startSchedulerDaemon(ctx)
		}
	}
	if err != nil {
		return "", err
	}
	st := a.cli.schedulerDaemonState(ctx)
	if a.cli.schedulerDaemon {
		st.Running, st.InProcess = true, false
	}
	out, err := json.Marshal(struct {
		OK      bool                  `json:"ok"`
		Message string                `json:"message,omitempty"`
		Daemon  SchedulerDaemonStatus `json:"daemon"`
	}{OK: true, Message: msg, Daemon: st})
	if err != nil {
		return "", err
	}
	return string(out), nil
}
