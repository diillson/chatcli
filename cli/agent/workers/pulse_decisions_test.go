/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package workers

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/pkg/pulse"
	"go.uber.org/zap"
)

// decisionsSince returns a reader of the decisions made after it was
// created. Decisions are journaled whether or not anything records.
func decisionsSince(t *testing.T) func(area, subject string) []pulse.Event {
	t.Helper()
	seq := func(ev pulse.Event) uint64 {
		n, _ := strconv.ParseUint(strings.TrimPrefix(ev.ID, "decision-"), 10, 64)
		return n
	}
	var mark uint64
	for _, ev := range pulse.Default().RecentDecisions(0) {
		if s := seq(ev); s > mark {
			mark = s
		}
	}
	return func(area, subject string) []pulse.Event {
		var out []pulse.Event
		for _, ev := range pulse.Default().RecentDecisions(0) {
			if seq(ev) > mark && ev.Name == area && ev.Attrs["subject"] == subject {
				out = append(out, ev)
			}
		}
		return out
	}
}

func reasons(evs []pulse.Event) []string {
	out := make([]string, 0, len(evs))
	for _, ev := range evs {
		out = append(out, ev.Attrs["verdict"]+":"+ev.Attrs["reason"])
	}
	return out
}

func wantReasons(t *testing.T, got []pulse.Event, want ...string) {
	t.Helper()
	if strings.Join(reasons(got), ",") != strings.Join(want, ",") {
		t.Fatalf("decisions = %v, want %v", reasons(got), want)
	}
}

// Every limit that stops one agent from asking another is named, and the
// decision hangs from the asking agent's run.
func TestConsultLimitsAreExplained(t *testing.T) {
	llm := fixedReply("never called")
	ctx := askerContext(t, "coder-dx", llm)
	read := decisionsSince(t)
	ask := func(ctx context.Context, to string) {
		executeConsult(ctx, askCall(map[string]interface{}{"to": to, "question": "q"}))
	}

	ask(ctx, "coder-dx")
	wantReasons(t, read(pulse.AreaDelegate, "coder-dx"), "blocked:"+reasonSelf)
	ask(ctx, "orchestrator")
	wantReasons(t, read(pulse.AreaDelegate, "orchestrator"), "blocked:"+reasonNotConsultable)
	ask(ctx, "nobody-dx")
	wantReasons(t, read(pulse.AreaDelegate, "nobody-dx"), "blocked:"+reasonUnknownAgent)

	ask(context.WithValue(ctx, consultChainKey{}, []string{"reviewer"}), "reviewer")
	ask(withSubagentContext(ctx, subagentContext{LLMClient: llm, Depth: DefaultSubagentMaxDepth}), "reviewer")
	got := read(pulse.AreaDelegate, "reviewer")
	wantReasons(t, got, "blocked:"+reasonCycle, "blocked:"+reasonMaxDepth)
	if got[0].Attrs["asker"] != "coder-dx" || got[0].Parent == "" {
		t.Fatalf("a refusal names who asked and belongs to its run: %+v", got[0])
	}

	// A call outside an agent loop is a wiring error, not a decision.
	ask(context.Background(), "tester")
	if got := read(pulse.AreaDelegate, "tester"); len(got) != 0 {
		t.Fatalf("no decision without an agent loop: %+v", got)
	}
}

func TestConsultAskedThenCappedIsExplained(t *testing.T) {
	ctx := askerContext(t, "coder-dc", fixedReply("ok"))
	read := decisionsSince(t)
	for i := 0; i <= ConsultMaxPerRun; i++ {
		executeConsult(ctx, askCall(map[string]interface{}{"to": "planner", "question": "q"}))
	}
	got := read(pulse.AreaDelegate, "planner")
	if len(got) != ConsultMaxPerRun+1 {
		t.Fatalf("one decision per question: %v", reasons(got))
	}
	if got[0].Attrs["reason"] != reasonAsked || got[0].Attrs["verdict"] != pulse.VerdictUsed || got[0].Attrs["review"] != "false" {
		t.Fatalf("a question that ran: %+v", got[0])
	}
	if last := got[len(got)-1]; last.Attrs["reason"] != reasonQuestionCap || last.Attrs["verdict"] != pulse.VerdictBlocked {
		t.Fatalf("the question past the limit: %+v", last)
	}
}

func TestConsultSilenceIsExplained(t *testing.T) {
	old := consultTimeout
	consultTimeout = 40 * time.Millisecond
	defer func() { consultTimeout = old }()
	silent := &scriptedClient{reply: func(ctx context.Context, _ []models.Message) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}}
	read := decisionsSince(t)
	executeConsult(askerContext(t, "coder-ds", silent), askCall(map[string]interface{}{"to": "tester", "question": "q"}))
	wantReasons(t, read(pulse.AreaDelegate, "tester"), "used:"+reasonAsked, "blocked:"+reasonTimeout)
}

