/*
 * ChatCLI - Scheduler: the model of a scheduled run, provider refusals,
 * approval failures
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/diillson/chatcli/cli/scheduler"
	"github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/utils"
	"go.uber.org/zap"
)

// runScriptClient answers with its script, one entry per call; an error
// entry fails that call.
type runScriptClient struct {
	model  string
	script []any
	calls  int
}

func (c *runScriptClient) GetModelName() string { return c.model }
func (c *runScriptClient) SendPrompt(context.Context, string, []models.Message, int) (string, error) {
	i := min(c.calls, len(c.script)-1)
	c.calls++
	switch v := c.script[i].(type) {
	case error:
		return "", v
	case string:
		return v, nil
	}
	return "", errors.New("bad script")
}

// runScriptManager hands out one scripted client per "PROVIDER|model".
type runScriptManager struct {
	fakeRoutingManager
	clients map[string]*runScriptClient
}

func (m *runScriptManager) GetClient(provider, model string) (client.LLMClient, error) {
	c, ok := m.clients[provider+"|"+model]
	if !ok {
		return nil, fmt.Errorf("no client for %s|%s", provider, model)
	}
	return c, nil
}

func newRunModelBridge(clients map[string]*runScriptClient, providers ...string) (*schedulerBridge, *runScriptManager) {
	mgr := &runScriptManager{clients: clients}
	mgr.providers = providers
	session := clients["OPENROUTER|session-model"]
	c := &ChatCLI{logger: zap.NewNop(), manager: mgr, Provider: "OPENROUTER", Model: "session-model"}
	if session != nil {
		c.Client = session
	}
	return newSchedulerBridge(c), mgr
}

const noCredit = `{"error":{"message":"This request requires more credits, or fewer max_tokens.","code":402},"user_id":"user_SECRET"}`

func TestProviderRefusalIsReadableAndKeepsNoAccountData(t *testing.T) {
	route := runRoute{provider: "OPENROUTER", model: "big-model"}
	for _, err := range []error{
		&utils.APIError{StatusCode: 402, Message: noCredit},
		fmt.Errorf("turn 1: %w", &utils.APIError{StatusCode: 402, Message: noCredit}),
		errors.New("API error: status 402 - " + noCredit),
	} {
		refusal, ok := asProviderRefusal(context.Background(), err, route)
		if !ok {
			t.Fatalf("%v must be a provider refusal", err)
		}
		msg := refusal.Error()
		for _, want := range []string{"OPENROUTER", "big-model", "out of credit", "HTTP 402", "requires more credits"} {
			if !strings.Contains(msg, want) {
				t.Errorf("%q must say %q", msg, want)
			}
		}
		if strings.Contains(msg, "user_SECRET") || strings.Contains(msg, "{") {
			t.Errorf("the provider's raw body must not be kept: %q", msg)
		}
	}
	for status, reason := range map[int]string{401: "credentials refused", 403: "credentials refused", 404: "model not found", 429: "rate limited", 503: "provider error", 400: "request refused"} {
		refusal, ok := asProviderRefusal(context.Background(), &utils.APIError{StatusCode: status, Message: "plain text"}, route)
		if !ok || refusal.reason != reason || refusal.detail != "plain text" {
			t.Errorf("status %d: got %+v", status, refusal)
		}
	}
	if _, ok := asProviderRefusal(context.Background(), errors.New("the model answered nothing"), route); ok {
		t.Error("an error that is not the provider's is not a refusal")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := asProviderRefusal(cancelled, &utils.APIError{StatusCode: 500}, route); ok {
		t.Error("a cancelled run is not a provider refusal")
	}
	if got := providerMessage(`{"detail":"slow down"}`); got != "slow down" {
		t.Errorf("got %q", got)
	}
	if got := providerMessage(`{"code":402}`); got != "" {
		t.Errorf("JSON with no sentence keeps nothing, got %q", got)
	}
	if got := providerMessage(strings.Repeat("x", 500)); len([]rune(got)) != providerDetailRunes {
		t.Errorf("a long body is clipped, got %d runes", len([]rune(got)))
	}
}

func TestJobRoutesFollowTheJobsModel(t *testing.T) {
	clients := map[string]*runScriptClient{
		"OPENROUTER|session-model":   {model: "session-model"},
		"CLAUDEAI|claude-sonnet-5-5": {model: "claude-sonnet-5-5"},
		"GOOGLEAI|gemini-3.8-flash":  {model: "gemini-3.8-flash"},
	}
	b, _ := newRunModelBridge(clients, "OPENROUTER", "CLAUDEAI", "GOOGLEAI")

	routes, err := b.jobRoutes(context.Background())
	if err != nil || len(routes) != 1 || !routes[0].session || routes[0].label() != "OPENROUTER / session-model" {
		t.Fatalf("a job that names no model runs on the session's, got %+v, %v", routes, err)
	}

	ctx := scheduler.WithJobModel(context.Background(), scheduler.JobModel{
		Model:    "CLAUDEAI:claude-sonnet-5-5",
		Fallback: []string{"GOOGLEAI:gemini-3.8-flash", "CLAUDEAI:claude-sonnet-5-5", "XAI:grok-5"},
	})
	routes, err = b.jobRoutes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var labels []string
	for _, r := range routes {
		labels = append(labels, r.label())
	}
	if got := strings.Join(labels, " > "); got != "CLAUDEAI / claude-sonnet-5-5 > GOOGLEAI / gemini-3.8-flash" {
		t.Fatalf("the model first, then each fallback this process can serve, once: %s", got)
	}

	// The session's model as a fallback of a pinned one.
	ctx = scheduler.WithJobModel(context.Background(), scheduler.JobModel{Model: "CLAUDEAI:claude-sonnet-5-5", Fallback: []string{"inherit"}})
	if routes, err = b.jobRoutes(ctx); err != nil || len(routes) != 2 || !routes[1].session {
		t.Fatalf("\"inherit\" is the session's model, got %+v, %v", routes, err)
	}

	// A model whose provider is not here never falls back to the session's.
	ctx = scheduler.WithJobModel(context.Background(), scheduler.JobModel{Model: "XAI:grok-5"})
	if _, err = b.jobRoutes(ctx); err == nil || !strings.Contains(err.Error(), "XAI:grok-5") || !strings.Contains(err.Error(), "not configured") {
		t.Fatalf("a job never runs on a model its owner did not choose, got %v", err)
	}

	empty, _ := newRunModelBridge(map[string]*runScriptClient{})
	if _, err = empty.jobRoutes(context.Background()); err == nil {
		t.Fatal("no model at all is an error")
	}
}

func TestOverRoutesMovesOnOnlyWhenTheProviderRefuses(t *testing.T) {
	b, _ := newRunModelBridge(map[string]*runScriptClient{})
	routes := []runRoute{{provider: "A", model: "one"}, {provider: "B", model: "two"}}
	refuse := &utils.APIError{StatusCode: 402, Message: noCredit}

	var tried []string
	err := b.overRoutes(context.Background(), routes, func(r runRoute) error {
		tried = append(tried, r.provider)
		if r.provider == "A" {
			return refuse
		}
		return nil
	})
	if err != nil || strings.Join(tried, ",") != "A,B" {
		t.Fatalf("a refused model gives way to the next, got %v, %v", tried, err)
	}

	err = b.overRoutes(context.Background(), routes, func(runRoute) error { return refuse })
	if err == nil || !strings.Contains(err.Error(), "provider A") || !strings.Contains(err.Error(), "then provider B") || !strings.Contains(err.Error(), "--fallback") {
		t.Fatalf("every refusal and the way out must be named, got %v", err)
	}
	if strings.Contains(err.Error(), "user_SECRET") {
		t.Fatalf("the stored error must not carry the raw body: %v", err)
	}

	tried = nil
	taskErr := errors.New("the task itself failed")
	err = b.overRoutes(context.Background(), routes, func(r runRoute) error {
		tried = append(tried, r.provider)
		return taskErr
	})
	if !errors.Is(err, taskErr) || len(tried) != 1 {
		t.Fatalf("a failure of the task is not retried on another model, got %v after %v", err, tried)
	}
}

func TestScheduledPromptFallsBackWhenTheProviderRefuses(t *testing.T) {
	clients := map[string]*runScriptClient{
		"OPENROUTER|session-model":  {model: "session-model", script: []any{&utils.APIError{StatusCode: 402, Message: noCredit}}},
		"GOOGLEAI|gemini-3.8-flash": {model: "gemini-3.8-flash", script: []any{"hello"}},
	}
	b, _ := newRunModelBridge(clients, "OPENROUTER", "GOOGLEAI")
	ctx := scheduler.WithJobModel(context.Background(), scheduler.JobModel{Fallback: []string{"GOOGLEAI:gemini-3.8-flash"}})
	trails := scheduler.NewTrailStore(t.TempDir(), nil)
	ctx, _ = trails.NewRunTrailContext(ctx, "job1", "hi")
	text, _, _, err := b.SendLLMPrompt(ctx, "", "say hi", 0)
	if err != nil || text != "hello" {
		t.Fatalf("the prompt must be answered by the fallback, got %q, %v", text, err)
	}
	steps, _, _ := trails.Read("job1")
	if len(steps) != 4 || steps[2].Kind != scheduler.TrailModelRefused || !strings.Contains(steps[2].Text, "out of credit") ||
		strings.Contains(steps[2].Text, "user_SECRET") || steps[3].Model != "GOOGLEAI:gemini-3.8-flash" {
		t.Fatalf("the trail shows the refusal and the model the run moved to: %+v", steps)
	}
	_, _, _, err = b.SendLLMPrompt(context.Background(), "", "say hi", 0)
	if err == nil || !strings.Contains(err.Error(), "out of credit") {
		t.Fatalf("with no fallback the refusal is the error, readable: %v", err)
	}
}

// The whole path of a scheduled agent run: the answer is the result, what
// the tools printed goes to the report, and a call nobody could approve
// fails the run.
func TestHeadlessRunSeparatesAnswerAndFailsOnMissingApproval(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	const call = `<tool_call name="@coder" args='{"cmd":"exec","args":{"cmd":"echo from-the-tool"}}' />`
	newBridge := func() *schedulerBridge {
		b, _ := newRunModelBridge(map[string]*runScriptClient{
			"OPENROUTER|session-model": {model: "session-model", script: []any{call, "the answer"}},
		}, "OPENROUTER")
		return b
	}

	ctx, report := scheduler.NewRunReportContext(context.Background())
	trails := scheduler.NewTrailStore(t.TempDir(), nil)
	ctx, _ = trails.NewRunTrailContext(ctx, "job1", "pulse")
	out, err := newBridge().RunAgentTask(ctx, "run the command and answer", "", true)
	if err != nil {
		t.Fatalf("a pre-authorized run: %v", err)
	}
	steps, _, _ := trails.Read("job1")
	var kinds []string
	for _, e := range steps {
		kinds = append(kinds, string(e.Kind))
	}
	if got := strings.Join(kinds, " "); got != "run.started model tool answer" {
		t.Fatalf("the run reports its steps to the trail, got %s", got)
	}
	if tool := steps[2]; tool.Tool != "@coder exec" || tool.Status != scheduler.TrailOK || !strings.Contains(tool.Text, "from-the-tool") {
		t.Errorf("the tool step names the call and what it printed: %+v", tool)
	}
	model, transcript := report.Snapshot()
	if out != "the answer" {
		t.Errorf("the result is the answer alone, got %q", out)
	}
	if !strings.Contains(transcript, "from-the-tool") || !strings.Contains(transcript, "the answer") {
		t.Errorf("what the tools printed is kept in the report, got %q", transcript)
	}
	if model != "OPENROUTER / session-model" {
		t.Errorf("the report names the model, got %q", model)
	}

	ctx, report = scheduler.NewRunReportContext(context.Background())
	out, err = newBridge().RunAgentTask(ctx, "run the command and answer", "", false)
	if !errors.Is(err, scheduler.ErrNeedsApproval) || out != "" {
		t.Fatalf("a call nobody could approve fails the run, got %q, %v", out, err)
	}
	for _, want := range []string{"@coder", "echo from-the-tool", "--i-know"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error must say %q: %v", want, err)
		}
	}
	if _, transcript = report.Snapshot(); !strings.Contains(transcript, "BLOCKED BY POLICY") {
		t.Errorf("the refused run keeps its transcript for the logs, got %q", transcript)
	}
}

func TestApprovalLedgerIsShortAndUnique(t *testing.T) {
	var l approvalLedger
	for i := 0; i < 5; i++ {
		l.add("@coder", `{"cmd":"exec"}`)
	}
	l.add("@coder", strings.Repeat("x ", 400))
	l.add("@a", "1")
	l.add("@b", "2")
	if len(l.calls) != 3 || len([]rune(l.calls[1])) > 120 {
		t.Fatalf("at most three distinct, clipped calls, got %q", l.calls)
	}
}

func TestDaemonReportsAModelItCouldNotAdopt(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	b, _ := newRunModelBridge(map[string]*runScriptClient{"OPENROUTER|session-model": {model: "session-model"}}, "OPENROUTER")
	if p, m, why := b.ModelDrift(); p+m+why != "" {
		t.Fatal("a session is not a daemon: nothing to report")
	}
	b.cli.schedulerDaemon = true
	if p, m, why := b.ModelDrift(); p+m+why != "" {
		t.Fatalf("no switch recorded, nothing to report, got %s %s %s", p, m, why)
	}
	// The session switches to a provider the daemon does not have.
	(&ChatCLI{logger: zap.NewNop(), Provider: "CLAUDEAI", Model: "claude-sonnet-5-5"}).writeRuntimeModelState()
	p, m, why := b.ModelDrift()
	if p != "CLAUDEAI" || m != "claude-sonnet-5-5" || why != scheduler.ModelDriftProviderMissing {
		t.Fatalf("the model that was not adopted must be named with the reason, got %s %s %s", p, m, why)
	}
	status := renderSchedulerDaemonStatus(SchedulerDaemonStatus{Running: true, Socket: "s", Stats: &scheduler.DaemonStats{
		Provider: "OPENROUTER", Model: "session-model", WantedProvider: p, WantedModel: m, WantedWhy: why}})
	if !strings.Contains(status, "CLAUDEAI") || !strings.Contains(status, "claude-sonnet-5-5") {
		t.Errorf("/jobs daemon must show it:\n%s", status)
	}
}
