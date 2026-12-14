/*
 * ChatCLI - Workers: watching the tool calls of a loop from outside
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package workers

import (
	"context"
	"encoding/json"
	"regexp"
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

// observedToolName is the name of a call for a record, always the tool
// with its subcommand when the call has one: "@coder exec" whether the
// engine ran it or the granted @coder plugin did, "@browser open",
// "@websearch" for a tool without subcommands.
func observedToolName(rtc resolvedToolCall) string {
	name, sub := "@coder", rtc.Subcmd
	if rtc.pluginName != "" {
		name, sub = rtc.pluginName, observedSubcommand(rtc)
	}
	if sub == "" {
		return name
	}
	return name + " " + sub
}

// observedSubcommandRe is what a subcommand looks like. Anything else in
// the envelope's "cmd" (a whole command line some models put there) is not
// a name to show next to the tool.
var observedSubcommandRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

// observedSubcommand reads the subcommand of a plugin call from the
// envelope it came in: {"cmd":"exec","args":{...}}.
func observedSubcommand(rtc resolvedToolCall) string {
	if sub, _ := rtc.NativeArgs["cmd"].(string); observedSubcommandRe.MatchString(sub) {
		return sub
	}
	var envelope struct {
		Cmd string `json:"cmd"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(rtc.RawArgs)), &envelope) != nil || !observedSubcommandRe.MatchString(envelope.Cmd) {
		return ""
	}
	return envelope.Cmd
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
