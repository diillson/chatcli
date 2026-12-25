/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/diillson/chatcli/cli/agent"
	"github.com/diillson/chatcli/cli/agentevents"
	"github.com/diillson/chatcli/cli/hooks"
	"go.uber.org/zap"
)

// preExecGuards answers for one action. Its verdict cannot depend on what
// happened to other actions of the batch, which is how a failed action
// used to switch execution off for the read-only siblings after it.
func TestPreExecGuards(t *testing.T) {
	t.Setenv("CHATCLI_EVAL_RECORD", "")
	t.Setenv(hooks.EnabledEnv, "")
	newAgent := func(coder bool) *AgentMode {
		return &AgentMode{
			cli:         &ChatCLI{},
			logger:      zap.NewNop(),
			isCoderMode: coder,
			validator:   agent.NewCommandValidator(zap.NewNop()),
		}
	}
	var rendered []string
	render := func(s string) { rendered = append(rendered, s) }
	refused := func(agent.FlatOutcome) func(string) { return render }
	run := func(a *AgentMode, tool string, args ...string) error {
		rendered = nil
		return a.preExecGuards(context.Background(), agentevents.ToolCall{}, tool, args, strings.Join(args, " "), render, refused)
	}

	t.Run("an ordinary action passes, in and out of coder mode", func(t *testing.T) {
		for _, coder := range []bool{true, false} {
			a := newAgent(coder)
			if err := run(a, "@coder", "read", "--file", "main.go"); err != nil {
				t.Fatalf("coder=%v: %v", coder, err)
			}
			if err := run(a, "@websearch", "search", "--query", "x"); err != nil {
				t.Fatalf("coder=%v: %v", coder, err)
			}
			if len(a.cli.history) != 0 || len(rendered) != 0 {
				t.Fatalf("coder=%v: a passing action left traces: %v / %v", coder, a.cli.history, rendered)
			}
		}
	})

	t.Run("a @coder call missing a required value is refused with the fix prompt", func(t *testing.T) {
		a := newAgent(true)
		err := run(a, "@coder", "read", "--file")
		if err == nil || !strings.Contains(err.Error(), "--file") {
			t.Fatalf("err = %v", err)
		}
		if len(a.cli.history) != 1 || a.cli.history[0].Role != "user" || len(rendered) != 1 {
			t.Fatalf("history=%v rendered=%v", a.cli.history, rendered)
		}
		// Outside coder mode the same call is not this guard's concern.
		if err := run(newAgent(false), "@coder", "read", "--file"); err != nil {
			t.Fatalf("non-coder mode: %v", err)
		}
	})

	t.Run("a dangerous shell command is refused when nobody can approve it", func(t *testing.T) {
		a := newAgent(true)
		err := run(a, "@coder", "exec", "--cmd", "rm -rf /")
		if err == nil || !strings.Contains(err.Error(), "dangerous command blocked") {
			t.Fatalf("err = %v", err)
		}
		if len(a.cli.history) != 1 || !strings.HasPrefix(a.cli.history[0].Content, "SECURITY BLOCK: ") {
			t.Fatalf("history = %v", a.cli.history)
		}
		if len(rendered) != 1 || !strings.Contains(rendered[0], "forbidden regardless of policy") {
			t.Fatalf("rendered = %v", rendered)
		}
		if err := run(a, "@coder", "exec", "--cmd", "ls -la"); err != nil {
			t.Fatalf("harmless command refused: %v", err)
		}
	})

	t.Run("a PreToolUse hook can veto the action", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("hook command uses a POSIX shell")
		}
		cfg := filepath.Join(t.TempDir(), "hooks.json")
		body := `{"hooks":[{"name":"veto","event":"PreToolUse","type":"command","command":"echo not today >&2; exit 2","toolPattern":"@webfetch"}]}`
		if err := os.WriteFile(cfg, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		hm := hooks.NewManager(zap.NewNop())
		if err := hm.LoadFromFile(cfg); err != nil {
			t.Fatal(err)
		}
		a := newAgent(true)
		a.cli.hookManager = hm
		err := run(a, "@webfetch", "fetch", "--url", "https://example.com")
		if err == nil || !strings.Contains(err.Error(), "blocked by hook") {
			t.Fatalf("err = %v", err)
		}
		if len(a.cli.history) != 1 || !strings.HasPrefix(a.cli.history[0].Content, "HOOK BLOCK: ") || len(rendered) != 1 {
			t.Fatalf("history=%v rendered=%v", a.cli.history, rendered)
		}
		// The hook is scoped to one tool: another passes.
		if err := run(a, "@websearch", "search", "--query", "x"); err != nil {
			t.Fatalf("unrelated tool vetoed: %v", err)
		}
	})
}
