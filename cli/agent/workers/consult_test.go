/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package workers

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/diillson/chatcli/cli/agent/mail"
	"github.com/diillson/chatcli/cli/agent/runs"
	"github.com/diillson/chatcli/models"
	"go.uber.org/zap"
)

// scriptedClient answers from a function of the conversation and keeps the
// system prompts it was called with.
type scriptedClient struct {
	mu      sync.Mutex
	reply   func(ctx context.Context, history []models.Message) (string, error)
	systems []string
}

func (c *scriptedClient) SendPrompt(ctx context.Context, _ string, history []models.Message, _ int) (string, error) {
	c.mu.Lock()
	if len(history) > 0 {
		c.systems = append(c.systems, history[0].Content)
	}
	c.mu.Unlock()
	return c.reply(ctx, history)
}
func (c *scriptedClient) GetModelName() string { return "scripted" }

func (c *scriptedClient) sawSystem(part string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, s := range c.systems {
		if strings.Contains(s, part) {
			return true
		}
	}
	return false
}

func fixedReply(text string) *scriptedClient {
	return &scriptedClient{reply: func(context.Context, []models.Message) (string, error) { return text, nil }}
}

// askerContext is the context of a working agent that can ask.
func askerContext(t *testing.T, agent string, llm *scriptedClient) context.Context {
	t.Helper()
	ctx, run := runs.NewRegistry(10).Begin(context.Background(), runs.Info{Kind: runs.KindWorker, Agent: agent})
	t.Cleanup(func() { run.End(nil) })
	ctx = withConsultBudget(ctx)
	return withSubagentContext(ctx, subagentContext{LLMClient: llm, LockManager: NewFileLockManager(), Logger: zap.NewNop()})
}

func askCall(args map[string]interface{}) validatedTC {
	return validatedTC{rtc: resolvedToolCall{ID: "a1", Subcmd: consultSubcmd, Native: true, NativeArgs: args}}
}

// exchangeOf returns the newest question from asker to agent and its answer.
func exchangeOf(t *testing.T, asker, agent string) (question, answer mail.Message) {
	t.Helper()
	for _, m := range mail.Default().Recent(0) {
		if answer.ID == "" && m.Kind == mail.KindAnswer && m.From == agent && m.To == asker {
			answer = m
		}
		if m.Kind != mail.KindAnswer && m.From == asker && m.To == agent && m.ID == answer.ReplyTo {
			return m, answer
		}
	}
	t.Fatalf("no recorded exchange between %s and %s", asker, agent)
	return
}

func TestConsult_AnswerComesBackAndIsRecorded(t *testing.T) {
	llm := fixedReply("Use the repository in store/user.go: it already hides the query.")
	ctx := askerContext(t, "coder-a1", llm)
	// Mail addressed to the working reviewer must stay for it.
	if _, err := mail.Default().Send("user", "reviewer", "", "for the working reviewer"); err != nil {
		t.Fatal(err)
	}
	defer mail.Default().Drain("reviewer")

	res := executeConsult(ctx, askCall(map[string]interface{}{"to": "Reviewer", "question": "Where should the query live?", "card_id": "card-7"}))
	if res.failed {
		t.Fatalf("ask failed: %s", res.output)
	}
	if !strings.Contains(res.output, "[answer from reviewer]") || !strings.Contains(res.output, "store/user.go") {
		t.Fatalf("the answer is the tool result: %s", res.output)
	}
	if !llm.sawSystem("YOU ARE BEING CONSULTED") || !llm.sawSystem(`"coder-a1"`) || !llm.sawSystem("READ-ONLY") {
		t.Fatal("the answering agent is told who asks and that it only reads")
	}
	if llm.sawSystem("VERDICT") {
		t.Fatal("a plain question asks for no verdict")
	}

	q, a := exchangeOf(t, "coder-a1", "reviewer")
	if q.Kind != mail.KindQuestion || q.CardID != "card-7" || q.Text != "Where should the query live?" {
		t.Fatalf("question on the record: %+v", q)
	}
	if a.ReplyTo != q.ID || a.CardID != "card-7" || a.Verdict != "" || !strings.Contains(a.Text, "store/user.go") {
		t.Fatalf("answer on the record: %+v", a)
	}
	if n := mail.Default().Pending(); n["coder-a1"] != 0 || n["reviewer"] != 1 {
		t.Fatalf("an exchange is recorded, never queued, and takes nobody's mail: %v", n)
	}
}

