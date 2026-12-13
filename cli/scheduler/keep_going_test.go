/*
 * ChatCLI - Scheduler: recurring jobs that survive a failed run
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package scheduler

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func recurringJob(t *testing.T, s *Scheduler, raw string) JobID {
	t.Helper()
	out, err := NewToolAdapter(s).ScheduleJob(context.Background(), Owner{Kind: OwnerUser, ID: "tester"}, raw)
	if err != nil || !decodeOut(t, out).OK {
		t.Fatalf("schedule: %s, %v", out, err)
	}
	return decodeOut(t, out).JobID
}

// Without keep_going nothing changes: the first failed run ends the job.
func TestRecurringJobStillEndsOnFailureByDefault(t *testing.T) {
	act := &scriptedAct{script: []ActionResult{{Err: errors.New("boom")}}}
	s := newDeliveryScheduler(t, NewNoopBridge(), act)
	id := recurringJob(t, s, `{"name":"strict","when":"every 20ms","do":"agent: go"}`)
	j := waitForStatus(t, s, id, StatusFailed)
	if act.count() != 1 || j.KeepGoing {
		t.Fatalf("the job must end on its first failed run, ran %d times", act.count())
	}
}

// With keep_going a failed run is a failed cycle: the job fires again, a
// success clears the count, and each failed cycle is told once.
func TestKeepGoingJobSurvivesFailedRuns(t *testing.T) {
	bridge := &chatBridge{CLIBridge: NewNoopBridge()}
	act := &scriptedAct{script: []ActionResult{
		{Err: errors.New("upstream is down")}, {Err: errors.New("upstream is down")}, {Output: "back"}, {Output: "back"},
	}}
	s := newDeliveryScheduler(t, bridge, act)
	id := recurringJob(t, s, `{"name":"resilient","when":"every 20ms","do":"agent: go","keep_going":true,"deliver":"telegram","deliver_on":"failure"}`)
	until(t, "the job ran past its failures", func() bool { return act.count() >= 4 })
	j, err := s.Query(id)
	if err != nil {
		t.Fatal(err)
	}
	if j.Status.IsTerminal() || j.Status == StatusPaused {
		t.Fatalf("two failed runs must not stop a keep-going job, it is %s", j.Status)
	}
	if j.FailureStreak != 0 {
		t.Errorf("a successful run clears the count of failed runs, got %d", j.FailureStreak)
	}
	if msgs := bridge.messages(); len(msgs) != 2 || !strings.Contains(msgs[0], "upstream is down") {
		t.Errorf("each failed cycle is told once, got %q", msgs)
	}
	if !strings.Contains(RenderShow(j), "0") {
		t.Errorf("/jobs show must say how the job handles failure:\n%s", RenderShow(j))
	}
	_ = s.Cancel(id, "done", Owner{Kind: OwnerUser, ID: "tester"})
}

// A job that cannot succeed is paused, not left failing forever, and a
// resume gives it a clean count.
func TestKeepGoingJobIsPausedAfterTooManyFailuresInARow(t *testing.T) {
	bridge := &chatBridge{CLIBridge: NewNoopBridge()}
	act := &scriptedAct{script: []ActionResult{{Err: errors.New("no such server")}}}
	// The action circuit breaker is a different guard (it covers every
	// job of an action type for a cool-down); kept out of the way here so
	// the test sees the job's own limit.
	s := newDeliveryScheduler(t, bridge, act, func(c *Config) { c.BreakerConfig.FailureThreshold = 1000 })
	owner := Owner{Kind: OwnerUser, ID: "tester"}
	id := recurringJob(t, s, `{"name":"broken","when":"every 10ms","do":"agent: go","keep_going":true,"deliver":"telegram"}`)
	j := waitForStatus(t, s, id, StatusPaused)
	if act.count() != FailureStreakLimit || j.FailureStreak != FailureStreakLimit {
		t.Fatalf("the job must be paused at the limit, ran %d times with a streak of %d", act.count(), j.FailureStreak)
	}
	if !strings.Contains(j.PauseReason, "failed runs in a row") || !strings.Contains(j.PauseReason, "no such server") {
		t.Errorf("the pause must say why, got %q", j.PauseReason)
	}
	until(t, "the pause was told", func() bool {
		msgs := bridge.messages()
		return len(msgs) == FailureStreakLimit && strings.Contains(msgs[len(msgs)-1], "paused after")
	})
	time.Sleep(60 * time.Millisecond)
	if act.count() != FailureStreakLimit {
		t.Fatalf("a paused job must not fire, ran %d times", act.count())
	}
	if err := s.Resume(id, owner); err != nil {
		t.Fatal(err)
	}
	until(t, "the resumed job ran again", func() bool { return act.count() > FailureStreakLimit })
	if j, _ = s.Query(id); j.FailureStreak >= FailureStreakLimit {
		t.Errorf("a resumed job starts over, streak is %d", j.FailureStreak)
	}
	_ = s.Cancel(id, "done", owner)
}

func TestKeepGoingOnlyAppliesToRecurringJobs(t *testing.T) {
	owner := Owner{Kind: OwnerUser, ID: "tester"}
	once, err := buildJobFromInput(&ToolInput{Name: "once", When: "+1h", Do: "noop", KeepGoing: true}, owner)
	if err != nil || once.KeepGoing {
		t.Fatalf("a job that fires once has no next time to keep going to: %+v, %v", once, err)
	}
	rec, err := buildJobFromInput(&ToolInput{Name: "rec", When: "every 1h", Do: "noop"}, owner)
	if err != nil {
		t.Fatal(err)
	}
	on, off := true, false
	if _, _, err := applyPatch(rec, &JobPatch{KeepGoing: &on}); err != nil || !rec.KeepGoing {
		t.Fatalf("an edit turns it on: %v", err)
	}
	if rec.Clone().KeepGoing != true {
		t.Fatal("a clone carries the setting")
	}
	// Moving the job to a one-off schedule takes the setting with it.
	once2 := "+5m"
	if _, _, err := applyPatch(rec, &JobPatch{When: &once2}); err != nil || rec.KeepGoing {
		t.Fatalf("a one-off schedule cannot keep going: %v", err)
	}
	rec.KeepGoing = true
	if _, _, err := applyPatch(rec, &JobPatch{KeepGoing: &off}); err != nil || rec.KeepGoing {
		t.Fatalf("an edit turns it off: %v", err)
	}
}
