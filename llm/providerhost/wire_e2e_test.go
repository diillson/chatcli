/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package providerhost

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/models"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// seenRequest is what the fake backend received.
type seenRequest struct {
	path, query string
	header      http.Header
	body        map[string]any
}

// wireBackend answers every request with reply and records it. The first
// chat is refused with 401 when expireFirst is set, so the replay with a
// fresh token is recorded too.
type wireBackend struct {
	mu          sync.Mutex
	seen        []seenRequest
	expireFirst bool
	reply       func(path string) string
}

func (b *wireBackend) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	b.mu.Lock()
	b.seen = append(b.seen, seenRequest{path: r.URL.Path, query: r.URL.RawQuery, header: r.Header.Clone(), body: body})
	first := len(b.seen) == 1
	b.mu.Unlock()
	if first && b.expireFirst {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"token expired"}}`))
		return
	}
	out := b.reply(r.URL.Path)
	if out == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(out))
}

func (b *wireBackend) requests() []seenRequest {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]seenRequest(nil), b.seen...)
}

// wiredPlugin installs a dialect fixture whose handshake and model carry
// the given wire rules (empty means none) and returns it logged in with
// its models listed.
func wiredPlugin(t *testing.T, fixture, backendURL, wire, modelWire string, logger *zap.Logger) *Plugin {
	t.Helper()
	dir := t.TempDir()
	installFixture(t, dir, fixture)
	files := map[string]string{"backend-url": backendURL, "wire.json": wire, "model-wire.json": modelWire}
	for name, content := range files {
		if content == "" {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	set := Load(context.Background(), LoadOptions{Dir: dir, Store: newMemStore(), CacheDir: t.TempDir(), HostVersion: "test", Logger: logger, StartTimeout: fixtureStartTimeout})
	t.Cleanup(func() { set.Close(context.Background()) })
	p, ok := set.Get("PH_GATEWAY")
	if !ok {
		t.Fatalf("plugin not loaded: %v", set.Errors())
	}
	if _, err := p.Login(context.Background(), nil, map[string]string{"token": "tok"}); err != nil {
		t.Fatal(err)
	}
	return p
}

func field(body map[string]any, path string) (any, bool) {
	var cur any = body
	for _, key := range strings.Split(path, ".") {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		if cur, ok = obj[key]; !ok {
			return nil, false
		}
	}
	return cur, true
}

// One set of wire rules drives all four built-in clients against a backend
// that serves chat at another path, wants a fixed query parameter, names
// the output limit differently and needs a field of its own. The reply is
// still parsed by the built-in client, and the replay after a 401 carries
// the same rewritten request.
func TestWireAdaptsEveryDialect(t *testing.T) {
	const wire = `{
		"endpoints": {"chat": "/chat-completions"},
		"query": {"api-version": "2026-01"},
		"body": {
			"drop": ["prompt_cache_key"],
			"rename": {
				"max_tokens": "max_completion_tokens",
				"max_output_tokens": "max_completion_tokens",
				"generationConfig.maxOutputTokens": "maxTokens"
			},
			"set": {"provider": "acme", "metadata.tenant": {"id": 7}}
		}
	}`
	cases := []struct {
		name, fixture, reply string
		limit, oldLimit      string
	}{
		{"openai-chat", "ph-dialect",
			`{"choices":[{"message":{"role":"assistant","content":"pong"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":1,"total_tokens":11,"prompt_tokens_details":{"cached_tokens":4}}}`,
			"max_completion_tokens", "max_tokens"},
		{"openai-responses", "ph-dialect-responses",
			`{"id":"r","object":"response","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"pong"}]}],"output_text":"pong","usage":{"input_tokens":10,"output_tokens":1,"total_tokens":11,"input_tokens_details":{"cached_tokens":4}}}`,
			"max_completion_tokens", "max_output_tokens"},
		{"anthropic-messages", "ph-dialect-anthropic",
			`{"id":"m","type":"message","role":"assistant","content":[{"type":"text","text":"pong"}],"stop_reason":"end_turn","usage":{"input_tokens":10,"output_tokens":1,"cache_read_input_tokens":4}}`,
			"max_completion_tokens", "max_tokens"},
		{"gemini", "ph-dialect-gemini",
			`{"candidates":[{"content":{"role":"model","parts":[{"text":"pong"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":1,"totalTokenCount":11,"cachedContentTokenCount":4}}`,
			"generationConfig.maxTokens", "generationConfig.maxOutputTokens"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			be := &wireBackend{expireFirst: true, reply: func(path string) string {
				if path == "/v1/chat-completions" {
					return tc.reply
				}
				return ""
			}}
			srv := httptest.NewServer(be)
			defer srv.Close()

			p := wiredPlugin(t, tc.fixture, srv.URL, wire, "", nil)
			ctx := context.Background()
			if _, err := p.Models(ctx); err != nil {
				t.Fatal(err)
			}
			c, err := p.NewClient("gw-sonnet")
			if err != nil {
				t.Fatal(err)
			}
			out, err := c.SendPrompt(ctx, "ping", []models.Message{{Role: "user", Content: "ping"}}, 64)
			seen := be.requests()
			if err != nil || out != "pong" {
				t.Fatalf("SendPrompt = %q, %v (backend saw %+v)", out, err, seen)
			}
			if len(seen) != 2 {
				t.Fatalf("backend saw %d requests, want the refused one and its replay", len(seen))
			}
			for i, r := range seen {
				if r.path != "/v1/chat-completions" || r.query != "api-version=2026-01" {
					t.Fatalf("request %d went to %s?%s", i, r.path, r.query)
				}
				if v, ok := field(r.body, tc.limit); !ok || v == nil {
					t.Fatalf("request %d: %s missing: %v", i, tc.limit, r.body)
				}
				if _, ok := field(r.body, tc.oldLimit); ok {
					t.Fatalf("request %d: %s was not renamed: %v", i, tc.oldLimit, r.body)
				}
				if v, _ := field(r.body, "provider"); v != "acme" {
					t.Fatalf("request %d: provider = %v", i, v)
				}
				if v, _ := field(r.body, "metadata.tenant.id"); v != float64(7) {
					t.Fatalf("request %d: metadata.tenant.id = %v", i, v)
				}
				if _, ok := r.body["prompt_cache_key"]; ok {
					t.Fatalf("request %d: prompt_cache_key was not dropped", i)
				}
			}
			if u := c.(client.UsageAwareClient).LastUsage(); u == nil || u.CacheReadInputTokens != 4 {
				t.Fatalf("usage = %+v, want cached tokens from the built-in parser", u)
			}
		})
	}
}

