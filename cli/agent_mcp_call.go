/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 *
 * How a tool call from the model reaches an MCP server in the agent loop:
 * which calls are MCP calls, and what arguments the server is sent.
 */

package cli

import (
	"encoding/json"
	"strings"

	"github.com/diillson/chatcli/cli/agent"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/utils"
)

// mcpToolPrefix marks a tool that belongs to an MCP server.
const mcpToolPrefix = "mcp_"

// nativeMCPCall maps a native call of an MCP tool to the call the loop
// dispatches to its server; false when the name is not an MCP tool's. A
// tool no server offers is mapped too, so the model is told that it does
// not exist instead of getting the error of an unrelated tool.
func (a *AgentMode) nativeMCPCall(ntc models.ToolCall) (agent.ToolCall, bool) {
	if a == nil || a.cli == nil || a.cli.mcpManager == nil || !strings.HasPrefix(ntc.Name, mcpToolPrefix) {
		return agent.ToolCall{}, false
	}
	args := ntc.Arguments
	if args == nil {
		args = map[string]interface{}{}
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return agent.ToolCall{}, false
	}
	return agent.ToolCall{Name: ntc.Name, Args: string(raw), Raw: string(raw)}, true
}

// mcpCallArguments returns the arguments of an MCP call. An MCP tool names
// its own parameters, so a JSON object is passed on exactly as written:
// "cmd", "args" and "argv" are the tool's own fields here, not the envelope
// the builtins use. argv is the same text split for a command line, and is
// only used for a call written as flags.
func mcpCallArguments(argsText string, argv []string) map[string]interface{} {
	text := strings.TrimSpace(argsText)
	if unescaped, ok := utils.MaybeUnescapeJSONishArgs(text); ok {
		text = strings.TrimSpace(unescaped)
	}
	args := map[string]interface{}{}
	if strings.HasPrefix(text, "{") {
		if err := unmarshalJSONLenient(text, &args); err != nil || args == nil {
			return map[string]interface{}{}
		}
		return args
	}
	for i := 0; i < len(argv)-1; i += 2 {
		args[strings.TrimLeft(argv[i], "-")] = argv[i+1]
	}
	return args
}
