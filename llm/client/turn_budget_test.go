/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package client

import (
	"context"
	"testing"
	"time"

	"github.com/diillson/chatcli/models"
)

type plainClient struct{}

func (plainClient) GetModelName() string { return "plain" }
func (plainClient) SendPrompt(context.Context, string, []models.Message, int) (string, error) {
	return "", nil
}

type queuingClient struct{ plainClient }

func (queuingClient) HonorsTurnBudget() bool { return true }

type wrapper struct {
	plainClient
	inner LLMClient
}

func (w wrapper) Unwrap() LLMClient { return w.inner }

func TestHonorsTurnBudgetSeesThroughWrappers(t *testing.T) {
	if HonorsTurnBudget(nil) || HonorsTurnBudget(plainClient{}) {
		t.Fatal("a plain client does not honor a turn budget")
	}
	if !HonorsTurnBudget(queuingClient{}) {
		t.Fatal("a queuing client honors it")
	}
	if !HonorsTurnBudget(wrapper{inner: wrapper{inner: queuingClient{}}}) {
		t.Fatal("the answer must come from the wrapped client")
	}
	if HonorsTurnBudget(wrapper{inner: plainClient{}}) {
		t.Fatal("a wrapped plain client does not honor it")
	}
}

// The two shapes of the same limit: a deadline for a client that would
// otherwise run unbounded, a budget and no deadline for one that queues.
func TestContextForTurn(t *testing.T) {
	ctx, cancel := ContextForTurn(context.Background(), plainClient{}, time.Minute)
	defer cancel()
	if _, ok := ctx.Deadline(); !ok {
		t.Fatal("a plain client must be bounded by a deadline")
	}
	if _, ok := TurnBudgetFromContext(ctx); ok {
		t.Fatal("a plain client gets no budget")
	}

	ctx, cancel = ContextForTurn(context.Background(), queuingClient{}, time.Minute)
	if _, ok := ctx.Deadline(); ok {
		t.Fatal("a queuing client must not carry a deadline that runs in the queue")
	}
	if d, ok := TurnBudgetFromContext(ctx); !ok || d != time.Minute {
		t.Fatalf("budget = %v, %v", d, ok)
	}
	cancel()
	if ctx.Err() == nil {
		t.Fatal("cancel must still stop the call")
	}
}
