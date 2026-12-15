/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cli

import (
	"encoding/json"
	"testing"

	"github.com/diillson/chatcli/cli/mcp"
	"github.com/diillson/chatcli/models"
	"go.uber.org/zap"
)

// sentToMCP runs a call's argument text through the steps of the agent loop
// and returns, as JSON, the arguments the server gets.
func sentToMCP(t *testing.T, tool, argsText string) string {
	t.Helper()
	text := sanitizeToolCallArgs(argsText, zap.NewNop(), tool, true)
	argv, _ := parseToolArgsWithJSON(text)
	raw, err := json.Marshal(mcpCallArguments(text, argv))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestMCPArgumentsReachTheServerAsWritten(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"plain":                 {`{"query":"status:error"}`, `{"query":"status:error"}`},
		"types are kept":        {`{"limit":7,"all":true,"tags":["a","b"],"f":{"x":null}}`, `{"all":true,"f":{"x":null},"limit":7,"tags":["a","b"]}`},
		"cmd is a parameter":    {`{"cmd":"list","limit":7}`, `{"cmd":"list","limit":7}`},
		"command and args":      {`{"command":"ls","args":["-l"]}`, `{"args":["-l"],"command":"ls"}`},
		"cmd with args object":  {`{"cmd":"x","args":{"a":1}}`, `{"args":{"a":1},"cmd":"x"}`},
		"argv with mixed types": {`{"argv":["a",1]}`, `{"argv":["a",1]}`},
		"missing last brace":    {`{"cmd":"list","limit":7`, `{"cmd":"list","limit":7}`},
		"several lines":         {"{\n  \"cmd\": \"list\"\n}", `{"cmd":"list"}`},
		"no arguments":          {`{}`, `{}`},
		"empty text":            {``, `{}`},
		"null":                  {`null`, `{}`},
		"flags":                 {`--query "status:error" --limit 7`, `{"limit":"7","query":"status:error"}`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := sentToMCP(t, "mcp_run_thing", c.in); got != c.want {
				t.Fatalf("server gets %s, want %s", got, c.want)
			}
		})
	}
}

func TestNativeMCPCallGoesToItsServer(t *testing.T) {
	a := &AgentMode{cli: &ChatCLI{mcpManager: mcp.NewManager(zap.NewNop())}, logger: zap.NewNop()}

	tc, ok := a.nativeMCPCall(models.ToolCall{Name: "mcp_Run_thing", Arguments: map[string]interface{}{"cmd": "list", "limit": 7}})
	if !ok || tc.Name != "mcp_Run_thing" {
		t.Fatalf("call = %+v, %v; want the MCP tool under its own name", tc, ok)
	}
	if got := sentToMCP(t, tc.Name, tc.Args); got != `{"cmd":"list","limit":7}` {
		t.Fatalf("server gets %s", got)
	}
	if tc, ok = a.nativeMCPCall(models.ToolCall{Name: "mcp_list"}); !ok || tc.Args != "{}" {
		t.Fatalf("a call without arguments = %+v, %v", tc, ok)
	}
	for _, name := range []string{"read_file", "web_search", "osv"} {
		if _, ok := a.nativeMCPCall(models.ToolCall{Name: name}); ok {
			t.Errorf("%s is not an MCP tool", name)
		}
	}
	if _, ok := (&AgentMode{cli: &ChatCLI{}}).nativeMCPCall(models.ToolCall{Name: "mcp_x"}); ok {
		t.Error("without MCP there is no MCP call")
	}
	if _, ok := a.nativeMCPCall(models.ToolCall{Name: "mcp_x", Arguments: map[string]interface{}{"bad": func() {}}}); ok {
		t.Error("arguments that are not JSON cannot be sent")
	}
}
