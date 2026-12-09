/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package providerproto

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func wireFromJSON(t *testing.T, raw string) *Wire {
	t.Helper()
	var w Wire
	if err := json.Unmarshal([]byte(raw), &w); err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return &w
}

func TestWireValidate(t *testing.T) {
	valid := []string{
		`{}`,
		`{"endpoints":{"chat":"/chat-completions"}}`,
		`{"endpoints":{"chat":"/deployments/{model}/chat/completions","countTokens":""}}`,
		`{"endpoints":{"chat":"https://other.example/v2/{model}/chat"}}`,
		`{"query":{"api-version":"2026-01","deployment":"{model}"}}`,
		`{"body":{"drop":["stream_options","messages.*.content.*.cache_control"]}}`,
		`{"body":{"rename":{"max_tokens":"max_completion_tokens","generationConfig.maxOutputTokens":"maxTokens"}}}`,
		`{"body":{"set":{"provider":"acme","metadata.tenant":{"id":7},"flag":null,"$schema":1}}}`,
		`{"body":{"drop":["options.stream"],"set":{"options.stream":true}}}`,
		`{"endpoints":{"chat":"/chat-completions","chatStream":"https://stream.example/v1/chat"}}`,
		`{"headers":{"x-acme-correlationID":"{uuid}","X-Route":"{model}","X-Trace":"req-{uuid}-{model}","X-Fixed":"a b"}}`,
	}
	for _, raw := range valid {
		if err := wireFromJSON(t, raw).Validate(); err != nil {
			t.Errorf("%s: unexpected error: %v", raw, err)
		}
	}
	if err := (*Wire)(nil).Validate(); err != nil {
		t.Errorf("nil wire: %v", err)
	}

	invalid := []struct{ raw, want string }{
		{`{"endpoints":{"models":"/m"}}`, "unknown endpoint"},
		{`{"endpoints":{"chat":"chat-completions"}}`, "neither a path"},
		{`{"endpoints":{"chat":"ftp://host/chat"}}`, "neither a path"},
		{`{"endpoints":{"chat":"/chat?x=1"}}`, "wire.query"},
		{`{"endpoints":{"chat":"/chat completions"}}`, "spaces"},
		{`{"endpoints":{"chat":"/deployments/{deployment}/chat"}}`, "placeholder"},
		{`{"query":{"":"x"}}`, "query parameter name"},
		{`{"query":{"id":"{uuid}"}}`, "placeholder"},
		{`{"headers":{"":"x"}}`, "not an HTTP header name"},
		{`{"headers":{"X Bad":"x"}}`, "not an HTTP header name"},
		{`{"headers":{"X-Id":"{guid}"}}`, "placeholder"},
		{`{"headers":{"X-Id":"a\nb"}}`, "control characters"},
		{`{"headers":{"Authorization":"Bearer x"}}`, "auth/token"},
		{`{"headers":{"x-api-key":"k"}}`, "auth/token"},
		{`{"headers":{"Content-Type":"text/plain"}}`, "set by the host"},
		{`{"query":{"v":"{region}"}}`, "placeholder"},
		{`{"body":{"drop":["stream"]}}`, "built-in client"},
		{`{"body":{"set":{"stream":false}}}`, "built-in client"},
		{`{"body":{"rename":{"stream":"streaming"}}}`, "built-in client"},
		{`{"body":{"rename":{"streaming":"stream"}}}`, "built-in client"},
		{`{"body":{"drop":["messages.*"]}}`, "must end in a field name"},
		{`{"body":{"drop":["a..b"]}}`, "not a field name"},
		{`{"body":{"drop":["a b"]}}`, "not a field name"},
		{`{"body":{"set":{"messages.*.role":"user"}}}`, `"*" is not allowed`},
		{`{"body":{"rename":{"max_tokens":"limits.max"}}}`, "single field name"},
		{`{"body":{"rename":{"max_tokens":"max_tokens"}}}`, "the same"},
	}
	for _, tc := range invalid {
		err := wireFromJSON(t, tc.raw).Validate()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error = %v, want one containing %q", tc.raw, err, tc.want)
		}
	}
}

