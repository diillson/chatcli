/*
 * ChatCLI - Scheduler: delivery and tool grant tests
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
	"time"
)

func TestNormalizeDelivery(t *testing.T) {
	d, err := NormalizeDelivery([]string{" Telegram ", "slack:C123, telegram", "", "Slack:C123"}, "Changed")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(d.Targets, "|"); got != "telegram|slack:C123" {
		t.Errorf("targets = %q", got)
	}
	if d.On != DeliverOnChange {
		t.Errorf("mode = %q", d.On)
	}
	if d, err := NormalizeDelivery(nil, ""); d != nil || err != nil {
		t.Errorf("no target is no delivery, got %+v, %v", d, err)
	}
	if d, _ := NormalizeDelivery([]string{"telegram"}, "always"); d == nil || d.On != "" {
		t.Errorf("always is the default and is stored empty, got %+v", d)
	}
	for _, bad := range []struct {
		targets []string
		on      string
	}{
		{[]string{"telegram"}, "sometimes"},
		{[]string{":123"}, ""},
		{[]string{"slack:"}, ""},
		{nil, "change"},
	} {
		if _, err := NormalizeDelivery(bad.targets, bad.on); err == nil {
			t.Errorf("%v / %q must be refused", bad.targets, bad.on)
		}
	}
}

func TestShouldDeliver(t *testing.T) {
	ok := func(out string) ExecutionResult { return ExecutionResult{Outcome: OutcomeSuccess, Output: out} }
	failed := ExecutionResult{Outcome: OutcomeFailed, Error: "boom"}
	base := outputDigest("same")
	for _, tc := range []struct {
		name     string
		on       string
		r        ExecutionResult
		baseline string
		want     bool
	}{
		{"always sends a success", "", ok("x"), "", true},
		{"always sends a failure", "", failed, "", true},
		{"success mode skips a failure", DeliverOnSuccess, failed, "", false},
		{"failure mode skips a success", DeliverOnFailure, ok("x"), "", false},
		{"failure mode sends a failure", DeliverOnFailure, failed, "", true},
		{"change: the first result is the baseline", DeliverOnChange, ok("same"), "", false},
		{"change: the same result again is quiet", DeliverOnChange, ok(" same\n"), base, false},
		{"change: a different result is sent", DeliverOnChange, ok("other"), base, true},
		{"change: a failure is always news", DeliverOnChange, failed, base, true},
		{"a run that answers the silent marker sends nothing", "", ok("  " + SilentMarker + "\n"), "", false},
		{"the marker inside a longer answer is just text", "", ok("note: " + SilentMarker), "", true},
	} {
		d := &Delivery{Targets: []string{"telegram"}, On: tc.on}
		if got := d.shouldDeliver(tc.r, tc.baseline); got != tc.want {
			t.Errorf("%s: got %v", tc.name, got)
		}
	}
	var none *Delivery
	if none.shouldDeliver(ok("x"), "") {
		t.Error("a job without delivery sends nothing")
	}
}

func TestDeliveryTextIsBounded(t *testing.T) {
	long := strings.Repeat("é", deliveryMaxRunes*2)
	text := deliveryText("watch", ExecutionResult{Outcome: OutcomeSuccess, Output: long})
	if n := len([]rune(text)); n != deliveryMaxRunes {
		t.Fatalf("a long result must be cut to %d runes, got %d", deliveryMaxRunes, n)
	}
	if !strings.HasPrefix(text, "[watch]\n") || !strings.HasSuffix(text, "…") {
		t.Errorf("the message names the job and marks the cut")
	}
	fail := deliveryText("watch", ExecutionResult{Outcome: OutcomeTimeout, Error: "took too long"})
	if !strings.Contains(fail, string(OutcomeTimeout)) || !strings.Contains(fail, "took too long") {
		t.Errorf("a failure says how it failed, got %q", fail)
	}
}

func TestFlexStringsTakesAStringOrAList(t *testing.T) {
	var in ToolInput
	if err := json.Unmarshal([]byte(`{"deliver":"telegram","tools":["mcp","@websearch"]}`), &in); err != nil {
		t.Fatal(err)
	}
	if len(in.Deliver) != 1 || in.Deliver[0] != "telegram" || len(in.Tools) != 2 {
		t.Fatalf("got deliver=%v tools=%v", in.Deliver, in.Tools)
	}
	if err := json.Unmarshal([]byte(`{"deliver":""}`), &in); err != nil || len(in.Deliver) != 0 {
		t.Fatalf("an empty string is no target, got %v, %v", in.Deliver, err)
	}
	if err := json.Unmarshal([]byte(`{"deliver":42}`), &in); err == nil {
		t.Fatal("a number is not a target")
	}
}

func TestBuildJobCarriesToolsAndDelivery(t *testing.T) {
	owner := Owner{Kind: OwnerUser, ID: "tester"}
	job, err := buildJobFromInput(&ToolInput{
		Name: "digest", Do: "/run summarize the day",
		Tools:   FlexStrings{"mcp:github, @websearch", "MCP:GitHub"},
		Deliver: FlexStrings{"telegram"}, DeliverOn: "success",
	}, owner)
	if err != nil {
		t.Fatal(err)
	}
	if got := job.Action.PayloadStringSlice(PayloadTools); strings.Join(got, "|") != "mcp:github|@websearch" {
		t.Errorf("tools = %v", got)
	}
	if job.Delivery == nil || job.Delivery.On != DeliverOnSuccess || job.Delivery.Targets[0] != "telegram" {
		t.Errorf("delivery = %+v", job.Delivery)
	}
	// The clone a caller gets is its own.
	dup := job.Clone()
	dup.Delivery.Targets[0] = "changed"
	if job.Delivery.Targets[0] != "telegram" {
		t.Error("a clone must not share the delivery with the job")
	}

	// Tools only mean something to a job that runs an agent.
	if _, err := buildJobFromInput(&ToolInput{Name: "x", Do: "shell: ls", Tools: FlexStrings{"mcp"}}, owner); err == nil {
		t.Error("tools on a shell job must be refused")
	}
	if _, err := buildJobFromInput(&ToolInput{Name: "x", Do: "noop", Deliver: FlexStrings{"telegram"}, DeliverOn: "never"}, owner); err == nil {
		t.Error("an unknown delivery mode must be refused")
	}
}

// chatBridge is a bridge that can send to a chat; it records what it sent.
type chatBridge struct {
	CLIBridge
	mu   sync.Mutex
	sent []string
	fail map[string]error
}

func (b *chatBridge) DeliverMessage(_ context.Context, target, text string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.fail[target]; err != nil {
		return err
	}
	b.sent = append(b.sent, target+" <- "+text)
	return nil
}

func (b *chatBridge) messages() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.sent...)
}

// scriptedAct answers with the next output of its script on each run, and
// records the tools the job granted to the run.
type scriptedAct struct {
	mu     sync.Mutex
	script []ActionResult
	runs   int
	tools  [][]string
	chats  []*Delivery
	recall [][]RecallNote
}

func (a *scriptedAct) Type() ActionType                    { return ActionAgentTask }
func (a *scriptedAct) ValidateSpec(_ map[string]any) error { return nil }
func (a *scriptedAct) Execute(ctx context.Context, _ Action, _ *ExecEnv) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tools = append(a.tools, JobToolsFrom(ctx))
	a.chats = append(a.chats, JobDeliveryFrom(ctx))
	a.recall = append(a.recall, JobRecallFrom(ctx))
	res := a.script[min(a.runs, len(a.script)-1)]
	a.runs++
	return res
}

func (a *scriptedAct) count() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.runs
}

func newDeliveryScheduler(t *testing.T, bridge CLIBridge, act ActionExecutor, tweaks ...func(*Config)) *Scheduler {
	t.Helper()
	cfg := DefaultConfig()
	cfg.DataDir = t.TempDir()
	cfg.AuditEnabled = false
	cfg.SnapshotInterval = 0
	cfg.WALGCInterval = 0
	for _, tweak := range tweaks {
		tweak(&cfg)
	}
	s, err := New(cfg, bridge, SchedulerDeps{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Actions().Register(act)
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.DrainAndShutdown(2 * time.Second) })
	return s
}

func until(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("never happened: %s", what)
}

// A recurring monitor in "change" mode: the first result is the baseline,
// a repeated result is quiet, a new one is sent, and a run that answers
// the silent marker sends nothing.
func TestRecurringJobDeliversOnlyChanges(t *testing.T) {
	bridge := &chatBridge{CLIBridge: NewNoopBridge()}
	act := &scriptedAct{script: []ActionResult{
		{Output: "price 10"}, {Output: "price 10"}, {Output: "price 12"}, {Output: SilentMarker}, {Output: "price 12"},
	}}
	s := newDeliveryScheduler(t, bridge, act)
	adapter := NewToolAdapter(s)
	out, err := adapter.ScheduleJob(context.Background(), Owner{Kind: OwnerUser, ID: "tester"},
		`{"name":"price-watch","when":"every 20ms","do":"agent: report the price","tools":"mcp:shop","deliver":"telegram","deliver_on":"change"}`)
	if err != nil || !decodeOut(t, out).OK {
		t.Fatalf("schedule: %s, %v", out, err)
	}
	id := decodeOut(t, out).JobID
	until(t, "five cycles ran", func() bool { return act.count() >= 5 })
	if err := s.Cancel(id, "done", Owner{Kind: OwnerUser, ID: "tester"}); err != nil {
		t.Fatal(err)
	}

	msgs := bridge.messages()
	if len(msgs) != 1 || msgs[0] != "telegram <- [price-watch]\nprice 12" {
		t.Fatalf("exactly the changed result must be sent, got %q", msgs)
	}
	act.mu.Lock()
	defer act.mu.Unlock()
	if got := strings.Join(act.tools[0], ","); got != "mcp:shop" {
		t.Errorf("the run must see the tools the job grants, got %q", got)
	}
	if d := act.chats[0]; d == nil || d.Targets[0] != "telegram" {
		t.Errorf("the run must know its answer is delivered, got %+v", d)
	}
	j, err := s.Query(id)
	if err != nil {
		t.Fatal(err)
	}
	var noted int
	for _, h := range j.History {
		if strings.Contains(h.Delivery, "sent to telegram") {
			noted++
		}
	}
	if noted != 1 {
		t.Errorf("the history must note the one delivery, noted %d in %+v", noted, j.History)
	}
	if !strings.Contains(RenderShow(j), "telegram (change)") || !strings.Contains(RenderShow(j), "mcp:shop") {
		t.Errorf("/jobs show must name the delivery and the tools:\n%s", RenderShow(j))
	}
}

// A failure is delivered once, when the job gives up — not on each retry —
// and a target that cannot be reached does not change how the job ended.
func TestFailureIsDeliveredOnceAndNeverChangesTheOutcome(t *testing.T) {
	bridge := &chatBridge{CLIBridge: NewNoopBridge(), fail: map[string]error{"slack:C1": errors.New("channel not found")}}
	act := &scriptedAct{script: []ActionResult{{Err: errors.New("upstream is down"), Transient: true}}}
	s := newDeliveryScheduler(t, bridge, act)
	owner := Owner{Kind: OwnerUser, ID: "tester"}
	job, err := buildJobFromInput(&ToolInput{
		Name: "sync", When: "+10ms", Do: "agent: sync", MaxRetries: 2,
		Deliver: FlexStrings{"telegram", "slack:C1"},
	}, owner)
	if err != nil {
		t.Fatal(err)
	}
	job.Budget.BackoffInitial = 5 * time.Millisecond
	job.Budget.BackoffMax = 10 * time.Millisecond
	queued, err := s.Enqueue(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	waitForStatus(t, s, queued.ID, StatusFailed)
	// The job is failed first and told about right after.
	until(t, "the failure was delivered and noted", func() bool {
		got, qErr := s.Query(queued.ID)
		return qErr == nil && got.LastResult != nil && got.LastResult.Delivery != ""
	})
	j, err := s.Query(queued.ID)
	if err != nil {
		t.Fatal(err)
	}

	msgs := bridge.messages()
	if len(msgs) != 1 || !strings.Contains(msgs[0], "telegram <- [sync] failed") || !strings.Contains(msgs[0], "upstream is down") {
		t.Fatalf("one failure message to the reachable target, got %q", msgs)
	}
	if act.count() < 2 {
		t.Fatalf("the action must have been retried, ran %d times", act.count())
	}
	if j.LastResult == nil || !strings.Contains(j.LastResult.Delivery, "sent to telegram") ||
		!strings.Contains(j.LastResult.Delivery, "not sent to slack:C1 (channel not found)") {
		t.Errorf("the last execution must say what was and was not sent, got %+v", j.LastResult)
	}
}

// A process that cannot send to a chat says so on the execution instead of
// dropping the delivery silently.
func TestDeliveryWithoutAChatIsReported(t *testing.T) {
	act := &scriptedAct{script: []ActionResult{{Output: "done"}}}
	s := newDeliveryScheduler(t, NewNoopBridge(), act)
	adapter := NewToolAdapter(s)
	out, err := adapter.ScheduleJob(context.Background(), Owner{Kind: OwnerUser, ID: "tester"},
		`{"name":"once","when":"+10ms","do":"agent: go","deliver":"telegram"}`)
	if err != nil || !decodeOut(t, out).OK {
		t.Fatalf("schedule: %s, %v", out, err)
	}
	j := waitForStatus(t, s, decodeOut(t, out).JobID, StatusCompleted)
	if j.LastResult == nil || !strings.Contains(j.LastResult.Delivery, "cannot send") {
		t.Fatalf("the missing chat must be reported, got %+v", j.LastResult)
	}
}

func TestNormalizeJobTools(t *testing.T) {
	got := NormalizeJobTools([]string{" mcp:github ,@websearch", "", "MCP:GitHub", "mcp_search"})
	if strings.Join(got, "|") != "mcp:github|@websearch|mcp_search" {
		t.Fatalf("got %v", got)
	}
	if ctx := WithJobTools(context.Background(), nil); JobToolsFrom(ctx) != nil {
		t.Fatal("no grant leaves the context without tools")
	}
}
