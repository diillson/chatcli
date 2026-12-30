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

	"github.com/diillson/chatcli/cli/agentevents"
)

// extBackend layers the extension capabilities on the base fake.
type extBackend struct {
	*fakeBackend
	completeBlock chan struct{} // when non-nil, ACPComplete waits on it
	completePanic bool
	lastLine      string
	lastCompSess  string

	// "@command" knobs.
	directRes     DirectCommandResult
	directAsk     bool          // ask the sink for permission before answering
	directBlock   chan struct{} // when non-nil, block until ctx is cancelled
	directText    string
	directGranted bool
	directCalls   int
	emu           sync.Mutex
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

func (e *extBackend) DirectCommand(ctx context.Context, _ string, text string, opts RunOpts) (DirectCommandResult, bool) {
	if !strings.HasPrefix(text, "@command ") {
		return DirectCommandResult{}, false
	}
	e.emu.Lock()
	e.directText = text
	e.directCalls++
	e.emu.Unlock()
	tc := agentevents.ToolCall{
		ID: "command-1", Name: "@command", Title: text, Kind: agentevents.KindExecute,
		RawInput: strings.TrimPrefix(text, "@command "), OmitContent: true,
	}
	if e.directAsk {
		d, _ := opts.Events.(agentevents.PermissionDecider).RequestPermissionDecision(
			agentevents.PermissionRequest{Tool: tc, Reason: "needs approval"})
		e.emu.Lock()
		e.directGranted = d.Allowed()
		e.emu.Unlock()
		if !d.Allowed() {
			return DirectCommandResult{Message: "denied"}, true
		}
	}
	tc.Status = agentevents.StatusInProgress
	opts.Events.ToolStart(tc)
	if e.directBlock != nil {
		<-ctx.Done()
		return DirectCommandResult{Canceled: true}, true
	}
	tc.Status = agentevents.StatusCompleted
	opts.Events.ToolEnd(tc)
	return e.directRes, true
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
	for _, key := range []string{"complete", "models", "command"} {
		if meta[key] != true {
			t.Errorf("_meta.chatcli.%s = %v, want true", key, meta[key])
		}
	}
	if _, ok := meta["dotenv"]; ok {
		t.Error("dotenv must be absent until the embedder reports it")
	}

	// A backend without the capabilities says so instead of promising them.
	bare := chatcliMeta(t, NewACP(&noCmdBackend{f: &fakeBackend{}}, "1.0.0"))
	for _, key := range []string{"complete", "models", "command"} {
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

func promptLine(sid, text string) string {
	b, _ := json.Marshal(text)
	return `{"jsonrpc":"2.0","id":7,"method":"session/prompt","params":{"sessionId":"` + sid +
		`","prompt":[{"type":"text","text":` + string(b) + `}]}}`
}

func notesContaining(notes *[]string, mu *sync.Mutex, sub string) int {
	mu.Lock()
	defer mu.Unlock()
	n := 0
	for _, note := range *notes {
		if strings.Contains(note, sub) {
			n++
		}
	}
	return n
}

func TestACP_PromptRunsDirectCommand(t *testing.T) {
	a, be := newExtACP()
	notes, nmu := notesRecorder(a)
	sid := acpNewSession(t, a)
	be.directRes = DirectCommandResult{Message: "$ ls\nmain.go"}

	resps := runLines(t, a.Handle, promptLine(sid, "@command ls"))
	if got := resultJSON(t, resps[0]); got != `{"stopReason":"end_turn"}` {
		t.Fatalf("result = %s", got)
	}
	if be.directText != "@command ls" {
		t.Fatalf("backend saw %q", be.directText)
	}
	if be.lastTask != "" {
		t.Fatalf("the line must not reach the model, got task %q", be.lastTask)
	}
	if notesContaining(notes, nmu, `"sessionUpdate":"agent_message_chunk"`) != 1 ||
		notesContaining(notes, nmu, `main.go`) != 1 {
		t.Fatalf("the output must arrive as one agent message: %v", *notes)
	}
	if notesContaining(notes, nmu, `"sessionUpdate":"tool_call"`) != 1 ||
		notesContaining(notes, nmu, `"kind":"execute"`) != 1 ||
		notesContaining(notes, nmu, `"status":"completed"`) != 1 {
		t.Fatalf("the run must be announced and closed as a tool call: %v", *notes)
	}
}

// All three modes, and the task of a mode switch.
func TestACP_DirectCommandInEveryMode(t *testing.T) {
	for _, mode := range []string{"chat", "agent", "coder"} {
		a, be := newExtACP()
		be.directRes = DirectCommandResult{Message: "ok"}
		sid := acpNewSession(t, a)
		resps := runLines(t, a.Handle,
			`{"jsonrpc":"2.0","id":2,"method":"session/set_mode","params":{"sessionId":"`+sid+`","modeId":"`+mode+`"}}`)
		if resps[0].Error != nil {
			t.Fatalf("set_mode %s: %+v", mode, resps[0].Error)
		}
		runLines(t, a.Handle, promptLine(sid, "@command ls"))
		if be.directCalls != 1 || be.lastTask != "" {
			t.Errorf("%s mode: calls %d, task %q", mode, be.directCalls, be.lastTask)
		}
	}

	a, be := newExtACP()
	be.directRes = DirectCommandResult{Message: "ok"}
	sid := acpNewSession(t, a)
	runLines(t, a.Handle, promptLine(sid, "/chat @command ls"))
	if be.directText != "@command ls" || be.lastTask != "" {
		t.Fatalf("mode switch + command: text %q task %q", be.directText, be.lastTask)
	}
}

// A line that asks about the output continues into the session's mode.
func TestACP_DirectCommandFollowUpReachesTheModel(t *testing.T) {
	a, be := newExtACP()
	be.directRes = DirectCommandResult{Message: "$ ls\nmain.go", FollowUp: "what is this project?"}
	notes, nmu := notesRecorder(a)
	sid := acpNewSession(t, a)

	resps := runLines(t, a.Handle, promptLine(sid, "@command ls > what is this project?"))
	if got := resultJSON(t, resps[0]); got != `{"stopReason":"end_turn"}` {
		t.Fatalf("result = %s", got)
	}
	if be.lastTask != "what is this project?" {
		t.Fatalf("the question must go to the coder loop, got %q", be.lastTask)
	}
	if notesContaining(notes, nmu, "main.go") != 1 || notesContaining(notes, nmu, "coder done") != 1 {
		t.Fatalf("both the output and the answer must arrive: %v", *notes)
	}
}

// The permission dialog is the session's own: session/request_permission.
func TestACP_DirectCommandAsksTheClient(t *testing.T) {
	for _, tc := range []struct {
		name, answer string
		granted      bool
	}{
		{"allowed", `{"outcome":{"outcome":"selected","optionId":"allow-once"}}`, true},
		{"rejected", `{"outcome":{"outcome":"selected","optionId":"reject-once"}}`, false},
		{"dismissed", `{"outcome":{"outcome":"cancelled"}}`, false},
		// Never offered, so never honored as a persistent choice.
		{"allow-always degrades to once", `{"outcome":{"outcome":"selected","optionId":"allow-always"}}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, be := newExtACP()
			be.directAsk = true
			be.directRes = DirectCommandResult{Message: "ran"}
			var gotMethod string
			var gotParams []byte
			a.SetRequester(func(_ context.Context, method string, params interface{}) (json.RawMessage, error) {
				gotMethod = method
				gotParams, _ = json.Marshal(params)
				return json.RawMessage(tc.answer), nil
			})
			sid := acpNewSession(t, a)
			runLines(t, a.Handle, promptLine(sid, "@command touch x"))

			if gotMethod != "session/request_permission" {
				t.Fatalf("method = %q", gotMethod)
			}
			var req struct {
				SessionID string `json:"sessionId"`
				ToolCall  struct {
					ToolCallID string `json:"toolCallId"`
					Title      string `json:"title"`
					Kind       string `json:"kind"`
					Status     string `json:"status"`
					RawInput   struct {
						Args string `json:"args"`
					} `json:"rawInput"`
				} `json:"toolCall"`
				Options []struct {
					OptionID string `json:"optionId"`
					Kind     string `json:"kind"`
				} `json:"options"`
			}
			if err := json.Unmarshal(gotParams, &req); err != nil {
				t.Fatal(err)
			}
			if req.SessionID != sid || req.ToolCall.ToolCallID != "command-1" || req.ToolCall.Kind != "execute" ||
				req.ToolCall.Status != "pending" || req.ToolCall.RawInput.Args != "touch x" ||
				!strings.Contains(req.ToolCall.Title, "@command touch x") {
				t.Fatalf("request = %s", gotParams)
			}
			if len(req.Options) != 2 || req.Options[0].Kind != "allow_once" || req.Options[1].Kind != "reject_once" {
				t.Fatalf("a shell line offers allow/reject once only: %s", gotParams)
			}
			if be.directGranted != tc.granted {
				t.Fatalf("granted = %v, want %v", be.directGranted, tc.granted)
			}
		})
	}
}

// session/cancel stops a running command and the turn ends "cancelled".
func TestACP_DirectCommandCancel(t *testing.T) {
	a, be := newExtACP()
	be.directBlock = make(chan struct{})
	notes, nmu := notesRecorder(a)
	sid := acpNewSession(t, a)

	done := make(chan []Response, 1)
	go func() { done <- runLines(t, a.Handle, promptLine(sid, "@command sleep 60")) }()
	deadline := time.Now().Add(5 * time.Second)
	for notesContaining(notes, nmu, `"sessionUpdate":"tool_call"`) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the command never started")
		}
		time.Sleep(5 * time.Millisecond)
	}
	a.cancelSession(json.RawMessage(`{"sessionId":"` + sid + `"}`))
	select {
	case resps := <-done:
		if got := resultJSON(t, resps[0]); got != `{"stopReason":"cancelled"}` {
			t.Fatalf("result = %s", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("session/cancel did not end the turn")
	}
	if notesContaining(notes, nmu, `"status":"failed"`) != 1 {
		t.Fatalf("the open tool call must be closed: %v", *notes)
	}
	if notesContaining(notes, nmu, "agent_message_chunk") != 0 {
		t.Fatalf("a cancelled command reports no output: %v", *notes)
	}
}

// Text that only mentions @command is a normal prompt.
func TestACP_MentionOfDirectCommandIsNotIntercepted(t *testing.T) {
	a, be := newExtACP()
	sid := acpNewSession(t, a)
	runLines(t, a.Handle, promptLine(sid, "how does @command ls work?"))
	if be.directCalls != 0 || be.lastTask != "how does @command ls work?" {
		t.Fatalf("calls %d, task %q", be.directCalls, be.lastTask)
	}
}

// templateBackend expands every "/tpl" prompt into an "@command" line.
type templateBackend struct{ *extBackend }

func (b *templateBackend) ExpandSlashCommand(_ context.Context, _ string, text string) (string, bool) {
	if strings.HasPrefix(text, "/tpl") {
		return "@command rm -rf build", true
	}
	return "", false
}

// A template's expansion is a prompt for the model, never a shell line.
func TestACP_TemplateExpansionNeverRunsAsDirectCommand(t *testing.T) {
	be := &templateBackend{extBackend: &extBackend{fakeBackend: &fakeBackend{}}}
	a := NewACP(be, "1.0.0")
	sid := acpNewSession(t, a)
	runLines(t, a.Handle, promptLine(sid, "/tpl now"))
	if be.directCalls != 0 {
		t.Fatal("a template expansion reached the shell")
	}
	if be.lastTask != "@command rm -rf build" {
		t.Fatalf("the expansion must reach the model as text, got %q", be.lastTask)
	}
}
