/*
 * ChatCLI - Workers: watching the tool calls of a loop from outside
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package workers

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

// Outcome of one tool call, as an observer is told.
const (
	ToolStatusOK        = "ok"
	ToolStatusError     = "error"
	ToolStatusBlocked   = "blocked"
	ToolStatusCancelled = "cancelled"
)

// ToolEvent is one tool call a worker loop made: what it called, when,
// how long it took and how it ended.
type ToolEvent struct {
	// Tool is the tool as a person would name it: "@coder exec",
	// "@websearch", "mcp_github_list_prs".
	Tool     string
	Args     string
	Status   string
	Output   string
	Started  time.Time
	Duration time.Duration
}

// ToolObserver is told of every tool call of the loops run under its
// context. Calls of one turn run in parallel: it must be safe to call
// from several goroutines, and it must not block.
type ToolObserver func(ToolEvent)

type toolObserverKey struct{}

// WithToolObserver makes every worker loop run under the returned context
// report its tool calls to fn. Whoever starts a run that must leave a
// record of what it did (a scheduled job, for one) sets it.
func WithToolObserver(ctx context.Context, fn ToolObserver) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, toolObserverKey{}, fn)
}

func toolObserverFrom(ctx context.Context) ToolObserver {
	fn, _ := ctx.Value(toolObserverKey{}).(ToolObserver)
	return fn
}

// observedToolName is the name of a call for a record: the granted
// plugin, or the engine with its subcommand.
func observedToolName(rtc resolvedToolCall) string {
	if rtc.pluginName != "" {
		return rtc.pluginName
	}
	if rtc.Subcmd != "" {
		return "@coder " + rtc.Subcmd
	}
	return "@coder"
}

// observedToolArgs is the arguments of a call for a record: what was
// asked, without the envelope it came in. A call with one argument
// (a command to run, a path to read) is that argument.
func observedToolArgs(rtc resolvedToolCall) string {
	raw := strings.TrimSpace(rtc.RawArgs)
	if raw == "" {
		return strings.Join(rtc.Args, " ")
	}
	var envelope struct {
		Args map[string]json.RawMessage `json:"args"`
	}
	if json.Unmarshal([]byte(raw), &envelope) != nil || len(envelope.Args) == 0 {
		return raw
	}
	if len(envelope.Args) == 1 {
		for _, v := range envelope.Args {
			var text string
			if json.Unmarshal(v, &text) == nil {
				return text
			}
		}
	}
	inner, err := json.Marshal(envelope.Args)
	if err != nil {
		return raw
	}
	return string(inner)
}

// observedToolStatus classifies how a call ended.
func observedToolStatus(ctx context.Context, v validatedTC, res execResult) string {
	switch {
	case v.blocked || (res.failed && res.record.Error != nil && res.record.Error.Error() == policyBlockedReason):
		return ToolStatusBlocked
	case ctx.Err() != nil:
		return ToolStatusCancelled
	case res.failed:
		return ToolStatusError
	}
	return ToolStatusOK
}
