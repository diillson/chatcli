/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diillson/chatcli/cli/mcp"
	"github.com/diillson/chatcli/i18n"
)

// mcpConfigFile is the strict shape of a file written by `mcp add`.
type mcpConfigFile struct {
	Servers []mcp.ServerConfig `json:"mcpServers"`
}

// withTempMCPHome points the config path at a temp HOME so tests never touch
// the real ~/.chatcli/mcp_servers.json.
func withTempMCPHome(t *testing.T) string {
	t.Helper()
	i18n.Init()
	home := t.TempDir()
	t.Setenv("HOME", home)
	return filepath.Join(home, ".chatcli", "mcp_servers.json")
}

func TestMCPConfig_AddListGetRemove(t *testing.T) {
	path := withTempMCPHome(t)

	// stdio add with env and command line after --.
	err := RunMCPConfig([]string{"add", "fs", "--env", "TOKEN=abc", "--",
		"npx", "-y", "@modelcontextprotocol/server-filesystem", "/tmp"})
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("config not written: %v", err)
	}
	var file mcpConfigFile
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatalf("config not valid JSON: %v", err)
	}
	if len(file.Servers) != 1 || file.Servers[0].Name != "fs" {
		t.Fatalf("unexpected servers: %+v", file.Servers)
	}
	s := file.Servers[0]
	if s.Command != "npx" || len(s.Args) != 3 || s.Env["TOKEN"] != "abc" || !s.Enabled {
		t.Fatalf("stdio fields wrong: %+v", s)
	}

	// sse add with header.
	if err := RunMCPConfig([]string{"add", "--transport", "sse", "linear",
		"https://mcp.linear.app/sse", "--header", "Authorization: Bearer x"}); err != nil {
		t.Fatalf("sse add: %v", err)
	}

	// Re-adding the same name replaces, not duplicates.
	if err := RunMCPConfig([]string{"add", "fs", "--", "npx", "-y", "other-server"}); err != nil {
		t.Fatalf("re-add: %v", err)
	}
	data, _ = os.ReadFile(path)
	_ = json.Unmarshal(data, &file)
	if len(file.Servers) != 2 {
		t.Fatalf("re-add must replace, got %d servers", len(file.Servers))
	}

	// list and get run without error; remove deletes.
	if err := RunMCPConfig([]string{"list"}); err != nil {
		t.Fatalf("list: %v", err)
	}
	if err := RunMCPConfig([]string{"get", "linear"}); err != nil {
		t.Fatalf("get: %v", err)
	}
	if err := RunMCPConfig([]string{"remove", "fs"}); err != nil {
		t.Fatalf("remove: %v", err)
	}
	data, _ = os.ReadFile(path)
	_ = json.Unmarshal(data, &file)
	if len(file.Servers) != 1 || file.Servers[0].Name != "linear" {
		t.Fatalf("remove failed: %+v", file.Servers)
	}
	if err := RunMCPConfig([]string{"remove", "ghost"}); err == nil {
		t.Fatal("removing a missing server must error")
	}
}

// TestMCPConfig_TypedAuth pins the secure-remote story: typed auth lands in
// the config with the ${VAR} reference intact (expansion happens per request
// in the transport), and conflicting auth flags are rejected.
func TestMCPConfig_TypedAuth(t *testing.T) {
	path := withTempMCPHome(t)
	if err := RunMCPConfig([]string{"add", "--transport", "http", "secure",
		"https://mcp.example.com/mcp", "--bearer", "${MCP_TOKEN}"}); err != nil {
		t.Fatalf("bearer add: %v", err)
	}
	data, _ := os.ReadFile(path)
	var file mcpConfigFile
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	s := file.Servers[0]
	if s.Auth == nil || s.Auth.Type != "bearer" || s.Auth.Token != "${MCP_TOKEN}" {
		t.Fatalf("bearer auth must persist with the env reference intact: %+v", s.Auth)
	}

	if err := RunMCPConfig([]string{"add", "--transport", "sse", "basic-srv",
		"https://mcp.example.com/sse", "--basic", "user:${PASS}"}); err != nil {
		t.Fatalf("basic add: %v", err)
	}
	if err := RunMCPConfig([]string{"add", "--transport", "sse", "hdr-srv",
		"https://mcp.example.com/sse", "--auth-header", "X-API-Key: ${KEY}"}); err != nil {
		t.Fatalf("auth-header add: %v", err)
	}

	// Conflicting auth flags and malformed basic are rejected.
	if err := RunMCPConfig([]string{"add", "--transport", "sse", "x",
		"https://e.com/sse", "--bearer", "t", "--basic", "u:p"}); err == nil {
		t.Error("conflicting auth flags must error")
	}
	if err := RunMCPConfig([]string{"add", "--transport", "sse", "x",
		"https://e.com/sse", "--basic", "nopass"}); err == nil {
		t.Error("malformed basic must error")
	}
}