func TestConsult_ReviewCarriesAVerdict(t *testing.T) {
	for _, c := range []struct{ reply, verdict, header string }{
		{"1. handler.go:40 ignores the error.\n\nVERDICT: FAIL", mail.VerdictFail, "verdict=FAIL"},
		{"Looks right.\n**Verdict: pass**", mail.VerdictPass, "verdict=PASS"},
		{"VERDICT: FAIL at first, then fixed.\nVERDICT: PASS", mail.VerdictPass, "verdict=PASS"},
		{"I could not tell.", "", "verdict=NONE"},
	} {
		llm := fixedReply(c.reply)
		ctx := askerContext(t, "coder-rv", llm)
		res := executeConsult(ctx, askCall(map[string]interface{}{"to": "reviewer", "question": "Validate the handler change.", "kind": "review"}))
		if res.failed || !strings.Contains(res.output, c.header) {
			t.Fatalf("%q: want %s in %s", c.reply, c.header, res.output)
		}
		if !llm.sawSystem("VERDICT: PASS") {
			t.Fatal("a review tells the agent to end with a verdict")
		}
		q, a := exchangeOf(t, "coder-rv", "reviewer")
		if q.Kind != mail.KindReview || a.Verdict != c.verdict {
			t.Fatalf("%q: recorded %+v / %+v", c.reply, q, a)
		}
	}
}

func TestConsult_Refusals(t *testing.T) {
	llm := fixedReply("never called")
	ask := func(ctx context.Context, to string) string {
		res := executeConsult(ctx, askCall(map[string]interface{}{"to": to, "question": "q"}))
		if !res.failed {
			t.Fatalf("asking %q must be refused: %s", to, res.output)
		}
		return res.output
	}
	ctx := askerContext(t, "coder", llm)
	if out := ask(ctx, "coder"); !strings.Contains(out, "cannot ask itself") {
		t.Fatalf("self: %s", out)
	}
	if out := ask(ctx, "orchestrator"); !strings.Contains(out, "cannot be consulted") {
		t.Fatalf("orchestrator: %s", out)
	}
	if out := ask(ctx, "nobody"); !strings.Contains(out, "reviewer") || !strings.Contains(out, `"nobody"`) {
		t.Fatalf("an unknown agent lists who can be asked: %s", out)
	}
	// reviewer asked coder, who now asks reviewer back: a loop.
	looped := context.WithValue(ctx, consultChainKey{}, []string{"reviewer"})
	if out := ask(looped, "reviewer"); !strings.Contains(out, "would loop") {
		t.Fatalf("cycle: %s", out)
	}
	deep := withSubagentContext(ctx, subagentContext{LLMClient: llm, Depth: DefaultSubagentMaxDepth})
	if out := ask(deep, "reviewer"); !strings.Contains(out, "depth") {
		t.Fatalf("depth: %s", out)
	}
	if out := ask(context.Background(), "reviewer"); !strings.Contains(out, "outside an active agent loop") {
		t.Fatalf("no loop: %s", out)
	}
	if res := executeConsult(ctx, askCall(map[string]interface{}{"to": "reviewer"})); !res.failed {
		t.Fatal("a question is required")
	}
	if len(llm.systems) != 0 {
		t.Fatal("a refused question runs nothing")
	}
}

func TestConsult_BudgetPerRun(t *testing.T) {
	ctx := askerContext(t, "coder-bd", fixedReply("ok"))
	for i := 0; i < ConsultMaxPerRun; i++ {
		if res := executeConsult(ctx, askCall(map[string]interface{}{"to": "planner", "question": "q"})); res.failed {
			t.Fatalf("question %d refused: %s", i+1, res.output)
		}
	}
	res := executeConsult(ctx, askCall(map[string]interface{}{"to": "planner", "question": "q"}))
	if !res.failed || !strings.Contains(res.output, "the limit") {
		t.Fatalf("the question past the limit is refused: %s", res.output)
	}
}

