/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package client

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/diillson/chatcli/models"
)

func TestWireSafeToolName(t *testing.T) {
	long := strings.Repeat("a", 80)
	for name, want := range map[string]string{
		"read_file":        "read_file",
		"cmd_session-list": "cmd_session-list",
		"cmd:help":         "cmd_help",
		"mcp_srv.search":   "mcp_srv_search",
		"busca ação":       "busca_a__o",
		"9lives":           "_9lives",
		"-dash":            "_-dash",
		"":                 "_",
	} {
		got := WireSafeToolName(name)
		if got != want {
			t.Errorf("WireSafeToolName(%q) = %q, want %q", name, got, want)
		}
		if !IsWireSafeToolName(got) {
			t.Errorf("WireSafeToolName(%q) = %q is not safe", name, got)
		}
	}
	a, b := WireSafeToolName(long+"x"), WireSafeToolName(long+"y")
	if !IsWireSafeToolName(a) || !IsWireSafeToolName(b) || a == b || len(a) != MaxWireToolName {
		t.Fatalf("long names must be cut, safe and distinct: %q %q", a, b)
	}
	if WireSafeToolName(long+"x") != a {
		t.Fatal("the same name must always get the same wire name")
	}
}

// fakeTools records what reached the provider and answers with calls.
type fakeTools struct {
	LLMClient
	history []models.Message
	tools   []models.ToolDefinition
	answer  []string
	err     error
}

func (f *fakeTools) SupportsNativeTools() bool { return true }
func (f *fakeTools) SendPromptWithTools(_ context.Context, _ string, history []models.Message, tools []models.ToolDefinition, _ int) (*models.LLMResponse, error) {
	f.history, f.tools = history, tools
	if f.err != nil {
		return nil, f.err
	}
	resp := &models.LLMResponse{}
	for _, n := range f.answer {
		resp.ToolCalls = append(resp.ToolCalls, models.ToolCall{Name: n})
	}
	return resp, nil
}

func defs(names ...string) []models.ToolDefinition {
	out := make([]models.ToolDefinition, len(names))
	for i, n := range names {
		out[i] = models.ToolDefinition{Type: "function", Function: models.ToolFunctionDef{Name: n}}
	}
	return out
}

func TestSendWithTools_CompliantRequestLeavesUntouched(t *testing.T) {
	tools := defs("read_file", "web_search")
	history := []models.Message{{Role: "assistant", ToolCalls: []models.ToolCall{{Name: "read_file"}}}}
	f := &fakeTools{answer: []string{"web_search"}}
	resp, err := SendWithTools(context.Background(), f, "", history, tools, 0)
	if err != nil || resp.ToolCalls[0].Name != "web_search" {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
	if &f.tools[0] != &tools[0] || &f.history[0] != &history[0] {
		t.Fatal("a request whose names all comply must reach the provider as it was given")
	}
}

func TestSendWithTools_RenamesOutAndBack(t *testing.T) {
	tools := defs("read_file", "cmd:help", "cmd_help", "cmd.help", "mcp_srv:search")
	history := []models.Message{
		{Role: "user", Content: "hi"},
		{Role: "assistant", ToolCalls: []models.ToolCall{{ID: "1", Name: "cmd:help"}, {ID: "2", Name: "gone:tool"}}},
	}
	f := &fakeTools{answer: []string{"cmd_help_2", "cmd_help", "mcp_srv_search", "cmd_help_3", "unknown"}}
	resp, err := SendWithTools(context.Background(), f, "", history, tools, 0)
	if err != nil {
		t.Fatal(err)
	}
	var sent []string
	seen := map[string]bool{}
	for _, d := range f.tools {
		if !IsWireSafeToolName(d.Function.Name) || seen[d.Function.Name] {
			t.Errorf("tool %q left unsafe or duplicated", d.Function.Name)
		}
		seen[d.Function.Name] = true
		sent = append(sent, d.Function.Name)
	}
	if want := []string{"read_file", "cmd_help_2", "cmd_help", "cmd_help_3", "mcp_srv_search"}; !reflect.DeepEqual(sent, want) {
		t.Fatalf("sent %v, want %v", sent, want)
	}
	if got := f.history[1].ToolCalls; got[0].Name != "cmd_help_2" || got[1].Name != "gone_tool" || got[0].ID != "1" {
		t.Fatalf("recorded calls must go out under the wire names: %+v", got)
	}
	var back []string
	for _, tc := range resp.ToolCalls {
		back = append(back, tc.Name)
	}
	if want := []string{"cmd:help", "cmd_help", "mcp_srv:search", "cmd.help", "unknown"}; !reflect.DeepEqual(back, want) {
		t.Fatalf("answer mapped to %v, want %v", back, want)
	}
	if tools[1].Function.Name != "cmd:help" || history[1].ToolCalls[0].Name != "cmd:help" {
		t.Fatal("the caller's tools and history must not be modified")
	}
}

func TestSendWithTools_ErrorPassesThrough(t *testing.T) {
	boom := errors.New("boom")
	if _, err := SendWithTools(context.Background(), &fakeTools{err: boom}, "", nil, defs("a:b"), 0); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
}

// A request with tools leaves through SendWithTools. A new call site that
// talks to the provider directly would send names nobody checked, and fail
// only on the provider that enforces them; clients that wrap another
// client are the exception, they are on the far side of the door.
func TestNoToolRequestBypassesSendWithTools(t *testing.T) {
	root := filepath.Join("..", "..")
	wrappers := map[string]bool{
		"llm/client/wire_names.go":          true,
		"llm/client/instrumented_client.go": true,
		"llm/fallback/chain.go":             true,
		"cli/agent/workers/usage_tally.go":  true,
	}
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := filepath.ToSlash(strings.TrimPrefix(path, root+string(filepath.Separator)))
		if d.IsDir() {
			if n := d.Name(); n == "vendor" || n == "node_modules" || n == "operator" || (strings.HasPrefix(n, ".") && path != root) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") || wrappers[rel] {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "SendPromptWithTools" {
				t.Errorf("%s: calls SendPromptWithTools directly; use client.SendWithTools", fset.Position(call.Pos()))
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
