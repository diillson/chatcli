/*
 * ChatCLI - Tests for reading and editing the MCP config document
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.uber.org/zap"
)

func mustParse(t *testing.T, doc string) *ParsedConfig {
	t.Helper()
	parsed, err := ParseConfig([]byte(doc))
	if err != nil {
		t.Fatalf("ParseConfig: %v\n%s", err, doc)
	}
	return parsed
}

func serverNames(p *ParsedConfig) []string {
	names := []string{}
	for _, s := range p.Servers {
		names = append(names, s.Name)
	}
	return names
}

func TestParseConfigContainers(t *testing.T) {
	for name, doc := range map[string]string{
		"list":            `{"mcpServers":[{"name":"a","command":"x","transport":"stdio","enabled":true}]}`,
		"object":          `{"mcpServers":{"a":{"command":"x"}}}`,
		"vscode":          `{"inputs":[],"servers":{"a":{"type":"stdio","command":"x"}}}`,
		"opencode":        `{"mcp":{"a":{"type":"local","command":["x"]},"timeout":5}}`,
		"opencode nested": `{"mcp":{"servers":{"a":{"type":"local","command":["x"]}}}}`,
		"gemini settings": `{"theme":"x","mcp":{"allowed":["a"]},"mcpServers":{"a":{"command":"x"}}}`,
		"bare object":     `{"a":{"command":"x"}}`,
		"bare list":       `[{"name":"a","command":"x","enabled":true}]`,
	} {
		t.Run(name, func(t *testing.T) {
			p := mustParse(t, doc)
			if len(p.Issues) != 0 || len(p.Servers) != 1 {
				t.Fatalf("got %+v", p)
			}
			s := p.Servers[0]
			if s.Name != "a" || s.Command != "x" || s.Transport != TransportStdio || !s.Enabled {
				t.Errorf("server = %+v", s)
			}
		})
	}
	for _, doc := range []string{`{}`, `{"mcpServers":null}`, `{"mcpServers":[]}`, `{"theme":"x"}`} {
		if p := mustParse(t, doc); len(p.Servers)+len(p.Issues) != 0 {
			t.Errorf("%s: got %+v", doc, p)
		}
	}
	for _, doc := range []string{``, `null`, `"x"`, `{"mcpServers":"x"}`, `{"mcpServers":[{]}`} {
		if _, err := ParseConfig([]byte(doc)); err == nil {
			t.Errorf("%q was accepted", doc)
		}
	}
}

// TestParseConfigCommentedOut covers the reported failure: commenting out a
// server, wherever it sits, must leave the others loading.
func TestParseConfigCommentedOut(t *testing.T) {
	for name, doc := range map[string]string{
		"line comments, last": `{
  // my servers
  "mcpServers": {
    "a": {"command": "x"}, // keep
    // "b": {
    //   "command": "y"
    // }
  }
}`,
		"line comments, first": `{"mcpServers": {
    // "b": {"command": "y"},
    "a": {"command": "x"}
}}`,
		"block comment taking the comma": `{"mcpServers": {
    "a": {"command": "x"} /* , "b": {"command": "y"}, */
    ,
}}`,
		"missing comma": `{"mcpServers": {
    "a": {"command": "x"} /* , "b": {"command": "y"}, */
    , // "c": {}
    , "//d": {"command": "z"}
}}`,
		"list":      "{\"mcpServers\": [\n# {\"name\":\"b\"},\n{\"name\":\"a\",\"command\":\"x\"},\n/* {\"name\":\"c\"} */\n]}",
		"bom, crlf": "\xef\xbb\xbf{\r\n// c\r\n\"mcpServers\": {\r\n\"a\": {\"command\": \"x\"},\r\n}\r\n}",
	} {
		t.Run(name, func(t *testing.T) {
			p := mustParse(t, doc)
			if got := serverNames(p); !reflect.DeepEqual(got, []string{"a"}) || len(p.Issues) != 0 {
				t.Fatalf("servers = %v, issues = %v", got, p.Issues)
			}
		})
	}
	p := mustParse(t, "{\"mcpServers\": {\n\"a\": {\"command\": \"x\"}\n// },\n\"b\": {\"command\": \"y\"}\n}}")
	if got := serverNames(p); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("comma lost to a comment: servers = %v", got)
	}
}

func TestParseConfigKeepsCommentMarksInsideStrings(t *testing.T) {
	p := mustParse(t, `{"mcpServers":{"a":{"url":"https://h/mcp#x","headers":{"X":"/* , } \" // */"}}}}`)
	if s := p.Servers[0]; s.URL != "https://h/mcp#x" || s.Headers["X"] != `/* , } " // */` {
		t.Errorf("server = %+v", s)
	}
}

func TestParseConfigSkipsOnlyTheBrokenEntry(t *testing.T) {
	p := mustParse(t, `{"mcpServers":{"bad":{"command":"x","args":"oops"},"worse":7,"a":{"command":"x"}}}`)
	if got := serverNames(p); !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("servers = %v", got)
	}
	if len(p.Issues) != 2 || p.Issues[0].Server != "bad" || p.Issues[1].Server != "worse" {
		t.Errorf("issues = %v", p.Issues)
	}
	p = mustParse(t, `[{"command":"x"},{"name":"a","command":"x"}]`)
	if len(p.Issues) != 1 || p.Issues[0].Server != "#1" || len(p.Servers) != 1 {
		t.Errorf("unnamed entry: %+v", p)
	}
}

func TestParseConfigSyntaxErrorNamesTheLine(t *testing.T) {
	_, err := ParseConfig([]byte("{\n  \"mcpServers\": {\n    \"a\" {}\n  }\n}"))
	if err == nil || !strings.Contains(err.Error(), "3") {
		t.Errorf("error = %v, want line 3", err)
	}
}

func TestUpsertServerKeepsEverythingElse(t *testing.T) {
	cfg := ServerConfig{Name: "new", Transport: TransportStdio, Command: "cmd", Enabled: true}
	for name, doc := range map[string]string{
		"object with comments": "{\n  // top\n  \"mcpServers\": {\n    \"a\": {\"command\": \"x\"},\n    // \"off\": {\"command\": \"y\"}\n  }\n}\n",
		"list":                 "{\n  \"mcpServers\": [\n    {\"name\": \"a\", \"command\": \"x\"}\n  ]\n}\n",
		"other keys only":      "{\"theme\": \"x\" /* keep */}",
		"empty containers":     "{\"mcpServers\": {}}",
		"empty list":           "{\"mcpServers\": [\n]}",
		"empty object":         "{}",
		"empty file":           "",
	} {
		t.Run(name, func(t *testing.T) {
			before := []string{}
			if doc != "" {
				before = serverNames(mustParse(t, doc))
			}
			out, replaced, err := UpsertServer([]byte(doc), cfg)
			if err != nil || replaced {
				t.Fatalf("replaced = %v, err = %v", replaced, err)
			}
			got := mustParse(t, string(out))
			if names := serverNames(got); !reflect.DeepEqual(names, append(before, "new")) || !got.Servers[len(names)-1].Enabled {
				t.Fatalf("servers = %v\n%s", names, out)
			}
			for _, keep := range []string{"// top", "// \"off\"", "/* keep */", "theme"} {
				if strings.Contains(doc, keep) && !strings.Contains(string(out), keep) {
					t.Errorf("%q lost:\n%s", keep, out)
				}
			}
			if json.Valid([]byte(doc)) && !json.Valid(out) {
				t.Errorf("strict JSON became lenient:\n%s", out)
			}

			cfg2 := cfg
			cfg2.Command = "other"
			again, replaced, err := UpsertServer(out, cfg2)
			if err != nil || !replaced {
				t.Fatalf("replaced = %v, err = %v", replaced, err)
			}
			if p := mustParse(t, string(again)); len(p.Servers) != len(before)+1 || p.Servers[len(before)].Command != "other" {
				t.Errorf("after replace:\n%s", again)
			}

			removed, ok, err := RemoveServer(again, "new")
			if err != nil || !ok {
				t.Fatalf("removed = %v, err = %v", ok, err)
			}
			if names := serverNames(mustParse(t, string(removed))); !reflect.DeepEqual(names, before) {
				t.Errorf("after remove: %v\n%s", names, removed)
			}
			if json.Valid([]byte(doc)) && !json.Valid(removed) {
				t.Errorf("remove left invalid JSON:\n%s", removed)
			}
		})
	}
}

func TestUpsertAndRemoveCollapseDuplicates(t *testing.T) {
	doc := []byte(`{"mcpServers":[{"name":"a","command":"1"},{"name":"b","command":"2"},{"name":"a","command":"3"}]}`)
	out, replaced, err := UpsertServer(doc, ServerConfig{Name: "a", Command: "new"})
	if err != nil || !replaced || !json.Valid(out) {
		t.Fatalf("replaced = %v, err = %v\n%s", replaced, err, out)
	}
	if got := serverNames(mustParse(t, string(out))); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("servers = %v", got)
	}
	out, _, err = RemoveServer(doc, "a")
	if err != nil || !json.Valid(out) {
		t.Fatalf("err = %v\n%s", err, out)
	}
	if got := serverNames(mustParse(t, string(out))); !reflect.DeepEqual(got, []string{"b"}) {
		t.Errorf("servers = %v", got)
	}
	if _, removed, _ := RemoveServer(doc, "zzz"); removed {
		t.Error("removed a server that is not there")
	}
}

func TestManagerReloadKeepsServerWhoseEntryBroke(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mcp_servers.json")
	write := func(doc string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	m := NewManagerWithOptions(zap.NewNop(), ChannelManagerOptions{})
	write(`{"mcpServers":{"a":{"type":"x","command":"1"},"b":{"type":"x","command":"1"}}}`)
	if err := m.LoadConfig(path); err != nil {
		t.Fatal(err)
	}
	write(`{"mcpServers":{"a":{"type":"x","command":7},"b":{"type":"x","command":"1"}}}`)
	diff, err := m.Reload(context.Background(), path)
	if err != nil || len(diff.Stopped)+len(diff.Updated)+len(diff.Started) != 0 {
		t.Errorf("diff = %+v, err = %v", diff, err)
	}
	if issues := m.ConfigIssues(); len(issues) != 1 || issues[0].Server != "a" {
		t.Errorf("issues = %v", issues)
	}
	write(`{"mcpServers":{"a":`)
	if _, err := m.Reload(context.Background(), path); err == nil {
		t.Error("a broken file reloaded without error")
	}
	if issues := m.ConfigIssues(); len(issues) != 1 || issues[0].Server != "" {
		t.Errorf("issues = %v", issues)
	}
	if got := m.ServerNames(); len(got) != 2 {
		t.Errorf("servers = %v", got)
	}
	write(`{"mcpServers":{"a":{"type":"x","command":"1"}}}`)
	if diff, err = m.Reload(context.Background(), path); err != nil || !reflect.DeepEqual(diff.Stopped, []string{"b"}) {
		t.Errorf("diff = %+v, err = %v", diff, err)
	}
	if issues := m.ConfigIssues(); len(issues) != 0 {
		t.Errorf("issues after the fix = %v", issues)
	}
}
