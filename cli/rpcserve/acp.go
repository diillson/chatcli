/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package rpcserve

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/diillson/chatcli/cli/palette"
	"github.com/diillson/chatcli/i18n"
	"github.com/google/uuid"
)

// ACPProtocolVersion is the Agent Client Protocol major version supported.
const ACPProtocolVersion = 1

// CommandInfo describes one slash command advertised to ACP clients via
// available_commands_update. Name carries no leading slash (ACP convention).
type CommandInfo struct {
	Name        string
	Description string
	InputHint   string
}

// ACPBackend is the capability surface the ACP server drives: plain chat
// plus the agent/coder loops. Structured runs receive an agentevents.Sink
// via opts.Events and return the clean final answer; opts.Emit remains the
// legacy line-scraper for callers that want the rendered transcript.
type ACPBackend interface {
	Backend
	AgentStream(ctx context.Context, session, task string, opts RunOpts) (string, error)
	CoderStream(ctx context.Context, session, task string, opts RunOpts) (string, error)
}

// ACPCommandBackend is an OPTIONAL capability (checked by type assertion,
// never required — expanding ACPBackend itself would break every existing
// implementer): backends that also expose the slash-command surface get
// available_commands_update advertising and headless execution.
type ACPCommandBackend interface {
	// ACPCommands lists the slash commands runnable over ACP (mode switches
	// plus the headless allowlist).
	ACPCommands() []CommandInfo
	// RunCommand executes one allowlisted slash command headless and returns
	// its captured output. Mode switches never reach it.
	RunCommand(ctx context.Context, session, line string) (string, error)
}

// SlashCommandExpander is an OPTIONAL backend capability (type assertion,
// same contract as ACPCommandBackend — never a method on the required
// interface): backends that carry a slash-command template catalog expand
// "/name args" prompts into their template body, which then flows through
// the session's normal mode.
type SlashCommandExpander interface {
	ExpandSlashCommand(ctx context.Context, session, text string) (string, bool)
}

// ACPWorkspaceBackend is an OPTIONAL capability (type assertion, same
// contract as ACPCommandBackend): backends that can adopt the client's
// project directory get session/new's cwd. ChatCLI uses it to layer that
// project's .env on top of its own configuration — fill-only, so a project
// can add settings (a per-repository AWS_PROFILE or model) but never take
// over one the user already set.
type ACPWorkspaceBackend interface {
	AdoptWorkspace(dir string)
}

// HistoryItem is one conversation message replayed to an ACP client on
// session/load (system messages and empty content are filtered out upstream).
type HistoryItem struct {
	Role    string
	Content string
}

// ACPSessionRestoreBackend is an OPTIONAL capability (type assertion, same
// contract as ACPCommandBackend): backends that can bring a prior session id
// back to life enable the ACP loadSession capability. RestoreSession returns
// the conversation to replay, in order.
type ACPSessionRestoreBackend interface {
	RestoreSession(ctx context.Context, session string) ([]HistoryItem, error)
}

// acpModes are the session modes advertised to the client. The mode decides
// which engine a session/prompt drives.
var acpModes = []map[string]interface{}{
	{"id": "coder", "name": "Coder", "description": "Full agent loop with every ChatCLI tool: read/edit files, run commands, web, memory, MCP. Recommended for any task."},
	{"id": "chat", "name": "Chat", "description": "Direct model conversation, no tools."},
	{"id": "agent", "name": "Agent", "description": "Command-oriented loop that proposes shell commands step by step."},
}

// acpDefaultMode is "coder" on purpose: the coder loop covers conversation
// AND autonomous tool work, so it serves chat-like and agent-like prompts
// alike; the agent mode remains as an opt-in for step-by-step command flows.
const acpDefaultMode = "coder"

// acpSession tracks one client session: its mode and, while a prompt is in
// flight, the cancel function session/cancel fires.
type acpSession struct {
	mode   string
	cancel context.CancelFunc
	// cmdsSig is the signature of the command list last advertised to this
	// session. The catalog is dynamic (slash-command files edited, /reload):
	// each prompt turn re-checks and re-advertises on change, so the IDE's
	// completion never drifts from reality.
	cmdsSig string
}

