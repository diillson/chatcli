/*
 * ChatCLI - Scheduler: the trail of a run
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package scheduler

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// trailingAct stands for an agent run that reports its steps: a model
// that refuses, the model it moves to, a tool call, an answer.
type trailingAct struct {
	mu  sync.Mutex
	err error
}

func (a *trailingAct) Type() ActionType                    { return ActionAgentTask }
func (a *trailingAct) ValidateSpec(_ map[string]any) error { return nil }
func (a *trailingAct) Execute(ctx context.Context, _ Action, _ *ExecEnv) ActionResult {
	a.mu.Lock()
	err := a.err
	a.mu.Unlock()
	trail := TrailFrom(ctx)
	trail.Model("OPENROUTER", "tiny")
	trail.ModelRefused("OPENROUTER", "tiny", "out of credit: add credit to the account")
	if err != nil {
		return ActionResult{Err: err}
	}
	trail.Model("CLAUDEAI", "claude-sonnet-5-5")
	trail.Tool(ToolStep{Tool: "@coder exec", Args: "gh pr list --token sk-ant-api03-abcdefghijklmnopqrstuvwxyz0123456789", Status: TrailOK, Output: "#1\n#2", Started: time.Now(), Duration: 40 * time.Millisecond})
	trail.Answer("2 open PRs")
	return ActionResult{Output: "2 open PRs"}
}

func kindsOf(steps []TrailEntry) string {
	kinds := make([]string, 0, len(steps))
	for _, e := range steps {
		kinds = append(kinds, string(e.Kind))
	}
	return strings.Join(kinds, " ")
}

// A run leaves its steps in order, each with its time, and the delivery
// of its result stays with it. A secret in a tool's arguments is not
// written.
func TestRunLeavesItsStepsInTheTrail(t *testing.T) {
	bridge := &chatBridge{CLIBridge: NewNoopBridge()}
	act := &trailingAct{}
	s := newDeliveryScheduler(t, bridge, act)
	out, err := NewToolAdapter(s).ScheduleJob(context.Background(), tester,
		`{"name":"digest","when":"every 20ms","do":"agent: list","deliver":"telegram"}`)
	if err != nil {
		t.Fatal(err)
	}
	id := decodeOut(t, out).JobID
	until(t, "a delivered run", func() bool { return len(bridge.messages()) >= 1 })
	_ = s.Cancel(id, "done", tester)

	entries, offset, err := s.Trail().Read(id)
	if err != nil || offset == 0 {
		t.Fatalf("read: %d bytes, %v", offset, err)
	}
	runs := GroupTrail(entries)
	first := runs[0]
	want := "run.started model model.refused model tool answer run.ended delivery"
	if got := kindsOf(first.Steps); got != want {
		t.Fatalf("steps of a run:\n got %s\nwant %s", got, want)
	}
	if !first.Finished() || first.Outcome != OutcomeSuccess || first.Model != "CLAUDEAI:claude-sonnet-5-5" || first.Name != "digest" {
		t.Errorf("the run must carry how it ended and on what, got %+v", first)
	}
	for i, e := range first.Steps {
		if e.Time.IsZero() || e.Run != first.ID {
			t.Errorf("step %d has no time or run: %+v", i, e)
		}
	}
	tool := first.Steps[4]
	if tool.Tool != "@coder exec" || tool.DurationMS != 40 || strings.Contains(tool.Detail, "sk-ant-api03") {
		t.Errorf("a tool step names the tool and its duration, and never a secret: %+v", tool)
	}
	if d := first.Steps[7]; d.Detail != "telegram" || d.Status != TrailSent {
		t.Errorf("the delivery names its target and what became of it: %+v", d)
	}

	// The trail goes away with the job's record.
	if _, err := s.Prune(PruneFilter{}); err != nil {
		t.Fatal(err)
	}
	if left, _, _ := s.Trail().Read(id); len(left) != 0 {
		t.Errorf("a pruned job keeps no trail, %d steps left", len(left))
	}
}

// Why a run failed is one word: what a chart groups by.
func TestFailedRunSaysWhy(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{fmt.Errorf("scheduler: %w. Refused: exec rm", ErrNeedsApproval), ReasonNeedsApproval},
		{errors.New("provider OPENROUTER refused the run"), ReasonProvider},
	}
	for _, c := range cases {
		act := &trailingAct{err: c.err}
		s := newDeliveryScheduler(t, NewNoopBridge(), act)
		out, _ := NewToolAdapter(s).ScheduleJob(context.Background(), tester, `{"name":"failing","when":"+10ms","do":"agent: go"}`)
		id := decodeOut(t, out).JobID
		until(t, "the failed run", func() bool {
			j, err := s.Query(id)
			return err == nil && j.Status.IsTerminal()
		})
		entries, _, _ := s.Trail().Read(id)
		runs := GroupTrail(entries)
		last := runs[len(runs)-1]
		if last.Outcome != OutcomeFailed || last.Reason != c.want || last.Error == "" {
			t.Errorf("%v: want reason %s, got %+v", c.err, c.want, last)
		}
	}
	if got := failureReason(OutcomeFailed, errors.New("boom"), false); got != ReasonTask {
		t.Errorf("a failure of the task itself: %s", got)
	}
	if got := failureReason(OutcomeTimeout, context.DeadlineExceeded, true); got != ReasonTimeout {
		t.Errorf("a run out of time: %s", got)
	}
}

// A follower sees the steps written after it started, of jobs that
// appear while it follows too, and stops with its context.
func TestFollowSeesNewSteps(t *testing.T) {
	store := NewTrailStore(t.TempDir(), nil)
	store.Append(TrailEntry{Job: "aaaa", Run: "1", Kind: TrailRunStarted})
	_, offset, _ := store.Read("aaaa")

	ctx, cancel := context.WithCancel(context.Background())
	var mu sync.Mutex
	var seen []string
	done := make(chan struct{})
	go func() {
		defer close(done)
		store.Follow(ctx, map[JobID]int64{"aaaa": offset}, func() []JobID { return []JobID{"aaaa", "bbbb"} }, 5*time.Millisecond, func(e TrailEntry) {
			mu.Lock()
			seen = append(seen, string(e.Job)+":"+string(e.Kind))
			mu.Unlock()
		})
	}()
	store.Append(TrailEntry{Job: "aaaa", Run: "1", Kind: TrailAnswer, Text: "hi"})
	store.Append(TrailEntry{Job: "bbbb", Run: "1", Kind: TrailRunStarted})
	until(t, "both steps", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(seen) == 2
	})
	cancel()
	<-done
	mu.Lock()
	defer mu.Unlock()
	// A pass reads one job at a time, so steps of different jobs written
	// during a pass can come out in either order: only the set is fixed.
	sort.Strings(seen)
	if got := strings.Join(seen, " "); got != "aaaa:answer bbbb:run.started" {
		t.Errorf("only what was written after the cursor, and the new job from its start: %s", got)
	}
}

// The file stays bounded: past the limit the oldest runs go, whole.
func TestTrailDropsItsOldestRuns(t *testing.T) {
	store := NewTrailStore(t.TempDir(), nil)
	big := strings.Repeat("x", 4000)
	for run := 0; run < 700; run++ {
		id := fmt.Sprintf("r%03d", run)
		store.Append(TrailEntry{Job: "job1", Run: id, Kind: TrailRunStarted})
		store.Append(TrailEntry{Job: "job1", Run: id, Kind: TrailAnswer, Text: big})
	}
	info, err := os.Stat(store.path("job1"))
	if err != nil || info.Size() > trailMaxBytes+8192 {
		t.Fatalf("the file must stay near its limit, got %d bytes, %v", info.Size(), err)
	}
	entries, _, _ := store.Read("job1")
	runs := GroupTrail(entries)
	if len(runs) == 0 || len(runs) >= 700 {
		t.Fatalf("old runs must be dropped, %d kept", len(runs))
	}
	if first := runs[0]; first.Steps[0].Kind != TrailRunStarted || len(first.Steps) != 2 {
		t.Errorf("what is kept starts at the start of a run: %+v", first.Steps)
	}
	if last := runs[len(runs)-1]; last.ID != "r699" {
		t.Errorf("the newest run is kept, got %s", last.ID)
	}
	// An id that cannot name a file writes nothing and reads nothing.
	store.Append(TrailEntry{Job: "../escape", Run: "1", Kind: TrailRunStarted})
	if got, _, err := store.Read("../escape"); len(got) != 0 || err != nil {
		t.Errorf("an unsafe id must be ignored, got %d steps, %v", len(got), err)
	}
	var none *RunTrail
	none.Model("P", "m")
	none.Tool(ToolStep{})
	none.Answer("x")
	none.end(ExecutionResult{}, nil)
}

func TestSummarizeTrail(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.Local)
	at := func(daysAgo int) time.Time { return now.AddDate(0, 0, -daysAgo) }
	run := func(id string, start time.Time, outcome Outcome, reason string, ms int64, steps ...TrailEntry) []TrailEntry {
		out := []TrailEntry{{Time: start, Job: "j", Run: id, Kind: TrailRunStarted}}
		for _, s := range steps {
			s.Time, s.Job, s.Run = start, "j", id
			out = append(out, s)
		}
		if outcome != "" {
			out = append(out, TrailEntry{Time: start, Job: "j", Run: id, Kind: TrailRunEnded, Status: string(outcome), Reason: reason, DurationMS: ms, Model: "CLAUDEAI:claude-sonnet-5-5", Tokens: 100, Cost: 0.01})
		}
		return out
	}
	var entries []TrailEntry
	entries = append(entries, run("old", at(20), OutcomeFailed, ReasonTask, 9000)...)
	entries = append(entries, run("a", at(3), OutcomeSuccess, "", 1000,
		TrailEntry{Kind: TrailTool, Tool: "@coder exec", Status: TrailOK, DurationMS: 100},
		TrailEntry{Kind: TrailTool, Tool: "@coder exec", Status: TrailError, DurationMS: 300},
		TrailEntry{Kind: TrailTool, Tool: "@websearch", Status: TrailBlocked, DurationMS: 5},
		TrailEntry{Kind: TrailDelivery, Detail: "telegram", Status: TrailSent})...)
	entries = append(entries, run("b", at(1), OutcomeSuccess, "", 3000, TrailEntry{Kind: TrailModelRefused})...)
	entries = append(entries, run("c", at(0), OutcomeFailed, ReasonProvider, 2000, TrailEntry{Kind: TrailDelivery, Detail: "telegram", Status: TrailNotSent})...)
	entries = append(entries, run("d", at(0), "", "", 0)...)

	runs := GroupTrail(entries)
	if got := LastRuns(runs, 2); len(got) != 2 || got[1].ID != "d" {
		t.Fatalf("the newest runs: %+v", got)
	}
	st := SummarizeTrail(runs, at(7), now)
	if st.Runs != 3 || st.Succeeded != 2 || st.Failed != 1 || st.Unfinished != 1 {
		t.Fatalf("counts in the window: %+v", st)
	}
	if st.AvgMS != 2000 || st.P50MS != 2000 || st.P95MS != 3000 || st.MaxMS != 3000 {
		t.Errorf("durations: avg %d p50 %d p95 %d max %d", st.AvgMS, st.P50MS, st.P95MS, st.MaxMS)
	}
	if st.Reasons[ReasonProvider] != 1 || st.FailureStreak != 1 || st.Refusals != 1 || st.Sent != 1 || st.NotSent != 1 {
		t.Errorf("reasons, streak, refusals, deliveries: %+v", st)
	}
	if st.Tokens != 300 || st.Models["CLAUDEAI:claude-sonnet-5-5"] != 3 {
		t.Errorf("tokens and models: %+v", st)
	}
	if len(st.Tools) != 2 || st.Tools[0].Tool != "@coder exec" || st.Tools[0].Calls != 2 || st.Tools[0].Errors != 1 || st.Tools[0].AvgMS != 200 || st.Tools[1].Blocked != 1 {
		t.Errorf("tools, most used first: %+v", st.Tools)
	}
	if len(st.Days) != 4 || st.Days[0].Runs != 1 || st.Days[1].Runs != 0 || st.Days[3].Failed != 1 {
		t.Errorf("one entry per day, the empty ones included: %+v", st.Days)
	}
	all := SummarizeTrail(runs, time.Time{}, now)
	if all.Runs != 4 || len(all.Days) != 21 {
		t.Errorf("with no window every finished run counts: %d runs, %d days", all.Runs, len(all.Days))
	}
	if empty := SummarizeTrail(nil, time.Time{}, now); empty.Runs != 0 || empty.Days != nil {
		t.Errorf("no runs, no numbers: %+v", empty)
	}
}

// A run that was under way when its job was pruned still writes the rest of
// its steps. They must not bring the removed trail back.
func TestTrailStaysRemovedWhenARunIsStillWriting(t *testing.T) {
	store := NewTrailStore(t.TempDir(), nil)
	const id = JobID("job-pruned")
	store.Append(TrailEntry{Job: id, Kind: TrailRunStarted})
	if got, _, _ := store.Read(id); len(got) != 1 {
		t.Fatalf("steps before the prune = %d, want 1", len(got))
	}

	store.Remove(id)
	for range 6 {
		store.Append(TrailEntry{Job: id, Kind: TrailRunEnded})
	}
	if left, _, _ := store.Read(id); len(left) != 0 {
		t.Fatalf("a pruned job keeps no trail, %d steps written after the prune", len(left))
	}
	if _, err := os.Stat(store.path(id)); !os.IsNotExist(err) {
		t.Fatalf("the trail file is back: %v", err)
	}

	// Other jobs are not affected.
	store.Append(TrailEntry{Job: "job-alive", Kind: TrailRunStarted})
	if got, _, _ := store.Read("job-alive"); len(got) != 1 {
		t.Fatalf("another job lost its trail: %d steps", len(got))
	}
}