func TestWireValidateLimits(t *testing.T) {
	deep := strings.TrimSuffix(strings.Repeat("a.", MaxWireBodyDepth+1), ".")
	if err := (&Wire{Body: &WireBody{Drop: []string{deep}}}).Validate(); err == nil {
		t.Error("a path deeper than the limit was accepted")
	}
	var many []string
	for i := 0; i <= MaxWireBodyRules; i++ {
		many = append(many, fmt.Sprintf("f%d", i))
	}
	if err := (&Wire{Body: &WireBody{Drop: many}}).Validate(); err == nil {
		t.Error("more body rules than the limit were accepted")
	}
	big := json.RawMessage(`"` + strings.Repeat("x", MaxWireSetValueSize) + `"`)
	if err := (&Wire{Body: &WireBody{Set: map[string]json.RawMessage{"f": big}}}).Validate(); err == nil {
		t.Error("a set value larger than the limit was accepted")
	}
	if err := (&Wire{Body: &WireBody{Set: map[string]json.RawMessage{"f": json.RawMessage(`{`)}}}).Validate(); err == nil {
		t.Error("a set value that is not JSON was accepted")
	}
	query := map[string]string{}
	for i := 0; i <= MaxWireQueryParams; i++ {
		query[fmt.Sprintf("p%d", i)] = "v"
	}
	if err := (&Wire{Query: query}).Validate(); err == nil {
		t.Error("more query parameters than the limit were accepted")
	}
	headers := map[string]string{}
	for i := 0; i <= MaxWireHeaders; i++ {
		headers[fmt.Sprintf("X-H%d", i)] = "v"
	}
	if err := (&Wire{Headers: headers}).Validate(); err == nil {
		t.Error("more headers than the limit were accepted")
	}
}

func TestMergeWire(t *testing.T) {
	base := wireFromJSON(t, `{
		"endpoints":{"chat":"/chat-completions","countTokens":"/tokens"},
		"query":{"api-version":"1","tenant":"a"},
		"headers":{"X-Id":"{uuid}","X-Team":"a"},
		"body":{"drop":["stream_options"],"rename":{"max_tokens":"max_completion_tokens"},"set":{"provider":"acme"}}}`)
	over := wireFromJSON(t, `{
		"endpoints":{"chat":""},
		"query":{"api-version":"2"},
		"headers":{"X-Team":"b"},
		"body":{"drop":["stream_options","user"],"rename":{"max_tokens":"limit"},"set":{"model":"dep-7"}}}`)
	baseBefore, _ := json.Marshal(base)

	got := MergeWire(base, over)
	want := wireFromJSON(t, `{
		"endpoints":{"chat":"","countTokens":"/tokens"},
		"query":{"api-version":"2","tenant":"a"},
		"headers":{"X-Id":"{uuid}","X-Team":"b"},
		"body":{"drop":["stream_options","user"],"rename":{"max_tokens":"limit"},"set":{"provider":"acme","model":"dep-7"}}}`)
	if !reflect.DeepEqual(got, want) {
		g, _ := json.Marshal(got)
		w, _ := json.Marshal(want)
		t.Fatalf("merged = %s\nwant     %s", g, w)
	}
	if after, _ := json.Marshal(base); string(after) != string(baseBefore) {
		t.Fatalf("the plugin-level wire was modified: %s", after)
	}
	if MergeWire(nil, nil) != nil || MergeWire(&Wire{}, &Wire{Body: &WireBody{}}) != nil {
		t.Fatal("merging nothing must give no wire")
	}
	if got := MergeWire(nil, over); !reflect.DeepEqual(got.Query, over.Query) {
		t.Fatalf("model-only wire = %+v", got)
	}
}