// ACP implements the Agent Client Protocol server methods, letting editors
// (e.g. Zed) and other agents drive ChatCLI over stdio. Prompt turns stream
// progress as session/update notifications, then return a stopReason.
type ACP struct {
	backend  ACPBackend
	version  string
	notify   func(method string, params interface{}) error
	request  func(ctx context.Context, method string, params interface{}) (json.RawMessage, error)
	mu       sync.Mutex
	sessions map[string]*acpSession
	// dotenv is the environment file the process loaded, reported at
	// initialize; nil when the embedder never said.
	dotenv *DotenvInfo
	// completions bounds the completion lookups in flight (acp_ext.go).
	completions chan struct{}
	// completeTimeout bounds one completion lookup.
	completeTimeout time.Duration
}

// NewACP builds an ACP handler.
func NewACP(backend ACPBackend, version string) *ACP {
	return &ACP{backend: backend, version: version, sessions: map[string]*acpSession{},
		completions: make(chan struct{}, acpCompleteInFlight), completeTimeout: acpCompleteTimeout}
}

// SetNotifier wires the server's notification writer (call after NewServer).
func (a *ACP) SetNotifier(fn func(method string, params interface{}) error) {
	a.notify = fn
}

// SetRequester wires the server's client-request round-trip, used for
// session/request_permission. Without it, permission requests deny.
func (a *ACP) SetRequester(fn func(ctx context.Context, method string, params interface{}) (json.RawMessage, error)) {
	a.request = fn
}

// Handle dispatches an ACP method.
func (a *ACP) Handle(ctx context.Context, method string, params json.RawMessage) (interface{}, *RPCError) {
	switch method {
	case "initialize":
		_, canRestore := a.backend.(ACPSessionRestoreBackend)
		return map[string]interface{}{
			"protocolVersion": ACPProtocolVersion,
			"agentInfo":       map[string]interface{}{"name": "chatcli", "version": a.version},
			"agentCapabilities": map[string]interface{}{
				"loadSession":        canRestore,
				"promptCapabilities": map[string]interface{}{"image": false, "audio": false, "embeddedContext": true},
				// ChatCLI's own extensions (acp_ext.go), under the key the
				// protocol reserves for them.
				"_meta": map[string]interface{}{"chatcli": a.extensionsMeta()},
			},
			"authMethods": []interface{}{},
		}, nil
	case "session/new":
		id := uuid.NewString()
		// cwd is the client's project directory. Editors spawn the agent
		// without the user's shell environment, so this is often the only
		// hint ChatCLI gets about which project it is serving.
		if wb, ok := a.backend.(ACPWorkspaceBackend); ok && len(params) > 0 {
			var p struct {
				Cwd string `json:"cwd"`
			}
			if err := json.Unmarshal(params, &p); err == nil && strings.TrimSpace(p.Cwd) != "" {
				wb.AdoptWorkspace(p.Cwd)
			}
		}
		a.mu.Lock()
		a.sessions[id] = &acpSession{mode: acpDefaultMode}
		a.mu.Unlock()
		result := map[string]interface{}{
			"sessionId": id,
			"modes": map[string]interface{}{
				"currentModeId":  acpDefaultMode,
				"availableModes": acpModes,
			},
		}
		// available_commands_update must trail the response on the wire —
		// PostReplyResult defers the notification until after the write.
		return PostReplyResult{Result: result, Post: func() { a.sendAvailableCommands(id) }}, nil
	case "session/load":
		return a.loadSession(ctx, params)
	case "session/set_mode":
		return a.setMode(params)
	case "session/prompt":
		return a.prompt(ctx, params)
	case "session/cancel":
		a.cancelSession(params)
		return nil, nil // notification
	case MethodComplete:
		return a.complete(ctx, params)
	case MethodModels:
		return a.models(params)
	default:
		return nil, errf(CodeMethodNotFound, "unknown method %q", method)
	}
}

