/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cmd

import (
	"context"
	"encoding/json"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/diillson/chatcli/cli"
	"github.com/diillson/chatcli/cli/rpcserve"
	"github.com/diillson/chatcli/config"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/models"
)

func TestACPDotenvInfo(t *testing.T) {
	boot := filepath.Join(string(filepath.Separator)+"work", "repo")
	abs := filepath.Join(string(filepath.Separator)+"home", "someone", ".chatcli", ".env")
	if runtime.GOOS == "windows" {
		boot, abs = `C:\work\repo`, `C:\Users\someone\.chatcli\.env`
	}
	cases := []struct {
		name string
		res  config.DotenvResolution
		want rpcserve.DotenvInfo
	}{
		{"pinned, absolute", config.DotenvResolution{Path: abs, Origin: config.DotenvFromEnvVar, Exists: true},
			rpcserve.DotenvInfo{Path: abs, Origin: "CHATCLI_DOTENV"}},
		{"pinned, relative, missing", config.DotenvResolution{Path: filepath.Join("conf", "dev.env"), Origin: config.DotenvFromEnvVar},
			rpcserve.DotenvInfo{Path: filepath.Join(boot, "conf", "dev.env"), Origin: "CHATCLI_DOTENV"}},
		{"project file", config.DotenvResolution{Path: ".env", Origin: config.DotenvFromWorkdir, Exists: true},
			rpcserve.DotenvInfo{Path: filepath.Join(boot, ".env"), Origin: "workdir"}},
		{"state directory", config.DotenvResolution{Path: abs, Origin: config.DotenvFromChatCLIDir, Exists: true},
			rpcserve.DotenvInfo{Path: abs, Origin: "chatcli-dir"}},
		{"home", config.DotenvResolution{Path: abs, Origin: config.DotenvFromHome, Exists: true},
			rpcserve.DotenvInfo{Path: abs, Origin: "home"}},
		// The resolver points at ".env" when nothing exists; that is not a
		// file anybody loaded.
		{"nothing found", config.DotenvResolution{Path: ".env", Origin: config.DotenvNotFound},
			rpcserve.DotenvInfo{Path: "", Origin: "none"}},
		{"zero value", config.DotenvResolution{}, rpcserve.DotenvInfo{Path: "", Origin: "none"}},
	}
	for _, tc := range cases {
		if got := acpDotenvInfo(tc.res, boot); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
	// Without a boot directory the path is still made absolute.
	got := acpDotenvInfo(config.DotenvResolution{Path: ".env", Origin: config.DotenvFromWorkdir, Exists: true}, "")
	if !filepath.IsAbs(got.Path) {
		t.Errorf("path must be absolute, got %q", got.Path)
	}
}

// The subcommands completion offers for /session are the ones the
// per-session dispatcher serves.
func TestRPCSessionSubcommandNames(t *testing.T) {
	names := rpcSessionSubcommandNames
	for _, want := range []string{"save", "load", "attach", "detach", "status", "list", "search", "delete", "new", "fork"} {
		if !names[want] {
			t.Errorf("missing %q", want)
		}
	}
	b := sessionBackend(newFakeStore())
	for name := range names {
		// "delete" and "load" of a missing session fail with their own
		// error; none of them is "unknown".
		out, _ := b.runSessionCommand(context.Background(), "s1", []string{name, "ghost"})
		if out == i18n.T("session.unknown_command", name) {
			t.Errorf("%q is listed but the dispatcher does not serve it", name)
		}
	}
	for _, sub := range []string{"export", "transcript", "bogus"} {
		if names[sub] {
			t.Errorf("%q is not served per session", sub)
		}
		out, err := b.runSessionCommand(context.Background(), "s1", []string{sub})
		if err != nil || out != i18n.T("session.unknown_command", sub) {
			t.Errorf("%q: got %q, %v", sub, out, err)
		}
	}
}

func TestFilterSessionCompletions(t *testing.T) {
	subs := []cli.CompletionRPC{{Text: "list"}, {Text: "load"}, {Text: "export"}, {Text: "transcript"}}
	texts := func(items []cli.CompletionRPC) string {
		var out []string
		for _, it := range items {
			out = append(out, it.Text)
		}
		return strings.Join(out, ",")
	}
	cases := []struct {
		line  string
		items []cli.CompletionRPC
		want  string
	}{
		{"/session ", subs, "list,load"},
		{"/session l", subs, "list,load"},
		{"/session", []cli.CompletionRPC{{Text: "/session"}}, "/session"},
		{"/session load ", []cli.CompletionRPC{{Text: "work"}}, "work"},
		{"/session load wo", []cli.CompletionRPC{{Text: "work"}}, "work"},
		{"/session export ", []cli.CompletionRPC{{Text: "md"}, {Text: "jsonl"}}, ""},
		{"/session transcript s", []cli.CompletionRPC{{Text: "search"}, {Text: "show"}}, ""},
		// Other commands pass through untouched.
		{"/mcp ", []cli.CompletionRPC{{Text: "export"}}, "export"},
		{"hello @fi", []cli.CompletionRPC{{Text: "@file"}}, "@file"},
		{"", nil, ""},
	}
	for _, tc := range cases {
		if got := texts(filterSessionCompletions(tc.line, tc.items)); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.line, got, tc.want)
		}
	}
}

