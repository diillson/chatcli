/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package pulsedash

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/diillson/chatcli/pkg/pulse"
)

const mountHost, mountToken = "127.0.0.1:4242", "host-token"

func mountedGet(h http.Handler, path, token, host string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "http://"+mountHost+path, nil)
	r.Host = host
	if token != "" {
		r.Header.Set(tokenHeader, token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestMountedDashboardKeepsItsGuards(t *testing.T) {
	h, err := Handler(Options{Root: t.TempDir()}, Mount{Base: "/view/pulse", Host: mountHost, Token: mountToken})
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		path, token, host string
		want              int
	}{
		"api with the host's token": {"/api/instances", mountToken, mountHost, http.StatusOK},
		"api without a token":       {"/api/instances", "", mountHost, http.StatusForbidden},
		"api under another name":    {"/api/instances", mountToken, "evil.test", http.StatusForbidden},
		"page under another name":   {"/", "", "evil.test", http.StatusForbidden},
		"decisions page":            {"/mind", "", mountHost, http.StatusOK},
		"unknown path":              {"/nope", "", mountHost, http.StatusNotFound},
	} {
		if got := mountedGet(h, c.path, c.token, c.host).Code; got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
	w := mountedGet(h, "/", "", mountHost)
	if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'self'") || w.Header().Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Errorf("only the host's own pages may frame it: %q", csp)
	}
	if !strings.Contains(w.Body.String(), `"base":"/view/pulse"`) {
		t.Error("the page must know where its API lives")
	}
	if strings.Contains(w.Body.String(), mountToken) {
		t.Error("the page must not carry the token")
	}
}

func TestMountNeedsARootAHostAndAToken(t *testing.T) {
	for _, c := range []struct {
		o Options
		m Mount
	}{{Options{}, Mount{Host: "h", Token: "t"}}, {Options{Root: "r"}, Mount{Token: "t"}}, {Options{Root: "r"}, Mount{Host: "h"}}} {
		if _, err := Handler(c.o, c.m); err == nil {
			t.Errorf("%+v %+v must be refused", c.o, c.m)
		}
	}
}

// Watching what another process turned on must not keep it on after that
// process turned it off.
func TestMountedPollingRenewsOnlyForItsOwner(t *testing.T) {
	root, owner := t.TempDir(), false
	h, err := Handler(Options{Root: root}, Mount{Host: mountHost, Token: mountToken, Renew: func() bool { return owner }})
	if err != nil {
		t.Fatal(err)
	}
	mountedGet(h, "/api/instances", mountToken, mountHost)
	if pulse.LeaseActive(root, time.Now()) {
		t.Fatal("a viewer that did not turn the recording on renewed it")
	}
	owner = true
	mountedGet(h, "/api/instances", mountToken, mountHost)
	if !pulse.LeaseActive(root, time.Now()) {
		t.Fatal("the owner's polling keeps the recording on")
	}
}

func TestMountedPagesSpeakTheAskedLanguage(t *testing.T) {
	h, err := Handler(Options{Root: t.TempDir(), Lang: "en", Strings: map[string]string{"title": "own"}, MindStrings: map[string]string{"title": "own mind"}},
		Mount{Host: mountHost, Token: mountToken, Localize: func(lang string) (map[string]string, map[string]string) {
			return map[string]string{"title": "dash " + lang}, map[string]string{"title": "mind " + lang}
		}})
	if err != nil {
		t.Fatal(err)
	}
	if body := mountedGet(h, "/?lang=%3C/script%3Eevil", "", mountHost).Body.String(); strings.Contains(body, "evil") {
		t.Error("the page must not repeat what the request said")
	}
	for path, want := range map[string]string{"/": `"title":"own"`, "/?lang=pt-BR": `"title":"dash pt-BR"`, "/mind": `"title":"own mind"`, "/mind?lang=pt-BR": `"title":"mind pt-BR"`} {
		if body := mountedGet(h, path, "", mountHost).Body.String(); !strings.Contains(body, want) {
			t.Errorf("%s misses %s", path, want)
		}
	}
}

func TestKeepAliveHoldsTheLeaseUntilShutdown(t *testing.T) {
	s, root := startDash(t, Options{})
	pulse.ReleaseLease(root)
	s.mu.Lock()
	s.lastRenew = time.Time{}
	s.mu.Unlock()
	s.KeepAlive()
	if !pulse.LeaseActive(root, time.Now()) {
		t.Fatal("an open host page counts as a browser watching")
	}
	_ = s.Shutdown(context.Background())
	s.KeepAlive()
	if pulse.LeaseActive(root, time.Now()) {
		t.Fatal("a stopped dashboard never takes the lease back")
	}
}
