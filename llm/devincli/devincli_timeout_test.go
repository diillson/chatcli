/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package devincli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/llm/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// countingDevin is a fake binary that appends a line to a file each time it
// runs, then behaves as script says. The count is how a test tells one
// invocation from a silent second one.
func countingDevin(t *testing.T, script string) (bin, runs string) {
	t.Helper()
	runs = filepath.Join(t.TempDir(), "runs")
	return fakeDevin(t, "echo run >> "+runs+"\n"+script), runs
}

func runCount(t *testing.T, runs string) int {
	t.Helper()
	data, err := os.ReadFile(runs)
	if os.IsNotExist(err) {
		return 0
	}
	require.NoError(t, err)
	return strings.Count(string(data), "run")
}

// A turn that ran into DEVIN_CLI_TIMEOUT is reported as that, once. With the
// default five attempts the same turn used to be sent again in silence, each
// time for the full limit.
func TestSendPrompt_OwnTimeoutNamesTheKnob(t *testing.T) {
	t.Setenv("DEVIN_CLI_TIMEOUT", "300ms")
	bin, _ := countingDevin(t, `sleep 5; echo late`)
	c := NewClient(bin, "claude-sonnet-4.6", zap.NewNop(), 1, 0)
	_, err := c.SendPrompt(context.Background(), "hi", nil, 0)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Contains(t, err.Error(), i18n.T("llm.devincli.timeout", "300ms"))
}

// When the caller's own deadline is the one that fired, the error must not
// send anyone to raise DEVIN_CLI_TIMEOUT, and the dead context is not retried.
func TestSendPrompt_CallerDeadlineIsNotBlamedOnTheProviderTimeout(t *testing.T) {
	t.Setenv("DEVIN_CLI_TIMEOUT", "10m")
	bin, runs := countingDevin(t, `sleep 5; echo late`)
	c := NewClient(bin, "claude-sonnet-4.6", zap.NewNop(), 5, time.Hour)

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := c.SendPrompt(ctx, "hi", nil, 0)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Contains(t, err.Error(), i18n.T("llm.devincli.caller_deadline"))
	assert.NotContains(t, err.Error(), "10m0s")
	assert.Less(t, time.Since(start), 5*time.Second, "a dead context must not be retried through the backoff")
	assert.Equal(t, 1, runCount(t, runs))
}

func TestSendPrompt_CancellationIsReportedAsCancellation(t *testing.T) {
	bin, runs := countingDevin(t, `sleep 5; echo late`)
	c := NewClient(bin, "claude-sonnet-4.6", zap.NewNop(), 5, time.Hour)

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	start := time.Now()
	_, err := c.SendPrompt(ctx, "hi", nil, 0)
	require.ErrorIs(t, err, context.Canceled)
	assert.Less(t, time.Since(start), 5*time.Second)
	assert.Equal(t, 1, runCount(t, runs))
}

// A caller that gave up in the queue never ran the CLI, and the error says so.
func TestSendPrompt_QueueTimeoutSaysTheTurnNeverStarted(t *testing.T) {
	bin := fakeDevin(t, `sleep 2; echo done`)
	c := NewClient(bin, "claude-sonnet-4.6", zap.NewNop(), 5, time.Hour)

	go func() { _, _ = c.SendPrompt(context.Background(), "long", nil, 0) }()
	time.Sleep(200 * time.Millisecond) // let the first call take the slot

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := c.SendPrompt(ctx, "queued", nil, 0)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Contains(t, err.Error(), i18n.T("llm.devincli.queue_abandoned"))
	assert.Less(t, time.Since(start), 2*time.Second)
}

// The case from the field: a background call queued behind a long interactive
// turn. Its limit, handed over as a turn budget, starts when its own turn
// does, so it survives a wait longer than the limit itself.
func TestSendPrompt_TurnBudgetStartsAfterTheQueue(t *testing.T) {
	t.Setenv("DEVIN_CLI_TIMEOUT", "10m")
	bin := fakeDevin(t, `sleep 1; echo answered`)
	c := NewClient(bin, "claude-sonnet-4.6", zap.NewNop(), 1, 0)
	require.True(t, client.HonorsTurnBudget(c))

	go func() { _, _ = c.SendPrompt(context.Background(), "interactive", nil, 0) }()
	time.Sleep(200 * time.Millisecond) // let the first call take the slot

	// 1.5s covers its own 1s turn but not the ~0.8s queue plus the turn.
	ctx, cancel := client.ContextForTurn(context.Background(), c, 1500*time.Millisecond)
	defer cancel()
	out, err := c.SendPrompt(ctx, "background", nil, 0)
	require.NoError(t, err)
	assert.Equal(t, "answered", out)
}

// The budget still bounds the turn once it runs, and the error is the
// provider-side timeout carrying the budget, not the configured maximum.
func TestSendPrompt_TurnBudgetBoundsTheTurn(t *testing.T) {
	t.Setenv("DEVIN_CLI_TIMEOUT", "10m")
	bin, runs := countingDevin(t, `sleep 5; echo late`)
	c := NewClient(bin, "claude-sonnet-4.6", zap.NewNop(), 1, 0)

	ctx, cancel := client.ContextForTurn(context.Background(), c, 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := c.SendPrompt(ctx, "hi", nil, 0)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Contains(t, err.Error(), "300ms")
	assert.Less(t, time.Since(start), 3*time.Second)
	assert.Equal(t, 1, runCount(t, runs))
}
