/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * acp_ext.go
 *
 * ChatCLI's extensions to the Agent Client Protocol. The protocol reserves
 * method names that start with "_" and the "_meta" members for them, so a
 * client that does not know these keeps working unchanged, and one that
 * does finds them announced at initialize under
 * agentCapabilities._meta.chatcli:
 *
 *   _chatcli/complete  completes the end of the prompt line being typed
 *   _chatcli/models    lists the configured providers and their models
 *   dotenv             the environment file the process loaded
 */
package rpcserve

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"time"
)

// Extension method names.
const (
	MethodComplete = "_chatcli/complete"
	MethodModels   = "_chatcli/models"
)

// acpCompleteTimeout bounds one completion: the client asks on keystrokes,
// and a late list is worth less than none. On timeout the answer is empty.
const acpCompleteTimeout = 2 * time.Second

// acpCompleteInFlight bounds the completion lookups running at once. A
// lookup that outlives its timeout keeps its slot until it returns, so a
// stuck source cannot pile up work behind every keystroke.
const acpCompleteInFlight = 4

// CompletionItem is one completion offered for the word being typed.
type CompletionItem struct {
	Text        string `json:"text"`
	Description string `json:"description,omitempty"`
}

// ACPCompletionBackend is an OPTIONAL capability (type assertion, same
// contract as ACPCommandBackend): backends that can complete a prompt line
// enable _chatcli/complete. word is the trailing fragment of line a chosen
// item replaces. Implementations must not fail: nothing to offer is an
// empty list.
type ACPCompletionBackend interface {
	ACPComplete(ctx context.Context, session, line string) (word string, items []CompletionItem)
}

// ACPModelsBackend is an OPTIONAL capability: backends that can describe
// their providers enable _chatcli/models. ProvidersJSON returns a JSON
// object, the same document the MCP list_providers tool serves.
type ACPModelsBackend interface {
	ProvidersJSON() (string, error)
}

// DotenvInfo names the environment file the process loaded.
type DotenvInfo struct {
	// Path is absolute; empty when no file was found.
	Path string
	// Origin is how the file was chosen: CHATCLI_DOTENV, workdir,
	// chatcli-dir, home or none.
	Origin string
}

// SetDotenv records the environment file reported at initialize, so a
// client that edits the user's settings writes to the file ChatCLI really
// reads. Only the location is ever reported, never a value.
func (a *ACP) SetDotenv(info DotenvInfo) {
	a.mu.Lock()
	a.dotenv = &info
	a.mu.Unlock()
}

// extensionsMeta is the agentCapabilities._meta.chatcli object: which
// extensions this server answers.
func (a *ACP) extensionsMeta() map[string]interface{} {
	_, canComplete := a.backend.(ACPCompletionBackend)
	_, canModels := a.backend.(ACPModelsBackend)
	meta := map[string]interface{}{
		"complete": canComplete,
		"models":   canModels,
	}
	a.mu.Lock()
	dotenv := a.dotenv
	a.mu.Unlock()
	if dotenv != nil {
		exists := false
		if dotenv.Path != "" {
			// #nosec G703 -- the path is the operator's own environment file, recorded at boot; stat only
			if st, err := os.Stat(dotenv.Path); err == nil && st.Mode().IsRegular() {
				exists = true
			}
		}
		meta["dotenv"] = map[string]interface{}{
			"path":   dotenv.Path,
			"origin": dotenv.Origin,
			"exists": exists,
		}
	}
	return meta
}

// knownSession validates an optional sessionId: empty passes, anything
// else must name a live session.
func (a *ACP) knownSession(id string) *RPCError {
	if id == "" {
		return nil
	}
	a.mu.Lock()
	_, ok := a.sessions[id]
	a.mu.Unlock()
	if !ok {
		return errf(CodeInvalidParams, "unknown session %q", id)
	}
	return nil
}

// trailingWord returns what follows the last blank of line: the fragment a
// completion replaces.
func trailingWord(line string) string {
	if i := strings.LastIndexAny(line, " \t\r\n"); i >= 0 {
		return line[i+1:]
	}
	return line
}

// complete implements _chatcli/complete.
func (a *ACP) complete(ctx context.Context, params json.RawMessage) (interface{}, *RPCError) {
	cb, ok := a.backend.(ACPCompletionBackend)
	if !ok {
		return nil, errf(CodeMethodNotFound, "%s is not supported by this backend", MethodComplete)
	}
	var p struct {
		SessionID string  `json:"sessionId"`
		Line      *string `json:"line"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, errf(CodeInvalidParams, "invalid params: %v", err)
	}
	if p.Line == nil {
		return nil, errf(CodeInvalidParams, "line is required")
	}
	if rpcErr := a.knownSession(p.SessionID); rpcErr != nil {
		return nil, rpcErr
	}
	line := *p.Line
	empty := map[string]interface{}{"word": trailingWord(line), "items": []CompletionItem{}}

	select {
	case a.completions <- struct{}{}:
	default:
		return empty, nil // every slot is busy: answer now, with nothing
	}
	type answer struct {
		word  string
		items []CompletionItem
	}
	done := make(chan answer, 1)
	go func() {
		defer func() { <-a.completions }()
		defer func() {
			// The backend promises not to fail; a panic there must still
			// not take the server down.
			if rec := recover(); rec != nil {
				done <- answer{word: trailingWord(line)}
			}
		}()
		word, items := cb.ACPComplete(ctx, p.SessionID, line)
		done <- answer{word: word, items: items}
	}()

	timer := time.NewTimer(a.completeTimeout)
	defer timer.Stop()
	select {
	case ans := <-done:
		if ans.items == nil {
			ans.items = []CompletionItem{}
		}
		return map[string]interface{}{"word": ans.word, "items": ans.items}, nil
	case <-timer.C:
		return empty, nil
	case <-ctx.Done():
		return empty, nil
	}
}

// models implements _chatcli/models.
func (a *ACP) models(params json.RawMessage) (interface{}, *RPCError) {
	mb, ok := a.backend.(ACPModelsBackend)
	if !ok {
		return nil, errf(CodeMethodNotFound, "%s is not supported by this backend", MethodModels)
	}
	var p struct {
		SessionID string `json:"sessionId"`
	}
	if len(params) > 0 {
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, errf(CodeInvalidParams, "invalid params: %v", err)
		}
	}
	if rpcErr := a.knownSession(p.SessionID); rpcErr != nil {
		return nil, rpcErr
	}
	doc, err := mb.ProvidersJSON()
	if err != nil {
		return nil, errf(CodeInternalError, "%v", err)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(doc), &obj); err != nil {
		return nil, errf(CodeInternalError, "providers document is not a JSON object: %v", err)
	}
	return obj, nil
}
