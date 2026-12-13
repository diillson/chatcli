/*
 * ChatCLI - Scheduler daemon: hand-over tests
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/diillson/chatcli/cli/plugins"
	"github.com/diillson/chatcli/cli/scheduler"
	"go.uber.org/zap"
)

// handoverSession builds a session whose scheduler lives in a temp data
// dir, with the hand-over timings shortened.
func handoverSession(t *testing.T) (*ChatCLI, string) {
	t.Helper()
	dataDir := t.TempDir()
	sockDir, err := os.MkdirTemp("", "cs")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHATCLI_SCHEDULER_DATA_DIR", dataDir)
	t.Setenv("CHATCLI_SCHEDULER_DAEMON_SOCKET", filepath.Join(sockDir, "s.sock"))
	t.Setenv("CHATCLI_SCHEDULER_ENABLED", "true")

	prevPoll, prevBoot, prevDrain := schedulerHandoverPoll, schedulerDaemonBootWait, schedulerYieldDrain
	schedulerHandoverPoll, schedulerDaemonBootWait, schedulerYieldDrain = 20*time.Millisecond, 100*time.Millisecond, time.Second
	prevAdapter := pluginsSetAdapter
	pluginsSetAdapter = func(plugins.SchedulerAdapter) {}

	c := &ChatCLI{logger: zap.NewNop()}
	t.Cleanup(func() {
		c.shutdownScheduler()
		schedulerHandoverPoll, schedulerDaemonBootWait, schedulerYieldDrain = prevPoll, prevBoot, prevDrain
		pluginsSetAdapter = prevAdapter
		_ = os.RemoveAll(sockDir)
	})
	return c, dataDir
}

// plantDaemonClaim writes the record a starting daemon leaves, under the
// pid of the test's parent process (alive for the whole test).
func plantDaemonClaim(t *testing.T, dataDir string) string {
	t.Helper()
	dir := filepath.Join(dataDir, "executors")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	pid := os.Getppid()
	data, _ := json.Marshal(scheduler.ExecutorRecord{PID: pid, Kind: scheduler.ExecutorDaemon, StartedAt: time.Now()})
	path := filepath.Join(dir, strconv.Itoa(pid)+".json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("never happened: %s", what)
}

func sessionRecorded(dataDir string) bool {
	for _, rec := range scheduler.LiveExecutors(dataDir) {
		if rec.PID == os.Getpid() && rec.Kind == scheduler.ExecutorSession {
			return true
		}
	}
	return false
}

// A session that runs the jobs must stop the moment a daemon claims the
// store, and run them again once the daemon is gone.
func TestSessionYieldsToADaemonAndComesBack(t *testing.T) {
	c, dataDir := handoverSession(t)
	c.initScheduler(context.Background())
	first := c.scheduler
	if first == nil || c.schedulerRemote != nil {
		t.Fatal("with no daemon the session runs the jobs itself")
	}
	if !sessionRecorded(dataDir) {
		t.Fatal("a session that runs the jobs must be recorded as doing so")
	}

	claim := plantDaemonClaim(t, dataDir)
	eventually(t, "the session's scheduler closes", first.IsClosed)
	eventually(t, "the session's record is removed", func() bool { return !sessionRecorded(dataDir) })

	// The daemon holds the store but does not answer yet: the session
	// must not run the jobs behind its back.
	if c.schedulerEnabled() {
		t.Fatal("no scheduler is usable while the daemon is still booting")
	}
	if c.scheduler != nil || sessionRecorded(dataDir) {
		t.Fatal("the session took the jobs back from a daemon that claimed them")
	}

	// The daemon goes away: the next scheduler command brings the
	// in-process scheduler back.
	if err := os.Remove(claim); err != nil {
		t.Fatal(err)
	}
	if !c.schedulerEnabled() {
		t.Fatal("with the daemon gone the session must run the jobs again")
	}
	if c.scheduler == nil || c.scheduler == first || c.scheduler.IsClosed() {
		t.Fatal("a fresh in-process scheduler is expected")
	}
	if !sessionRecorded(dataDir) {
		t.Fatal("the session runs the jobs again and must be recorded")
	}
}

// A session connected to a daemon that stops must fall back to running the
// jobs itself instead of answering every command with a dead connection.
func TestSessionFallsBackWhenItsDaemonStops(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the daemon listens on a UNIX socket")
	}
	c, dataDir := handoverSession(t)
	socket := os.Getenv("CHATCLI_SCHEDULER_DAEMON_SOCKET")

	cfg := scheduler.LoadConfigFromEnv()
	cfg.AuditEnabled = false
	s, err := scheduler.New(cfg, scheduler.NewNoopBridge(), scheduler.SchedulerDeps{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	d := scheduler.NewDaemon(s, socket, nil)
	if err := d.Start(context.Background()); err != nil {
		t.Fatal(err)
	}

	c.initScheduler(context.Background())
	if c.schedulerRemote == nil || c.scheduler != nil {
		t.Fatal("with a daemon up the session is its client")
	}
	if sessionRecorded(dataDir) {
		t.Fatal("a client of the daemon does not run the jobs")
	}
	if st := c.schedulerDaemonState(context.Background()); !st.Running || st.InProcess || st.Stats == nil {
		t.Fatalf("status must report the daemon with its figures, got %+v", st)
	}

	_ = d.Stop(2 * time.Second)
	remote := c.schedulerRemote
	eventually(t, "the client notices the daemon stopped", remote.Closed)
	if !c.schedulerEnabled() || c.scheduler == nil || c.schedulerRemote != nil {
		t.Fatal("the session must run the jobs itself once its daemon stopped")
	}
	if st := c.schedulerDaemonState(context.Background()); st.Running || !st.InProcess {
		t.Fatalf("status must report the in-process scheduler, got %+v", st)
	}
}

// The daemon's own process never re-routes: it is the scheduler.
func TestDaemonProcessKeepsItsScheduler(t *testing.T) {
	c := &ChatCLI{logger: zap.NewNop(), schedulerDaemon: true, schedulerPending: true}
	c.ensureSchedulerRoute()
	if c.scheduler != nil || c.schedulerRemote != nil {
		t.Fatal("the daemon process must not build a second scheduler")
	}
	c2 := &ChatCLI{logger: zap.NewNop()}
	c2.initScheduler(WithSchedulerDaemon(context.Background()))
	if c2.scheduler != nil || c2.schedulerRemote != nil || c2.schedulerRelease != nil {
		t.Fatal("the daemon's boot must leave the scheduler for RunSchedulerDaemon")
	}
}

func TestDaemonCannotBeControlledFromItsOwnJobs(t *testing.T) {
	a := &schedulerPluginAdapter{cli: &ChatCLI{logger: zap.NewNop(), schedulerDaemon: true}}
	for _, action := range []string{"start", "stop", "restart"} {
		if _, err := a.DaemonControl(context.Background(), action); err == nil {
			t.Errorf("%s from inside the daemon must be refused", action)
		}
	}
	out, err := a.DaemonControl(context.Background(), "status")
	if err != nil || !strings.Contains(out, `"running":true`) {
		t.Fatalf("status inside the daemon reports it running, got %s, %v", out, err)
	}
}

func TestRenderSchedulerDaemonStatus(t *testing.T) {
	stats := &scheduler.DaemonStats{Uptime: "3m0s", JobsActive: 2, QueueDepth: 1, Connections: 1, Provider: "ACME", Model: "model-1"}
	got := renderSchedulerDaemonStatus(SchedulerDaemonStatus{Running: true, Socket: "/tmp/s.sock", Stats: stats})
	for _, want := range []string{"/tmp/s.sock", "3m0s", "ACME / model-1"} {
		if !strings.Contains(got, want) {
			t.Errorf("status misses %q:\n%s", want, got)
		}
	}
	noModel := renderSchedulerDaemonStatus(SchedulerDaemonStatus{Running: true, Stats: &scheduler.DaemonStats{}})
	if strings.Contains(noModel, " / ") {
		t.Errorf("a daemon without a model must say so:\n%s", noModel)
	}
	if renderSchedulerDaemonStatus(SchedulerDaemonStatus{InProcess: true}) == renderSchedulerDaemonStatus(SchedulerDaemonStatus{}) {
		t.Error("in-process and no scheduler at all must read differently")
	}
}

// runDaemon starts RunSchedulerDaemon on a goroutine and returns the
// function that stops it and hands back its error.
func runDaemon(parent context.Context, t *testing.T, c *ChatCLI, socket string) (stop func() error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.WithoutCancel(parent))
	done := make(chan error, 1)
	go func() { done <- c.RunSchedulerDaemon(ctx, socket) }()
	return func() error {
		cancel()
		select {
		case err := <-done:
			return err
		case <-time.After(10 * time.Second):
			t.Fatal("the daemon did not stop")
			return nil
		}
	}
}

// The daemon runs the jobs with the session's real bridge: what used to be
// refused there (anything needing the shell or the model) now runs.
func TestSchedulerDaemonRunsJobsWithTheSessionBridge(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the daemon listens on a UNIX socket")
	}
	_, dataDir := handoverSession(t)
	socket := os.Getenv("CHATCLI_SCHEDULER_DAEMON_SOCKET")
	t.Setenv("HOME", t.TempDir())

	d := &ChatCLI{logger: zap.NewNop(), Provider: "ACME", Model: "model-1"}
	d.initScheduler(WithSchedulerDaemon(context.Background()))
	stop := runDaemon(context.Background(), t, d, socket)
	eventually(t, "the daemon answers on its socket", func() bool { return scheduler.CheckDaemon(socket) == nil })

	if !d.unattended || !d.schedulerDaemon {
		t.Fatal("the daemon runs unattended and knows it is the daemon")
	}
	if rec, ok := scheduler.ClaimingDaemon(dataDir); !ok || rec.PID != os.Getpid() {
		t.Fatalf("the daemon must be recorded as the one running the jobs, got %+v", rec)
	}

	client, err := scheduler.Dial(socket)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	marker := filepath.Join(t.TempDir(), "fired")
	out, err := client.Enqueue(ctx, scheduler.Owner{Kind: scheduler.OwnerUser, ID: "tester"}, scheduler.ToolInput{
		Name: "shell-in-the-daemon",
		When: "+20ms",
		Do:   "shell: echo fired > " + marker,
		// The session's policy asks before a shell command; the job
		// carries the creator's go-ahead, as --i-know does.
		IKnow: true,
	})
	if err != nil || out == nil || !out.OK {
		t.Fatalf("enqueue: %+v, %v", out, err)
	}
	eventually(t, "the shell job runs inside the daemon", func() bool {
		_, err := os.Stat(marker)
		return err == nil
	})

	stats, err := client.Stats(ctx)
	if err != nil || stats.Provider != "ACME" || stats.Model != "model-1" {
		t.Fatalf("the status names the daemon's model, got %+v, %v", stats, err)
	}

	// A second daemon on the same socket is refused.
	if err := (&ChatCLI{logger: zap.NewNop()}).RunSchedulerDaemon(ctx, socket); err == nil {
		t.Fatal("a second daemon on a live socket must be refused")
	}

	if err := stop(); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if _, ok := scheduler.ClaimingDaemon(dataDir); ok {
		t.Fatal("a stopped daemon must release the store")
	}
}

// A daemon must not start while a session still runs the jobs, and must
// give way to a daemon that claimed the store before it.
func TestSchedulerDaemonRefusesToShareTheStore(t *testing.T) {
	_, dataDir := handoverSession(t)
	socket := os.Getenv("CHATCLI_SCHEDULER_DAEMON_SOCKET")
	prev := schedulerHandoverTimeout
	schedulerHandoverTimeout = 150 * time.Millisecond
	t.Cleanup(func() { schedulerHandoverTimeout = prev })
	parent := strconv.Itoa(os.Getppid())
	dir := filepath.Join(dataDir, "executors")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	plant := func(kind string, started time.Time) string {
		data, _ := json.Marshal(scheduler.ExecutorRecord{PID: os.Getppid(), Kind: kind, StartedAt: started})
		path := filepath.Join(dir, parent+".json")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}

	// A session that never yields: the daemon gives up and names it.
	session := plant(scheduler.ExecutorSession, time.Now())
	err := (&ChatCLI{logger: zap.NewNop()}).RunSchedulerDaemon(context.Background(), socket)
	if err == nil || !strings.Contains(err.Error(), parent) {
		t.Fatalf("the daemon must refuse to start and name the session, got %v", err)
	}
	if scheduler.CheckDaemon(socket) == nil {
		t.Fatal("a daemon that could not take the store must not be serving")
	}
	_ = os.Remove(session)

	// An older daemon holds the claim: the newer one leaves at once.
	plant(scheduler.ExecutorDaemon, time.Now().Add(-time.Minute))
	err = (&ChatCLI{logger: zap.NewNop()}).RunSchedulerDaemon(context.Background(), socket)
	if err == nil || !strings.Contains(err.Error(), parent) {
		t.Fatalf("a second daemon must give way to the first, got %v", err)
	}
	for _, rec := range scheduler.LiveExecutors(dataDir) {
		if rec.PID == os.Getpid() {
			t.Fatal("a daemon that did not start must not leave its claim behind")
		}
	}
}

// Starting the daemon from inside a session moves the session onto it;
// stopping it brings the in-process scheduler back.
func TestStartAndStopTheDaemonFromASession(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the daemon listens on a UNIX socket")
	}
	c, dataDir := handoverSession(t)
	socket := os.Getenv("CHATCLI_SCHEDULER_DAEMON_SOCKET")
	t.Setenv("HOME", t.TempDir())

	var stopDaemon func() error
	fail := false
	prev := runDaemonSubcommand
	t.Cleanup(func() { runDaemonSubcommand = prev })
	runDaemonSubcommand = func(ctx context.Context, args ...string) (string, error) {
		switch args[0] {
		case "start":
			if fail {
				return "boom", os.ErrInvalid
			}
			// The session must already have let go of the jobs.
			if sessionRecorded(dataDir) {
				t.Error("the session still held the jobs when the daemon was started")
			}
			d := &ChatCLI{logger: zap.NewNop()}
			stopDaemon = runDaemon(ctx, t, d, socket)
			eventually(t, "the daemon answers", func() bool { return scheduler.CheckDaemon(socket) == nil })
			return "chatcli daemon started", nil
		case "stop":
			return "chatcli daemon stopped", stopDaemon()
		}
		return "", nil
	}

	c.initScheduler(context.Background())
	ctx := context.Background()
	if out, err := c.stopSchedulerDaemon(ctx); err != nil || out == "" || c.scheduler == nil {
		t.Fatalf("stopping when nothing runs is a plain answer, got %q, %v", out, err)
	}

	// A start that fails leaves the session running the jobs.
	fail = true
	if _, err := c.startSchedulerDaemon(ctx); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("a failed start must say why, got %v", err)
	}
	if c.scheduler == nil || c.scheduler.IsClosed() || !sessionRecorded(dataDir) {
		t.Fatal("after a failed start the session must run the jobs again")
	}

	fail = false
	a := &schedulerPluginAdapter{cli: c}
	report, err := a.DaemonControl(ctx, "start")
	if err != nil || !strings.Contains(report, `"running":true`) {
		t.Fatalf("start: %s, %v", report, err)
	}
	if c.schedulerRemote == nil || c.scheduler != nil || sessionRecorded(dataDir) {
		t.Fatal("after start the session is a client of the daemon")
	}
	if out, err := c.startSchedulerDaemon(ctx); err != nil || !strings.Contains(out, socket) {
		t.Fatalf("a second start reports the daemon already running, got %q, %v", out, err)
	}
	c.jobsDaemon(ctx, nil)

	report, err = a.DaemonControl(ctx, "stop")
	if err != nil || !strings.Contains(report, `"in_process":true`) {
		t.Fatalf("stop: %s, %v", report, err)
	}
	if c.scheduler == nil || c.schedulerRemote != nil || !sessionRecorded(dataDir) {
		t.Fatal("after stop the session runs the jobs itself")
	}

	c.jobsDaemon(ctx, []string{"restart"})
	if c.schedulerRemote == nil {
		t.Fatal("restart leaves the daemon running with the session as its client")
	}
	c.jobsDaemon(ctx, []string{"stop"})
	c.jobsDaemon(ctx, []string{"nonsense"})
	if c.scheduler == nil {
		t.Fatal("the session runs the jobs after the last stop")
	}
}
