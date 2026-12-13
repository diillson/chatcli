/*
 * ChatCLI - Bots: what the first live run of a bot found
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/diillson/chatcli/cli/scheduler"
)

func TestJobFlagsTakeProviderModelAndFallback(t *testing.T) {
	p, err := parseJobPatchFlags("/bot edit", []string{"--provider", "CLAUDEAI", "--model", "claude-sonnet-5-5", "--fallback", "GOOGLEAI:gemini-3.8-flash", "--fallback", "inherit"})
	if err != nil {
		t.Fatal(err)
	}
	if *p.Model != "CLAUDEAI:claude-sonnet-5-5" || strings.Join(*p.Fallback, "|") != "GOOGLEAI:gemini-3.8-flash|inherit" {
		t.Fatalf("got model %q fallback %v", *p.Model, *p.Fallback)
	}
	if p, err = parseJobPatchFlags("/bot edit", []string{"--model", "none"}); err != nil || *p.Model != "none" {
		t.Fatalf("--model none: %v", err)
	}
	for _, bad := range [][]string{
		{"--provider", "CLAUDEAI"},
		{"--provider", "CLAUDEAI", "--model", "OTHER:m"},
	} {
		if _, err := parseJobPatchFlags("/bot edit", bad); err == nil {
			t.Errorf("%v: a provider without its own model must be refused", bad)
		}
	}
	for _, tc := range []struct{ current, flag, val, want string }{
		{"", "--model", "m", "m"},
		{"", "--provider", "P", "P:"},
		{"P:", "--model", "m", "P:m"},
		{"m", "--provider", "P", "P:m"},
		{"P:m", "--model", "n", "P:n"},
	} {
		if got := joinProviderModel(tc.current, tc.flag, tc.val); got != tc.want {
			t.Errorf("joinProviderModel(%q, %s %q) = %q, want %q", tc.current, tc.flag, tc.val, got, tc.want)
		}
	}
	var in scheduler.ToolInput
	in.Tags = map[string]string{}
	args := []string{"--model", "m", "--provider", "P", "--fallback", "Q:n"}
	for i := 0; i < len(args); i++ {
		ni, handled, err := parseSharedJobFlag("/schedule", &in, args, i)
		if !handled || err != nil {
			t.Fatalf("%s: handled=%v err=%v", args[i], handled, err)
		}
		i = ni
	}
	if in.Model != "P:m" || in.Fallback[0] != "Q:n" {
		t.Fatalf("/schedule flags: model %q fallback %v", in.Model, in.Fallback)
	}
}

func TestBotViewSaysWhatARunNeedsToKnow(t *testing.T) {
	job := scheduler.NewJob("watch", scheduler.Owner{Kind: scheduler.OwnerUser, ID: "u"},
		scheduler.Schedule{Kind: scheduler.ScheduleInterval, Interval: time.Hour},
		scheduler.Action{Type: scheduler.ActionAgentTask, Payload: map[string]any{
			"task": "report", scheduler.PayloadModel: "P:m", scheduler.PayloadFallback: []string{"Q:n"}}})
	job.Budget.ActionTimeout = 5 * time.Minute
	job.CycleCount = 3
	job.Status = scheduler.StatusRunning
	job.History = []scheduler.ExecutionResult{{Outcome: scheduler.OutcomeSuccess, Output: "answer", Transcript: "[exec] x\nanswer", Model: "P / m"}}
	job.LastResult = &job.History[0]

	v := botViewOf(job, false)
	if v.Model != "P:m" || v.Fallback[0] != "Q:n" || v.Timeout != "5m0s" || v.IKnow {
		t.Fatalf("model, fallback, time limit and pre-authorization must show, got %+v", v)
	}
	if v.Runs != 2 {
		t.Errorf("a run in progress is not a finished one: runs = %d, want 2", v.Runs)
	}
	if v.LastRun.Model != "P / m" || v.LastRun.Transcript != "" {
		t.Errorf("the last run names its model; the transcript is for the logs: %+v", v.LastRun)
	}
	if logs := botViewOf(job, true); logs.History[0].Transcript == "" || logs.History[0].Result != "answer" {
		t.Errorf("the logs carry the transcript beside the answer: %+v", logs.History[0])
	}
	if botApprovalWarning(&v) == "" {
		t.Error("a bot without i_know is told its runs fail on a call that needs approval")
	}
	job.DangerousConfirmed = true
	job.Status = scheduler.StatusPending
	if v = botViewOf(job, false); botApprovalWarning(&v) != "" || v.Runs != 3 {
		t.Errorf("a pre-authorized, idle bot: no warning and every run counted, got %+v", v)
	}
	if botApprovalWarning(nil) != "" {
		t.Error("no bot, no warning")
	}
}

func TestModelFlagsCompleteWithWhatTheProcessHas(t *testing.T) {
	c, _ := newRoutingTestCLI()
	values, ok := c.jobAgentFlagValues("--provider")
	if !ok || len(values) != 2 || values[0].Text != "CLAUDEAI" {
		t.Fatalf("--provider completes with the configured providers, got %v", values)
	}
	for _, flag := range []string{"--model", "--fallback"} {
		if _, ok := c.jobAgentFlagValues(flag); !ok {
			t.Errorf("%s must be a flag with values", flag)
		}
	}
	var names []string
	for _, s := range jobsEditFlagSuggestions() {
		names = append(names, s.Text)
	}
	for _, flag := range []string{"--model", "--provider", "--fallback"} {
		if !strings.Contains(strings.Join(names, " "), flag) {
			t.Errorf("/jobs edit and /bot must offer %s", flag)
		}
	}
}
