/*
 * ChatCLI - Scheduler: job edit and run-now tests
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func patchOf(t *testing.T, raw string) JobPatch {
	t.Helper()
	var p JobPatch
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestApplyPatchChangesOnlyWhatIsSent(t *testing.T) {
	owner := Owner{Kind: OwnerUser, ID: "tester"}
	base, err := buildJobFromInput(&ToolInput{
		Name: "digest", When: "every 1h", Do: "agent: summarize the day", Description: "daily digest",
		Skills: []string{"clean-code"}, Tools: FlexStrings{"mcp:github"},
		Deliver: FlexStrings{"telegram"}, DeliverOn: "change", MaxRetries: 3,
	}, owner)
	if err != nil {
		t.Fatal(err)
	}

	// Nothing but the schedule.
	job := base.Clone()
	sched, act, err := applyPatch(job, ptr(patchOf(t, `{"when":"every 30m"}`)))
	if err != nil || !sched || act {
		t.Fatalf("schedule-only patch: sched=%v act=%v err=%v", sched, act, err)
	}
	if job.Schedule.Interval != 30*time.Minute || job.Description != "daily digest" ||
		job.Delivery.On != DeliverOnChange || job.Budget.MaxRetries != 3 {
		t.Fatalf("only the schedule may change, got %+v", job)
	}

	// A new action keeps the grants it can use; the live job's payload is
	// never the map being written to.
	job = base.Clone()
	if _, act, err = applyPatch(job, ptr(patchOf(t, `{"do":"/run summarize the week"}`))); err != nil || !act {
		t.Fatalf("action patch: %v", err)
	}
	if job.Action.Type != ActionSlashCmd || strings.Join(job.Action.PayloadStringSlice(PayloadTools), ",") != "mcp:github" {
		t.Fatalf("the tools must follow the job to the new action, got %+v", job.Action)
	}
	if _, has := job.Action.Payload[payloadSkills]; has {
		t.Error("skills only belong to an agent: action and must not follow to a slash command")
	}
	if strings.Join(base.Action.PayloadStringSlice(PayloadTools), ",") != "mcp:github" {
		t.Error("patching a copy must not touch the job it was copied from")
	}

	// Removing things.
	job = base.Clone()
	if _, _, err = applyPatch(job, ptr(patchOf(t, `{"tools":"none","skills":[],"deliver":[],"max_retries":0,"i_know":true,"notify":true,"description":" new "}`))); err != nil {
		t.Fatal(err)
	}
	if len(job.Action.PayloadStringSlice(PayloadTools)) != 0 || job.Delivery != nil || job.Budget.MaxRetries != 0 ||
		!job.DangerousConfirmed || job.Tags["notify"] != "on" || job.Description != "new" {
		t.Fatalf("the removals did not take: %+v", job)
	}
	if _, has := job.Action.Payload[payloadSkills]; has {
		t.Error("an empty skills list removes the skills")
	}

	// Only the mode; then only the targets.
	job = base.Clone()
	if _, _, err = applyPatch(job, ptr(patchOf(t, `{"deliver_on":"failure"}`))); err != nil ||
		job.Delivery.On != DeliverOnFailure || job.Delivery.Targets[0] != "telegram" {
		t.Fatalf("mode-only patch: %+v, %v", job.Delivery, err)
	}
	if _, _, err = applyPatch(job, ptr(patchOf(t, `{"deliver":"slack:C1","timeout":"10 min"}`))); err != nil ||
		job.Delivery.On != DeliverOnFailure || job.Delivery.Targets[0] != "slack:C1" || job.Budget.ActionTimeout != 10*time.Minute {
		t.Fatalf("targets-only patch: %+v, %v", job.Delivery, err)
	}

	for name, bad := range map[string]string{
		"an unreadable schedule":            `{"when":"whenever"}`,
		"an unreadable action":              `{"do":""}`,
		"tools on a job that runs no agent": `{"do":"shell: ls","tools":["mcp"]}`,
		"a mode without a target":           `{"deliver":"none","deliver_on":"change"}`,
		"a zero timeout":                    `{"timeout":"0s"}`,
		"negative retries":                  `{"max_retries":-1}`,
	} {
		if _, _, err := applyPatch(base.Clone(), ptr(patchOf(t, bad))); err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
}

func ptr(v JobPatch) *JobPatch { return &v }

func TestUpdateEditsAQueuedJobInPlace(t *testing.T) {
	act := &scriptedAct{script: []ActionResult{{Output: "done"}}}
	s := newDeliveryScheduler(t, NewNoopBridge(), act)
	owner := Owner{Kind: OwnerUser, ID: "tester"}
	adapter := NewToolAdapter(s)
	out, err := adapter.ScheduleJob(context.Background(), owner,
		`{"name":"digest","when":"+1h","do":"agent: summarize","tools":"mcp:github"}`)
	if err != nil || !decodeOut(t, out).OK {
		t.Fatalf("schedule: %s, %v", out, err)
	}
	id := decodeOut(t, out).JobID

	if _, err := s.Update(id, JobPatch{}, owner); err == nil {
		t.Fatal("an empty patch must be refused")
	}
	if _, err := s.Update(id, patchOf(t, `{"description":"x"}`), Owner{Kind: OwnerAgent, ID: "someone-else"}); !errors.Is(err, ErrNotAuthorized) {
		t.Fatalf("an agent that does not own the job must not edit it, got %v", err)
	}
	if _, err := s.Update("nope", patchOf(t, `{"description":"x"}`), owner); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("got %v", err)
	}
	// An edit that would not pass as a new job changes nothing.
	if _, err := s.Update(id, patchOf(t, `{"when":"whenever"}`), owner); err == nil {
		t.Fatal("an unreadable schedule must be refused")
	}

	// By name, through the tool: schedule and delivery change, the job
	// stays the same job.
	edited, err := adapter.EditJob(context.Background(), owner,
		`{"id":"digest","when":"+50ms","deliver":"telegram","deliver_on":"failure","description":"edited"}`)
	if err != nil || !decodeOut(t, edited).OK {
		t.Fatalf("edit: %s, %v", edited, err)
	}
	got := decodeOut(t, edited)
	if got.JobID != id || got.Job.Description != "edited" || got.Job.Delivery.On != DeliverOnFailure ||
		strings.Join(got.Job.Action.PayloadStringSlice(PayloadTools), ",") != "mcp:github" {
		t.Fatalf("the edit must keep the job's identity and untouched fields, got %+v", got.Job)
	}
	// The new schedule is the one in the queue: the job fires in 50ms,
	// not in an hour.
	j := waitForStatus(t, s, id, StatusCompleted)
	if act.count() != 1 {
		t.Fatalf("the job must have fired once on its new schedule, ran %d", act.count())
	}
	if _, err := s.Update(id, patchOf(t, `{"description":"late"}`), owner); !errors.Is(err, ErrJobTerminal) {
		t.Fatalf("a finished job cannot be edited, got %v (job %s)", err, j.Status)
	}

	if bad, err := adapter.EditJob(context.Background(), owner, `{"when":"+1m"}`); err != nil || decodeOut(t, bad).OK {
		t.Fatalf("an edit without an id must fail in the reply, got %s, %v", bad, err)
	}
}

func TestUpdateKeepsAPausedJobPausedAndSurvivesRestart(t *testing.T) {
	cfg := DefaultConfig()
	cfg.DataDir = t.TempDir()
	cfg.AuditEnabled = false
	cfg.SnapshotInterval = 0
	cfg.WALGCInterval = 0
	owner := Owner{Kind: OwnerUser, ID: "tester"}
	boot := func() *Scheduler {
		s, err := New(cfg, NewNoopBridge(), SchedulerDeps{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		_ = s.Actions().Register(&scriptedAct{script: []ActionResult{{Output: "done"}}})
		if err := s.Start(context.Background()); err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := boot()
	out, err := NewToolAdapter(s).ScheduleJob(context.Background(), owner, `{"name":"held","when":"+1h","do":"agent: go"}`)
	if err != nil || !decodeOut(t, out).OK {
		t.Fatalf("schedule: %s, %v", out, err)
	}
	id := decodeOut(t, out).JobID
	if err := s.Pause(id, "hold", owner); err != nil {
		t.Fatal(err)
	}
	edited, err := s.Update(id, patchOf(t, `{"when":"every 15m","deliver":"telegram"}`), owner)
	if err != nil {
		t.Fatal(err)
	}
	if edited.Status != StatusPaused {
		t.Fatalf("editing a paused job must not put it back in the queue, got %s", edited.Status)
	}
	if _, err := s.RunNow(id, owner); !errors.Is(err, ErrJobBusy) {
		t.Fatalf("a paused job is resumed before it is run, got %v", err)
	}
	s.DrainAndShutdown(2 * time.Second)

	s = boot()
	defer s.DrainAndShutdown(2 * time.Second)
	j, err := s.Query(id)
	if err != nil {
		t.Fatal(err)
	}
	if j.Schedule.Interval != 15*time.Minute || j.Delivery == nil || j.Delivery.Targets[0] != "telegram" || j.Status != StatusPaused {
		t.Fatalf("the edit must survive a restart, got %+v", j)
	}
}

func TestRunNowFiresAheadOfScheduleAndKeepsRecurring(t *testing.T) {
	act := &scriptedAct{script: []ActionResult{{Output: "done"}}}
	s := newDeliveryScheduler(t, NewNoopBridge(), act)
	owner := Owner{Kind: OwnerUser, ID: "tester"}
	adapter := NewToolAdapter(s)
	out, err := adapter.ScheduleJob(context.Background(), owner, `{"name":"hourly","when":"every 1h","do":"agent: go"}`)
	if err != nil || !decodeOut(t, out).OK {
		t.Fatalf("schedule: %s, %v", out, err)
	}
	id := decodeOut(t, out).JobID
	if act.count() != 0 {
		t.Fatal("an hourly job must not have fired yet")
	}
	ran, err := adapter.RunJobNow(context.Background(), owner, `{"id":"hourly"}`)
	if err != nil || !decodeOut(t, ran).OK {
		t.Fatalf("run now: %s, %v", ran, err)
	}
	until(t, "the job fired ahead of its schedule", func() bool { return act.count() == 1 })
	// It went back to its schedule: pending again, an hour away.
	until(t, "the job is queued for its next cycle", func() bool {
		j, qErr := s.Query(id)
		return qErr == nil && j.Status == StatusPending && time.Until(j.NextFireAt) > 30*time.Minute
	})
	if _, err := s.RunNow("nope", owner); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("got %v", err)
	}
	if err := s.Cancel(id, "done", owner); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RunNow(id, owner); !errors.Is(err, ErrJobTerminal) {
		t.Fatalf("a cancelled job cannot be run, got %v", err)
	}
}

// Edit and run-now reach a job that lives in the daemon.
func TestDaemonEditsAndRunsJobs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the daemon listens on a UNIX socket")
	}
	cfg := DefaultConfig()
	cfg.DataDir = t.TempDir()
	cfg.AuditEnabled = false
	cfg.SnapshotInterval = 0
	cfg.WALGCInterval = 0
	s, err := New(cfg, NewNoopBridge(), SchedulerDeps{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	act := &scriptedAct{script: []ActionResult{{Output: "done"}}}
	_ = s.Actions().Register(act)
	sockDir, err := os.MkdirTemp("", "cs")
	if err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(sockDir, "s.sock")
	d := NewDaemon(s, socket, nil)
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
	out, err := client.Enqueue(ctx, owner, ToolInput{Name: "remote", When: "every 1h", Do: "agent: go"})
	if err != nil || out == nil || !out.OK {
		t.Fatalf("enqueue: %+v, %v", out, err)
	}

	patch := patchOf(t, `{"description":"edited remotely","deliver":"telegram"}`)
	patch.ID = string(out.JobID)
	edited, err := client.Update(ctx, owner, patch)
	if err != nil || edited.Description != "edited remotely" || edited.Delivery == nil {
		t.Fatalf("update through the daemon: %+v, %v", edited, err)
	}
	patch = patchOf(t, `{"when":"whenever"}`)
	patch.ID = string(out.JobID)
	if _, err := client.Update(ctx, owner, patch); err == nil {
		t.Fatal("the daemon must refuse an unreadable schedule")
	}
	if _, err := client.RunNow(ctx, owner, out.JobID); err != nil {
		t.Fatalf("run now through the daemon: %v", err)
	}
	until(t, "the job fired in the daemon", func() bool { return act.count() == 1 })
	if _, err := client.RunNow(ctx, owner, "nope"); err == nil {
		t.Fatal("an unknown job must be an error")
	}
}