func TestResolveEndpoint(t *testing.T) {
	azure := wireFromJSON(t, `{"endpoints":{"chat":"/deployments/{model}/chat/completions"},"query":{"api-version":"2026-01"}}`)
	cases := []struct {
		name          string
		base          string
		api           DialectAPI
		w             *Wire
		ep            Endpoint
		model         string
		want          string
		wantRequested bool
	}{
		{"default path", "https://gw.example/v1/", DialectOpenAIChat, nil, EndpointChat, "m", "https://gw.example/v1/chat/completions", true},
		{"hyphenated path", "https://gw.example/v1", DialectOpenAIChat, wireFromJSON(t, `{"endpoints":{"chat":"/chat-completions"}}`), EndpointChat, "m", "https://gw.example/v1/chat-completions", true},
		{"model in path and query", "https://gw.example/openai", DialectOpenAIChat, azure, EndpointChat, "gpt 6/x", "https://gw.example/openai/deployments/gpt%206%2Fx/chat/completions?api-version=2026-01", true},
		{"absolute url", "https://gw.example/v1", DialectOpenAIResponses, wireFromJSON(t, `{"endpoints":{"chat":"https://other.example/r"}}`), EndpointChat, "m", "https://other.example/r", true},
		{"gemini default", "https://gw.example/v1beta", DialectGemini, nil, EndpointChat, "gemini-pro", "https://gw.example/v1beta/models/gemini-pro:generateContent", true},
		{"gemini count tokens", "https://gw.example/v1beta", DialectGemini, wireFromJSON(t, `{"endpoints":{"countTokens":"/count/{model}"}}`), EndpointCountTokens, "gemini-pro", "https://gw.example/v1beta/count/gemini-pro", true},
		{"anthropic count tokens default", "https://gw.example/v1", DialectAnthropicMessages, nil, EndpointCountTokens, "m", "https://gw.example/v1/messages/count_tokens", true},
		{"empty override is the default", "https://gw.example/v1", DialectAnthropicMessages, wireFromJSON(t, `{"endpoints":{"chat":""}}`), EndpointChat, "m", "https://gw.example/v1/messages", true},
		{"never requested", "https://gw.example/v1", DialectOpenAIChat, nil, EndpointCountTokens, "m", "", false},
		{"stream follows chat", "https://gw.example/v1", DialectOpenAIChat, wireFromJSON(t, `{"endpoints":{"chat":"/chat-completions"}}`), EndpointChatStream, "m", "https://gw.example/v1/chat-completions", true},
		{"stream on its own host", "https://gw.example/v1", DialectAnthropicMessages, wireFromJSON(t, `{"endpoints":{"chat":"/msg","chatStream":"https://stream.example/msg"}}`), EndpointChatStream, "m", "https://stream.example/msg", true},
		{"gemini never streams", "https://gw.example/v1", DialectGemini, nil, EndpointChatStream, "m", "", false},
	}
	for _, tc := range cases {
		got, ok, err := ResolveEndpoint(tc.base, tc.api, tc.w, tc.ep, tc.model)
		if err != nil || ok != tc.wantRequested || got != tc.want {
			t.Errorf("%s: ResolveEndpoint = %q, %v, %v; want %q, %v", tc.name, got, ok, err, tc.want, tc.wantRequested)
		}
	}
}

// Every dialect API a host can drive has a chat endpoint; a new API added
// without one would be unreachable.
func TestEveryDialectHasAChatEndpoint(t *testing.T) {
	for _, api := range []DialectAPI{DialectOpenAIChat, DialectOpenAIResponses, DialectAnthropicMessages, DialectGemini} {
		if p, ok := DefaultEndpointPath(api, EndpointChat); !ok || !strings.HasPrefix(p, "/") {
			t.Errorf("%s: chat endpoint = %q, %v", api, p, ok)
		}
	}
}
