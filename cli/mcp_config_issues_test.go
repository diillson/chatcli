/*
 * ChatCLI - Tests for MCP config problems on every surface
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diillson/chatcli/cli/mcp"
	"go.uber.org/zap"
)

func TestMCPConfigIssuesAreShownEverywhere(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mcp_servers.json")
	write := func(doc string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"mcpServers": {
  // "off": {"command": "x"},
  "good": {"type": "unsupported", "command": "x"},
  "bad": {"command": "x", "args": "oops"},
}}`)
	m := mcp.NewManagerWithOptions(zap.NewNop(), mcp.ChannelManagerOptions{})
	if err := m.LoadConfig(path); err != nil {
		t.Fatal(err)
	}
	cli := &ChatCLI{mcpManager: m, mcpConfigPath: path, mcpCtx: context.Background(), logger: zap.NewNop()}

	for _, cmd := range []string{"/mcp status", "/mcp reload"} {
		if out := captureStdout(t, func() { cli.handleMCPCommand(context.Background(), cmd) }); !strings.Contains(out, `"bad"`) {
			t.Errorf("%s does not name the broken entry:\n%s", cmd, out)
		}
	}
	if out, err := (&mcpLoginAdapter{cli: cli}).Status(); err != nil || !strings.Contains(out, `"bad"`) || !strings.Contains(out, "good") {
		t.Errorf("tool status = %q, %v", out, err)
	}
	rows := cli.MCPStatusRPC()
	if len(rows) != 2 || rows[0].Name != "bad" || rows[0].LastError == "" || rows[1].Name != "good" {
		t.Errorf("rows = %+v", rows)
	}

	// The whole file broken: the running set stays and the cause is shown.
	write("{\n\"mcpServers\": {\n\"good\" 1}}")
	if out := captureStdout(t, func() { cli.mcpReload() }); !strings.Contains(out, "line 3") {
		t.Errorf("reload output = %s", out)
	}
	rows = cli.MCPStatusRPC()
	if len(rows) != 2 || rows[0].Name != "good" || rows[1].Name != "mcp_servers.json" {
		t.Errorf("rows = %+v", rows)
	}
}