// loadSession implements ACP session/load: bring a prior sessionId back to
// life (live state or the autosave mirror, via the backend capability),
// replay its conversation as session/update notifications AFTER the response
// is on the wire, and re-advertise modes/commands. cwd/mcpServers params are
// accepted and ignored — ChatCLI's workspace is the server process's own.
func (a *ACP) loadSession(ctx context.Context, params json.RawMessage) (interface{}, *RPCError) {
	rb, ok := a.backend.(ACPSessionRestoreBackend)
	if !ok {
		return nil, errf(CodeMethodNotFound, "session/load is not supported by this backend")
	}
	var p struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(params, &p); err != nil || p.SessionID == "" {
		return nil, errf(CodeInvalidParams, "sessionId is required")
	}
	items, err := rb.RestoreSession(ctx, p.SessionID)
	if err != nil {
		return nil, errf(CodeInvalidParams, "%v", err)
	}
	a.mu.Lock()
	if _, exists := a.sessions[p.SessionID]; !exists {
		a.sessions[p.SessionID] = &acpSession{mode: acpDefaultMode}
	}
	// Report the session's REAL mode: an already-live session keeps the
	// mode the client set, and advertising the default would desync the
	// client UI from the engine actually serving the prompts.
	mode := a.sessions[p.SessionID].mode
	a.mu.Unlock()
	result := map[string]interface{}{
		"modes": map[string]interface{}{
			"currentModeId":  mode,
			"availableModes": acpModes,
		},
	}
	// Replay must trail the response on the wire (same ordering contract as
	// session/new's available_commands_update).
	return PostReplyResult{Result: result, Post: func() {
		for _, it := range items {
			a.emitHistoryChunk(p.SessionID, it)
		}
		a.sendAvailableCommands(p.SessionID)
	}}, nil
}

// emitHistoryChunk replays one restored message: user turns as
// user_message_chunk, everything else as agent_message_chunk.
func (a *ACP) emitHistoryChunk(sessionID string, item HistoryItem) {
	if a.notify == nil || item.Content == "" {
		return
	}
	kind := "agent_message_chunk"
	if item.Role == "user" {
		kind = "user_message_chunk"
	}
	_ = a.notify("session/update", map[string]interface{}{
		"sessionId": sessionID,
		"update": map[string]interface{}{
			"sessionUpdate": kind,
			"content":       map[string]interface{}{"type": "text", "text": item.Content},
		},
	})
}

func (a *ACP) setMode(params json.RawMessage) (interface{}, *RPCError) {
	var p struct {
		SessionID string `json:"sessionId"`
		ModeID    string `json:"modeId"`
	}
	if err := json.Unmarshal(params, &p); err != nil || p.SessionID == "" {
		return nil, errf(CodeInvalidParams, "sessionId is required")
	}
	valid := false
	for _, m := range acpModes {
		if m["id"] == p.ModeID {
			valid = true
			break
		}
	}
	if !valid {
		return nil, errf(CodeInvalidParams, "unknown mode %q", p.ModeID)
	}
	a.mu.Lock()
	s, ok := a.sessions[p.SessionID]
	if ok {
		s.mode = p.ModeID
	}
	a.mu.Unlock()
	if !ok {
		return nil, errf(CodeInvalidParams, "unknown session %q", p.SessionID)
	}
	// Confirm after the response: clients treat current_mode_update as the
	// authoritative mode signal (also emitted on slash-driven switches).
	return PostReplyResult{
		Result: map[string]interface{}{},
		Post:   func() { a.emitCurrentMode(p.SessionID, p.ModeID) },
	}, nil
}

// emitCurrentMode notifies the client that the session's mode changed.
func (a *ACP) emitCurrentMode(sessionID, modeID string) {
	if a.notify == nil {
		return
	}
	_ = a.notify("session/update", map[string]interface{}{
		"sessionId": sessionID,
		"update": map[string]interface{}{
			"sessionUpdate": "current_mode_update",
			"currentModeId": modeID,
		},
	})
}

// sendAvailableCommands advertises the backend's slash-command surface,
// when the backend implements the optional ACPCommandBackend capability.
// commandsSignature folds the advertised command surface into a cheap
// comparison key (names + descriptions + hints).
func commandsSignature(cmds []CommandInfo) string {
	var b strings.Builder
	for _, c := range cmds {
		b.WriteString(c.Name)
		b.WriteByte('\x1f')
		b.WriteString(c.Description)
		b.WriteByte('\x1f')
		b.WriteString(c.InputHint)
		b.WriteByte('\x1e')
	}
	return b.String()
}