func TestConsult_TimeoutIsReportedAndRecorded(t *testing.T) {
	old := consultTimeout
	consultTimeout = 40 * time.Millisecond
	defer func() { consultTimeout = old }()
	llm := &scriptedClient{reply: func(ctx context.Context, _ []models.Message) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}}
	ctx := askerContext(t, "coder-to", llm)
	res := executeConsult(ctx, askCall(map[string]interface{}{"to": "tester", "question": "Does it pass?"}))
	if !res.failed || !strings.Contains(res.output, "did not answer within") {
		t.Fatalf("a silent agent is a failed question: %s", res.output)
	}
	_, a := exchangeOf(t, "coder-to", "tester")
	if !strings.Contains(a.Text, "[no answer:") {
		t.Fatalf("the record says no answer came: %+v", a)
	}
	for _, r := range runs.Default().Active() {
		if r.Kind == runs.KindConsult && r.Agent == "tester" {
			t.Fatalf("the answering run is over: %+v", r)
		}
	}
}

// The answering agent keeps only the part of its tools that reads.
func TestConsultToolsAreReadOnly(t *testing.T) {
	reg := SetupDefaultRegistry()
	for _, a := range reg.All() {
		tools := consultTools(a)
		if len(tools) == 0 {
			t.Fatalf("%s answers with no tools", a.Type())
		}
		for _, cmd := range tools {
			if isWriteCommand(cmd) || cmd == "delegate" {
				t.Fatalf("%s would answer with %q", a.Type(), cmd)
			}
		}
	}
}

func TestParseConsultArgs(t *testing.T) {
	args, err := parseConsultArgs(nil, `{"cmd":"ask","args":{"agent":"Planner","text":"how?","mode":"validate","card":"card-2"}}`)
	if err != nil || args.To != "planner" || args.Question != "how?" || !args.Review || args.CardID != "card-2" {
		t.Fatalf("text-mode envelope: %+v, %v", args, err)
	}
	if _, err := parseConsultArgs(map[string]interface{}{"question": "q"}, ""); err == nil {
		t.Fatal("a recipient is required")
	}
}

func TestRegisterAgentRegistry(t *testing.T) {
	reg := NewRegistry()
	coder, _ := SetupDefaultRegistry().Get(AgentTypeCoder)
	reg.Register(coder)
	RegisterAgentRegistry(reg)
	defer RegisterAgentRegistry(nil)
	resolve, list := currentAgentResolver()
	if _, ok := resolve("reviewer"); ok {
		t.Fatal("only the registered squad is consulted")
	}
	if names := list(); len(names) != 1 || names[0] != string(AgentTypeCoder) {
		t.Fatalf("names: %v", names)
	}
	RegisterAgentRegistry(nil)
	if resolve, _ = currentAgentResolver(); resolve == nil {
		t.Fatal("no resolver")
	} else if _, ok := resolve("reviewer"); !ok {
		t.Fatal("without a squad the built-in specialists answer")
	}
}

// A worker asks through its own loop and continues with the answer.
func TestConsult_ThroughTheWorkerLoop(t *testing.T) {
	llm := &scriptedClient{reply: func(_ context.Context, history []models.Message) (string, error) {
		if strings.Contains(history[0].Content, "YOU ARE BEING CONSULTED") {
			return "Split it in two commits: schema first.", nil
		}
		last := history[len(history)-1].Content
		if strings.Contains(last, "[answer from planner]") {
			return "Done as the planner said: schema first.", nil
		}
		return `<tool_call name="@coder" args='{"cmd":"ask","args":{"to":"planner","question":"How do I split this change?"}}' />`, nil
	}}
	ctx, run := runs.NewRegistry(10).Begin(context.Background(), runs.Info{Kind: runs.KindWorker, Agent: "coder-loop"})
	defer run.End(nil)
	result, err := RunWorkerReAct(ctx, WorkerReActConfig{SystemPrompt: "You write code.", AllowedCommands: []string{"read"}}, "Change the schema.", llm, NewFileLockManager(), nil, nil, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, "schema first") {
		t.Fatalf("the worker finishes with the answer in hand: %q", result.Output)
	}
	if !llm.sawSystem("ASKING ANOTHER AGENT") {
		t.Fatal("a worker calling tools through text is told how to ask")
	}
	if q, a := exchangeOf(t, "coder-loop", "planner"); q.ID == "" || !strings.Contains(a.Text, "two commits") {
		t.Fatalf("exchange: %+v / %+v", q, a)
	}
}
