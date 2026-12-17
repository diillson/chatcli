/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package webui

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/diillson/chatcli/cli"
)

// hubBackend has one view that can be switched and one that cannot.
type hubBackend struct {
	*fakeBackend
	on   bool
	fail error
}

func (b *hubBackend) Views() []cli.WebViewRPC {
	state := cli.WebViewOff
	if b.on {
		state = cli.WebViewOn
	}
	return []cli.WebViewRPC{{ID: "dash", State: state, Path: "/pulse/", Command: "/dash", Switch: true}, {ID: "tasks", State: cli.WebViewEmpty}}
}

func (b *hubBackend) SwitchView(_ context.Context, _ string, on bool) error {
	if b.fail == nil {
		b.on = on
	}
	return b.fail
}

func (b *hubBackend) ViewHandler(base, host, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(base + " " + r.URL.Path + " " + host + " " + token))
	})
}

func startViews(t *testing.T) (*Server, *hubBackend) {
	t.Helper()
	b := &hubBackend{fakeBackend: newFakeBackend()}
	srv, err := Start(Options{Backend: b, Version: "t"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })
	return srv, b
}

func TestViewsAreListedSwitchedAndServed(t *testing.T) {
	srv, b := startViews(t)
	if _, body := call(t, srv, http.MethodGet, "/api/boot", nil, true); !strings.Contains(string(body), `"views":true`) {
		t.Fatal("boot must offer the views")
	}
	code, body := call(t, srv, http.MethodPost, "/api/views/dash", map[string]bool{"on": true}, true)
	var got struct{ Views []cli.WebViewRPC }
	if err := json.Unmarshal(body, &got); err != nil || code != http.StatusOK || len(got.Views) != 2 || got.Views[0].State != cli.WebViewOn {
		t.Fatalf("switch = %d %s", code, body)
	}
	for name, c := range map[string]struct {
		id   string
		body any
		want int
	}{
		"a view with no switch":  {"tasks", map[string]bool{"on": true}, http.StatusConflict},
		"a view that is unknown": {"nope", map[string]bool{"on": true}, http.StatusConflict},
		"no direction given":     {"dash", map[string]bool{}, http.StatusBadRequest},
	} {
		if code, _ := call(t, srv, http.MethodPost, "/api/views/"+c.id, c.body, true); code != c.want {
			t.Errorf("%s = %d, want %d", name, code, c.want)
		}
	}
	b.fail = errors.New("no spool")
	if code, body := call(t, srv, http.MethodPost, "/api/views/dash", map[string]bool{"on": false}, true); code != http.StatusConflict || !strings.Contains(string(body), "no spool") {
		t.Errorf("a failed switch says why: %d %s", code, body)
	}
	if code, _ := call(t, srv, http.MethodGet, "/api/views", nil, false); code != http.StatusForbidden {
		t.Errorf("the list needs the token: %d", code)
	}
	if _, body := call(t, srv, http.MethodGet, "/view/pulse/mind", nil, false); string(body) != "/view /pulse/mind "+srv.Host()+" "+srv.Token() {
		t.Errorf("the handler gets its path without the mount and the server's host and token: %s", body)
	}
}

func TestViewsAreHiddenWithoutTheSeam(t *testing.T) {
	srv, _ := startTest(t)
	if _, body := call(t, srv, http.MethodGet, "/api/boot", nil, true); !strings.Contains(string(body), `"views":false`) {
		t.Error("boot must not offer views the backend lacks")
	}
	for _, c := range []struct{ method, path string }{{http.MethodGet, "/api/views"}, {http.MethodPost, "/api/views/dash"}, {http.MethodGet, "/view/pulse/"}} {
		if code, _ := call(t, srv, c.method, c.path, map[string]bool{"on": true}, true); code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", c.method, c.path, code)
		}
	}
}

// The poll of the views would fill the dashboard it frames with itself.
func TestViewPollStaysOffTheDashboard(t *testing.T) {
	for _, rt := range routes {
		if want := rt.method != http.MethodGet || rt.resource != viewsResource; rt.traced() != want {
			t.Errorf("%s %s: traced = %v", rt.method, rt.resource, rt.traced())
		}
	}
}

// The page names every view and state the engine reports.
func TestPageKnowsEveryViewAndState(t *testing.T) {
	page := string(Page())
	table := func(name string) string {
		m := regexp.MustCompile(`(?s)const ` + name + ` = \{(.*?)\n?\};`).FindStringSubmatch(page)
		if m == nil {
			t.Fatalf("the page has no %s", name)
		}
		return m[1]
	}
	names, states := table("VIEW_TEXT"), table("VIEW_STATE")
	for _, id := range []string{cli.WebViewDash, cli.WebViewMind, cli.WebViewTasks, cli.WebViewMemory, cli.WebViewConversation, cli.WebViewOperator} {
		if !strings.Contains(names, id+": {") {
			t.Errorf("the page cannot name the view %q", id)
		}
	}
	for _, st := range []string{cli.WebViewOn, cli.WebViewOff, cli.WebViewEmpty, cli.WebViewUnavailable, cli.WebViewElsewhere} {
		if !strings.Contains(states, st+": '") {
			t.Errorf("the page cannot name the state %q", st)
		}
	}
	if !strings.Contains(page, "renderTeam(); renderViews(); }") {
		t.Error("the views must follow a language change")
	}
}

// The list of views is resized and hidden from the page: the handle is
// reachable by keyboard, and its texts exist in every language.
func TestViewListCanBeResizedAndHidden(t *testing.T) {
	page := string(Page())
	for _, want := range []string{`id="viewSplit" role="separator" tabindex="0"`, `data-vact="list"`, "#views.nolist", "chatcli_web_views_list"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page has no %s", want)
		}
	}
	for _, key := range []string{"views.list.hide", "views.list.show", "views.list.drag"} {
		if !strings.Contains(page, "'"+key+"':") {
			t.Errorf("no text for %s", key)
		}
	}
}
