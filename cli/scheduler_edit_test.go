/*
 * ChatCLI - Scheduler: /jobs edit and /jobs run tests
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cli

import (
	"context"
	"strings"
	"testing"
	"time"

	prompt "github.com/c-bata/go-prompt"
	"github.com/diillson/chatcli/cli/plugins"
	"github.com/diillson/chatcli/cli/scheduler"
)

func TestParseJobPatchArgs(t *testing.T) {
	p, err := parseJobPatchArgs([]string{
		"--every", "30m", "--do", "/run summarize", "--description", "the digest",
		"--tools", "mcp:github", "--tools", "@websearch", "--skill", "none",
		"--deliver", "telegram", "--deliver-on", "change", "--timeout", "10m",
		"--max-retries", "2", "--no-i-know", "--notify", "--keep-going",
	})
	if err != nil {
		t.Fatal(err)
	}
	if *p.When != "every 30m" || *p.Do != "/run summarize" || *p.Description != "the digest" ||
		strings.Join(*p.Tools, "|") != "mcp:github|@websearch" || strings.Join(*p.Skills, "|") != "none" ||
		strings.Join(*p.Deliver, "|") != "telegram" || *p.DeliverOn != "change" || *p.Timeout != "10m" ||
		*p.MaxRetries != 2 || *p.IKnow || !*p.Notify || !*p.KeepGoing {
		t.Fatalf("got %+v", p)
	}
	if off, err := parseJobPatchArgs([]string{"--no-keep-going", "--no-notify"}); err != nil || *off.KeepGoing || *off.Notify {
		t.Fatalf("got %+v, %v", off, err)
	}
	// What is not given stays untouched.
	only, err := parseJobPatchArgs([]string{"--cron", "0 9 * * 1-5"})
	if err != nil || *only.When != "0 9 * * 1-5" || only.Do != nil || only.Tools != nil || only.IKnow != nil {
		t.Fatalf("got %+v, %v", only, err)
	}
	for _, bad := range [][]string{
		{"--when"},
		{"--bogus", "x"},
		{"--max-retries", "many"},
		{"--max-retries", "-1"},
		{"stray"},
	} {
		if _, err := parseJobPatchArgs(bad); err == nil {
			t.Errorf("%v must be refused", bad)
		}
	}
}

// okReply reports whether a tool reply (pretty-printed JSON) says ok.
func okReply(out string) bool {
	return strings.Contains(strings.Join(strings.Fields(out), ""), `"ok":true`)
}

// /jobs edit and /jobs run act on the session's own scheduler, by name.
func TestJobsEditAndRunCommands(t *testing.T) {
	c, _ := handoverSession(t)
	c.initScheduler(context.Background())
	if c.scheduler == nil {
		t.Fatal("the session must run its own scheduler here")
	}
	owner := c.currentSchedulerOwner()
	out, err := scheduler.NewToolAdapter(c.scheduler).ScheduleJob(context.Background(), owner,
		`{"name":"digest","when":"+1h","do":"noop"}`)
	if err != nil || !okReply(out) {
		t.Fatalf("schedule: %s, %v", out, err)
	}

	text := captureStdout(t, func() {
		c.handleJobsCommand(context.Background(), `/jobs edit digest --every 2h --description "twice a day" --deliver telegram --deliver-on failure`)
	})
	if !strings.Contains(text, "digest") || !strings.Contains(text, "telegram (failure)") {
		t.Fatalf("the edit must be confirmed with the job's new state:\n%s", text)
	}
	id, _ := c.scheduler.ResolveRef("digest")
	j, err := c.scheduler.Query(id)
	if err != nil || j.Schedule.Interval != 2*time.Hour || j.Description != "twice a day" {
		t.Fatalf("the job was not edited: %+v, %v", j, err)
	}

	for _, bad := range []string{"/jobs edit", "/jobs edit digest", "/jobs edit digest --bogus x", "/jobs edit digest --when whenever", "/jobs edit nope --when +1m", "/jobs run", "/jobs run nope"} {
		text := captureStdout(t, func() { c.handleJobsCommand(context.Background(), bad) })
		if strings.Contains(text, "✔") {
			t.Errorf("%q must not report success:\n%s", bad, text)
		}
	}

	text = captureStdout(t, func() { c.handleJobsCommand(context.Background(), "/jobs run digest") })
	if !strings.Contains(text, "✔") {
		t.Fatalf("run must be confirmed:\n%s", text)
	}
	eventually(t, "the job fired ahead of its schedule", func() bool {
		got, qErr := c.scheduler.Query(id)
		return qErr == nil && len(got.History) > 0
	})
	usage := captureStdout(t, func() { c.handleJobsCommand(context.Background(), "/jobs help") })
	if !strings.Contains(usage, "/jobs edit <id>") || !strings.Contains(usage, "/jobs run <id>") {
		t.Errorf("the usage must list edit and run:\n%s", usage)
	}
}

// The @scheduler tool edits and runs through the session adapter.
func TestSchedulerAdapterEditsAndRuns(t *testing.T) {
	c, _ := handoverSession(t)
	c.initScheduler(context.Background())
	a := &schedulerPluginAdapter{cli: c}
	ctx := context.Background()
	owner := plugins.SchedulerOwner{Kind: "user", ID: "tester"}
	if out, err := a.ScheduleJob(ctx, owner, `{"name":"watch","when":"+1h","do":"noop"}`); err != nil || !okReply(out) {
		t.Fatalf("schedule: %s, %v", out, err)
	}
	out, err := a.EditJob(ctx, owner, `{"id":"watch","description":"edited by the tool","deliver":"slack:C1"}`)
	if err != nil || !okReply(out) || !strings.Contains(out, "edited by the tool") || !strings.Contains(out, "slack:C1") {
		t.Fatalf("edit: %s, %v", out, err)
	}
	out, err = a.RunJobNow(ctx, owner, `{"id":"watch"}`)
	if err != nil || !okReply(out) {
		t.Fatalf("run: %s, %v", out, err)
	}
	if out, _ := a.EditJob(ctx, owner, `{"id":"nope","description":"x"}`); okReply(out) {
		t.Fatalf("an unknown job must not be edited: %s", out)
	}
}

func TestJobsEditCompletion(t *testing.T) {
	c := newTestCLI()
	texts := func(s []prompt.Suggest) string {
		var out []string
		for _, x := range s {
			out = append(out, x.Text)
		}
		return strings.Join(out, " ")
	}
	if got := texts(c.jobsEditSuggestions([]string{"digest"}, "", true)); !strings.Contains(got, "--deliver-on") || !strings.Contains(got, "--no-notify") {
		t.Errorf("after the id the flags are offered, got %q", got)
	}
	if got := texts(c.jobsEditSuggestions([]string{"digest", "--deliver-on"}, "", true)); !strings.Contains(got, "change") {
		t.Errorf("--deliver-on offers the modes, got %q", got)
	}
	if got := texts(c.jobsEditSuggestions([]string{"digest", "--tools"}, "", true)); !strings.Contains(got, "mcp") {
		t.Errorf("--tools offers the MCP wildcard, got %q", got)
	}
	if got := c.jobsEditSuggestions([]string{"digest", "--description"}, "", true); got != nil {
		t.Errorf("free text offers nothing, got %v", got)
	}
	if got := texts(c.jobsEditSuggestions([]string{"digest"}, "--", false)); !strings.Contains(got, "--ends") || !strings.Contains(got, "--max-runs") {
		t.Errorf("the end is offered among the flags, got %q", got)
	}
	if got := texts(c.jobsEditSuggestions([]string{"digest", "--ends"}, "", true)); !strings.Contains(got, "7d") || !strings.Contains(got, "none") || !strings.Contains(got, "18:00") {
		t.Errorf("--ends offers the ways an end is written, got %q", got)
	}
	if got := c.jobsEditSuggestions([]string{"digest", "--max-runs"}, "", true); got != nil {
		t.Errorf("a number offers nothing, got %v", got)
	}
	bot := texts(botEndFlagName(c.jobsEditSuggestions([]string{"digest"}, "--", false), "--"))
	if !strings.Contains(bot, "--until") || strings.Contains(bot, "--ends") {
		t.Errorf("/bot calls its end --until, got %q", bot)
	}
	if got := botEndFlagName([]prompt.Suggest{{Text: "--ends"}}, "--e"); len(got) != 0 {
		t.Errorf("--until does not answer to what was typed, got %v", got)
	}
	subs := texts(jobsSubcommandSuggestions())
	if !strings.Contains(subs, "edit") || !strings.Contains(subs, "run") {
		t.Errorf("/jobs must offer edit and run, got %q", subs)
	}
}