// A model's wire is layered over the plugin's: its own endpoint (with the
// model id in the path) and its own body field, the plugin's query kept.
func TestWirePerModelOverride(t *testing.T) {
	be := &wireBackend{reply: func(string) string {
		return `{"choices":[{"message":{"role":"assistant","content":"pong"},"finish_reason":"stop"}]}`
	}}
	srv := httptest.NewServer(be)
	defer srv.Close()

	p := wiredPlugin(t, "ph-dialect", srv.URL,
		`{"endpoints":{"chat":"/chat-completions"},"query":{"api-version":"2026-01"}}`,
		`{"endpoints":{"chat":"/deployments/{model}/chat"},"body":{"set":{"model":"deployment-7"}}}`, nil)
	ctx := context.Background()
	if _, err := p.Models(ctx); err != nil {
		t.Fatal(err)
	}
	c, err := p.NewClient("gw-sonnet")
	if err != nil {
		t.Fatal(err)
	}
	if out, err := c.SendPrompt(ctx, "ping", nil, 64); err != nil || out != "pong" {
		t.Fatalf("SendPrompt = %q, %v", out, err)
	}
	seen := be.requests()
	if len(seen) != 1 || seen[0].path != "/v1/deployments/gw-sonnet/chat" || seen[0].query != "api-version=2026-01" {
		t.Fatalf("backend saw %+v", seen)
	}
	if seen[0].body["model"] != "deployment-7" {
		t.Fatalf("model = %v, want the model's own id for the backend", seen[0].body["model"])
	}
}

// The token count is its own endpoint: remapped on its own, with the chat
// endpoint left where the API puts it.
func TestWireCountTokensEndpoint(t *testing.T) {
	be := &wireBackend{reply: func(path string) string {
		if path == "/v1/tokens/gw-sonnet" {
			return `{"input_tokens":7}`
		}
		return ""
	}}
	srv := httptest.NewServer(be)
	defer srv.Close()

	p := wiredPlugin(t, "ph-dialect-anthropic", srv.URL, `{"endpoints":{"countTokens":"/tokens/{model}"}}`, "", nil)
	ctx := context.Background()
	if _, err := p.Models(ctx); err != nil {
		t.Fatal(err)
	}
	c, err := p.NewClient("gw-sonnet")
	if err != nil {
		t.Fatal(err)
	}
	counter, ok := client.AsTokenCounter(c)
	if !ok {
		t.Fatal("the anthropic dialect client lost its token counter")
	}
	n, err := counter.CountTokens(ctx, "ping", []models.Message{{Role: "user", Content: "ping"}})
	if err != nil || n != 7 {
		t.Fatalf("CountTokens = %d, %v (backend saw %+v)", n, err, be.requests())
	}
}

