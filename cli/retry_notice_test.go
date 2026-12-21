/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cli

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/utils"
	"go.uber.org/zap"
)

// A retried model call shows on the agent's turn line while the next attempt
// runs, and a new call starts clean.
func TestRetryNoticeReachesTheTurnSpinner(t *testing.T) {
	a := &AgentMode{cli: &ChatCLI{animation: NewAnimationManager()}}
	ctx := a.cli.withRetryNotices(context.Background())

	var during string
	calls := 0
	_, err := utils.Retry(ctx, zap.NewNop(), 3, time.Millisecond, func(context.Context) (string, error) {
		calls++
		if calls == 1 {
			return "", &utils.APIError{StatusCode: 529, Message: "overloaded"}
		}
		during, _ = a.buildTurnSpinnerFrame(time.Minute, "m", false)
		return "ok", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := i18n.T("llm.retry.notice.status", "529", 2, 3)
	if !strings.Contains(during, want) {
		t.Fatalf("frame during the retry = %q, want it to carry %q", during, want)
	}
	if strings.Contains(during, "overloaded") {
		t.Fatalf("the provider's error text must stay out of the status line: %q", during)
	}

	a.cli.withRetryNotices(context.Background())
	if after, _ := a.buildTurnSpinnerFrame(time.Minute, "m", false); strings.Contains(after, want) {
		t.Fatalf("the next call must start without the old notice: %q", after)
	}
}

func TestRetryNoticeText(t *testing.T) {
	got := retryNoticeText(utils.RetryNotice{Attempt: 1, MaxAttempts: 5, Cause: "timeout"})
	if want := i18n.T("llm.retry.notice.timeout", 2, 5); got != want {
		t.Fatalf("timeout notice = %q, want %q", got, want)
	}
}

// Surfaces without a spinner (tests, headless runs) get the context back
// untouched instead of a nil dereference.
func TestWithRetryNoticesWithoutASpinner(t *testing.T) {
	var none *ChatCLI
	ctx := context.Background()
	if none.withRetryNotices(ctx) != ctx || (&ChatCLI{}).withRetryNotices(ctx) != ctx {
		t.Fatal("no spinner, no observer")
	}
}

// ShowThinkingAnimation opens a new wait, so it drops the previous notice.
func TestAnimationNoticeClearsOnANewWait(t *testing.T) {
	am := NewAnimationManager()
	am.SetNotice("x")
	am.ShowThinkingAnimation("model")
	defer am.StopThinkingAnimation()
	if am.Notice() != "" {
		t.Fatalf("notice survived a new wait: %q", am.Notice())
	}
}

// A short wait shows only the message; a long one shows the clock, and a
// retry in progress is named before it.
func TestSpinnerLine(t *testing.T) {
	if got := spinnerLine("model", "", 5*time.Second); got != "model" {
		t.Fatalf("short wait = %q", got)
	}
	if got := spinnerLine("model", "", 95*time.Second); got != "model · 1m35s" {
		t.Fatalf("long wait = %q", got)
	}
	if got := spinnerLine("model", "retrying", 95*time.Second); got != "model — retrying · 1m35s" {
		t.Fatalf("retry on a long wait = %q", got)
	}
}
