/*
 * ChatCLI - Tests for MCP entries written for other clients
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package mcp

import (
	"encoding/json"
	"reflect"
	"testing"
)

func parseEntry(t *testing.T, entry string) ServerConfig {
	t.Helper()
	p := mustParse(t, `{"mcpServers":{"s":`+entry+`}}`)
	if len(p.Issues) != 0 {
		t.Fatalf("issues = %v", p.Issues)
	}
	return p.Servers[0]
}

func TestEntryTransport(t *testing.T) {
	for entry, want := range map[string]TransportType{
		`{"command":"x"}`:                                  TransportStdio,
		`{"type":"local","command":["x","y"]}`:             TransportStdio,
		`{"url":"https://h/mcp"}`:                          TransportStreamableHTTP,
		`{"url":"https://h/sse"}`:                          TransportSSE,
		`{"type":"http","url":"https://h/sse"}`:            TransportStreamableHTTP,
		`{"type":"streamable-http","url":"https://h/mcp"}`: TransportStreamableHTTP,
		`{"type":"streamableHttp","url":"https://h/mcp"}`:  TransportStreamableHTTP,
		`{"type":"sse","url":"https://h/mcp"}`:             TransportSSE,
		`{"type":"remote","url":"https://h/mcp"}`:          TransportStreamableHTTP,
		`{"httpUrl":"https://h/mcp"}`:                      TransportStreamableHTTP,
		`{"serverUrl":"https://h/mcp"}`:                    TransportStreamableHTTP,
		`{"transport":"sse","type":"http","url":"u"}`:      TransportSSE,
	} {
		s := parseEntry(t, entry)
		if s.Transport != want {
			t.Errorf("%s: transport = %q, want %q", entry, s.Transport, want)
		}
		if want != TransportStdio && s.URL == "" {
			t.Errorf("%s: url lost", entry)
		}
		if len(s.Extensions) != 0 {
			t.Errorf("%s: leftovers %v", entry, s.Extensions)
		}
	}
}

func TestEntryFields(t *testing.T) {
	s := parseEntry(t, `{"command":["npx","-y"],"args":["pkg",8080],"environment":{"PORT":8080,"ON":true,"N":null,"S":"x"},
		"excludeTools":["b"],"includeTools":["a","b"],"timeout":{"startup":1500,"execution":30000}}`)
	if s.Command != "npx" || !reflect.DeepEqual(s.Args, []string{"-y", "pkg", "8080"}) {
		t.Errorf("command = %q %v", s.Command, s.Args)
	}
	if !reflect.DeepEqual(s.Env, map[string]string{"PORT": "8080", "ON": "true", "S": "x"}) {
		t.Errorf("env = %v", s.Env)
	}
	if !s.IsToolVisible("a") || s.IsToolVisible("b") {
		t.Errorf("filters = %v / %v", s.EnabledTools, s.DisabledTools)
	}
	if s.Timeout != 30 || s.InitTimeout != 2 {
		t.Errorf("timeouts = %d, %d", s.Timeout, s.InitTimeout)
	}
	if s := parseEntry(t, `{"command":"x","includeTools":["a"],"excludeTools":["a"]}`); s.IsToolVisible("a") || s.IsToolVisible("z") {
		t.Error("an allowlist emptied by exclusions exposes tools")
	}
	if s := parseEntry(t, `{"command":"x","tools":["*"],"excludeTools":["a"]}`); s.IsToolVisible("a") || !s.IsToolVisible("z") {
		t.Error("exclusion lost to the wildcard")
	}
}

func TestEntryEnabledAndTimeoutByForm(t *testing.T) {
	for entry, want := range map[string]bool{
		`{"command":"x"}`:                                  true,
		`{"command":"x","disabled":true}`:                  false,
		`{"command":"x","disabled":false}`:                 true,
		`{"command":"x","enabled":false}`:                  false,
		`{"command":"x","enabled":true,"disabled":true}`:   false,
		`{"command":"x","enabled":false,"disabled":false}`: false,
	} {
		if got := parseEntry(t, entry).Enabled; got != want {
			t.Errorf("%s: enabled = %v", entry, got)
		}
	}
	if s := parseEntry(t, `{"command":"x","timeout":60000}`); s.Timeout != 60 {
		t.Errorf("milliseconds read as %d s", s.Timeout)
	}
	if s := parseEntry(t, `{"command":"x","timeout":90}`); s.Timeout != 90 {
		t.Errorf("seconds read as %d s", s.Timeout)
	}
	// The original list form keeps its meaning.
	s := mustParse(t, `{"mcpServers":[{"name":"s","transport":"stdio","command":"x","timeout":1800}]}`).Servers[0]
	if s.Enabled || s.Timeout != 1800 {
		t.Errorf("list entry = %+v", s)
	}
}

func TestEntryOAuthSpellings(t *testing.T) {
	want := OAuthConfig{ClientID: "id", ClientSecret: "sec", Scopes: []string{"a", "b"}}
	for name, entry := range map[string]string{
		"claude code": `{"type":"http","url":"u","oauth":{"clientId":"id","clientSecret":"sec","scopes":"a b"}}`,
		"gemini":      `{"httpUrl":"u","oauth":{"enabled":true,"clientId":"id","clientSecret":"sec","scopes":["a","b"]}}`,
		"opencode":    `{"type":"remote","url":"u","oauth":{"client_id":"id","client_secret":"sec","scope":"a b"}}`,
		"cursor":      `{"url":"u","auth":{"CLIENT_ID":"id","CLIENT_SECRET":"sec","scopes":["a","b"]}}`,
		"devin":       `{"transport":"http","url":"u","oauthClientId":"id","oauthClientSecret":"sec","oauthScopes":["a","b"]}`,
	} {
		s := parseEntry(t, entry)
		if s.OAuth == nil || !reflect.DeepEqual(*s.OAuth, want) {
			t.Errorf("%s: oauth = %+v", name, s.OAuth)
		}
		if s.Auth != nil || len(s.Extensions) != 0 {
			t.Errorf("%s: auth = %+v, leftovers = %v", name, s.Auth, s.Extensions)
		}
	}
	full := parseEntry(t, `{"url":"u","oauth":{"callbackPort":8080,"redirectUri":"r","authServerMetadataUrl":"m","issuer":"i","authorizationUrl":"z","tokenUrl":"t","resource":""}}`).OAuth
	if full.CallbackPort != 8080 || full.RedirectURI != "r" || full.AuthServerMetadataURL != "m" || full.Issuer != "i" ||
		full.AuthorizationURL != "z" || full.TokenURL != "t" || full.Resource == nil || *full.Resource != "" {
		t.Errorf("oauth = %+v", full)
	}
	for _, entry := range []string{`{"url":"u","oauth":false}`, `{"url":"u","oauth":{"enabled":true}}`, `{"url":"u","auth":"oauth"}`, `{"url":"u"}`} {
		if s := parseEntry(t, entry); s.OAuth != nil || s.Auth != nil {
			t.Errorf("%s: oauth = %+v, auth = %+v", entry, s.OAuth, s.Auth)
		}
	}
	if s := parseEntry(t, `{"url":"u","auth":{"type":"bearer","token":"t"}}`); s.Auth == nil || s.Auth.Token != "t" {
		t.Errorf("typed auth = %+v", s.Auth)
	}
	for _, entry := range []string{`{"url":"u","oauthClientId":7}`, `{"url":"u","oauth":[1]}`, `{"url":"u","oauthScopes":[{}]}`, `{"url":"u","oauth":{"callbackPort":"x"}}`, `{"url":"u","oauthResource":1}`} {
		if p := mustParse(t, `{"mcpServers":{"s":`+entry+`}}`); len(p.Issues) != 1 {
			t.Errorf("%s was accepted: %+v", entry, p.Servers)
		}
	}
}

// TestOAuthSurvivesRoundTrip guards the difference between an empty resource
// and none, which Reload and `mcp add` depend on.
func TestOAuthSurvivesRoundTrip(t *testing.T) {
	s := parseEntry(t, `{"url":"u","oauthClientId":"id","oauthResource":""}`)
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var back ServerConfig
	if err := json.Unmarshal(data, &back); err != nil || !reflect.DeepEqual(s, back) {
		t.Errorf("%s -> %+v, %v", data, back, err)
	}
	if plain := parseEntry(t, `{"url":"u","oauthClientId":"id"}`); serverConfigsEqual(s, plain) {
		t.Error("removing oauthResource goes unnoticed on reload")
	}
}
