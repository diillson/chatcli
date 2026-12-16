/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cmd

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/diillson/chatcli/cli"
	"github.com/diillson/chatcli/cli/webui"
	"github.com/diillson/chatcli/models"
)

func TestWebBackend_DefaultsRouteAndAttachments(t *testing.T) {
	b := &rpcBackend{provider: "OPENAI", model: "gpt-6", sessions: map[string][]models.Message{}}
	if p, m := b.routeOf(webui.TurnOptions{}); p != "OPENAI" || m != "gpt-6" {
		t.Fatalf("empty route = %s/%s", p, m)
	}
	// Another provider without a model must not inherit the default model,
	// which belongs to the default provider.
	if p, m := b.routeOf(webui.TurnOptions{Provider: "CLAUDEAI"}); p != "CLAUDEAI" || m != "" {
		t.Fatalf("cross-provider route = %s/%s", p, m)
	}
	b.SetDefaults("", "gpt-6-luna")
	if p, m := b.Defaults(); p != "OPENAI" || m != "gpt-6-luna" {
		t.Fatalf("SetDefaults with empty provider = %s/%s", p, m)
	}
	if attachmentsOf(webui.TurnOptions{}) != nil {
		t.Fatal("no images must give nil attachments")
	}
	att := attachmentsOf(webui.TurnOptions{Images: []webui.ImageInput{{Name: "a.png", MediaType: "image/png", Data: []byte{1}}}})
	if att == nil || len(att.Images) != 1 || att.Images[0].FileName != "a.png" {
		t.Fatalf("attachments = %+v", att)
	}
}

func TestWebBackend_DegradedWithoutEngine(t *testing.T) {
	b := &rpcBackend{mgr: &fakeManager{noProviders: true}, sessions: map[string][]models.Message{}} // no provider, no cli
	if _, err := b.Chat(context.Background(), "web", "hi", webui.TurnOptions{}, nil); err == nil {
		t.Fatal("chat without an LLM must fail")
	}
	if _, err := b.RunCoder(context.Background(), "web", "task", webui.TurnOptions{}, nil); err == nil {
		t.Fatal("coder without the engine must fail")
	}
	if st := b.Status(); st.Version == "" || st.MCP != nil || st.Cost != nil {
		t.Fatalf("degraded status = %+v", st)
	}
	if b.SessionCatalog() != nil || b.Commands() != nil {
		t.Fatal("catalogs must be empty without the engine")
	}
	if got := webLang(); got != "en" && got != "pt-BR" {
		t.Fatalf("webLang = %q", got)
	}
}

func TestRunWeb_RejectsUnknownFlags(t *testing.T) {
	if err := RunWeb([]string{"-bogus"}, nil, nil); err == nil {
		t.Fatal("an unknown flag must fail before anything boots")
	}
}

// A restored transcript carries what people said, never the context
// ChatCLI injected for a turn or a run.
func TestRestoreSession_SkipsInjectedContext(t *testing.T) {
	b := &rpcBackend{sessions: map[string][]models.Message{"web": {
		models.TurnContextMessage("[TURN CONTEXT] recalled facts"),
		{Role: "user", Content: "hello"},
		models.RunContextMessage("[RUN CONTEXT] workspace"),
		{Role: "assistant", Content: "hi"},
	}}}
	items, err := b.RestoreSession(context.Background(), "web")
	if err != nil || len(items) != 2 || items[0].Content != "hello" || items[1].Content != "hi" {
		t.Fatalf("items = %+v err=%v", items, err)
	}
}

// A standalone `chatcli web` without --session binds a fresh web-<stamp>
// session (lazily: the file appears on the first turn), an explicit name is
// honored, and a backend without a store stays unbound instead of failing.
func TestBindWebSession(t *testing.T) {
	store := newFakeStore()
	b := sessionBackend(store)

	name, err := bindWebSession(context.Background(), b, "")
	if err != nil || !strings.HasPrefix(name, webui.SessionPrefix) {
		t.Fatalf("default binding: name=%q err=%v", name, err)
	}
	if got := b.boundName(webLiveSession); got != name {
		t.Fatalf("live session must be bound to %q, got %q", name, got)
	}
	if _, ok := store.saved[name]; ok {
		t.Fatalf("binding must not create %q before the first turn", name)
	}

	name, err = bindWebSession(context.Background(), b, " shared ")
	if err != nil || name != "shared" {
		t.Fatalf("explicit binding: name=%q err=%v", name, err)
	}
	if got := b.boundName(webLiveSession); got != "shared" {
		t.Fatalf("explicit name must rebind, got %q", got)
	}

	if name, err := bindWebSession(context.Background(), &rpcBackend{sessions: map[string][]models.Message{}}, ""); err != nil || name != "" {
		t.Fatalf("no store must stay unbound without error: name=%q err=%v", name, err)
	}
	if _, err := bindWebSession(context.Background(), &rpcBackend{sessions: map[string][]models.Message{}}, "x"); err == nil {
		t.Fatal("an explicit name without a store must fail")
	}
}

