/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package dash

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/diillson/chatcli/i18n"
)

func TestMountedDashKeepsItsGuardsAndSpeaksTheAskedLanguage(t *testing.T) {
	const host, token = "127.0.0.1:4242", "host-token"
	h, err := Handler(t.TempDir(), Mount{Base: "/view/tasks", Host: host, Token: token})
	if err != nil {
		t.Fatal(err)
	}
	get := func(path, header, as string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "http://"+host+path, nil)
		r.Host = as
		r.Header.Set(tokenHeader, header)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, c := range []struct {
		path, header, host string
		want               int
	}{
		{"/", "", host, http.StatusForbidden},
		{"/?t=" + token, "", "evil.test", http.StatusForbidden},
		{"/api/runs", "", host, http.StatusForbidden},
		{"/api/runs?t=" + token, "", host, http.StatusForbidden},
		{"/api/runs", token, host, http.StatusOK},
	} {
		if got := get(c.path, c.header, c.host).Code; got != c.want {
			t.Errorf("%s as %s = %d, want %d", c.path, c.host, got, c.want)
		}
	}
	w := get("/?lang=pt-BR&t="+token, "", host)
	body := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(body, `"base":"/view/tasks"`) || !strings.Contains(body, "grafo de tarefas") {
		t.Fatalf("mounted page = %d", w.Code)
	}
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'self'") {
		t.Error("only the host's own pages may frame it")
	}
	if hostile := get("/?lang=%3C/script%3Eevil&t="+token, "", host).Body.String(); strings.Contains(hostile, "evil") {
		t.Error("the page must not repeat what the request said")
	}
	if _, err := Handler(t.TempDir(), Mount{Host: host}); err == nil {
		t.Error("a mount without a token must be refused")
	}
}

// Every label the page asks for exists in every catalog.
func TestPageLabelsAreTranslated(t *testing.T) {
	page := string(dashHTML)
	keys := map[string]bool{}
	for _, re := range []string{`\bL\('([a-z.]+)',`, `data-l="([a-z.]+)"`} {
		for _, m := range regexp.MustCompile(re).FindAllStringSubmatch(page, -1) {
			keys[m[1]] = true
		}
	}
	for _, s := range []string{"pending", "running", "reviewing", "done", "failed", "blocked"} {
		keys["status."+s] = true
	}
	delete(keys, "status.")
	if len(keys) < 25 {
		t.Fatalf("found only %d labels: the patterns no longer match the page", len(keys))
	}
	for _, lang := range []string{"en", "pt-BR"} {
		catalog := i18n.WithPrefixIn(lang, stringsPrefix)
		for k := range keys {
			if catalog[k] == "" {
				t.Errorf("%s has no %s%s", lang, stringsPrefix, k)
			}
		}
	}
}
