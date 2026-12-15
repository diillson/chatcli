/*
 * ChatCLI - Scheduler: bots and the memory of a recurring job
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * A bot is a recurring agent job with a name a person manages it by:
 * instructions, a schedule, the tools it may call, where its result goes
 * and a memory of its last results. It is a job like any other in the
 * queue, the WAL and the daemon, marked with a reserved tag, so every
 * guarantee a job has (durability, policy, retries, delivery) is a bot's
 * too, and nothing about bots is a second engine. A bot keeps going after
 * a failed run (Job.KeepGoing).
 */
package scheduler

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var endTester = Owner{Kind: OwnerUser, ID: "tester"}

func TestParseEnd(t *testing.T) {
	// A time written without a zone, and a cron expression, are read on the
	// clock of the machine the scheduler runs on.
	loc := time.Local
	now := time.Date(2026, 12, 13, 15, 0, 0, 0, loc) // a Sunday
	at := func(y int, m time.Month, d, h, min, s int) time.Time { return time.Date(y, m, d, h, min, s, 0, loc) }
	cases := []struct {
		in   string
		want time.Time
	}{
		{"", time.Time{}}, {"none", time.Time{}}, {" Never ", time.Time{}}, {"off", time.Time{}},
		{"7d", now.Add(7 * 24 * time.Hour)}, {"36h", now.Add(36 * time.Hour)}, {"2 weeks", now.Add(14 * 24 * time.Hour)},
		{"2026-12-31", at(2026, 12, 31, 23, 59, 59)}, {"31/12/2026", at(2026, 12, 31, 23, 59, 59)},
		{"2026-12-31 18:00", at(2026, 12, 31, 18, 0, 0)}, {"2026-12-31T18:00", at(2026, 12, 31, 18, 0, 0)},
		{"31/12/2026 18:30", at(2026, 12, 31, 18, 30, 0)}, {"2026-12-31 18:00:05", at(2026, 12, 31, 18, 0, 5)},
		{"2026-12-31T18:00:00Z", time.Date(2026, 12, 31, 18, 0, 0, 0, time.UTC)},
		{"18:00", at(2026, 12, 13, 18, 0, 0)},      // later today
		{"09:00", at(2026, 12, 14, 9, 0, 0)},       // already past: tomorrow
		{"0 18 * * 5", at(2026, 12, 18, 18, 0, 0)}, // the next Friday, 18:00
	}
	for _, c := range cases {
		got, err := ParseEnd(c.in, now)
		if err != nil || !got.Equal(c.want) {
			t.Errorf("ParseEnd(%q) = %v, %v; want %v", c.in, got, err, c.want)
		}
	}
	for _, bad := range []string{"2020-01-01", "2026-12-13 14:00", "soon", "99 99 * * *", "12", "-3h"} {
		if got, err := ParseEnd(bad, now); err == nil {
			t.Errorf("ParseEnd(%q) must be refused, got %v", bad, got)
		}
	}
}

// A job with a run limit makes that many runs, then is held with its
// history, and says why.
func TestJobIsHeldAfterItsLastRun(t *testing.T) {
	act := &scriptedAct{script: []ActionResult{{Output: "ok"}}}
	s := newDeliveryScheduler(t, NewNoopBridge(), act)
	id := recurringJob(t, s, `{"name":"three","when":"every 20ms","do":"agent: go","max_runs":3}`)
	j := waitForStatus(t, s, id, StatusPaused)
	time.Sleep(120 * time.Millisecond) // it would have fired again by now
	if act.count() != 3 || j.EndedBy != EndedByRuns || j.RunsLeft() != 0 || !strings.Contains(j.PauseReason, "ran 3 time(s)") {
		t.Fatalf("three runs, then held: ran %d, ended_by=%q, reason=%q", act.count(), j.EndedBy, j.PauseReason)
	}
	if len(j.History) != 3 {
		t.Errorf("an ended job keeps its history, got %d results", len(j.History))
	}

	// Resuming it with the end in place is refused, with the way out.
	if err := s.Resume(id, endTester); !errors.Is(err, ErrJobEnded) || !strings.Contains(err.Error(), "change or remove its end") {
		t.Fatalf("resume at the end: %v", err)
	}
	// A limit it has already reached is refused too.
	two := 2
	if _, err := s.Update(id, JobPatch{MaxRuns: &two}, endTester); err == nil || !strings.Contains(err.Error(), "already ran 3") {
		t.Fatalf("a limit below the runs made: %v", err)
	}
	// Raising the limit puts it back to work, without a resume.
	five := 5
	j, err := s.Update(id, JobPatch{MaxRuns: &five}, endTester)
	if err != nil || j.Status != StatusPending || j.EndedBy != "" || j.PauseReason != "" || j.RunsLeft() != 2 {
		t.Fatalf("a higher limit reopens the job: %+v, %v", j, err)
	}
	j = waitForStatus(t, s, id, StatusPaused)
	if act.count() != 5 || j.EndedBy != EndedByRuns {
		t.Fatalf("two more runs, then held again: ran %d, ended_by=%q", act.count(), j.EndedBy)
	}
	// Removing the limit lets it run on.
	zero := 0
	if _, err := s.Update(id, JobPatch{MaxRuns: &zero}, endTester); err != nil {
		t.Fatal(err)
	}
	until(t, "it runs past the old limit", func() bool { return act.count() >= 7 })
	_ = s.Cancel(id, "done", endTester)
}

