/*
 * ChatCLI - Scheduler: the model of a job and its run report
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
)

// reportingAct stands for an agent run: it answers, says which model it
// ran on and what its tools printed, and records the model it was given.
type reportingAct struct {
	mu         sync.Mutex
	runs       int
	models     []JobModel
	answer     string
	transcript string
	err        error
}

func (a *reportingAct) Type() ActionType                    { return ActionAgentTask }
func (a *reportingAct) ValidateSpec(_ map[string]any) error { return nil }
func (a *reportingAct) Execute(ctx context.Context, _ Action, _ *ExecEnv) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.runs++
	a.models = append(a.models, JobModelFrom(ctx))
	report := RunReportFrom(ctx)
	report.SetModel("CLAUDEAI", "claude-sonnet-5-5")
	report.SetTranscript(a.transcript)
	return ActionResult{Output: a.answer, Err: a.err}
}

func (a *reportingAct) count() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.runs
}

var tester = Owner{Kind: OwnerUser, ID: "tester"}

func decodeToolInput(raw string, in *ToolInput) error { return json.Unmarshal([]byte(raw), in) }

func TestJobCarriesItsModelToTheRun(t *testing.T) {
	act := &reportingAct{answer: "done"}
	s := newDeliveryScheduler(t, NewNoopBridge(), act)
	out, err := NewToolAdapter(s).ScheduleJob(context.Background(), tester,
		`{"name":"pinned","when":"every 20ms","do":"agent: report","model":"CLAUDEAI:claude-sonnet-5-5","fallback":"GOOGLEAI:gemini-3.8-flash, XAI:grok-5"}`)
	if err != nil || !decodeOut(t, out).OK {
		t.Fatalf("schedule: %s, %v", out, err)
	}
	id := decodeOut(t, out).JobID
	until(t, "a run", func() bool { return act.count() >= 1 })
	if err := s.Cancel(id, "done", tester); err != nil {
		t.Fatal(err)
	}
	act.mu.Lock()
	got := act.models[0]
	act.mu.Unlock()
	if got.Model != "CLAUDEAI:claude-sonnet-5-5" || strings.Join(got.Fallback, "|") != "GOOGLEAI:gemini-3.8-flash|XAI:grok-5" {
		t.Fatalf("the run must be given the job's model and fallbacks, got %+v", got)
	}
	job, err := s.Query(id)
	if err != nil {
		t.Fatal(err)
	}
	if show := RenderShow(job); !strings.Contains(show, "CLAUDEAI:claude-sonnet-5-5") || !strings.Contains(show, "XAI:grok-5") {
		t.Errorf("/jobs show must name the model and the fallbacks:\n%s", show)
	}
}

// The answer is the result; what the tools printed is kept beside it, and
// the model the run ended on is recorded.
func TestRunReportIsStoredWithTheExecution(t *testing.T) {
	act := &reportingAct{answer: "3 open PRs", transcript: "[exec] gh pr list\n#1\n#2\n#3\n3 open PRs"}
	s := newDeliveryScheduler(t, NewNoopBridge(), act)
	out, _ := NewToolAdapter(s).ScheduleJob(context.Background(), tester, `{"name":"digest","when":"every 20ms","do":"agent: list"}`)
	id := decodeOut(t, out).JobID
	until(t, "a run", func() bool {
		j, err := s.Query(id)
		return err == nil && len(j.History) >= 1
	})
	_ = s.Cancel(id, "done", tester)
	job, _ := s.Query(id)
	h := job.History[0]
	if h.Output != "3 open PRs" || !strings.Contains(h.Transcript, "gh pr list") || h.Model != "CLAUDEAI / claude-sonnet-5-5" {
		t.Fatalf("answer, transcript and model must each be stored, got %+v", h)
	}
}

// A run that worked with tools and then answers the silent marker stays
// silent: the marker is compared with the answer, not with the answer
// after everything the tools printed.
func TestSilentAnswerAfterToolOutputSendsNothing(t *testing.T) {
	bridge := &chatBridge{CLIBridge: NewNoopBridge()}
	act := &reportingAct{answer: SilentMarker, transcript: "[exec] check incidents\nnone\n" + SilentMarker}
	s := newDeliveryScheduler(t, bridge, act)
	out, _ := NewToolAdapter(s).ScheduleJob(context.Background(), tester,
		`{"name":"incidents","when":"every 20ms","do":"agent: check","deliver":"telegram"}`)
	id := decodeOut(t, out).JobID
	until(t, "two runs", func() bool { return act.count() >= 2 })
	_ = s.Cancel(id, "done", tester)
	if msgs := bridge.messages(); len(msgs) != 0 {
		t.Fatalf("a silent answer must send nothing, got %q", msgs)
	}
}

func TestModelBelongsToActionsThatCallAModel(t *testing.T) {
	for _, tc := range []struct {
		in      string
		wantErr string
	}{
		{`{"name":"a","when":"every 1h","do":"agent: x","model":"m"}`, ""},
		{`{"name":"b","when":"every 1h","do":"/run x","model":"P:m"}`, ""},
		{`{"name":"c","when":"every 1h","do":"llm: say hi","model":"m"}`, ""},
		{`{"name":"d","when":"every 1h","do":"shell: date","model":"m"}`, "only a job that runs an agent or a prompt"},
		{`{"name":"e","when":"every 1h","do":"agent: x","model":"two words"}`, "not a model name"},
		{`{"name":"f","when":"every 1h","do":"agent: x","model":"CLAUDEAI:"}`, "a provider needs its model"},
		{`{"name":"g","when":"every 1h","do":"agent: x","fallback":["a","b","c","d"]}`, "at most 3"},
	} {
		var in ToolInput
		if err := decodeToolInput(tc.in, &in); err != nil {
			t.Fatalf("%s: %v", tc.in, err)
		}
		_, err := buildJobFromInput(&in, tester)
		switch {
		case tc.wantErr == "" && err != nil:
			t.Errorf("%s: unexpected error %v", tc.in, err)
		case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
			t.Errorf("%s: want an error with %q, got %v", tc.in, tc.wantErr, err)
		}
	}
}

func TestEditChangesAndRemovesTheModel(t *testing.T) {
	var in ToolInput
	if err := decodeToolInput(`{"name":"a","when":"every 1h","do":"agent: x","model":"P:one","fallback":"Q:two"}`, &in); err != nil {
		t.Fatal(err)
	}
	job, err := buildJobFromInput(&in, tester)
	if err != nil {
		t.Fatal(err)
	}
	str := func(s string) *string { return &s }

	// A new action keeps the model of the one it replaces.
	if _, _, err := applyPatch(job, &JobPatch{Do: str("agent: y")}); err != nil {
		t.Fatal(err)
	}
	if m := ModelOf(job.Action); m.Model != "P:one" || len(m.Fallback) != 1 {
		t.Fatalf("replacing the action must keep the model, got %+v", m)
	}
	if _, changed, err := applyPatch(job, &JobPatch{Model: str("R:three")}); err != nil || !changed {
		t.Fatalf("edit model: %v, changed=%v", err, changed)
	}
	if m := ModelOf(job.Action); m.Model != "R:three" || m.Fallback[0] != "Q:two" {
		t.Fatalf("only the model changes, got %+v", m)
	}
	none := FlexStrings{"none"}
	if _, _, err := applyPatch(job, &JobPatch{Model: str("none"), Fallback: &none}); err != nil {
		t.Fatal(err)
	}
	if m := ModelOf(job.Action); !m.IsZero() {
		t.Fatalf("\"none\" goes back to the session's model, got %+v", m)
	}
	if (&JobPatch{Model: str("x")}).IsEmpty() || (&JobPatch{Fallback: &none}).IsEmpty() {
		t.Error("a patch that changes the model is not empty")
	}
	// An action that calls no model cannot be given one.
	shell := testShellJob("s", "date", true)
	if _, _, err := applyPatch(shell, &JobPatch{Model: str("m")}); err == nil {
		t.Error("a shell job takes no model")
	}
}

func TestBotSpecCarriesModelAndFallback(t *testing.T) {
	in, err := BotSpec{Name: "b", Instructions: "x", When: "every 1h", Model: "P:m", Fallback: FlexStrings{"Q:n"}}.JobInput()
	if err != nil {
		t.Fatal(err)
	}
	job, err := buildJobFromInput(&in, tester)
	if err != nil {
		t.Fatal(err)
	}
	if m := ModelOf(job.Action); m.Model != "P:m" || m.Fallback[0] != "Q:n" {
		t.Fatalf("got %+v", m)
	}
}

func TestRunReportIsNilSafe(t *testing.T) {
	var r *RunReport
	r.SetModel("P", "m")
	r.SetTranscript("x")
	if model, transcript := r.Snapshot(); model != "" || transcript != "" {
		t.Fatal("a nil report holds nothing")
	}
	if RunReportFrom(context.Background()) != nil || !JobModelFrom(context.Background()).IsZero() {
		t.Fatal("a context that is not a job's carries neither")
	}
	if ctx := WithJobModel(context.Background(), JobModel{}); !JobModelFrom(ctx).IsZero() {
		t.Fatal("no model choice attaches nothing")
	}
}

// A run that needed an approval is a failed run and is not retried.
func TestRunThatNeededApprovalFailsWithoutRetry(t *testing.T) {
	act := &reportingAct{err: errors.Join(ErrNeedsApproval, errors.New("refused: @coder exec"))}
	s := newDeliveryScheduler(t, NewNoopBridge(), act)
	out, _ := NewToolAdapter(s).ScheduleJob(context.Background(), tester, `{"name":"blocked","when":"+20ms","do":"agent: x","max_retries":3}`)
	id := decodeOut(t, out).JobID
	until(t, "the job failed", func() bool {
		j, err := s.Query(id)
		return err == nil && j.Status == StatusFailed
	})
	if act.count() != 1 {
		t.Fatalf("a run that needs approval must not be retried, ran %d times", act.count())
	}
}
