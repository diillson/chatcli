/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package providerhost

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/diillson/chatcli/llm/catalog"
	"github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/pkg/providerproto"
)

// An alias is a name for people: the request that reaches the backend
// carries the model id, with the headers of that model.
func TestModelAliasReachesTheBackendAsTheID(t *testing.T) {
	var mu sync.Mutex
	var models, routes []string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		models = append(models, body.Model)
		routes = append(routes, r.Header.Get("X-Route"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"pong"},"finish_reason":"stop"}]}`))
	}))
	defer backend.Close()

	dir := t.TempDir()
	installFixture(t, dir, "ph-dialect")
	if err := os.WriteFile(filepath.Join(dir, "backend-url"), []byte(backend.URL), 0o600); err != nil {
		t.Fatal(err)
	}
	set := loadSet(t, dir, newMemStore())
	p, ok := set.Get("PH_GATEWAY")
	if !ok {
		t.Fatalf("PH_GATEWAY not loaded: %v", set.Errors())
	}
	ctx := context.Background()
	if _, err := p.Login(ctx, nil, map[string]string{"token": "tok"}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Models(ctx); err != nil {
		t.Fatal(err)
	}

	// The alias resolves to the model, whatever its case; an id the plugin
	// did not list is passed through for the backend to judge.
	for _, name := range []string{"sonnet", "FAST", " gw-sonnet ", "unlisted-model"} {
		c, err := p.NewClient(name)
		if err != nil {
			t.Fatalf("NewClient(%q): %v", name, err)
		}
		if out, err := c.SendPrompt(ctx, "ping", nil, 64); err != nil || out != "pong" {
			t.Fatalf("SendPrompt via %q = %q, %v", name, out, err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	wantModels := []string{"gw-sonnet", "gw-sonnet", "gw-sonnet", "unlisted-model"}
	wantRoutes := []string{"anthropic", "anthropic", "anthropic", ""}
	if strings.Join(models, ",") != strings.Join(wantModels, ",") {
		t.Fatalf("backend saw models %v, want %v", models, wantModels)
	}
	if strings.Join(routes, ",") != strings.Join(wantRoutes, ",") {
		t.Fatalf("per-model headers %v, want %v", routes, wantRoutes)
	}

	// The catalog resolves the alias to the same entry, so limits, pricing
	// and capabilities are the model's.
	meta, ok := catalog.ResolveExact("PH_GATEWAY", "sonnet")
	if !ok || meta.ID != "gw-sonnet" {
		t.Fatalf("catalog did not learn the alias: %+v, %v", meta, ok)
	}
	if got := catalog.GetContextWindow("PH_GATEWAY", "fast"); got != catalog.GetContextWindow("CLAUDEAI", "claude-sonnet-4-6") {
		t.Fatalf("alias window %d is not its model's", got)
	}

	// Pickers show the aliases beside the name.
	c, _ := p.NewClient("sonnet")
	lm, err := c.(client.ModelLister).ListModels(ctx)
	if err != nil || len(lm) != 1 || lm[0].ID != "gw-sonnet" || !strings.HasSuffix(lm[0].DisplayName, "[sonnet, Fast]") {
		t.Fatalf("ListModels = %+v, %v", lm, err)
	}
}

func TestListedName(t *testing.T) {
	cases := []struct {
		m    providerproto.Model
		want string
	}{
		{providerproto.Model{ID: "m1"}, "m1"},
		{providerproto.Model{ID: "m1", DisplayName: " Model One "}, "Model One"},
		{providerproto.Model{ID: "m1", DisplayName: "Model One", Aliases: []string{"one", " uno "}}, "Model One [one, uno]"},
		{providerproto.Model{ID: "m1", Aliases: []string{"M1", "", "one"}}, "m1 [one]"},
	}
	for _, c := range cases {
		if got := listedName(c.m); got != c.want {
			t.Errorf("listedName(%+v) = %q, want %q", c.m, got, c.want)
		}
	}
}

// A list whose aliases would not say which model was meant is refused, and
// the error names the alias.
func TestValidateModelsRefusesAmbiguousAliases(t *testing.T) {
	cases := []struct {
		name   string
		models []providerproto.Model
		want   string
	}{
		{"empty", []providerproto.Model{{ID: "a", Aliases: []string{" "}}}, "model a: empty alias"},
		{"duplicate", []providerproto.Model{{ID: "a", Aliases: []string{"fast"}}, {ID: "b", Aliases: []string{"FAST"}}}, `alias "FAST" is already an alias of model a`},
		{"shadows id", []providerproto.Model{{ID: "a", Aliases: []string{"b"}}, {ID: "b"}}, `alias "b" is the id of another model`},
	}
	for _, c := range cases {
		err := validateModels(c.models)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to contain %q", c.name, err, c.want)
		}
	}
	ok := []providerproto.Model{{ID: "a", Aliases: []string{"fast", "A"}}, {ID: "b", Aliases: []string{"smart"}}, {ID: "c"}}
	if err := validateModels(ok); err != nil {
		t.Fatalf("valid aliases refused: %v", err)
	}
}
