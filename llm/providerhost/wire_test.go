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
	"strings"
	"testing"

	"github.com/diillson/chatcli/pkg/providerproto"
)

func compileTestBody(t *testing.T, raw string) *bodyRules {
	t.Helper()
	var b providerproto.WireBody
	if err := json.Unmarshal([]byte(raw), &b); err != nil {
		t.Fatal(err)
	}
	if err := (&providerproto.Wire{Body: &b}).Validate(); err != nil {
		t.Fatal(err)
	}
	r, err := compileBody(&b)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestBodyRules(t *testing.T) {
	cases := []struct{ name, rules, in, want string }{
		{"drop top level", `{"drop":["stream_options","absent"]}`,
			`{"model":"m","stream_options":{"include_usage":true}}`,
			`{"model":"m"}`},
		{"drop through arrays and objects", `{"drop":["messages.*.content.*.cache_control","tools.*.cache_control"]}`,
			`{"messages":[{"role":"user","content":[{"type":"text","text":"a","cache_control":{"type":"ephemeral"}}]},{"role":"assistant","content":"plain"}],"tools":[{"name":"t","cache_control":{"type":"ephemeral"}}]}`,
			`{"messages":[{"content":[{"text":"a","type":"text"}],"role":"user"},{"content":"plain","role":"assistant"}],"tools":[{"name":"t"}]}`},
		{"wildcard over object values", `{"drop":["limits.*.burst"]}`,
			`{"limits":{"a":{"burst":1,"rate":2},"b":{"burst":3}}}`,
			`{"limits":{"a":{"rate":2},"b":{}}}`},
		{"rename keeps the value", `{"rename":{"max_tokens":"max_completion_tokens","generationConfig.maxOutputTokens":"maxTokens"}}`,
			`{"max_tokens":64,"generationConfig":{"maxOutputTokens":128,"temperature":0.5}}`,
			`{"generationConfig":{"maxTokens":128,"temperature":0.5},"max_completion_tokens":64}`},
		{"set creates and replaces", `{"set":{"provider":"acme","metadata.tenant.id":7,"model":"dep-7","flags":[1,2]}}`,
			`{"model":"m","metadata":"was-a-string"}`,
			`{"flags":[1,2],"metadata":{"tenant":{"id":7}},"model":"dep-7","provider":"acme"}`},
		{"parent is set before its child", `{"set":{"a.b":1,"a":{"c":2}}}`,
			`{}`,
			`{"a":{"b":1,"c":2}}`},
		{"drop then rename then set", `{"drop":["user"],"rename":{"n":"user"},"set":{"n":3}}`,
			`{"user":"old","n":1}`,
			`{"n":3,"user":1}`},
		{"numbers and markup survive", `{"set":{"x":true}}`,
			`{"big":12345678901234567890,"price":0.10,"text":"<a href=\"x\">&</a>"}`,
			`{"big":12345678901234567890,"price":0.10,"text":"<a href=\"x\">&</a>","x":true}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := compileTestBody(t, tc.rules)
			got := string(r.apply([]byte(tc.in)))
			if got != tc.want {
				t.Fatalf("got  %s\nwant %s", got, tc.want)
			}
			// Rules hold no state between requests.
			if again := string(r.apply([]byte(tc.in))); again != got {
				t.Fatalf("second run differs: %s", again)
			}
		})
	}
}

func TestBodyRulesLeaveOtherBodiesAlone(t *testing.T) {
	r := compileTestBody(t, `{"set":{"provider":"acme"}}`)
	for _, in := range []string{``, `not json`, `[1,2]`, `"text"`, `{"a":1} {"b":2}`, `{"a":`} {
		if got := string(r.apply([]byte(in))); got != in {
			t.Errorf("%q became %q", in, got)
		}
	}
}

func testProfile(t *testing.T, api providerproto.DialectAPI, base, wire, modelWire, model string) *wireProfile {
	t.Helper()
	d := &providerproto.Dialect{API: api, BaseURL: base}
	if wire != "" {
		d.Wire = &providerproto.Wire{}
		if err := json.Unmarshal([]byte(wire), d.Wire); err != nil {
			t.Fatal(err)
		}
	}
	var m providerproto.Model
	if modelWire != "" {
		m.Wire = &providerproto.Wire{}
		if err := json.Unmarshal([]byte(modelWire), m.Wire); err != nil {
			t.Fatal(err)
		}
	}
	p, err := compileWire(d, api, m, model)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func newRequest(t *testing.T, method, target, body string) *http.Request {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, target, r)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func TestCompileWireWithoutRulesIsNoProfile(t *testing.T) {
	if p := testProfile(t, providerproto.DialectOpenAIChat, "https://gw.example/v1", "", "", "m"); p != nil {
		t.Fatalf("profile = %+v, want none", p)
	}
	if p := testProfile(t, providerproto.DialectOpenAIChat, "https://gw.example/v1", `{"endpoints":{"chat":""}}`, `{"body":{}}`, "m"); p != nil && (len(p.routes) != 0 || p.body != nil) {
		t.Fatalf("profile = %+v, want nothing to rewrite", p)
	}
}

func TestWireRewrite(t *testing.T) {
	const base = "https://gw.example/v1"
	p := testProfile(t, providerproto.DialectGemini, base,
		`{"endpoints":{"chat":"/generate/{model}","countTokens":"https://count.example/{model}"},"query":{"api-version":"2","model":"{model}"},"body":{"set":{"tenant":"a"}}}`, "", "Gemini-Pro")

	// The built-in client requests the API's own path; case is the
	// client's business (some lower-case the model id).
	req := newRequest(t, http.MethodPost, base+"/models/gemini-pro:generateContent?alt=sse&api-version=1", `{"contents":[]}`)
	out, err := p.rewrite(req)
	if err != nil {
		t.Fatal(err)
	}
	if got := out.URL.String(); got != "https://gw.example/v1/generate/Gemini-Pro?alt=sse&api-version=2&model=Gemini-Pro" {
		t.Fatalf("chat URL = %s", got)
	}
	if req.URL.Path != "/v1/models/gemini-pro:generateContent" {
		t.Fatalf("the caller's request was modified: %s", req.URL)
	}
	body, _ := io.ReadAll(out.Body)
	if string(body) != `{"contents":[],"tenant":"a"}` || out.ContentLength != int64(len(body)) {
		t.Fatalf("body = %s (length %d)", body, out.ContentLength)
	}
	replay, err := out.GetBody()
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := io.ReadAll(replay); string(again) != string(body) {
		t.Fatalf("replay body = %s", again)
	}

	out, err = p.rewrite(newRequest(t, http.MethodPost, base+"/models/Gemini-Pro:countTokens", `{}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := out.URL.String(); got != "https://count.example/Gemini-Pro?api-version=2&model=Gemini-Pro" || out.Host != "" {
		t.Fatalf("countTokens URL = %s (Host %q)", got, out.Host)
	}

	// An endpoint without an override keeps its path and gets the query.
	out, err = p.rewrite(newRequest(t, http.MethodGet, base+"/cachedContents/abc", ""))
	if err != nil {
		t.Fatal(err)
	}
	if got := out.URL.String(); got != base+"/cachedContents/abc?api-version=2&model=Gemini-Pro" {
		t.Fatalf("other URL = %s", got)
	}
}

// A redirect to another origin goes through the same transport; it is not
// the plugin's backend and keeps its URL and body.
func TestWireLeavesOtherOriginsAlone(t *testing.T) {
	p := testProfile(t, providerproto.DialectOpenAIChat, "https://gw.example/v1",
		`{"endpoints":{"chat":"/chat-completions"},"query":{"k":"v"},"body":{"set":{"tenant":"a"}}}`, "", "m")
	for _, target := range []string{
		"https://elsewhere.example/v1/chat/completions",
		"http://gw.example/v1/chat/completions",
		"https://gw.example/v10/chat/completions",
		"https://gw.example/other",
	} {
		req := newRequest(t, http.MethodPost, target, `{"a":1}`)
		out, err := p.rewrite(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(out.Body)
		if out.URL.String() != target || string(body) != `{"a":1}` {
			t.Errorf("%s was rewritten to %s with body %s", target, out.URL, body)
		}
	}
}

// The host validates what a plugin not built on the Go SDK may send.
func TestHostValidatesWire(t *testing.T) {
	info := providerproto.InitializeResult{
		ProtocolVersion: providerproto.ProtocolVersion,
		Provider:        providerproto.ProviderInfo{Name: "PH_RAW", DisplayName: map[string]string{"en": "Raw"}},
		Mode:            providerproto.ModeDialect,
		Dialect: &providerproto.Dialect{API: providerproto.DialectOpenAIChat, BaseURL: "https://gw.example/v1",
			Wire: &providerproto.Wire{Endpoints: map[providerproto.Endpoint]string{"chat": "/chat-completions"}}},
	}
	if err := validateInfo(info); err != nil {
		t.Fatalf("valid wire refused: %v", err)
	}
	info.Dialect.Wire.Body = &providerproto.WireBody{Drop: []string{"stream"}}
	if err := validateInfo(info); err == nil || !strings.Contains(err.Error(), "PH_RAW") || !strings.Contains(err.Error(), "stream") {
		t.Fatalf("validateInfo = %v, want an error naming the provider and the field", err)
	}
	bad := []providerproto.Model{{ID: "ok"}, {ID: "broken", Wire: &providerproto.Wire{Query: map[string]string{"": "x"}}}}
	if err := validateModels(bad); err == nil || !strings.Contains(err.Error(), "broken") {
		t.Fatalf("validateModels = %v, want an error naming the model", err)
	}
	if _, err := compileWire(info.Dialect, providerproto.DialectOpenAIChat, providerproto.Model{}, "m"); err == nil {
		t.Fatal("compileWire accepted rules that Validate refuses")
	}
}