func TestMCPConfig_AddValidation(t *testing.T) {
	withTempMCPHome(t)
	cases := [][]string{
		{"add"},      // no name
		{"add", "x"}, // stdio without command
		{"add", "x", "--env", "notkv", "--", "cmd"}, // bad env
		{"add", "--transport", "sse", "x"},          // sse without url
		{"add", "--transport", "weird", "x", "--", "cmd"},
		{"nonsense"},
	}
	for _, c := range cases {
		if err := RunMCPConfig(c); err == nil {
			t.Errorf("expected error for %v", c)
		}
	}
}

func TestMCPConfig_PreservesUnknownKeysAndDisabled(t *testing.T) {
	path := withTempMCPHome(t)
	seed := `{"mcpServers":[{"name":"keep","transport":"stdio","command":"x","enabled":true,"customExtension":{"a":1}}]}`
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RunMCPConfig([]string{"add", "new", "--disabled", "--", "cmd"}); err != nil {
		t.Fatalf("add: %v", err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "customExtension") {
		t.Fatalf("unknown keys must survive a rewrite: %s", data)
	}
	var file mcpConfigFile
	_ = json.Unmarshal(data, &file)
	for _, s := range file.Servers {
		if s.Name == "new" && s.Enabled {
			t.Fatal("--disabled must persist enabled=false")
		}
	}
}

func TestMCPConfig_AddWithOAuthClient(t *testing.T) {
	path := withTempMCPHome(t)
	if err := RunMCPConfig([]string{"add", "--transport", "http", "corp", "https://mcp.example.com/mcp",
		"--client-id", "client-1", "--client-secret", "${SECRET}", "--oauth-scope", "a", "--oauth-scope", "b",
		"--oauth-resource", "", "--callback-port", "9000"}); err != nil {
		t.Fatal(err)
	}
	if err := RunMCPConfig([]string{"add", "--transport", "http", "plain", "https://mcp.example.com/mcp"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	var file mcpConfigFile
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	o := file.Servers[0].OAuth
	if o == nil || o.ClientID != "client-1" || o.ClientSecret != "${SECRET}" || len(o.Scopes) != 2 ||
		o.CallbackPort != 9000 || o.Resource == nil || *o.Resource != "" {
		t.Errorf("oauth = %+v", o)
	}
	if file.Servers[1].OAuth != nil {
		t.Errorf("oauth without flags = %+v", file.Servers[1].OAuth)
	}
}

func TestMCPConfig_AddJSON(t *testing.T) {
	path := withTempMCPHome(t)
	seed := "{\n  // mine\n  \"mcpServers\": {\n    \"a\": {\"command\": \"x\"}\n    // \"off\": {}\n  }\n}\n"
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"add-json", "b", `{"type":"http","url":"https://mcp.example.com/mcp","oauth":{"clientId":"client-1"}} // note`},
		{"add-json", `{"mcpServers":{"c":{"command":"y"},"d":{"command":"z"}}}`},
		{"remove", "c"},
		{"list"},
		{"get", "b"},
	} {
		if err := RunMCPConfig(args); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	data, _ := os.ReadFile(path)
	parsed, err := mcp.ParseConfig(data)
	if err != nil || len(parsed.Servers) != 3 {
		t.Fatalf("servers = %+v, %v\n%s", parsed, err, data)
	}
	if !strings.Contains(string(data), "// mine") || !strings.Contains(string(data), `// "off"`) {
		t.Errorf("comments lost:\n%s", data)
	}
	for _, args := range [][]string{
		{"add-json"}, {"add-json", "x", "{"}, {"add-json", "x", "{}"}, {"add-json", "{}"},
		{"add-json", "x", `{"command":"x","args":"oops"}`}, {"add-json", "a", "b", "c"}, {"remove", "nope"},
	} {
		if err := RunMCPConfig(args); err == nil {
			t.Errorf("%v was accepted", args)
		}
	}
}

func TestMCPConfig_BrokenFileIsNotOverwritten(t *testing.T) {
	path := withTempMCPHome(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	const broken = `{"mcpServers": {"a" }`
	if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "b", "--", "x"}, {"remove", "a"}, {"list"}, {"get", "a"}} {
		if err := RunMCPConfig(args); err == nil {
			t.Errorf("%v succeeded on a broken file", args)
		}
	}
	if data, _ := os.ReadFile(path); string(data) != broken {
		t.Errorf("file changed: %s", data)
	}
}
