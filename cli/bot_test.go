/*
 * ChatCLI - Bots: service, /bot command and completion tests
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
	"github.com/diillson/chatcli/cli/plugins"
	"github.com/diillson/chatcli/cli/scheduler"
)

func botSession(t *testing.T) (*ChatCLI, *schedulerPluginAdapter) {
	t.Helper()
	c, _ := handoverSession(t)
	c.initScheduler(context.Background())
	if c.scheduler == nil {
		t.Fatal("the session must run its own scheduler here")
	}
	return c, &schedulerPluginAdapter{cli: c}
}

func botCall(t *testing.T, a *schedulerPluginAdapter, verb, in string) botReplyJSON {
	t.Helper()
	raw, err := a.BotCommand(context.Background(), verb, in)
	if err != nil {
		t.Fatalf("@bot %s %s: %v", verb, in, err)
	}
	var reply botReplyJSON
	if err := json.Unmarshal([]byte(raw), &reply); err != nil || !reply.OK {
		t.Fatalf("@bot %s: unreadable reply %q (%v)", verb, raw, err)
	}
	return reply
}

// The whole life of a bot through the operations the @bot tool calls.
func TestBotLifecycleThroughTheTool(t *testing.T) {
	c, a := botSession(t)
	ctx := context.Background()
	var manager plugins.SchedulerBotManager = a // the adapter is what @bot reaches

	created := botCall(t, a, "create", `{"name":"pr-digest","when":"every 1h","instructions":"list the open pull requests",
		"description":"daily digest","deliver":"telegram","deliver_on":"change"}`)
	b := created.Bot
	if b == nil || b.Name != "pr-digest" || b.Schedule != "every 1h0m0s" || b.Instructions != "list the open pull requests" ||
		b.Recall != scheduler.DefaultBotRecall || b.DeliverOn != "change" || b.Status != "pending" || b.NextRun.IsZero() {
		t.Fatalf("created bot = %+v", b)
	}
	// No daemon here: the reply tells the model the bots stop with the session.
	if created.DaemonRunning || created.Note == "" {
		t.Fatalf("the reply must say no daemon keeps the bots running: %+v", created)
	}

	// A plain job is not a bot: bot operations never touch it.
	if out, err := a.ScheduleJob(ctx, a.botOwner(), `{"name":"plain","when":"+1h","do":"noop"}`); err != nil || !okReply(out) {
		t.Fatalf("schedule: %s, %v", out, err)
	}
	for _, verb := range []string{"show", "edit", "pause", "run", "delete", "logs"} {
		if _, err := manager.BotCommand(ctx, verb, `{"name":"plain","when":"every 2h"}`); err == nil {
			t.Errorf("@bot %s must refuse a job that is not a bot", verb)
		}
	}
	if list := botCall(t, a, "list", ""); len(list.Bots) != 1 || list.Bots[0].Name != "pr-digest" {
		t.Fatalf("the listing holds the bots and nothing else, got %+v", list.Bots)
	}

	// The reserved tag cannot be forged: a job created with it in the
	// input is refused outright.
	if out, _ := a.ScheduleJob(ctx, a.botOwner(), `{"name":"forged","when":"every 1h","do":"noop","tags":{"chatcli.bot":"1"}}`); okReply(out) {
		t.Fatal("an input must not be able to mark its job as a bot")
	}

	edited := botCall(t, a, "edit", `{"name":"pr-digest","instructions":"list the merged pull requests","when":"every 2h","tools":"none","recall":0}`)
	if edited.Bot.Instructions != "list the merged pull requests" || edited.Bot.Schedule != "every 2h0m0s" || edited.Bot.Recall != 0 ||
		edited.Bot.ID != b.ID || edited.Bot.DeliverOn != "change" {
		t.Fatalf("edited bot = %+v", edited.Bot)
	}
	for name, bad := range map[string]string{
		"a one-off schedule":   `{"name":"pr-digest","when":"+5m"}`,
		"empty instructions":   `{"name":"pr-digest","instructions":"  "}`,
		"an unknown bot":       `{"name":"nope","when":"every 2h"}`,
		"a bot without a name": `{"when":"every 2h"}`,
	} {
		if _, err := manager.BotCommand(ctx, "edit", bad); err == nil {
			t.Errorf("editing with %s must be refused", name)
		}
	}
	if _, err := manager.BotCommand(ctx, "create", `{"name":"pr-digest","when":"every 1h","instructions":"again"}`); err == nil {
		t.Error("two live bots cannot share a name")
	}

	// A pause a person asked for carries no scheduler reason; one the
	// scheduler imposed after too many failed runs says why.
	paused := botCall(t, a, "pause", `{"name":"pr-digest"}`).Bot
	if paused.Status != "paused" || paused.PausedBecause != "" {
		t.Fatalf("paused bot = %+v", paused)
	}
	held := &scheduler.Job{Status: scheduler.StatusPaused, PauseReason: "5 failed runs in a row", FailureStreak: scheduler.FailureStreakLimit}
	if got := botViewOf(held, false).PausedBecause; got != held.PauseReason {
		t.Fatalf("a bot the scheduler paused must say why, got %q", got)
	}
	if got := botCall(t, a, "resume", `{"name":"pr-digest"}`).Bot.Status; got != "pending" {
		t.Fatalf("resumed bot is %s", got)
	}
	// Running it fires the agent task; with no model configured the run
	// fails, which is a run in the bot's history and not the end of the
	// bot: it goes back to its schedule.
	botCall(t, a, "run", `{"name":"pr-digest"}`)
	eventually(t, "the bot ran and went back to its schedule", func() bool {
		raw, err := a.BotCommand(ctx, "logs", `{"name":"pr-digest"}`)
		return err == nil && strings.Contains(raw, `"history"`) && strings.Contains(raw, `"status": "pending"`)
	})
	if got := botCall(t, a, "delete", `{"name":"pr-digest"}`).Bot.Status; got != "cancelled" {
		t.Fatalf("deleted bot is %s", got)
	}
	if list := botCall(t, a, "list", ""); len(list.Bots) != 0 {
		t.Fatalf("a deleted bot leaves the listing, got %+v", list.Bots)
	}
	_ = c
}

func TestBotCommand(t *testing.T) {
	c, _ := botSession(t)
	run := func(line string) string {
		return captureStdout(t, func() { c.handleBotCommand(context.Background(), line) })
	}
	if out := run("/bot"); !strings.Contains(out, "/bot create") {
		t.Fatalf("an empty listing says how to create a bot:\n%s", out)
	}
	out := run(`/bot create price-watch --every 30m --do "report the price of the item" --tools @websearch --deliver slack:C1 --deliver-on change --recall 5 --description "watches a price"`)
	for _, want := range []string{"✔", "price-watch", "every 30m0s", "report the price of the item", "slack:C1 (change)", "/jobs daemon start"} {
		if !strings.Contains(out, want) {
			t.Fatalf("create must confirm with %q:\n%s", want, out)
		}
	}
	if out := run("/bot list"); !strings.Contains(out, "price-watch") || !strings.Contains(out, "slack:C1") {
		t.Fatalf("list:\n%s", out)
	}
	if out := run(`/bot edit price-watch --cron "0 9 * * 1-5" --deliver none`); !strings.Contains(out, "0 9 * * 1-5") || strings.Contains(out, "slack:C1") {
		t.Fatalf("edit:\n%s", out)
	}
	if out := run("/bot show price-watch"); !strings.Contains(out, "watches a price") {
		t.Fatalf("show:\n%s", out)
	}
	if out := run("/bot logs price-watch"); strings.Contains(out, "❌") {
		t.Fatalf("logs of a bot that has not run is not an error:\n%s", out)
	}
	for _, line := range []string{"/bot pause price-watch", "/bot resume price-watch", "/bot run price-watch"} {
		if out := run(line); !strings.Contains(out, "✔") {
			t.Fatalf("%s:\n%s", line, out)
		}
	}
	for _, bad := range []string{
		"/bot explode x", "/bot show", "/bot show nope", "/bot edit price-watch", "/bot edit price-watch --bogus x",
		"/bot create one-off --when +5m --do x", `/bot create no-task --every 1h`, `/bot create "unterminated`,
	} {
		if out := run(bad); strings.Contains(out, "✔") {
			t.Errorf("%q must not report success:\n%s", bad, out)
		}
	}
	if out := run("/bot delete price-watch"); !strings.Contains(out, "✔") {
		t.Fatalf("delete:\n%s", out)
	}
	if out := run("/bot help"); !strings.Contains(out, "/bot create <name>") {
		t.Fatalf("help:\n%s", out)
	}
}

func TestRecallPromptBlock(t *testing.T) {
	if recallPromptBlock(nil) != "" {
		t.Fatal("a run with nothing to remember gets no block")
	}
	block := recallPromptBlock([]scheduler.RecallNote{
		{At: time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC), Outcome: scheduler.OutcomeSuccess, Text: "3 PRs open"},
		{At: time.Date(2026, 1, 3, 9, 0, 0, 0, time.UTC), Outcome: scheduler.OutcomeFailed, Text: "github is down"},
	})
	first, second := strings.Index(block, "3 PRs open"), strings.Index(block, "github is down")
	if first < 0 || second < first || !strings.Contains(block, "2026-01-02 09:00") {
		t.Fatalf("the block lists the runs oldest first with their time:\n%s", block)
	}
}

func TestBotCompletion(t *testing.T) {
	c, a := botSession(t)
	botCall(t, a, "create", `{"name":"pr-digest","when":"every 1h","instructions":"x"}`)
	texts := func(line string) string {
		buf := prompt.NewBuffer()
		buf.InsertText(line, false, true)
		var out []string
		for _, s := range c.getBotSuggestions(*buf.Document()) {
			out = append(out, s.Text)
		}
		return strings.Join(out, " ")
	}
	if got := texts("/bot "); !strings.Contains(got, "create") || !strings.Contains(got, "delete") {
		t.Errorf("subcommands, got %q", got)
	}
	if got := texts("/bot show "); got != "pr-digest" {
		t.Errorf("live bot names, got %q", got)
	}
	if got := texts("/bot create "); got != "" {
		t.Errorf("a new bot's name is free text, got %q", got)
	}
	if got := texts("/bot edit pr-digest "); !strings.Contains(got, "--deliver") || !strings.Contains(got, "--recall") {
		t.Errorf("flags after the name, got %q", got)
	}
	if got := texts("/bot edit pr-digest --deliver-on "); !strings.Contains(got, "change") {
		t.Errorf("flag values, got %q", got)
	}
	if got := texts("/bot list "); got != "" {
		t.Errorf("list takes nothing, got %q", got)
	}
}
