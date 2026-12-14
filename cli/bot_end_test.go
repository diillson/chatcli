/*
 * ChatCLI - Bots: the desk the web page works at
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/diillson/chatcli/cli/scheduler"
)

// A bot takes an end from the tool, under the names a model reaches for,
// and shows it back.
func TestBotEndFromTheTool(t *testing.T) {
	_, a := botSession(t)
	b := botCall(t, a, "create", `{"name":"campaign","when":"every 1h","instructions":"watch the campaign","ends":"7d","max_runs":10}`).Bot
	if b.MaxRuns != 10 || b.RunsLeft == nil || *b.RunsLeft != 10 || b.EndedBy != "" {
		t.Fatalf("the run limit: %+v", b)
	}
	if d := time.Until(b.Ends); d < 6*24*time.Hour || d > 7*24*time.Hour+time.Minute {
		t.Fatalf("the end is seven days from now, got %s", b.Ends)
	}
	// An edit moves one half and leaves the other.
	b = botCall(t, a, "edit", `{"name":"campaign","max_runs":0}`).Bot
	if b.MaxRuns != 0 || b.RunsLeft != nil || b.Ends.IsZero() {
		t.Fatalf("0 removes the limit and keeps the end time: %+v", b)
	}
	b = botCall(t, a, "edit", `{"name":"campaign","ends":"none","max_runs":3}`).Bot
	if !b.Ends.IsZero() || b.MaxRuns != 3 {
		t.Fatalf("none removes the end time: %+v", b)
	}
	ctx := context.Background()
	for _, bad := range []string{
		`{"name":"campaign","ends":"2020-01-01"}`, `{"name":"campaign","ends":"whenever"}`, `{"name":"campaign","max_runs":-2}`,
	} {
		if _, err := a.BotCommand(ctx, "edit", bad); err == nil {
			t.Errorf("must be refused: %s", bad)
		}
	}
}

// The command takes the same end, and says it in /bot show.
func TestBotEndFromTheCommand(t *testing.T) {
	c, a := botSession(t)
	ctx := context.Background()
	out := stripANSI(captureStdout(t, func() {
		c.handleBotCommand(ctx, `/bot create launch --every 1h --do "watch the launch" --until "0 18 * * 5" --max-runs 4`)
	}))
	b := botCall(t, a, "show", `{"name":"launch"}`).Bot
	if b.MaxRuns != 4 || b.Ends.Weekday() != time.Friday || b.Ends.Hour() != 18 {
		t.Fatalf("a cron end is its next match, got %+v\n%s", b, out)
	}
	out = stripANSI(captureStdout(t, func() { c.handleBotCommand(ctx, "/bot show launch") }))
	if !strings.Contains(out, "Ends") || !strings.Contains(out, "after 4 runs (4 left)") || !strings.Contains(out, b.Ends.Local().Format("2006-01-02 15:04")) {
		t.Errorf("/bot show must say when the bot ends:\n%s", out)
	}
	c.handleBotCommand(ctx, "/bot edit launch --until none --max-runs 0")
	if b = botCall(t, a, "show", `{"name":"launch"}`).Bot; !b.Ends.IsZero() || b.MaxRuns != 0 {
		t.Errorf("the end is removed: %+v", b)
	}
}

// A bot held at its end reads as ended, with why, and not as paused.
func TestAnEndedBotReadsAsEnded(t *testing.T) {
	j := &scheduler.Job{
		ID: "abc", Name: "done", Status: scheduler.StatusPaused, CycleCount: 3, MaxRuns: 3,
		EndedBy: scheduler.EndedByRuns, PauseReason: "ended: it ran 3 time(s), its limit",
		Schedule: scheduler.Schedule{Kind: scheduler.ScheduleInterval, Interval: time.Hour},
	}
	v := botViewOf(j, false)
	if v.Status != BotStatusEnded || v.EndedBy != scheduler.EndedByRuns || v.RunsLeft == nil || *v.RunsLeft != 0 || !strings.Contains(v.PausedBecause, "ran 3") {
		t.Fatalf("an ended bot: %+v", v)
	}
	j.EndedBy, j.PauseReason = "", "paused by hand"
	if v = botViewOf(j, false); v.Status != string(scheduler.StatusPaused) || v.EndedBy != "" {
		t.Fatalf("a paused bot stays paused: %+v", v)
	}
}
