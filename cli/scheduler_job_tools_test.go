/*
 * ChatCLI - Scheduler: job tool grant and delivery tests
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/diillson/chatcli/cli/agent/workers"
	"github.com/diillson/chatcli/cli/scheduler"
)

func TestResolveJobToolGrants(t *testing.T) {
	mcpTools := []jobMCPTool{
		{Name: "getIssue", Server: "github"},
		{Name: "list_prs", Server: "github"},
		{Name: "query", Server: "warehouse"},
	}
	builtins := map[string]bool{"@websearch": true, "@send": true}
	has := func(name string) bool { return builtins[name] }

	for _, tc := range []struct {
		name    string
		in      []string
		want    string
		missing string
	}{
		{"every MCP tool", []string{"mcp"}, "mcp_getIssue|mcp_list_prs|mcp_query", ""},
		{"one server, any case", []string{"MCP:GitHub"}, "mcp_getIssue|mcp_list_prs", ""},
		{"one tool keeps the server's case", []string{"mcp_getissue"}, "mcp_getIssue", ""},
		{"builtins with and without @", []string{"websearch", "@Send"}, "@websearch|@send", ""},
		{"overlapping grants are one grant", []string{"mcp:github", "mcp_list_prs", "mcp"}, "mcp_getIssue|mcp_list_prs|mcp_query", ""},
		{"an unknown server is missing", []string{"mcp:jira", "@websearch"}, "@websearch", "mcp:jira"},
		{"an unknown tool is missing", []string{"mcp_nope", "@nope"}, "", "mcp_nope|@nope"},
		{"a tool a run may never be granted is missing", []string{"@coder"}, "", "@coder"},
	} {
		grants, missing := resolveJobToolGrants(tc.in, mcpTools, has)
		if got := strings.Join(grants, "|"); got != tc.want {
			t.Errorf("%s: grants = %q, want %q", tc.name, got, tc.want)
		}
		if got := strings.Join(missing, "|"); got != tc.missing {
			t.Errorf("%s: missing = %q, want %q", tc.name, got, tc.missing)
		}
	}
	if grants, missing := resolveJobToolGrants([]string{"mcp"}, nil, has); len(grants) != 0 || len(missing) != 1 {
		t.Errorf("\"mcp\" with no MCP server connected must be reported, got %v / %v", grants, missing)
	}
}

// The grants a job resolves to must survive the worker's own
// normalization, or the run would start without the tool it was given.
func TestJobGrantsSurviveWorkerNormalization(t *testing.T) {
	grants, _ := resolveJobToolGrants([]string{"mcp", "@websearch"},
		[]jobMCPTool{{Name: "getIssue", Server: "github"}},
		func(string) bool { return true })
	got := workers.NormalizePluginGrant(grants)
	if strings.Join(got, "|") != "mcp_getIssue|@websearch" {
		t.Fatalf("worker normalization changed the grants: %v", got)
	}
}

func TestJobToolGrantsFailsWhenTheProcessLacksATool(t *testing.T) {
	c := newTestCLI()
	b := newSchedulerBridge(c)
	if grants, err := b.jobToolGrants(context.Background()); grants != nil || err != nil {
		t.Fatalf("a job that grants nothing resolves to nothing, got %v, %v", grants, err)
	}
	ctx := scheduler.WithJobTools(context.Background(), []string{"mcp:github"})
	_, err := b.jobToolGrants(ctx)
	if err == nil || !strings.Contains(err.Error(), "mcp:github") {
		t.Fatalf("a grant this process cannot serve must fail the run by name, got %v", err)
	}
}

// Naming a tool on the job is the go-ahead for the run to call it: a tool
// the policy would ask about is admitted when granted, and only then.
func TestSchedulerPolicyAdmitsGrantedTools(t *testing.T) {
	b := &schedulerBridge{cli: &ChatCLI{}}
	const call = `{"cmd":"run","args":{}}`
	plain := newSchedulerPolicyChecker(b, nil, false, nil)
	if ok, _ := plain.CheckAndPrompt(context.Background(), "mcp_getIssue", call); ok {
		t.Fatal("a tool the job does not grant must not be admitted without a rule")
	}
	granted := newSchedulerPolicyChecker(b, nil, false, []string{"mcp_getIssue"})
	if ok, msg := granted.CheckAndPrompt(context.Background(), "mcp_getIssue", call); !ok {
		t.Fatalf("a tool the job grants must be admitted, got %q", msg)
	}
	if ok, _ := granted.CheckAndPrompt(context.Background(), "mcp_other", call); ok {
		t.Fatal("the grant covers the named tool only")
	}
}

func TestDeliveryPromptHint(t *testing.T) {
	if deliveryPromptHint(nil) != "" || deliveryPromptHint(&scheduler.Delivery{}) != "" {
		t.Fatal("a job that delivers nothing adds nothing to the prompt")
	}
	hint := deliveryPromptHint(&scheduler.Delivery{Targets: []string{"telegram", "slack:C1"}})
	for _, want := range []string{"telegram, slack:C1", scheduler.SilentMarker} {
		if !strings.Contains(hint, want) {
			t.Errorf("the hint must mention %q:\n%s", want, hint)
		}
	}
}

func TestBridgeDeliveryNeedsAConfiguredPlatform(t *testing.T) {
	c := newTestCLI()
	b := newSchedulerBridge(c)
	if _, ok := scheduler.AsDeliverer(b); !ok {
		t.Fatal("the session bridge must be able to deliver")
	}
	if err := b.DeliverMessage(context.Background(), "no-such-platform", "hello"); err == nil {
		t.Fatal("delivering to a platform that is not configured must fail, not vanish")
	}
}

func TestScheduleFlagsCarryToolsAndDelivery(t *testing.T) {
	in, err := parseScheduleArgs([]string{"digest", "--when", "+1m", "--do", "/run summarize",
		"--tools", "mcp:github,@websearch", "--tools", "mcp_query",
		"--deliver", "telegram", "--deliver", "slack:C1", "--deliver-on", "change", "--keep-going", "--recall", "4"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(in.Tools, "|") != "mcp:github,@websearch|mcp_query" ||
		strings.Join(in.Deliver, "|") != "telegram|slack:C1" || in.DeliverOn != "change" || !in.KeepGoing || in.Recall != 4 {
		t.Fatalf("got tools=%v deliver=%v on=%q", in.Tools, in.Deliver, in.DeliverOn)
	}
	in, err = parseScheduleArgs([]string{"digest", "--every", "1h", "--do", "/run summarize", "--ends", "0 18 * * 5", "--max-runs", "12"})
	if err != nil || in.Ends != "0 18 * * 5" || in.MaxRuns != 12 {
		t.Fatalf("the end of a job: ends=%q max_runs=%d, %v", in.Ends, in.MaxRuns, err)
	}
	if _, err := parseScheduleArgs([]string{"x", "--every", "1h", "--do", "noop", "--max-runs", "many"}); err == nil {
		t.Fatal("--max-runs takes a whole number")
	}
	if _, err := parseScheduleArgs([]string{"x", "--when", "+1m", "--do", "noop", "--deliver"}); err == nil {
		t.Fatal("--deliver without a value must be refused")
	}
}

func TestJobAgentFlagValues(t *testing.T) {
	c := newTestCLI()
	modes, ok := c.jobAgentFlagValues("--deliver-on")
	if !ok || len(modes) != 4 {
		t.Fatalf("--deliver-on offers the four modes, got %v", modes)
	}
	if targets, ok := c.jobAgentFlagValues("--deliver"); !ok || len(targets) == 0 {
		t.Fatalf("--deliver offers the gateway platforms, got %v", targets)
	}
	tools, ok := c.jobAgentFlagValues("--tools")
	if !ok || len(tools) == 0 || tools[0].Text != "mcp" {
		t.Fatalf("--tools offers the MCP wildcard first, got %v", tools)
	}
	if _, ok := c.jobAgentFlagValues("--when"); ok {
		t.Fatal("other flags are not this function's")
	}
}
