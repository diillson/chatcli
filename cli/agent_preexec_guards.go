/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/diillson/chatcli/cli/agent"
	"github.com/diillson/chatcli/cli/agentevents"
	"github.com/diillson/chatcli/cli/hooks"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/models"
)

// preExecGuards runs the checks an action has to pass immediately before
// it executes: required @coder arguments, the dangerous-command guard and
// the PreToolUse hook. It returns nil when the action may run, or the
// error that stands as the action's result when a guard refuses it. The
// first refusal ends the checks.
//
// The verdict is about this action only. Whether an earlier action of the
// same batch failed is the caller's business and plays no part here: a
// read-only sibling of a failed action still has to run.
func (a *AgentMode) preExecGuards(
	ctx context.Context,
	eventTC agentevents.ToolCall,
	toolName string,
	toolArgs []string,
	normalizedArgs string,
	renderError func(string),
	refused func(agent.FlatOutcome) func(string),
) error {
	// Guard-rail do /coder (@coder) - Argumentos obrigatórios
	if a.isCoderMode && strings.EqualFold(strings.TrimSpace(toolName), "@coder") {
		if missing, which := isCoderArgsMissingRequiredValue(toolArgs); missing {
			renderError("Args inválido: falta " + which)
			a.cli.history = append(a.cli.history, models.Message{Role: "user", Content: buildCoderToolCallFixPrompt(which)})
			return fmt.Errorf("argumento obrigatório faltando: %s", which)
		}
	}

	// Dangerous exec guard. Even if policy says "allow", a dangerous
	// command never runs on its own: this catches the case where the user
	// clicked "Allow Always" for @coder exec. When a structured sink
	// provides a PermissionRequester (ACP), the human decides through the
	// client's native dialog; an explicit approval there runs the
	// command, anything else keeps the block.
	if a.isCoderMode {
		if dangerous, shellCmd := a.isCoderExecDangerous(toolArgs); dangerous {
			allowed, asked := a.requestActionPermission(eventTC, i18n.T("agent.permission.dangerous_exec", shellCmd))
			if !asked || !allowed {
				msg := fmt.Sprintf(
					"BLOCKED: Dangerous command detected in @coder exec: %q. "+
						"This command is forbidden regardless of policy rules. "+
						"DO NOT retry this command.", shellCmd)
				outcome := agent.FlatBlocked
				if asked {
					outcome = agent.FlatDenied
					msg = fmt.Sprintf(
						"BLOCKED: Dangerous command %q was DENIED by the user. "+
							"DO NOT retry this command.", shellCmd)
				}
				refused(outcome)(msg)
				a.cli.history = append(a.cli.history, models.Message{Role: "user", Content: "SECURITY BLOCK: " + msg})
				return fmt.Errorf("dangerous command blocked: %s", shellCmd)
			}
		}
	}

	// PreToolUse hook: may block the action.
	if a.cli.hookManager != nil {
		wd, _ := os.Getwd()
		hookResult := a.cli.hookManager.Fire(ctx, hooks.HookEvent{
			Type:       hooks.EventPreToolUse,
			Timestamp:  time.Now(),
			ToolName:   toolName,
			ToolArgs:   normalizedArgs,
			SessionID:  a.cli.currentSessionName,
			WorkingDir: wd,
		})
		if hookResult != nil && hookResult.Blocked {
			msg := "BLOCKED by hook: " + hookResult.BlockReason
			refused(agent.FlatBlocked)(msg)
			a.cli.history = append(a.cli.history, models.Message{Role: "user", Content: "HOOK BLOCK: " + msg})
			return fmt.Errorf("blocked by hook: %s", hookResult.BlockReason)
		}
	}
	return nil
}
