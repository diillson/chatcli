/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package client

import (
	"context"
	"time"
)

// A turn budget is how long a caller is willing to let one model call run,
// handed over as a hint instead of a context deadline.
//
// The difference matters for a client that runs one turn at a time and makes
// the others wait in line. A context deadline starts counting when the caller
// sets it, so a background call queued behind a long interactive turn spends
// its whole allowance waiting and is cut off moments after it finally starts.
// A budget only starts when the turn does.

type turnBudgetKey struct{}

// WithTurnBudget returns a context asking for a turn of at most d.
func WithTurnBudget(ctx context.Context, d time.Duration) context.Context {
	if d <= 0 {
		return ctx
	}
	return context.WithValue(ctx, turnBudgetKey{}, d)
}

// TurnBudgetFromContext returns the budget set by WithTurnBudget.
func TurnBudgetFromContext(ctx context.Context) (time.Duration, bool) {
	d, ok := ctx.Value(turnBudgetKey{}).(time.Duration)
	return d, ok && d > 0
}

// TurnBudgetHonorer is implemented by a client that queues its turns and
// applies TurnBudgetFromContext to the turn itself, not to the wait.
type TurnBudgetHonorer interface {
	HonorsTurnBudget() bool
}

// HonorsTurnBudget reports whether c, or the client it wraps, applies a turn
// budget on its own. When it does not, the caller must bound the call with a
// context deadline as usual.
func HonorsTurnBudget(c LLMClient) bool {
	for depth := 0; c != nil && depth < 8; depth++ {
		if h, ok := c.(TurnBudgetHonorer); ok {
			return h.HonorsTurnBudget()
		}
		u, ok := c.(interface{ Unwrap() LLMClient })
		if !ok {
			return false
		}
		c = u.Unwrap()
	}
	return false
}

// ContextForTurn bounds one call to c by d: as a turn budget when the client
// applies one itself, as a context deadline otherwise.
func ContextForTurn(parent context.Context, c LLMClient, d time.Duration) (context.Context, context.CancelFunc) {
	if HonorsTurnBudget(c) {
		return context.WithCancel(WithTurnBudget(parent, d))
	}
	return context.WithTimeout(parent, d)
}
