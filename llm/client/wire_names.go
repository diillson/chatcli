/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package client

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"

	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/pkg/textfold"
)

// Tool names on the wire.
//
// A tool reaches a turn from many places (builtins, slash command
// adapters, MCP servers, plugins, the chat tools) and every provider has
// its own rule for the name of a function. The rule below is the one all
// of them accept: a letter or "_" first, then letters, digits, "_" and
// "-", 64 characters at most. A provider that enforces a stricter rule
// than the name's author knew about refuses the whole turn, so the name is
// never trusted to comply: SendWithTools is the one door a request with
// tools leaves through, it rewrites the names that do not comply and maps
// the calls of the answer back to the names the session knows.

// MaxWireToolName is the longest function name every provider accepts.
const MaxWireToolName = 64

// IsWireSafeToolName reports whether every provider accepts name as the
// name of a function.
func IsWireSafeToolName(name string) bool {
	if name == "" || len(name) > MaxWireToolName {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '_':
		case c >= '0' && c <= '9', c == '-':
			if i == 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// WireSafeToolName returns name when every provider accepts it, and
// otherwise the same name with each refused character replaced by "_", a
// "_" in front when it would start with a digit or a dash, and a too long
// name cut and closed with a digest of the whole, so that two long names
// stay distinct. The result is the same for the same name, always.
func WireSafeToolName(name string) string {
	if IsWireSafeToolName(name) {
		return name
	}
	safe := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
			return r
		}
		return '_'
	}, name)
	if safe == "" {
		safe = "_"
	}
	if c := safe[0]; c == '-' || (c >= '0' && c <= '9') {
		safe = "_" + safe
	}
	if len(safe) > MaxWireToolName {
		sum := sha256.Sum256([]byte(name))
		tail := "_" + hex.EncodeToString(sum[:4])
		safe = textfold.Cut(safe, MaxWireToolName-len(tail)) + tail
	}
	return safe
}

// wireNames is the renaming of one request: the name each tool goes out
// under and, for the answer, the tool each of those names stands for.
type wireNames struct {
	toWire   map[string]string
	fromWire map[string]string
}

// newWireNames gives every tool that needs one a name for the wire. Two
// tools never share a name: when a rewritten name is taken, by a tool that
// already complied or by one rewritten before it, it is numbered.
func newWireNames(tools []models.ToolDefinition) wireNames {
	n := wireNames{toWire: map[string]string{}, fromWire: map[string]string{}}
	taken := make(map[string]bool, len(tools))
	for _, t := range tools {
		if IsWireSafeToolName(t.Function.Name) {
			taken[t.Function.Name] = true
		}
	}
	for _, t := range tools {
		name := t.Function.Name
		if IsWireSafeToolName(name) {
			continue
		}
		if _, done := n.toWire[name]; done {
			continue
		}
		wire := WireSafeToolName(name)
		for i := 2; taken[wire]; i++ {
			wire = numbered(WireSafeToolName(name), i)
		}
		taken[wire] = true
		n.toWire[name] = wire
		n.fromWire[wire] = name
	}
	return n
}

// numbered closes base with "_<i>", cutting it to keep the length.
func numbered(base string, i int) string {
	tail := "_" + strconv.Itoa(i)
	if len(base)+len(tail) > MaxWireToolName {
		base = textfold.Cut(base, MaxWireToolName-len(tail))
	}
	return base + tail
}

// wire returns the name a tool goes out under. A name the request does
// not offer (a call recorded in an earlier turn, for a tool since gone)
// is rewritten by the same rule.
func (n wireNames) wire(name string) string {
	if w, ok := n.toWire[name]; ok {
		return w
	}
	return WireSafeToolName(name)
}

// needsWireNames reports whether anything in the request has a name a
// provider could refuse. Nearly every request has none and leaves as is.
func needsWireNames(history []models.Message, tools []models.ToolDefinition) bool {
	for _, t := range tools {
		if !IsWireSafeToolName(t.Function.Name) {
			return true
		}
	}
	for _, m := range history {
		for _, tc := range m.ToolCalls {
			if !IsWireSafeToolName(tc.Name) {
				return true
			}
		}
	}
	return false
}

// SendWithTools sends a turn with tools through c. Call it instead of
// c.SendPromptWithTools: the tools and the calls recorded in the history
// go out under names every provider accepts, and the calls of the answer
// come back under the names they were offered with. The caller's history
// and tools are never modified.
func SendWithTools(ctx context.Context, c ToolAwareClient, prompt string, history []models.Message, tools []models.ToolDefinition, maxTokens int) (*models.LLMResponse, error) {
	if !needsWireNames(history, tools) {
		return c.SendPromptWithTools(ctx, prompt, history, tools, maxTokens)
	}
	names := newWireNames(tools)

	wireTools := make([]models.ToolDefinition, len(tools))
	for i, t := range tools {
		t.Function.Name = names.wire(t.Function.Name)
		wireTools[i] = t
	}
	wireHistory := make([]models.Message, len(history))
	for i, m := range history {
		if len(m.ToolCalls) > 0 {
			calls := make([]models.ToolCall, len(m.ToolCalls))
			for j, tc := range m.ToolCalls {
				tc.Name = names.wire(tc.Name)
				calls[j] = tc
			}
			m.ToolCalls = calls
		}
		wireHistory[i] = m
	}

	resp, err := c.SendPromptWithTools(ctx, prompt, wireHistory, wireTools, maxTokens)
	if resp != nil {
		for i := range resp.ToolCalls {
			if original, ok := names.fromWire[resp.ToolCalls[i].Name]; ok {
				resp.ToolCalls[i].Name = original
			}
		}
	}
	return resp, err
}