// acpHarness drives the real ACP handler over the real backend and engine,
// with only the model replaced.
type acpHarness struct {
	t       *testing.T
	acp     *rpcserve.ACP
	backend *rpcBackend
	model   *e2eModel
	sid     string

	mu     sync.Mutex
	notes  []string
	asked  []string
	answer string
}

func newACPHarness(t *testing.T) *acpHarness {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fixtures are POSIX shell lines")
	}
	t.Setenv("SHELL", "/bin/sh")
	w := startE2EWeb(t)
	backend := &rpcBackend{mgr: &e2eManager{model: w.model}, cli: w.engine, store: w.engine,
		provider: "OPENAI", model: "gpt-4o", sessions: map[string][]models.Message{}}
	h := &acpHarness{t: t, backend: backend, model: w.model, acp: rpcserve.NewACP(backend, "t"),
		answer: `{"outcome":{"outcome":"selected","optionId":"allow-once"}}`}
	h.acp.SetNotifier(func(method string, params interface{}) error {
		raw, _ := json.Marshal(params)
		h.mu.Lock()
		h.notes = append(h.notes, method+":"+string(raw))
		h.mu.Unlock()
		return nil
	})
	h.acp.SetRequester(func(_ context.Context, method string, params interface{}) (json.RawMessage, error) {
		raw, _ := json.Marshal(params)
		h.mu.Lock()
		h.asked = append(h.asked, method+":"+string(raw))
		answer := h.answer
		h.mu.Unlock()
		return json.RawMessage(answer), nil
	})
	var created struct {
		SessionID string `json:"sessionId"`
	}
	h.call("session/new", map[string]interface{}{"cwd": ""}, &created)
	h.sid = created.SessionID
	h.call("session/set_mode", map[string]interface{}{"sessionId": h.sid, "modeId": "chat"}, nil)
	return h
}

func (h *acpHarness) call(method string, params interface{}, out interface{}) {
	h.t.Helper()
	raw, _ := json.Marshal(params)
	res, rpcErr := h.acp.Handle(context.Background(), method, raw)
	if rpcErr != nil {
		h.t.Fatalf("%s: %+v", method, rpcErr)
	}
	if pr, ok := res.(rpcserve.PostReplyResult); ok {
		res = pr.Result
		if pr.Post != nil {
			pr.Post()
		}
	}
	if out != nil {
		b, _ := json.Marshal(res)
		if err := json.Unmarshal(b, out); err != nil {
			h.t.Fatalf("%s: decode %s: %v", method, b, err)
		}
	}
}

// Completion and models over the real backend.
func TestACP_CompleteAndModelsEndToEnd(t *testing.T) {
	h := newACPHarness(t)
	type completion struct {
		Word  string `json:"word"`
		Items []struct {
			Text        string `json:"text"`
			Description string `json:"description"`
		} `json:"items"`
	}
	complete := func(line string) (string, map[string]string) {
		var c completion
		h.call("_chatcli/complete", map[string]interface{}{"sessionId": h.sid, "line": line}, &c)
		out := map[string]string{}
		for _, it := range c.Items {
			out[it.Text] = it.Description
		}
		return c.Word, out
	}

	word, items := complete("/session ")
	if word != "" || items["list"] == "" || items["attach"] == "" {
		t.Fatalf("/session: word %q items %v", word, items)
	}
	for _, sub := range []string{"export", "transcript"} {
		if _, ok := items[sub]; ok {
			t.Errorf("/session %s is answered \"unknown\" over ACP and must not be offered", sub)
		}
	}
	if _, items := complete("/session export "); len(items) != 0 {
		t.Fatalf("/session export: %v", items)
	}
	if _, items := complete("/auth "); len(items) != 0 {
		t.Fatalf("/auth is refused over ACP: %v", items)
	}
	if word, items := complete("see @fi"); word != "@fi" || items["@file"] == "" {
		t.Fatalf("@fi: word %q items %v", word, items)
	}

	var doc struct {
		ActiveProvider string `json:"active_provider"`
		ActiveModel    string `json:"active_model"`
		Providers      []struct {
			Name         string   `json:"name"`
			Active       bool     `json:"active"`
			Models       []string `json:"models"`
			ModelsSource string   `json:"models_source"`
		} `json:"providers"`
	}
	h.call("_chatcli/models", map[string]interface{}{"sessionId": h.sid}, &doc)
	if doc.ActiveProvider != "OPENAI" || len(doc.Providers) != 1 {
		t.Fatalf("models: %+v", doc)
	}
	p := doc.Providers[0]
	if p.Name != "OPENAI" || !p.Active || p.Models == nil || p.ModelsSource == "" {
		t.Fatalf("provider: %+v", p)
	}
}