// A failed last run ends the job like any other: held at its end, not
// counted towards the pause for failing too often.
func TestAFailedLastRunStillEndsTheJob(t *testing.T) {
	act := &scriptedAct{script: []ActionResult{{Output: "ok"}, {Err: errors.New("boom")}}}
	s := newDeliveryScheduler(t, NewNoopBridge(), act)
	id := recurringJob(t, s, `{"name":"lastfails","when":"every 20ms","do":"agent: go","keep_going":true,"max_runs":2}`)
	j := waitForStatus(t, s, id, StatusPaused)
	if act.count() != 2 || j.EndedBy != EndedByRuns || !strings.Contains(j.PauseReason, "ended:") {
		t.Fatalf("held at its end after a failed last run: ran %d, ended_by=%q, reason=%q", act.count(), j.EndedBy, j.PauseReason)
	}
}

// A job with an end time fires until that moment and is held after it.
func TestJobIsHeldAtItsEndTime(t *testing.T) {
	act := &scriptedAct{script: []ActionResult{{Output: "ok"}}}
	s := newDeliveryScheduler(t, NewNoopBridge(), act)
	id := recurringJob(t, s, `{"name":"timed","when":"every 30ms","do":"agent: go","keep_going":true,"ends":"400ms"}`)
	j := waitForStatus(t, s, id, StatusPaused)
	ran := act.count()
	if ran < 2 || j.EndedBy != EndedByTime || !strings.Contains(j.PauseReason, "reached its end") {
		t.Fatalf("held at its end time: ran %d, ended_by=%q, reason=%q", ran, j.EndedBy, j.PauseReason)
	}
	time.Sleep(120 * time.Millisecond)
	if act.count() != ran {
		t.Errorf("no run after the end: %d → %d", ran, act.count())
	}
	if err := s.Resume(id, endTester); !errors.Is(err, ErrJobEnded) {
		t.Fatalf("resume past the end time: %v", err)
	}
	// Moving the end reopens it; removing it too.
	later := "1h"
	if j, err := s.Update(id, JobPatch{Ends: &later}, endTester); err != nil || j.Status != StatusPending || j.EndAt.Before(time.Now().Add(50*time.Minute)) {
		t.Fatalf("a later end reopens the job: %+v, %v", j, err)
	}
	// The job is firing again by now, and an edit that lands on a run is
	// refused with "try again"; so try again.
	none := "none"
	var reopened *Job
	until(t, "none removes the end", func() bool {
		edited, err := s.Update(id, JobPatch{Ends: &none}, endTester)
		if errors.Is(err, ErrJobBusy) {
			return false
		}
		if err != nil {
			t.Fatalf("none removes the end: %v", err)
		}
		reopened = edited
		return true
	})
	if !reopened.EndAt.IsZero() {
		t.Fatalf("none removes the end: %+v", reopened)
	}
	_ = s.Cancel(id, "done", endTester)
}

// A fire that comes up after the end (the machine was off) does not run.
func TestJobPastItsEndDoesNotFire(t *testing.T) {
	act := &scriptedAct{script: []ActionResult{{Output: "ok"}}}
	s := newDeliveryScheduler(t, NewNoopBridge(), act)
	id := recurringJob(t, s, `{"name":"late","when":"every 1h","do":"agent: go","ends":"1h"}`)
	s.mu.RLock()
	j := s.jobs[id]
	s.mu.RUnlock()
	j.lock()
	j.EndAt = time.Now().Add(-time.Minute)
	j.unlock()
	if _, err := s.RunNow(id, endTester); err != nil {
		t.Fatal(err)
	}
	got := waitForStatus(t, s, id, StatusPaused)
	if act.count() != 0 || got.EndedBy != EndedByTime || got.CycleCount != 0 {
		t.Fatalf("no run past the end: ran %d, ended_by=%q, cycles=%d", act.count(), got.EndedBy, got.CycleCount)
	}
}

func TestAnEndIsForAJobThatRepeats(t *testing.T) {
	s := newDeliveryScheduler(t, NewNoopBridge(), &scriptedAct{script: []ActionResult{{Output: "ok"}}})
	a := NewToolAdapter(s)
	for _, raw := range []string{
		`{"name":"once","when":"+1h","do":"agent: go","max_runs":3}`,
		`{"name":"once","when":"+1h","do":"agent: go","ends":"7d"}`,
		`{"name":"neg","when":"every 1h","do":"agent: go","max_runs":-1}`,
		`{"name":"past","when":"every 1h","do":"agent: go","ends":"2020-01-01"}`,
	} {
		if out, err := a.ScheduleJob(t.Context(), endTester, raw); err == nil && decodeOut(t, out).OK {
			t.Errorf("must be refused: %s → %s", raw, out)
		}
	}
}

// The end reads the same in /jobs show and in /bot show.
func TestDescribeEnd(t *testing.T) {
	at := time.Date(2026, 12, 31, 18, 0, 0, 0, time.Local)
	if got := DescribeEnd(time.Time{}, 0, -1); got != "" {
		t.Errorf("a job with no end says nothing, got %q", got)
	}
	if got := DescribeEnd(at, 10, 3); !strings.Contains(got, "2026-12-31 18:00") || !strings.Contains(got, "10") || !strings.Contains(got, "3") {
		t.Errorf("both halves of the end, got %q", got)
	}
	j := &Job{ID: "j1", Name: "n", Status: StatusPaused, MaxRuns: 2, CycleCount: 2, EndedBy: EndedByRuns,
		Schedule: Schedule{Kind: ScheduleInterval, Interval: time.Hour}}
	if out := RenderShow(j); !strings.Contains(out, DescribeEnd(time.Time{}, 2, 0)) {
		t.Errorf("/jobs show must say when the job ends:\n%s", out)
	}
}
