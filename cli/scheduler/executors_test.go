/*
 * ChatCLI - Scheduler: executor hand-over tests
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package scheduler

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

// writeExecutor plants the record of another process, as that process
// would have written it.
func writeExecutor(t *testing.T, dataDir string, pid int, kind string, started time.Time) string {
	t.Helper()
	dir := filepath.Join(dataDir, executorsDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(ExecutorRecord{PID: pid, Kind: kind, StartedAt: started})
	path := filepath.Join(dir, strconv.Itoa(pid)+".json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// deadPID is a process id no process holds: far above any pid the kernel
// hands out in a test run.
const deadPID = 2_000_000_000

func TestRegisterExecutorIsListedUntilReleased(t *testing.T) {
	dir := t.TempDir()
	release, err := RegisterExecutor(dir, ExecutorSession)
	if err != nil {
		t.Fatal(err)
	}
	live := LiveExecutors(dir)
	if len(live) != 1 || live[0].PID != os.Getpid() || live[0].Kind != ExecutorSession {
		t.Fatalf("this process must be the one executor, got %+v", live)
	}
	release()
	release() // a second release is harmless
	if live := LiveExecutors(dir); len(live) != 0 {
		t.Fatalf("a released executor must be gone, got %+v", live)
	}
}

func TestLiveExecutorsDropsTheDeadAndTheForged(t *testing.T) {
	dir := t.TempDir()
	dead := writeExecutor(t, dir, deadPID, ExecutorDaemon, time.Now())
	// A record whose content names another process than its file does is
	// not believed: here the parent's pid (alive) under a dead pid's name.
	forged := filepath.Join(dir, executorsDirName, strconv.Itoa(deadPID-1)+".json")
	data, _ := json.Marshal(ExecutorRecord{PID: os.Getppid(), Kind: ExecutorDaemon, StartedAt: time.Now()})
	if err := os.WriteFile(forged, data, 0o600); err != nil {
		t.Fatal(err)
	}
	garbage := filepath.Join(dir, executorsDirName, "1.json")
	if err := os.WriteFile(garbage, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	if live := LiveExecutors(dir); len(live) != 0 {
		t.Fatalf("no record here names a live executor, got %+v", live)
	}
	if _, ok := ClaimingDaemon(dir); ok {
		t.Fatal("a dead daemon must not hold the store")
	}
	for _, path := range []string{dead, forged, garbage} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s must have been removed", filepath.Base(path))
		}
	}
}

func TestClaimingDaemonIsTheOldestLiveDaemon(t *testing.T) {
	dir := t.TempDir()
	// The parent process stands in for a daemon started before this one.
	writeExecutor(t, dir, os.Getppid(), ExecutorDaemon, time.Now().Add(-time.Minute))
	release, err := RegisterExecutor(dir, ExecutorDaemon)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	got, ok := ClaimingDaemon(dir)
	if !ok || got.PID != os.Getppid() {
		t.Fatalf("the older daemon holds the claim, got %+v (found %v)", got, ok)
	}
}

func TestAwaitSoleExecutorWaitsForTheOthersToLeave(t *testing.T) {
	dir := t.TempDir()
	release, err := RegisterExecutor(dir, ExecutorDaemon)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	other := writeExecutor(t, dir, os.Getppid(), ExecutorSession, time.Now())

	// While the session stands, the wait ends with it named.
	short, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	remaining, err := AwaitSoleExecutor(short, dir, 10*time.Millisecond)
	cancel()
	if err == nil || len(remaining) != 1 || remaining[0].PID != os.Getppid() {
		t.Fatalf("the wait must time out naming the session, got %+v, %v", remaining, err)
	}

	// The session yields: the wait returns as soon as its record is gone.
	go func() {
		time.Sleep(40 * time.Millisecond)
		_ = os.Remove(other)
	}()
	long, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if remaining, err := AwaitSoleExecutor(long, dir, 10*time.Millisecond); err != nil {
		t.Fatalf("the store is free once the session left, got %+v, %v", remaining, err)
	}
}

// A wrapper embeds the CLIBridge interface and so hides every optional
// method of what it wraps; the finders must still see them.
type skillBridge struct{ CLIBridge }

func (skillBridge) RunAgentTaskWithSkills(context.Context, string, string, bool, []string) (string, error) {
	return "with skills", nil
}

func TestCapabilityFindersLookThroughTheDaemonWrapper(t *testing.T) {
	inner := skillBridge{CLIBridge: NewNoopBridge()}
	wrapped := newDaemonBridge(inner, &Daemon{})
	if _, ok := wrapped.(SkillAwareBridge); ok {
		t.Fatal("the wrapper is expected to hide the capability from a plain assertion")
	}
	sb, ok := AsSkillAware(wrapped)
	if !ok {
		t.Fatal("the capability must be found behind the daemon wrapper")
	}
	if out, _ := sb.RunAgentTaskWithSkills(context.Background(), "", "", false, nil); out != "with skills" {
		t.Fatalf("got %q", out)
	}
	if _, ok := AsSkillAware(NewNoopBridge()); ok {
		t.Fatal("a bridge without the capability must not report it")
	}
	if _, ok := AsSkillAware(nil); ok {
		t.Fatal("a nil bridge has no capability")
	}
}

// modelBridge is a bridge that can run agent tasks: it names its model.
type modelBridge struct{ CLIBridge }

func (modelBridge) ActiveModel() (string, string) { return "ACME", "model-1" }

// The daemon is what runs the jobs. It used to bind its socket around a
// scheduler nobody had started: a job enqueued through it stayed pending
// forever. Start now replays the store and starts the dispatch loops.
func TestDaemonStartRunsTheJobsItAccepts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the daemon listens on a UNIX socket")
	}
	cfg := DefaultConfig()
	cfg.DataDir = t.TempDir()
	cfg.AuditEnabled = false
	cfg.SnapshotInterval = 0
	cfg.WALGCInterval = 0
	cfg.ActionAllowlist[ActionType("fake_act")] = true
	s, err := New(cfg, modelBridge{CLIBridge: NewNoopBridge()}, SchedulerDeps{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	fa := &fakeAct{}
	_ = s.Actions().Register(fa)

	// A UNIX socket path is short; t.TempDir's nested name can exceed it.
	sockDir, err := os.MkdirTemp("", "cs")
	if err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(sockDir, "s.sock")
	d := NewDaemon(s, socket, nil)
	// No s.Start here: starting the scheduler is the daemon's job.
	if err := d.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	client, err := Dial(socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = client.Close()
		_ = d.Stop(2 * time.Second)
		_ = os.RemoveAll(sockDir)
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	owner := Owner{Kind: OwnerUser, ID: "tester"}
	out, err := client.Enqueue(ctx, owner, ToolInput{
		Name:   "fires-in-the-daemon",
		When:   "+50ms",
		Action: &Action{Type: ActionType("fake_act")},
	})
	if err != nil || out == nil || !out.OK {
		t.Fatalf("enqueue through the daemon: %+v, %v", out, err)
	}
	waitForStatus(t, s, out.JobID, StatusCompleted)
	if fa.calls.Load() != 1 {
		t.Fatalf("the action must have run once, ran %d times", fa.calls.Load())
	}

	// The status names the model a bridge that runs agent tasks reports,
	// through the daemon's own wrapper around that bridge.
	stats, err := client.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Provider != "ACME" || stats.Model != "model-1" {
		t.Fatalf("status must name the model, got %q / %q", stats.Provider, stats.Model)
	}

	if client.Closed() {
		t.Fatal("a live connection is not closed")
	}
	_ = d.Stop(2 * time.Second)
	deadline := time.Now().Add(2 * time.Second)
	for !client.Closed() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !client.Closed() {
		t.Fatal("a client must learn that its daemon stopped")
	}
}
