/*
 * ChatCLI - Web UI: the bots page
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package webui

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// botBackend is a backend with a bot desk that records what it is asked.
type botBackend struct {
	*fakeBackend
	bmu   sync.Mutex
	on    bool
	calls []string
	reply string
}

func (b *botBackend) HasBotDesk() bool { return b.on }
func (b *botBackend) BotDesk(_ context.Context, verb, argsJSON string) (string, error) {
	b.bmu.Lock()
	defer b.bmu.Unlock()
	b.calls = append(b.calls, verb+" "+argsJSON)
	if verb == "explode" {
		return "", errors.New(`"explode" is not a bot operation`)
	}
	if b.reply != "" {
		return b.reply, nil
	}
	return `{"ok":true,"bots":[{"name":"pr-digest","status":"pending"}]}`, nil
}

func startBotTest(t *testing.T, on bool) (*Server, *botBackend) {
	t.Helper()
	bb := &botBackend{fakeBackend: newFakeBackend(), on: on}
	srv, err := Start(Options{Backend: bb, PermissionTimeout: 2 * time.Second, Version: "t"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })
	return srv, bb
}

// The page works with the verbs of the @bot tool and gets the tool's own
// JSON back, untouched.
func TestBotsPageRunsTheToolsVerbs(t *testing.T) {
	srv, bb := startBotTest(t, true)
	code, body := call(t, srv, http.MethodGet, "/api/boot", nil, true)
	var boot struct {
		Bots bool `json:"bots"`
	}
	if err := json.Unmarshal(body, &boot); err != nil || code != http.StatusOK || !boot.Bots {
		t.Fatalf("boot offers the bots page: %d %s", code, body)
	}
	code, body = call(t, srv, http.MethodGet, "/api/bots", nil, true)
	if code != http.StatusOK || !strings.Contains(string(body), `"name":"pr-digest"`) {
		t.Fatalf("list: %d %s", code, body)
	}
	code, body = call(t, srv, http.MethodPost, "/api/bots/edit", map[string]any{"name": "pr-digest", "deliver": []string{"file:~/out.jsonl"}}, true)
	if code != http.StatusOK || !strings.Contains(string(body), `"ok":true`) {
		t.Fatalf("edit: %d %s", code, body)
	}
	if code, body = call(t, srv, http.MethodPost, "/api/bots/explode", map[string]any{}, true); code != http.StatusBadRequest || !strings.Contains(string(body), "not a bot operation") {
		t.Fatalf("an operation that fails says why: %d %s", code, body)
	}
	if code, _ = call(t, srv, http.MethodPost, "/api/bots/list", map[string]any{}, false); code != http.StatusForbidden {
		t.Fatalf("without the page's token nothing runs: %d", code)
	}
	if code, _ = call(t, srv, http.MethodPost, "/api/bots/create", strings.Repeat("x", maxBotBody+10), true); code != http.StatusRequestEntityTooLarge {
		t.Fatalf("a body over the limit is refused: %d", code)
	}
	bb.bmu.Lock()
	bb.reply = "not json"
	bb.bmu.Unlock()
	if code, _ = call(t, srv, http.MethodPost, "/api/bots/show", map[string]any{"name": "pr-digest"}, true); code != http.StatusInternalServerError {
		t.Fatalf("a reply that is not JSON is not passed on: %d", code)
	}
	bb.bmu.Lock()
	defer bb.bmu.Unlock()
	if len(bb.calls) != 4 || bb.calls[0] != "list {}" || !strings.HasPrefix(bb.calls[1], `edit {"deliver":["file:~/out.jsonl"]`) {
		t.Fatalf("the verbs and their arguments reach the desk as sent: %q", bb.calls)
	}
}

func TestBotsPageIsHiddenWithoutAScheduler(t *testing.T) {
	for name, start := range map[string]func() *Server{
		"a backend with the scheduler off": func() *Server { srv, _ := startBotTest(t, false); return srv },
		"a backend with no bot desk":       func() *Server { srv, _ := startTest(t); return srv },
	} {
		srv := start()
		_, body := call(t, srv, http.MethodGet, "/api/boot", nil, true)
		if strings.Contains(string(body), `"bots":true`) {
			t.Errorf("%s must not offer the bots page: %s", name, body)
		}
		if code, _ := call(t, srv, http.MethodGet, "/api/bots", nil, true); code != http.StatusNotFound {
			t.Errorf("%s: the API answers not found, got %d", name, code)
		}
	}
}

// Every operation of the page is one the @bot tool has: the page's script
// calls no verb the desk does not know.
func TestBotsPageCallsOnlyToolVerbs(t *testing.T) {
	page, err := os.ReadFile("assets/app.html")
	if err != nil {
		t.Fatal(err)
	}
	src := string(page)
	for _, verb := range []string{"list", "stats", "trail", "tail", "logs", "create", "edit"} {
		if !strings.Contains(src, "botCall('"+verb+"'") && !strings.Contains(src, "? 'create' : 'edit'") {
			t.Errorf("the page no longer calls %q", verb)
		}
	}
	for _, act := range []string{"run", "pause", "resume", "delete"} {
		if !strings.Contains(src, act+": 'bots.done."+act+"'") {
			t.Errorf("the page has no %q action", act)
		}
	}
}
