/*
 * ChatCLI - Bots: the trail, the tail and the numbers
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	prompt "github.com/c-bata/go-prompt"
	"github.com/diillson/chatcli/cli/scheduler"
)

// writeBotRun writes the steps of one finished run of a bot, the way the
// dispatcher and the bridge do while it runs.
func writeBotRun(t *testing.T, c *ChatCLI, id, name string, outcome scheduler.Outcome, reason string) {
	t.Helper()
	store := c.botTrails()
	ctx, trail := store.NewRunTrailContext(context.Background(), scheduler.JobID(id), name)
	if scheduler.TrailFrom(ctx) != trail {
		t.Fatal("the run's trail must ride its context")
	}
	trail.Model("CLAUDEAI", "claude-sonnet-5-5")
	trail.Tool(scheduler.ToolStep{Tool: "@coder exec", Args: "gh pr list", Status: scheduler.TrailOK, Output: "#1", Started: time.Now(), Duration: 1200 * time.Millisecond})
	if outcome == scheduler.OutcomeSuccess {
		trail.Answer("1 open PR")
	}
	store.Append(scheduler.TrailEntry{
		Job: scheduler.JobID(id), Name: name, Run: scheduler.GroupTrail(mustRead(t, store, id))[runCount(t, store, id)-1].ID,
		Kind: scheduler.TrailRunEnded, Status: string(outcome), Reason: reason, DurationMS: 15200, Model: "CLAUDEAI:claude-sonnet-5-5",
	})
	// Two runs written in the same millisecond would share an id.
	time.Sleep(3 * time.Millisecond)
}

func mustRead(t *testing.T, store *scheduler.TrailStore, id string) []scheduler.TrailEntry {
	t.Helper()
	entries, _, err := store.Read(scheduler.JobID(id))
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func runCount(t *testing.T, store *scheduler.TrailStore, id string) int {
	return len(scheduler.GroupTrail(mustRead(t, store, id)))
}

func TestBotTrailTailAndStats(t *testing.T) {
	c, a := botSession(t)
	ctx := context.Background()
	pulse := botCall(t, a, "create", `{"name":"pulse","when":"every 1h","instructions":"watch the repository"}`).Bot
	other := botCall(t, a, "create", `{"name":"other","when":"every 1h","instructions":"watch something else"}`).Bot
	writeBotRun(t, c, pulse.ID, "pulse", scheduler.OutcomeSuccess, "")
	writeBotRun(t, c, pulse.ID, "pulse", scheduler.OutcomeFailed, scheduler.ReasonProvider)
	writeBotRun(t, c, other.ID, "other", scheduler.OutcomeSuccess, "")

	// The tool: the newest run, step by step; a number may come as text.
	raw, err := a.BotCommand(ctx, "trail", `{"name":"pulse","runs":"1"}`)
	if err != nil {
		t.Fatal(err)
	}
	var trail struct {
		Bot  string               `json:"bot"`
		Runs []scheduler.TrailRun `json:"runs"`
	}
	if err := json.Unmarshal([]byte(raw), &trail); err != nil {
		t.Fatal(err)
	}
	if trail.Bot != "pulse" || len(trail.Runs) != 1 || trail.Runs[0].Reason != scheduler.ReasonProvider || len(trail.Runs[0].Steps) != 4 {
		t.Fatalf("the newest run with its steps, got %s", raw)
	}
	if _, err := a.BotCommand(ctx, "trail", `{"name":"nobody"}`); err == nil {
		t.Error("the trail of a bot that does not exist is an error")
	}

	// The numbers: of one bot, and of all with their total.
	raw, err = a.BotCommand(ctx, "stats", `{"name":"pulse","days":0}`)
	if err != nil {
		t.Fatal(err)
	}
	var one struct {
		Stats []BotStats `json:"stats"`
	}
	_ = json.Unmarshal([]byte(raw), &one)
	if len(one.Stats) != 1 || one.Stats[0].Stats.Runs != 2 || one.Stats[0].Stats.Failed != 1 || one.Stats[0].Stats.Reasons[scheduler.ReasonProvider] != 1 {
		t.Fatalf("the numbers of one bot, got %s", raw)
	}
	all, err := a.botStats(ctx, "", botStatsDefaultDays)
	if err != nil || len(all) != 3 || all[2].Name != botStatsTotal || all[2].Stats.Runs != 3 {
		t.Fatalf("every bot, then the total: %+v, %v", all, err)
	}

	// What a person reads.
	out := stripANSI(captureStdout(t, func() { c.handleBotCommand(ctx, "/bot trail pulse --runs 5") }))
	for _, want := range []string{"model CLAUDEAI:claude-sonnet-5-5", "tool @coder exec ok 1.2s", "gh pr list", "answer", "ended failed 15.2s", "(provider refused)"} {
		if !strings.Contains(out, want) {
			t.Errorf("/bot trail must show %q:\n%s", want, out)
		}
	}
	out = stripANSI(captureStdout(t, func() { c.handleBotCommand(ctx, "/bot stats") }))
	for _, want := range []string{"pulse", "other", "All bots", "2 · 1 succeeded (50%) · 1 failed", "provider refused ×1", "@coder exec ×3", "p95 15.2s"} {
		if !strings.Contains(out, want) {
			t.Errorf("/bot stats must show %q:\n%s", want, out)
		}
	}
	out = stripANSI(captureStdout(t, func() { c.handleBotCommand(ctx, "/bot tail --no-follow --lines 2") }))
	if lines := strings.Split(strings.TrimSpace(out), "\n"); len(lines) != 2 || !strings.Contains(lines[1], "other") || !strings.Contains(lines[1], "ended success") {
		t.Errorf("the last two steps of all bots, each with its bot:\n%s", out)
	}
	out = stripANSI(captureStdout(t, func() { c.jobsTrail(ctx, []string{pulse.ID, "--runs", "1"}) }))
	if !strings.Contains(out, "tool @coder exec") {
		t.Errorf("/jobs trail shows the same steps for any job:\n%s", out)
	}
	for _, bad := range []string{"/bot trail", "/bot tail nobody", "/bot stats --days x", "/bot trail pulse extra"} {
		if got := captureStdout(t, func() { c.handleBotCommand(ctx, bad) }); strings.Contains(got, "@coder exec") || strings.TrimSpace(got) == "" {
			t.Errorf("%s must explain itself and show no steps:\n%s", bad, got)
		}
	}
}

// A tail keeps printing what is written until it is interrupted.
func TestBotTailFollowsUntilInterrupted(t *testing.T) {
	c, a := botSession(t)
	pulse := botCall(t, a, "create", `{"name":"pulse","when":"every 1h","instructions":"watch"}`).Bot
	writeBotRun(t, c, pulse.ID, "pulse", scheduler.OutcomeSuccess, "")
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(60 * time.Millisecond)
		c.botTrails().Append(scheduler.TrailEntry{Job: scheduler.JobID(pulse.ID), Name: "pulse", Run: "live", Kind: scheduler.TrailTool, Tool: "@websearch", Status: scheduler.TrailBlocked})
		time.Sleep(700 * time.Millisecond)
		cancel()
	}()
	out := stripANSI(captureStdout(t, func() { c.handleBotCommand(ctx, "/bot tail pulse --lines 1") }))
	if !strings.Contains(out, "ended success") || !strings.Contains(out, "tool @websearch blocked") || !strings.Contains(out, "Ctrl+C") {
		t.Errorf("the last step, then the one written while following:\n%s", out)
	}
	if strings.Contains(out, "gh pr list") {
		t.Errorf("--lines 1 shows one earlier step only:\n%s", out)
	}
}

func TestBotObserveFlagsAndCompletion(t *testing.T) {
	f, err := parseBotObserveFlags([]string{"pulse", "--runs", "9", "-n", "4", "--days", "0", "--no-follow"})
	if err != nil || f.name != "pulse" || f.runs != 9 || f.lines != 4 || f.days != 0 || !f.noFollow {
		t.Fatalf("flags: %+v, %v", f, err)
	}
	for _, bad := range [][]string{{"--runs"}, {"--runs", "-2"}, {"--what"}, {"a", "b"}} {
		if _, err := parseBotObserveFlags(bad); err == nil {
			t.Errorf("%v must be refused", bad)
		}
	}
	var n looseInt
	if err := json.Unmarshal([]byte(`"12"`), &n); err != nil || n != 12 {
		t.Errorf("a number written as text: %d, %v", n, err)
	}
	if err := json.Unmarshal([]byte(`"many"`), &n); err == nil {
		t.Error("a word is not a number")
	}
	if got := sparkline([]int{0, 1, 4, 8}); got != "·▁▄█" {
		t.Errorf("sparkline: %q", got)
	}
	if fmtMS(850) != "850ms" || fmtMS(125_000) != "2m05s" {
		t.Errorf("durations: %s, %s", fmtMS(850), fmtMS(125_000))
	}

	c, a := botSession(t)
	botCall(t, a, "create", `{"name":"pulse","when":"every 1h","instructions":"watch"}`)
	texts := func(line string) string {
		buf := prompt.NewBuffer()
		buf.InsertText(line, false, true)
		var out []string
		for _, s := range c.getBotSuggestions(*buf.Document()) {
			out = append(out, s.Text)
		}
		return strings.Join(out, " ")
	}
	if got := texts("/bot t"); got != "trail tail" {
		t.Errorf("the subcommands: %q", got)
	}
	if got := texts("/bot tail "); got != "pulse --lines --no-follow" {
		t.Errorf("a bot, or the flags of tail: %q", got)
	}
	if got := texts("/bot stats pulse --"); got != "--days" {
		t.Errorf("the flag of stats: %q", got)
	}
	if got := texts("/bot trail pulse --runs "); got != "" {
		t.Errorf("a number is typed, not completed: %q", got)
	}
}

// A model cannot hold a prompt: it follows a run by coming back with the
// cursor of its last reply. And the trail of any job is a tool call away.
func TestToolsFollowWithACursorAndReadAnyJob(t *testing.T) {
	c, a := botSession(t)
	ctx := context.Background()
	pulse := botCall(t, a, "create", `{"name":"pulse","when":"every 1h","instructions":"watch"}`).Bot
	writeBotRun(t, c, pulse.ID, "pulse", scheduler.OutcomeSuccess, "")

	type tailReply struct {
		Steps  []scheduler.TrailEntry `json:"steps"`
		Cursor string                 `json:"cursor"`
	}
	tail := func(in string) tailReply {
		t.Helper()
		raw, err := a.BotCommand(ctx, "tail", in)
		if err != nil {
			t.Fatalf("@bot tail %s: %v", in, err)
		}
		var r tailReply
		if err := json.Unmarshal([]byte(raw), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	first := tail(`{"lines":"2"}`)
	if len(first.Steps) != 2 || first.Steps[1].Kind != scheduler.TrailRunEnded || first.Cursor == "" {
		t.Fatalf("the latest steps and a cursor, got %+v", first)
	}
	if again := tail(`{"cursor":"` + first.Cursor + `"}`); len(again.Steps) != 0 || again.Cursor == "" {
		t.Fatalf("nothing happened since: no steps, got %+v", again.Steps)
	}
	c.botTrails().Append(scheduler.TrailEntry{Job: scheduler.JobID(pulse.ID), Name: "pulse", Run: "live", Kind: scheduler.TrailTool, Tool: "@websearch", Status: scheduler.TrailOK})
	if since := tail(`{"name":"pulse","cursor":"` + first.Cursor + `"}`); len(since.Steps) != 1 || since.Steps[0].Tool != "@websearch" {
		t.Fatalf("only the step written since, got %+v", since.Steps)
	}
	for _, bad := range []string{`{"cursor":"not-a-cursor"}`, `{"name":"nobody"}`} {
		if _, err := a.BotCommand(ctx, "tail", bad); err == nil {
			t.Errorf("@bot tail %s must be an error", bad)
		}
	}

	// @scheduler trail: any job, by id or name.
	raw, err := a.JobTrail(ctx, a.botOwner(), `{"id":"pulse","runs":"1"}`)
	if err != nil {
		t.Fatal(err)
	}
	var jt struct {
		Name string               `json:"name"`
		Runs []scheduler.TrailRun `json:"runs"`
	}
	_ = json.Unmarshal([]byte(raw), &jt)
	if jt.Name != "pulse" || len(jt.Runs) != 1 {
		t.Fatalf("the trail of a job by name, got %s", raw)
	}
	if _, err := a.JobTrail(ctx, a.botOwner(), `{}`); err == nil {
		t.Error("a trail needs a job")
	}
	if _, err := a.JobTrail(ctx, a.botOwner(), `{"id":"nobody-at-all"}`); err == nil {
		t.Error("the trail of a job that does not exist is an error")
	}
}

// A deleted bot leaves the fleet's numbers: its runs used to stay in the
// list and in the total of bots it was no longer one of.
func TestBotStatsLeaveOutADeletedBot(t *testing.T) {
	c, a := botSession(t)
	ctx := context.Background()
	kept := botCall(t, a, "create", `{"name":"kept","when":"every 1h","instructions":"watch"}`).Bot
	gone := botCall(t, a, "create", `{"name":"gone","when":"every 1h","instructions":"watch"}`).Bot
	also := botCall(t, a, "create", `{"name":"also","when":"every 1h","instructions":"watch"}`).Bot
	writeBotRun(t, c, kept.ID, "kept", scheduler.OutcomeSuccess, "")
	writeBotRun(t, c, also.ID, "also", scheduler.OutcomeSuccess, "")
	writeBotRun(t, c, gone.ID, "gone", scheduler.OutcomeFailed, scheduler.ReasonProvider)
	writeBotRun(t, c, gone.ID, "gone", scheduler.OutcomeFailed, scheduler.ReasonProvider)

	before, err := a.botStats(ctx, "", 0)
	if err != nil || len(before) != 4 || before[3].Stats.Runs != 4 {
		t.Fatalf("three bots and their total before the delete: %+v, %v", before, err)
	}
	botCall(t, a, "delete", `{"name":"gone"}`)
	after, err := a.botStats(ctx, "", 0)
	if err != nil || len(after) != 3 {
		t.Fatalf("two bots and their total after the delete: %+v, %v", after, err)
	}
	for _, row := range after {
		if row.Name == "gone" {
			t.Errorf("a deleted bot is not a row of the fleet: %+v", row)
		}
	}
	if total := after[2]; total.Name != botStatsTotal || total.Stats.Runs != 2 || total.Stats.Failed != 0 {
		t.Errorf("the total counts the bots that exist: %+v", total.Stats)
	}
}