// The backend's default route is the pair the engine booted on when the
// environment names no model (LLM_MODEL is optional): the page then shows
// the pair that serves, and a turn that names no model is recorded under
// it. An explicit env route wins, and a model named for another provider
// is not carried over.
func TestAdoptEngineRoute(t *testing.T) {
	engine := &cli.ChatCLI{Provider: "CLAUDEAI", Model: "claude-sonnet-4-6"}

	b := &rpcBackend{}
	b.adoptEngineRoute(engine)
	if p, m := b.Defaults(); p != "CLAUDEAI" || m != "claude-sonnet-4-6" {
		t.Fatalf("empty env must adopt the engine pair, got %s/%s", p, m)
	}

	b = &rpcBackend{provider: "claudeai"}
	b.adoptEngineRoute(engine)
	if _, m := b.Defaults(); m != "claude-sonnet-4-6" {
		t.Fatalf("same provider in another case must still adopt the model, got %q", m)
	}

	b = &rpcBackend{provider: "OPENAI"}
	b.adoptEngineRoute(engine)
	if _, m := b.Defaults(); m != "" {
		t.Fatalf("another provider must not inherit the engine's model, got %q", m)
	}

	b = &rpcBackend{provider: "CLAUDEAI", model: "claude-opus-5-5"}
	b.adoptEngineRoute(engine)
	if _, m := b.Defaults(); m != "claude-opus-5-5" {
		t.Fatalf("an explicit env model must win, got %q", m)
	}

	b = &rpcBackend{}
	b.adoptEngineRoute(nil)
	if p, m := b.Defaults(); p != "" || m != "" {
		t.Fatalf("no engine must leave the route empty, got %s/%s", p, m)
	}
}

// The team room goes through the engine; without one there is no squad.
func TestWebBackend_TeamRoom(t *testing.T) {
	degraded := &rpcBackend{}
	room := degraded.TeamRoom()
	if room.Agents == nil || room.Runs == nil || room.Cards == nil || room.Events == nil {
		t.Fatalf("a room without an engine is empty, never null: %+v", room)
	}
	if _, err := degraded.TeamSend("coder", "", "hi"); err == nil {
		t.Fatal("a message without an engine is refused")
	}
	if degraded.TeamCancelRun("run-a-1") {
		t.Fatal("nothing is cancelled without an engine")
	}

	b := &rpcBackend{cli: &cli.ChatCLI{}}
	if room := b.TeamRoom(); len(room.Agents) == 0 {
		t.Fatalf("the engine lists its agents: %+v", room)
	}
	if _, err := b.TeamSend("", "", "hi"); err == nil {
		t.Fatal("a message with no recipient is refused")
	}
	if b.TeamCancelRun("run-none-1") {
		t.Fatal("an unknown run is not cancelled")
	}
}

// Changing the squad needs the engine: without one every action is refused
// and nothing is written. With one, the built-in agents are readable.
func TestWebBackend_TeamManage(t *testing.T) {
	degraded := &rpcBackend{}
	if _, err := degraded.TeamAgent("coder"); !errors.Is(err, cli.ErrTeamNoAgents) {
		t.Fatalf("read: %v", err)
	}
	if _, err := degraded.TeamAgentSave(cli.TeamAgentDefRPC{Name: "mine"}, true); !errors.Is(err, cli.ErrTeamNoAgents) {
		t.Fatalf("save: %v", err)
	}
	if err := degraded.TeamAgentDelete("mine"); !errors.Is(err, cli.ErrTeamNoAgents) {
		t.Fatalf("delete: %v", err)
	}
	if _, err := degraded.TeamAgentDraft(context.Background(), "an agent"); !errors.Is(err, errNoLLM) {
		t.Fatalf("draft: %v", err)
	}
	if _, err := degraded.TeamCardCreate("t", "", ""); !errors.Is(err, cli.ErrTeamNoAgents) {
		t.Fatalf("card: %v", err)
	}
	if _, err := degraded.TeamCardUpdate("card-1", cli.TeamCardChangeRPC{}); !errors.Is(err, cli.ErrTeamNoAgents) {
		t.Fatalf("card update: %v", err)
	}

	b := &rpcBackend{cli: &cli.ChatCLI{}}
	if def, err := b.TeamAgent("coder"); err != nil || def.Editable || def.Prompt == "" {
		t.Fatalf("a built-in agent is readable and not editable: %+v, %v", def, err)
	}
	if _, err := b.TeamAgentSave(cli.TeamAgentDefRPC{Name: "coder", Description: "d", Prompt: "p"}, true); !errors.Is(err, cli.ErrTeamNoAgents) && !errors.Is(err, cli.ErrTeamAgentBuiltin) {
		t.Fatalf("saving over a built-in: %v", err)
	}
	if err := b.TeamAgentDelete("coder"); err == nil {
		t.Fatal("a built-in agent is never deleted")
	}
}

// The views come from the engine, and the conversation graph draws the live
// session the page names, not the engine's own history.
func TestWebBackend_Views(t *testing.T) {
	b := &rpcBackend{sessions: map[string][]models.Message{"web": {{Role: "user", Content: "hello-from-the-page"}}}}
	if len(b.Views()) != 0 || b.ViewHandler("/view", "h", "t") != nil || b.SwitchView(context.Background(), cli.WebViewDash, true) == nil {
		t.Fatal("without an engine there is nothing to show or switch")
	}
	b.cli = &cli.ChatCLI{}
	if len(b.Views()) == 0 {
		t.Fatal("the engine lists its views")
	}
	if err := b.SwitchView(context.Background(), cli.WebViewDash, true); err == nil {
		t.Fatal("an engine with no recorder cannot turn the dashboard on")
	}
	r := httptest.NewRequest(http.MethodGet, "http://h/graph/?source=conversation&session=web&t=t", nil)
	w := httptest.NewRecorder()
	b.ViewHandler("/view", "h", "t").ServeHTTP(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "hello-from-the-page") {
		t.Fatalf("conversation graph = %d", w.Code)
	}
}