func TestSubagentDepthAndUnknownAgentAreExplained(t *testing.T) {
	read := decisionsSince(t)
	t.Setenv("CHATCLI_AGENT_SUBAGENT_MAX_DEPTH", "1")
	ctx := withSubagentContext(context.Background(), subagentContext{Depth: 1, LLMClient: &simpleStubClient{reply: "x"}, Logger: zap.NewNop()})
	if _, err := runSubagent(ctx, delegateArgs{Prompt: "x"}); err == nil {
		t.Fatal("depth limit")
	}
	got := read(pulse.AreaDelegate, "subagent")
	wantReasons(t, got, "blocked:"+reasonMaxDepth)
	if got[0].Attrs["depth"] != "2" || got[0].Attrs["max"] != "1" {
		t.Fatalf("depth evidence: %+v", got[0].Attrs)
	}

	d := NewDispatcher(NewRegistry(), &mockLLMManager{client: &mockLLMClient{responses: []string{"done"}}},
		DispatcherConfig{MaxWorkers: 1, WorkerTimeout: time.Second}, zap.NewNop())
	d.Dispatch(context.Background(), []AgentCall{{Agent: "ghost-dx", Task: "t", ID: "1"}})
	wantReasons(t, read(pulse.AreaDelegate, "ghost-dx"), "blocked:"+reasonUnknownAgent)
}

func TestBlockedWorkerToolsSayWhichRuleBlockedThem(t *testing.T) {
	read := decisionsSince(t)
	resolved := []resolvedToolCall{{Subcmd: "dx-forbidden"}, {Subcmd: "write"}, {Subcmd: "dx-worn"}, {Subcmd: "read"}}
	allowed := map[string]bool{"write": true, "read": true, "dx-worn": true}
	validated, _ := classifyToolCalls(resolved, allowed, map[string]int{"dx-worn": maxBlockedRetries}, WorkerReActConfig{ReadOnly: true})
	decideBlockedTools(context.Background(), validated)

	wantReasons(t, read(pulse.AreaTool, "dx-forbidden"), "blocked:"+reasonNotAllowed)
	wantReasons(t, read(pulse.AreaTool, "write"), "blocked:"+reasonReadOnly)
	wantReasons(t, read(pulse.AreaTool, "dx-worn"), "blocked:"+reasonPermanentlyBlocked)
	if got := read(pulse.AreaTool, "read"); len(got) != 0 {
		t.Fatalf("a call that runs is not a decision: %+v", got)
	}
}

// What a worker starts with is reported by size only: the recalled text
// never leaves the prompt.
func TestWorkerSessionContextIsReportedBySize(t *testing.T) {
	read := decisionsSince(t)
	t.Cleanup(func() { RegisterWorkerContextProvider(nil) })

	RegisterWorkerContextProvider(func(string) string { return "RECALLED-SECRET" })
	prompt := buildWorkerSystemPrompt(context.Background(), WorkerReActConfig{}, false, "task")
	if !strings.Contains(prompt, "RECALLED-SECRET") {
		t.Fatal("the block still reaches the worker")
	}
	RegisterWorkerContextProvider(func(string) string { return "  " })
	buildWorkerSystemPrompt(context.Background(), WorkerReActConfig{}, false, "task")

	got := read(pulse.AreaContext, subjectSessionContext)
	wantReasons(t, got, "used:"+reasonTaskMatched, "skipped:"+reasonNothingRelevant)
	if got[0].Attrs["chars"] != strconv.Itoa(len("RECALLED-SECRET")) {
		t.Fatalf("size evidence: %+v", got[0].Attrs)
	}
	for k, v := range got[0].Attrs {
		if strings.Contains(v, "RECALLED") {
			t.Fatalf("recalled text leaked in %s", k)
		}
	}
}

// thoughtsOf collects the reasoning events published while fn runs, with
// content shared or not.
func thoughtsOf(t *testing.T, shared bool, fn func()) []pulse.Event {
	t.Helper()
	bus := pulse.Default()
	ch, cancel := bus.Subscribe(64)
	bus.SetEnabled(true)
	bus.SetContentShared(shared)
	defer func() { bus.SetContentShared(false); bus.SetEnabled(false); cancel() }()
	fn()
	var out []pulse.Event
	for {
		select {
		case ev := <-ch:
			if ev.Kind == pulse.KindDecision && ev.Name == pulse.AreaThought {
				out = append(out, ev)
			}
		case <-time.After(150 * time.Millisecond):
			return out
		}
	}
}

// A worker's reasoning reaches the decisions page under its own run: the
// model's reasoning blocks, and what it wrote before acting. Its final
// answer is not reasoning, and nothing is published unless asked.
func TestWorkerThinkingIsSharedOnlyWhenAsked(t *testing.T) {
	ctx := askerContext(t, "tester-th", fixedReply("x"))
	blocks := []models.ThinkingBlock{{Type: "thinking", Thinking: "native reasoning", Signature: "s"}}

	if got := thoughtsOf(t, false, func() { shareWorkerThinking(ctx, blocks, "I will read the file first", true) }); len(got) != 0 {
		t.Fatalf("nobody asked: %+v", got)
	}
	got := thoughtsOf(t, true, func() {
		shareWorkerThinking(ctx, blocks, "I will read the file first", true)
		shareWorkerThinking(ctx, nil, "the final answer", false)
	})
	if len(got) != 2 {
		t.Fatalf("native reasoning and the words before acting: %+v", got)
	}
	if got[0].Attrs["text"] != "native reasoning" || got[1].Attrs["text"] != "I will read the file first" || got[0].Parent == "" {
		t.Fatalf("thoughts of the worker's run: %+v", got)
	}
}