// refreshAvailableCommands re-advertises the command list to a session when
// it changed since the last send — command files edited mid-session (or a
// /reload) reach the IDE without reconnecting.
func (a *ACP) refreshAvailableCommands(sessionID string) {
	cb, ok := a.backend.(ACPCommandBackend)
	if a.notify == nil || !ok {
		return
	}
	sig := commandsSignature(cb.ACPCommands())
	a.mu.Lock()
	s := a.sessions[sessionID]
	changed := s != nil && s.cmdsSig != sig
	if changed {
		s.cmdsSig = sig
	}
	a.mu.Unlock()
	if changed {
		a.sendAvailableCommands(sessionID)
	}
}

func (a *ACP) sendAvailableCommands(sessionID string) {
	cb, ok := a.backend.(ACPCommandBackend)
	if a.notify == nil || !ok {
		return
	}
	cmds := cb.ACPCommands()
	a.mu.Lock()
	if s := a.sessions[sessionID]; s != nil {
		s.cmdsSig = commandsSignature(cmds)
	}
	a.mu.Unlock()
	list := make([]map[string]interface{}, 0, len(cmds))
	for _, c := range cmds {
		entry := map[string]interface{}{"name": c.Name, "description": c.Description}
		if c.InputHint != "" {
			entry["input"] = map[string]interface{}{"hint": c.InputHint}
		}
		list = append(list, entry)
	}
	_ = a.notify("session/update", map[string]interface{}{
		"sessionId": sessionID,
		"update": map[string]interface{}{
			"sessionUpdate":     "available_commands_update",
			"availableCommands": list,
		},
	})
}

