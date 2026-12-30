/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package rpcserve

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// extBackend layers the extension capabilities on the base fake.
type extBackend struct {
	*fakeBackend
	completeBlock chan struct{} // when non-nil, ACPComplete waits on it
	completePanic bool
	lastLine      string
	lastCompSess  string

	emu sync.Mutex
}

func (e *extBackend) ACPComplete(_ context.Context, session, line string) (string, []CompletionItem) {
	e.emu.Lock()
	e.lastLine, e.lastCompSess = line, session
	block, blowUp := e.completeBlock, e.completePanic
	e.emu.Unlock()
	if blowUp {
		panic("completer blew up")
	}
	if block != nil {
		<-block
	}
	if strings.HasSuffix(line, "none") {
		return trailingWord(line), nil
	}
	return trailingWord(line), []CompletionItem{
		{Text: "list", Description: "List saved sessions"},
		{Text: "load"},
	}
}

func newExtACP() (*ACP, *extBackend) {
	be := &extBackend{fakeBackend: &fakeBackend{}}
	return NewACP(be, "1.0.0"), be
}

func resultJSON(t *testing.T, r Response) string {
	t.Helper()
	if r.Error != nil {
		t.Fatalf("unexpected error: %+v", r.Error)
	}
	b, err := json.Marshal(r.Result)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func chatcliMeta(t *testing.T, a *ACP) map[string]interface{} {
	t.Helper()
	resps := runLines(t, a.Handle, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1}}`)
	var init struct {
		AgentCapabilities struct {
			LoadSession bool `json:"loadSession"`
			Meta        struct {
				ChatCLI map[string]interface{} `json:"chatcli"`
			} `json:"_meta"`
		} `json:"agentCapabilities"`
	}
	if err := json.Unmarshal([]byte(resultJSON(t, resps[0])), &init); err != nil {
		t.Fatal(err)
	}
	if init.AgentCapabilities.Meta.ChatCLI == nil {
		t.Fatalf("initialize must carry agentCapabilities._meta.chatcli: %s", resultJSON(t, resps[0]))
	}
	return init.AgentCapabilities.Meta.ChatCLI
}

func TestACP_InitializeAdvertisesExtensions(t *testing.T) {
	a, _ := newExtACP()
	meta := chatcliMeta(t, a)
	for _, key := range []string{"complete", "models"} {
		if meta[key] != true {
			t.Errorf("_meta.chatcli.%s = %v, want true", key, meta[key])
		}
	}
	if _, ok := meta["dotenv"]; ok {
		t.Error("dotenv must be absent until the embedder reports it")
	}

	// A backend without the capabilities says so instead of promising them.
	bare := chatcliMeta(t, NewACP(&noCmdBackend{f: &fakeBackend{}}, "1.0.0"))
	for _, key := range []string{"complete", "models"} {
		if bare[key] != false {
			t.Errorf("bare backend: _meta.chatcli.%s = %v, want false", key, bare[key])
		}
	}
}

func TestACP_InitializeReportsTheDotenvFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "settings.env")
	if err := os.WriteFile(file, []byte("PLACEHOLDER_KEY=placeholder-value\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	a, _ := newExtACP()
	a.SetDotenv(DotenvInfo{Path: file, Origin: "CHATCLI_DOTENV"})
	raw, _ := json.Marshal(chatcliMeta(t, a)["dotenv"])
	want, _ := json.Marshal(map[string]interface{}{"path": file, "origin": "CHATCLI_DOTENV", "exists": true})
	if string(raw) != string(want) {
		t.Fatalf("dotenv = %s, want %s", raw, want)
	}
	if strings.Contains(string(raw), "placeholder-value") || strings.Contains(string(raw), "PLACEHOLDER_KEY") {
		t.Fatal("only the location is reported, never the contents")
	}

	// A pinned file that is not there yet: the path is kept, exists is false.
	missing := filepath.Join(dir, "not-created.env")
	a.SetDotenv(DotenvInfo{Path: missing, Origin: "CHATCLI_DOTENV"})
	dotenv := chatcliMeta(t, a)["dotenv"].(map[string]interface{})
	if dotenv["path"] != missing || dotenv["exists"] != false {
		t.Fatalf("missing file: %+v", dotenv)
	}
	// It is read again on each initialize: created since, it now exists.
	if err := os.WriteFile(missing, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := chatcliMeta(t, a)["dotenv"].(map[string]interface{}); got["exists"] != true {
		t.Fatalf("created file: %+v", got)
	}
	// A directory is not an environment file.
	a.SetDotenv(DotenvInfo{Path: dir, Origin: "workdir"})
	if got := chatcliMeta(t, a)["dotenv"].(map[string]interface{}); got["exists"] != false {
		t.Fatalf("directory: %+v", got)
	}

	// Nothing found: no path, origin none.
	a.SetDotenv(DotenvInfo{Origin: "none"})
	dotenv = chatcliMeta(t, a)["dotenv"].(map[string]interface{})
	if dotenv["path"] != "" || dotenv["origin"] != "none" || dotenv["exists"] != false {
		t.Fatalf("none: %+v", dotenv)
	}
}

func TestACP_UnknownMethodsStayMethodNotFound(t *testing.T) {
	a, _ := newExtACP()
	for _, method := range []string{"_chatcli/nope", "_other/complete", "session/set_model", "chatcli/complete"} {
		resps := runLines(t, a.Handle, `{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":{}}`)
		if resps[0].Error == nil || resps[0].Error.Code != CodeMethodNotFound {
			t.Errorf("%s: want -32601, got %+v", method, resps[0])
		}
	}
	// And the extensions themselves, on a backend that lacks them.
	bare := NewACP(&noCmdBackend{f: &fakeBackend{}}, "1.0.0")
	for _, line := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"_chatcli/complete","params":{"line":"/se"}}`,
		`{"jsonrpc":"2.0","id":1,"method":"_chatcli/models","params":{}}`,
	} {
		resps := runLines(t, bare.Handle, line)
		if resps[0].Error == nil || resps[0].Error.Code != CodeMethodNotFound {
			t.Errorf("%s: want -32601, got %+v", line, resps[0])
		}
	}
}

func TestACP_CompleteShape(t *testing.T) {
	a, be := newExtACP()
	sid := acpNewSession(t, a)

	resps := runLines(t, a.Handle,
		`{"jsonrpc":"2.0","id":1,"method":"_chatcli/complete","params":{"sessionId":"`+sid+`","line":"/session l"}}`)
	got := resultJSON(t, resps[0])
	// (keys sorted: the helper decodes and re-encodes the wire result)
	want := `{"items":[{"description":"List saved sessions","text":"list"},{"text":"load"}],"word":"l"}`
	if got != want {
		t.Fatalf("result = %s\nwant     %s", got, want)
	}
	be.emu.Lock()
	lastLine, lastSess := be.lastLine, be.lastCompSess
	be.emu.Unlock()
	if lastLine != "/session l" || lastSess != sid {
		t.Fatalf("backend saw line %q session %q", lastLine, lastSess)
	}

	// The session is optional; nothing to offer is an empty list, not null.
	resps = runLines(t, a.Handle,
		`{"jsonrpc":"2.0","id":1,"method":"_chatcli/complete","params":{"line":"hello none"}}`)
	if got := resultJSON(t, resps[0]); got != `{"items":[],"word":"none"}` {
		t.Fatalf("result = %s", got)
	}
	resps = runLines(t, a.Handle,
		`{"jsonrpc":"2.0","id":1,"method":"_chatcli/complete","params":{"line":"/session "}}`)
	if got := resultJSON(t, resps[0]); !strings.Contains(got, `"word":""`) {
		t.Fatalf("after a space the word is empty: %s", got)
	}
}

func TestACP_CompleteValidatesParams(t *testing.T) {
	a, _ := newExtACP()
	for name, line := range map[string]string{
		"unknown session": `{"jsonrpc":"2.0","id":1,"method":"_chatcli/complete","params":{"sessionId":"nope","line":"/se"}}`,
		"missing line":    `{"jsonrpc":"2.0","id":1,"method":"_chatcli/complete","params":{}}`,
		"line not a text": `{"jsonrpc":"2.0","id":1,"method":"_chatcli/complete","params":{"line":7}}`,
	} {
		resps := runLines(t, a.Handle, line)
		if resps[0].Error == nil || resps[0].Error.Code != CodeInvalidParams {
			t.Errorf("%s: want -32602, got %+v", name, resps[0])
		}
	}
}

// A slow or broken completer yields an empty list in bounded time; it never
// fails the request and never holds the server.
func TestACP_CompleteIsBounded(t *testing.T) {
	a, be := newExtACP()
	a.completeTimeout = 30 * time.Millisecond
	release := make(chan struct{})
	be.emu.Lock()
	be.completeBlock = release
	be.emu.Unlock()

	const line = `{"jsonrpc":"2.0","id":1,"method":"_chatcli/complete","params":{"line":"/session l"}}`
	start := time.Now()
	resps := runLines(t, a.Handle, line)
	if got := resultJSON(t, resps[0]); got != `{"items":[],"word":"l"}` {
		t.Fatalf("timeout result = %s", got)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("the request waited for the completer")
	}

	// Lookups that never return keep their slots; once they are all taken
	// the answer is immediate and empty.
	for i := 0; i < acpCompleteInFlight+2; i++ {
		resps = runLines(t, a.Handle, line)
		if got := resultJSON(t, resps[0]); got != `{"items":[],"word":"l"}` {
			t.Fatalf("saturated result = %s", got)
		}
	}
	if len(a.completions) != acpCompleteInFlight {
		t.Fatalf("in flight = %d, want the cap %d", len(a.completions), acpCompleteInFlight)
	}
	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for len(a.completions) != 0 {
		if time.Now().After(deadline) {
			t.Fatal("slots were not released")
		}
		time.Sleep(5 * time.Millisecond)
	}

	be.emu.Lock()
	be.completeBlock = nil
	be.completePanic = true
	be.emu.Unlock()
	resps = runLines(t, a.Handle, line)
	if got := resultJSON(t, resps[0]); got != `{"items":[],"word":"l"}` {
		t.Fatalf("panic result = %s", got)
	}
}

func TestACP_ModelsShape(t *testing.T) {
	a, _ := newExtACP()
	sid := acpNewSession(t, a)
	for _, params := range []string{`{"sessionId":"` + sid + `"}`, `{}`} {
		resps := runLines(t, a.Handle, `{"jsonrpc":"2.0","id":1,"method":"_chatcli/models","params":`+params+`}`)
		var doc struct {
			ActiveProvider string `json:"active_provider"`
			Providers      []struct {
				Name string `json:"name"`
			} `json:"providers"`
		}
		// The result is the document itself, not a string holding it.
		if err := json.Unmarshal([]byte(resultJSON(t, resps[0])), &doc); err != nil {
			t.Fatalf("result must be a JSON object: %v", err)
		}
		if doc.ActiveProvider != "OPENAI" || len(doc.Providers) != 2 || doc.Providers[1].Name != "DEVIN" {
			t.Fatalf("doc = %+v", doc)
		}
	}
	resps := runLines(t, a.Handle, `{"jsonrpc":"2.0","id":1,"method":"_chatcli/models","params":{"sessionId":"nope"}}`)
	if resps[0].Error == nil || resps[0].Error.Code != CodeInvalidParams {
		t.Fatalf("unknown session: %+v", resps[0])
	}
}