// The HTTP log names the URL that reached the backend, not the one the
// built-in client asked for: a wrong path is diagnosed from the log.
func TestWireIsWhatTheLogShows(t *testing.T) {
	be := &wireBackend{reply: func(string) string {
		return `{"choices":[{"message":{"role":"assistant","content":"pong"},"finish_reason":"stop"}]}`
	}}
	srv := httptest.NewServer(be)
	defer srv.Close()

	core, logs := observer.New(zapcore.InfoLevel)
	p := wiredPlugin(t, "ph-dialect", srv.URL, `{"endpoints":{"chat":"/chat-completions"}}`, "", zap.New(core))
	if _, err := p.Models(context.Background()); err != nil {
		t.Fatal(err)
	}
	c, err := p.NewClient("gw-sonnet")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.SendPrompt(context.Background(), "ping", nil, 64); err != nil {
		t.Fatal(err)
	}
	var urls []string
	for _, e := range logs.All() {
		if u, ok := e.ContextMap()["URL"].(string); ok {
			urls = append(urls, u)
		}
	}
	if len(urls) == 0 {
		t.Fatal("no HTTP request was logged")
	}
	for _, u := range urls {
		if !strings.HasSuffix(u, "/v1/chat-completions") {
			t.Fatalf("log shows %s, want the rewritten endpoint", u)
		}
	}
}

// Malformed rules never reach a request: in the handshake the plugin does
// not load, in a model the listing fails and names it.
func TestWireRejectsMalformedRules(t *testing.T) {
	t.Run("handshake", func(t *testing.T) {
		dir := t.TempDir()
		installFixture(t, dir, "ph-dialect")
		for name, content := range map[string]string{"backend-url": "http://127.0.0.1:1", "wire.json": `{"body":{"drop":["stream"]}}`} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		set := loadSet(t, dir, newMemStore())
		if _, ok := set.Get("PH_GATEWAY"); ok {
			t.Fatal("a plugin that drops the stream field was loaded")
		}
		// The plugin's own SDK refuses to serve such rules before the host
		// sees them (TestHostValidatesWire covers the host's own refusal),
		// so what the host reports is a plugin that did not start.
		if errs := set.Errors(); len(errs) != 1 {
			t.Fatalf("load errors = %v, want exactly one", errs)
		}
	})
	t.Run("model", func(t *testing.T) {
		p := wiredPlugin(t, "ph-dialect", "http://127.0.0.1:1", "", `{"endpoints":{"chat":"chat-completions"}}`, nil)
		if _, err := p.Models(context.Background()); err == nil || !strings.Contains(err.Error(), "gw-sonnet") {
			t.Fatalf("Models error = %v, want one naming the model", err)
		}
	})
}

// A backend that wants a correlation id of its own on every call and
// serves streaming at another endpoint: both come from the wire rules, the
// stream is read by the built-in client, and each call has its own id.
func TestWireCorrelationHeaderAndStreamEndpoint(t *testing.T) {
	be := &wireBackend{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/chat-stream" {
			raw, _ := io.ReadAll(r.Body)
			var body map[string]any
			_ = json.Unmarshal(raw, &body)
			be.mu.Lock()
			be.seen = append(be.seen, seenRequest{path: r.URL.Path, header: r.Header.Clone(), body: body})
			be.mu.Unlock()
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"po\"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"ng\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
			return
		}
		be.ServeHTTP(w, r)
	}))
	defer srv.Close()
	be.reply = func(path string) string {
		if path == "/v1/chat/completions" {
			return `{"choices":[{"message":{"role":"assistant","content":"pong"},"finish_reason":"stop"}]}`
		}
		return ""
	}

	p := wiredPlugin(t, "ph-dialect", srv.URL,
		`{"endpoints":{"chatStream":"/chat-stream"},"headers":{"x-acme-correlationID":"{uuid}","X-Route":"from-wire"}}`, "", nil)
	ctx := context.Background()
	if _, err := p.Models(ctx); err != nil {
		t.Fatal(err)
	}
	c, err := p.NewClient("gw-sonnet")
	if err != nil {
		t.Fatal(err)
	}
	if out, err := c.SendPrompt(ctx, "ping", nil, 64); err != nil || out != "pong" {
		t.Fatalf("SendPrompt = %q, %v (backend saw %+v)", out, err, be.requests())
	}
	chunks, err := c.(client.StreamingClient).SendPromptStream(ctx, "ping", nil, 64)
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for ch := range chunks {
		if ch.Error != nil {
			t.Fatalf("stream: %v", ch.Error)
		}
		text.WriteString(ch.Text)
	}
	if text.String() != "pong" {
		t.Fatalf("stream text = %q", text.String())
	}

	seen := be.requests()
	if len(seen) != 2 || seen[0].path != "/v1/chat/completions" || seen[1].path != "/v1/chat-stream" {
		t.Fatalf("backend saw %+v, want chat at the API's path and the stream at its own", seen)
	}
	first, second := seen[0].header.Get("X-Acme-Correlationid"), seen[1].header.Get("X-Acme-Correlationid")
	if len(first) != 36 || len(second) != 36 || first == second {
		t.Fatalf("correlation ids = %q and %q, want two different UUIDs", first, second)
	}
	// The model's own header wins over the wire header of the same name.
	if got := seen[0].header.Get("X-Route"); got != "anthropic" {
		t.Fatalf("X-Route = %q, want the model's header", got)
	}
}