// cancelSession fires the in-flight prompt's cancel function, if any.
func (a *ACP) cancelSession(params json.RawMessage) {
	var p struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(params, &p); err != nil || p.SessionID == "" {
		return
	}
	a.mu.Lock()
	s, ok := a.sessions[p.SessionID]
	var cancel context.CancelFunc
	if ok && s.cancel != nil {
		cancel = s.cancel
	}
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

type acpPromptParams struct {
	SessionID string `json:"sessionId"`
	Prompt    []struct {
		Type string `json:"type"`
		Text string `json:"text"`
		// resource_link fields (mandatory-support content block).
		URI  string `json:"uri"`
		Name string `json:"name"`
		// resource carries embedded context (embeddedContext capability).
		Resource *struct {
			URI      string `json:"uri"`
			Text     string `json:"text"`
			Blob     string `json:"blob"` // base64 binary contents (a PDF)
			MimeType string `json:"mimeType"`
		} `json:"resource"`
	} `json:"prompt"`
}

// flattenPromptParts renders the prompt's content blocks as the model-facing
// text. text blocks pass through; resource_link becomes a file reference the
// agent's tools can open; resource embeds the provided contents inline.
// Parts are joined with newlines — concatenating them raw glued words from
// adjacent blocks together ("/coder" + "do X" = "/coderdo X").
func flattenPromptParts(ctx context.Context, p acpPromptParams) string {
	var parts []string
	for _, part := range p.Prompt {
		switch part.Type {
		case "text":
			if t := strings.TrimSpace(part.Text); t != "" {
				parts = append(parts, t)
			}
		case "resource_link":
			ref := part.URI
			if ref == "" {
				ref = part.Name
			}
			if ref != "" {
				path := strings.TrimPrefix(ref, "file://")
				if text, ok := acpPDFFromPath(ctx, path); ok {
					parts = append(parts, text)
					continue
				}
				parts = append(parts, "Referenced file: "+path)
			}
		case "resource":
			if part.Resource == nil {
				continue
			}
			name := strings.TrimPrefix(part.Resource.URI, "file://")
			if strings.TrimSpace(part.Resource.Text) != "" {
				parts = append(parts, "Attached context ("+name+"):\n"+part.Resource.Text)
				continue
			}
			if part.Resource.Blob != "" {
				if text, ok := acpPDFFromBlob(ctx, name, part.Resource.MimeType, part.Resource.Blob); ok {
					parts = append(parts, text)
				}
			}
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}

func (a *ACP) prompt(ctx context.Context, params json.RawMessage) (interface{}, *RPCError) {
	var p acpPromptParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, errf(CodeInvalidParams, "invalid params: %v", err)
	}
	if p.SessionID == "" {
		return nil, errf(CodeInvalidParams, "sessionId is required")
	}
	a.mu.Lock()
	s, ok := a.sessions[p.SessionID]
	a.mu.Unlock()
	if !ok {
		return nil, errf(CodeInvalidParams, "unknown session %q — call session/new first", p.SessionID)
	}

	text := flattenPromptParts(ctx, p)
	if text == "" {
		return map[string]interface{}{"stopReason": "end_turn"}, nil
	}

	// Register a cancelable context so session/cancel can interrupt. The
	// spec forbids overlapping prompts on one session; a second in-flight
	// prompt is rejected instead of silently clobbering the first one's
	// cancel bookkeeping (which would make session/cancel a no-op).
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	a.mu.Lock()
	if s.cancel != nil {
		a.mu.Unlock()
		return nil, errf(CodeInvalidRequest, "a prompt is already in flight for session %q", p.SessionID)
	}
	s.cancel = cancel
	mode := s.mode
	a.mu.Unlock()
	defer func() {
		// Overlapping prompts are rejected above, so the registered cancel
		// is necessarily ours — safe to clear unconditionally.
		a.mu.Lock()
		s.cancel = nil
		a.mu.Unlock()
	}()

	// The command surface is dynamic (slash-command files edited, /reload):
	// re-advertise to this session when it changed, so IDE completion never
	// drifts mid-session.
	a.refreshAvailableCommands(p.SessionID)

	// Slash interception: mode switches are handled here; allowlisted
	// commands run headless through the backend; a KNOWN REPL command that
	// is not headless-capable gets a clear "not available over ACP" answer.
	// Anything else falls through to the model — a prompt that merely
	// starts with "/" (a filesystem path, a typo'd word) is user input, and
	// user input is never hijacked.
	fromTemplate := false
	if strings.HasPrefix(text, "/") {
		token, rest := splitSlashCommand(text)
		// Slash-command templates expand FIRST (they can never collide with
		// a built-in name — the catalog refuses those): the expanded prompt
		// then flows through the session's normal mode below, exactly like
		// typed user text. Optional capability so older backends keep
		// working unchanged.
		if expander, hasExp := a.backend.(SlashCommandExpander); hasExp {
			if expanded, isTemplate := expander.ExpandSlashCommand(runCtx, p.SessionID, text); isTemplate {
				text = expanded
				token = "" // neutralize the built-in interception below
				fromTemplate = true
			}
		}
		if modeID, isMode := acpSlashModes[token]; isMode {
			a.mu.Lock()
			s.mode = modeID
			a.mu.Unlock()
			a.emitCurrentMode(p.SessionID, modeID)
			a.emitMessageChunk(p.SessionID, i18n.T("acp.mode_switched", modeID))
			if rest == "" {
				return map[string]interface{}{"stopReason": "end_turn"}, nil
			}
			// "/coder fix the tests": switch the session, then run the task
			// in the new mode within this same turn.
			mode = modeID
			text = rest
		} else if cb, isCmd := a.commandAdvertised(token); isCmd {
			out, cmdErr := cb.RunCommand(runCtx, p.SessionID, text)
			if cmdErr != nil {
				a.emitMessageChunk(p.SessionID, i18n.T("acp.command_failed", cmdErr.Error()))
			} else {
				a.emitMessageChunk(p.SessionID, out)
			}
			return map[string]interface{}{"stopReason": "end_turn"}, nil
		} else if _, known := palette.RootSummary(token); known {
			a.emitMessageChunk(p.SessionID, i18n.T("acp.command_unsupported", token))
			return map[string]interface{}{"stopReason": "end_turn"}, nil
		}
		// Unknown token: plain user text — reaches the model untouched.
	}

	// "@command <cmd>": the line the user typed (also as the task of a mode
	// switch) runs in the shell behind the permission gate. A template's
	// expansion is a prompt for the model and never a shell line.
	if !fromTemplate {
		followUp, done, result := a.directCommand(runCtx, p.SessionID, text)
		if done {
			return result, nil
		}
		if followUp != "" {
			text = followUp
		}
	}

	var reply string
	var err error
	var sink *acpSink
	switch mode {
	case "chat":
		// A chat reply may propose a coder handoff; once the user accepts
		// it the coder run follows in this turn (handoff.go).
		sink, reply, err = a.chatTurn(runCtx, s, p.SessionID, text)
	case "coder":
		sink = newACPSink(a, p.SessionID, runCtx)
		reply, err = a.backend.CoderStream(runCtx, p.SessionID, text, RunOpts{Events: sink})
	default: // agent
		sink = newACPSink(a, p.SessionID, runCtx)
		reply, err = a.backend.AgentStream(runCtx, p.SessionID, text, RunOpts{Events: sink})
	}

	switch {
	case errors.Is(runCtx.Err(), context.Canceled):
		if sink != nil {
			// Never leave the client with an eternally in-progress call.
			sink.closeOpen("cancelled")
		}
		return map[string]interface{}{"stopReason": "cancelled"}, nil
	case err != nil:
		if sink != nil {
			sink.closeOpen("error: " + err.Error())
		}
		a.emitMessageChunk(p.SessionID, "error: "+err.Error())
		return map[string]interface{}{"stopReason": "refusal"}, nil
	default:
		// Safety net: a structured run whose loop emitted no prose still
		// delivers its final answer (the backend's return value).
		if sink != nil && !sink.hasMessage() && strings.TrimSpace(reply) != "" {
			a.emitMessageChunk(p.SessionID, reply)
		}
		if sink != nil {
			// Normally a no-op; heals abnormal-but-non-error loop exits
			// (e.g. an @park sentinel) that left a tool call announced —
			// the client must never keep an eternal spinner.
			sink.closeOpen("not completed")
		}
		return map[string]interface{}{"stopReason": "end_turn"}, nil
	}
}

// acpSlashModes maps mode-switch slash tokens to session mode ids.
var acpSlashModes = map[string]string{
	"/chat":  "chat",
	"/agent": "agent",
	"/run":   "agent",
	"/coder": "coder",
}

// splitSlashCommand splits "/cmd rest of line" into its token and remainder.
// The token ends at ANY whitespace (space, tab, newline) — editor-style
// prompt boxes routinely produce "/coder\nfix the tests".
func splitSlashCommand(text string) (token, rest string) {
	idx := strings.IndexFunc(text, unicode.IsSpace)
	if idx < 0 {
		return strings.TrimSpace(text), ""
	}
	return strings.TrimSpace(text[:idx]), strings.TrimSpace(text[idx:])
}

// commandAdvertised reports whether token (with leading slash) is in the
// backend's advertised command surface (mode switches excluded — the caller
// drains those first). Returns the capability so the caller can execute
// without re-asserting; nil/false when the backend lacks the capability.
func (a *ACP) commandAdvertised(token string) (ACPCommandBackend, bool) {
	cb, ok := a.backend.(ACPCommandBackend)
	if !ok {
		return nil, false
	}
	// An alias (/status, /settings, /limits, /v) is the command it stands
	// for: unresolved, it matched nothing and the line went to the model
	// as chat text.
	name := strings.TrimPrefix(palette.Canonical(token), "/")
	for _, c := range cb.ACPCommands() {
		if c.Name == name {
			return cb, true
		}
	}
	return nil, false
}

// emitMessageChunk sends an ACP session/update with an agent message chunk.
func (a *ACP) emitMessageChunk(sessionID, text string) {
	if a.notify == nil || text == "" {
		return
	}
	_ = a.notify("session/update", map[string]interface{}{
		"sessionId": sessionID,
		"update": map[string]interface{}{
			"sessionUpdate": "agent_message_chunk",
			"content":       map[string]interface{}{"type": "text", "text": text},
		},
	})
}
