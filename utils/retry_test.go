/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package utils

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"go.uber.org/zap"
)

// A caller whose deadline already passed gets the failure back at once: each
// further attempt would fail the same way and only add its backoff.
func TestRetryStopsWhenTheContextIsDone(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	calls := 0
	start := time.Now()
	_, err := Retry(ctx, zap.NewNop(), 5, time.Hour, func(ctx context.Context) (string, error) {
		calls++
		<-ctx.Done()
		return "", fmt.Errorf("turn: %w", ctx.Err())
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want the deadline", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1: a dead context must not be retried", calls)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("returned after %s: the backoff ran against a dead context", took)
	}
}

// Cancelling during the wait between attempts returns right away with the
// failure that caused the wait.
func TestRetryBackoffHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	want := &APIError{StatusCode: 503, Message: "busy"}
	calls := 0
	start := time.Now()
	_, err := Retry(WithRetryObserver(ctx, func(RetryNotice) { cancel() }), zap.NewNop(), 5, time.Hour,
		func(context.Context) (string, error) {
			calls++
			return "", want
		})
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want the 503", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("returned after %s: the backoff ignored the cancellation", took)
	}
}

func TestRetryTellsTheObserverBeforeEachWait(t *testing.T) {
	var got []RetryNotice
	ctx := WithRetryObserver(context.Background(), func(n RetryNotice) { got = append(got, n) })
	calls := 0
	out, err := Retry(ctx, zap.NewNop(), 4, time.Millisecond, func(context.Context) (string, error) {
		calls++
		switch calls {
		case 1:
			return "", &APIError{StatusCode: 429, Message: "slow down"}
		case 2:
			return "", fmt.Errorf("dial: %w", context.DeadlineExceeded)
		}
		return "ok", nil
	})
	if err != nil || out != "ok" {
		t.Fatalf("Retry = %q, %v", out, err)
	}
	want := []RetryNotice{
		{Attempt: 1, MaxAttempts: 4, Backoff: time.Millisecond, Cause: "429"},
		{Attempt: 2, MaxAttempts: 4, Backoff: 2 * time.Millisecond, Cause: "timeout"},
	}
	if len(got) != len(want) {
		t.Fatalf("notices = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("notice %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// The last attempt has no retry after it, so it must not announce one.
func TestRetryDoesNotAnnounceAfterTheLastAttempt(t *testing.T) {
	notices := 0
	ctx := WithRetryObserver(context.Background(), func(RetryNotice) { notices++ })
	want := &APIError{StatusCode: 500, Message: "boom"}
	_, err := Retry(ctx, zap.NewNop(), 3, time.Millisecond, func(context.Context) (string, error) {
		return "", want
	})
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want the 500", err)
	}
	if notices != 2 {
		t.Fatalf("notices = %d, want 2 for 3 attempts", notices)
	}
}

func TestNoRetryReason(t *testing.T) {
	timeout := fmt.Errorf("turn: %w", context.DeadlineExceeded)
	done, cancel := context.WithCancel(context.Background())
	cancel()
	cases := []struct {
		name  string
		ctx   context.Context
		err   error
		took  time.Duration
		retry bool
	}{
		{"quick timeout is a hiccup", context.Background(), timeout, 5 * time.Second, true},
		{"timeout after the whole budget is not sent again", context.Background(), timeout, 10 * time.Minute, false},
		{"slow 503 is still retried", context.Background(), &APIError{StatusCode: 503}, 10 * time.Minute, true},
		{"rate limit", context.Background(), &APIError{StatusCode: 429}, time.Second, true},
		{"bad request", context.Background(), &APIError{StatusCode: 400}, time.Second, false},
		{"plain error", context.Background(), errors.New("nope"), time.Second, false},
		{"caller gone", done, &APIError{StatusCode: 503}, time.Second, false},
	}
	for _, c := range cases {
		if got := noRetryReason(c.ctx, c.err, c.took) == ""; got != c.retry {
			t.Errorf("%s: retry = %v, want %v", c.name, got, c.retry)
		}
	}
}

// A timeout that used the whole limit comes back once, still recognizable as
// a deadline, with the wait spelled out for whoever reads the error.
func TestRetryExplainsATimeoutItWillNotRepeat(t *testing.T) {
	prev := slowTimeoutNoRetry
	slowTimeoutNoRetry = 30 * time.Millisecond
	defer func() { slowTimeoutNoRetry = prev }()

	calls := 0
	_, err := Retry(context.Background(), zap.NewNop(), 5, time.Hour, func(context.Context) (string, error) {
		calls++
		time.Sleep(60 * time.Millisecond)
		return "", fmt.Errorf("Post \"https://api.example\": %w", context.DeadlineExceeded)
	})
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want it to stay a deadline", err)
	}
	if got := err.Error(); got == "Post \"https://api.example\": context deadline exceeded" {
		t.Fatalf("the error says nothing about the wait: %q", got)
	}
}
