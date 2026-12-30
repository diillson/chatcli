/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * acp_direct_command.go
 *
 * "@command <cmd>" for surfaces without a terminal (the ACP server). The
 * REPL runs the line as soon as it is typed, because the person at the
 * keyboard is the one who typed it. A server cannot assume that: the line
 * arrives over a protocol, so it goes through the same gate a coder exec
 * goes through (policy rules, safety immunity, the dangerous-command guard,
 * session automode and the client's permission dialog) before the shell
 * sees it. What runs, how it is parsed and how it is kept in the
 * conversation are the REPL's own.
 */
package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/diillson/chatcli/cli/agent"
	"github.com/diillson/chatcli/cli/agentevents"
	"github.com/diillson/chatcli/cli/coder"
	"github.com/diillson/chatcli/cli/plugins"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/utils"
	"go.uber.org/zap"
)

// directCommandToolName is the name the run carries in tool-call events and
// in the permission dialog.
const directCommandToolName = "@command"

// directCommandPolicyTool is the tool the policy judges the line as: a
// coder exec, so the rules an operator wrote for shell commands, the
// read-only classification and the safety immunity apply unchanged.
const directCommandPolicyTool = "@coder"

// directCommandWaitDelay bounds how long a finished or killed command may
// keep its output pipe open through a child it left behind.
const directCommandWaitDelay = 2 * time.Second

// directCommandSeq numbers the tool-call ids of direct commands.
var directCommandSeq atomic.Int64

// DirectCommandRPCResult is the outcome of one "@command" line.
type DirectCommandRPCResult struct {
	// Message is what the user reads: the command and its output, or why
	// it did not run. Empty when the run was cancelled.
	Message string
	// History are the messages the session's conversation gains, in the
	// shape the REPL records them. Empty when nothing ran.
	History []models.Message
	// FollowUp is the prompt to send to the model next, when the line asked
	// for an answer about the output (--ai, or a question after " > ").
	FollowUp string
	// Canceled reports that the turn was cancelled before or while the
	// command ran.
	Canceled bool
}

// IsDirectCommandLine reports whether text is an "@command" line: one that
// starts with it, as in the REPL. Text that merely mentions it is not.
func IsDirectCommandLine(text string) bool {
	_, ok := directCommandLine(text)
	return ok
}

// RunDirectCommandRPC runs an "@command" line headless. events receives the
// tool-call lifecycle and is asked for permission when the gate needs a
// human; without a dialog there, a line that needs approval is refused. The
// boolean is false when text is not an "@command" line at all.
func (cli *ChatCLI) RunDirectCommandRPC(ctx context.Context, text string, events agentevents.Sink) (DirectCommandRPCResult, bool) {
	raw, ok := directCommandLine(text)
	if !ok {
		return DirectCommandRPCResult{}, false
	}
	parsed := parseDirectCommand(raw)
	if parsed.interactive {
		// No terminal to hand over: stdin is the protocol channel.
		return DirectCommandRPCResult{Message: i18n.T("acp.direct.interactive_unsupported")}, true
	}
	if parsed.shell == "" {
		return DirectCommandRPCResult{
			Message: i18n.T("command.error.execution") + " " + i18n.T("command.error.empty"),
		}, true
	}

	tc := agentevents.ToolCall{
		ID:       fmt.Sprintf("command-%d", directCommandSeq.Add(1)),
		Name:     directCommandToolName,
		Title:    directCommandToolName + " " + parsed.shell,
		Kind:     agentevents.KindExecute,
		RawInput: parsed.shell,
		// The output reaches the client as message content; the tool call
		// only carries the state of the run.
		OmitContent: true,
	}
	if refusal := cli.directCommandGate(ctx, parsed.shell, tc, events); refusal != "" {
		tc.Status, tc.IsError = agentevents.StatusFailed, true
		if events != nil {
			events.ToolEnd(tc)
		}
		return DirectCommandRPCResult{Message: refusal, Canceled: ctx.Err() != nil}, true
	}

	tc.Status = agentevents.StatusInProgress
	if events != nil {
		events.ToolStart(tc)
	}
	start := time.Now()
	output, runErr := cli.runDirectCommand(ctx, parsed.shell)
	tc.Duration = time.Since(start)
	tc.Status = agentevents.StatusCompleted
	if runErr != nil {
		tc.Status, tc.IsError = agentevents.StatusFailed, true
	}
	if events != nil {
		events.ToolEnd(tc)
	}
	if ctx.Err() != nil {
		// Stopped by the user: nothing to report and nothing to keep.
		return DirectCommandRPCResult{Canceled: true}, true
	}

	safeCmd := utils.SanitizeSensitiveText(parsed.shell)
	safeOutput := plugins.TruncateForLLM(utils.SanitizeSensitiveText(output), plugins.DefaultMaxResultChars)
	res := DirectCommandRPCResult{
		Message: directCommandMessage(safeCmd, safeOutput, runErr),
		History: []models.Message{directCommandHistoryMessage(safeCmd, safeOutput)},
	}
	if parsed.sendToAI {
		// The output is already in the conversation: the prompt carries only
		// what the user asked, so nothing the command printed is read as a
		// context command ("@file", "@env") on its way to the model.
		res.FollowUp = parsed.question
		if res.FollowUp == "" {
			res.FollowUp = i18n.T("acp.direct.ai_default_question")
		}
	}
	return res, true
}

// directCommandMessage renders the command, its output and its failure, if
// any, for the client.
func directCommandMessage(safeCmd, safeOutput string, runErr error) string {
	body := strings.TrimRight(safeOutput, "\r\n")
	if strings.TrimSpace(body) == "" {
		body = i18n.T("acp.command_empty_output")
	}
	fence := directCommandFence(safeCmd + "\n" + body)
	msg := fence + "\n$ " + safeCmd + "\n" + body + "\n" + fence
	if runErr != nil {
		msg += "\n\n" + i18n.T("command.error.execution") + " " + runErr.Error()
	}
	return msg
}

// directCommandFence returns a code fence longer than any run of backticks
// in the text, so output that prints fences of its own stays inside it.
func directCommandFence(text string) string {
	longest, run := 0, 0
	for i := 0; i < len(text); i++ {
		if text[i] != '`' {
			run = 0
			continue
		}
		run++
		if run > longest {
			longest = run
		}
	}
	if longest < 3 {
		return "```"
	}
	return strings.Repeat("`", longest+1)
}

// directCommandPolicyArgs renders the line as the coder exec call the
// policy knows how to read.
func directCommandPolicyArgs(shell string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	// The shell line must reach the policy as typed: escaping "<", ">" and
	// "&" would hide redirections and chains behind backslashes.
	enc.SetEscapeHTML(false)
	if err := enc.Encode(map[string]any{"cmd": "exec", "args": map[string]string{"cmd": shell}}); err != nil {
		return "exec"
	}
	return strings.TrimSpace(buf.String())
}

// directCommandGate decides whether the line may run. It returns "" when it
// may, or the localized reason it may not.
//
// The order is the coder exec's: a deny rule refuses; a dangerous command
// never rides an allow rule or automode and needs an explicit approval; an
// "ask" verdict is approved by session automode unless the command is
// safety-immune, and otherwise by the client's permission dialog. Without a
// dialog nobody can approve, and the line is refused.
func (cli *ChatCLI) directCommandGate(ctx context.Context, shell string, tc agentevents.ToolCall, events agentevents.Sink) string {
	if ctx.Err() != nil {
		return i18n.T("agent.policy.ask_failed", tc.Title)
	}
	pm, err := coder.NewPolicyManager(cli.logger)
	if err != nil {
		cli.logger.Error("coder policy unavailable; refusing @command", zap.Error(err))
		return i18n.T("agent.policy.manager_unavailable", err, directCommandToolName)
	}
	args := directCommandPolicyArgs(shell)
	action := pm.Check(directCommandPolicyTool, args)
	if action == coder.ActionDeny {
		cli.logger.Info("@command denied by policy rule")
		return i18n.T("acp.direct.denied_by_policy", shell)
	}

	reason := ""
	switch {
	case agent.NewCommandValidator(cli.logger).IsDangerous(shell):
		if cli.dangerBlock {
			cli.logger.Info("@command refused: dangerous command and the operator blocks those")
			return i18n.T("acp.direct.dangerous_blocked", shell)
		}
		reason = i18n.T("acp.direct.dangerous_reason", shell)
	case action == coder.ActionAsk:
		_, normalized := coder.NormalizeCoderArgs(args)
		immune := coder.IsSafetyImmune(directCommandPolicyTool, args) || coder.IsSafetyImmune(directCommandPolicyTool, normalized)
		if cli.PolicyAutoMode() && !immune {
			cli.logger.Info("@command: 'ask' auto-approved (session automode)")
			return ""
		}
		reason = i18n.T("agent.permission.policy_ask", directCommandToolName)
	default:
		return "" // allowed by a rule or as a read-only command
	}

	tc.Status = agentevents.StatusPending
	decision, asked, reqErr := requestDirectCommandDecision(events, agentevents.PermissionRequest{Tool: tc, Reason: reason})
	switch {
	case !asked:
		cli.logger.Info("@command refused: it needs approval and the client offers no permission dialog")
		return i18n.T("agent.policy.unattended_denied", tc.Title)
	case errors.Is(reqErr, agentevents.ErrPermissionTimeout):
		return i18n.T("agent.policy.ask_timeout", tc.Title)
	case reqErr != nil:
		cli.logger.Warn("@command: permission request failed; refusing", zap.Error(reqErr))
		return i18n.T("agent.policy.ask_failed", tc.Title)
	case !decision.Allowed():
		return i18n.T("agent.policy.ask_denied", tc.Title)
	}
	return ""
}

// requestDirectCommandDecision asks the sink's permission dialog, with the
// contract the agent loop uses: asked is false when no dialog exists (no
// capability, or a client that does not implement the round-trip), and any
// failure of a dialog that does exist denies.
func requestDirectCommandDecision(events agentevents.Sink, req agentevents.PermissionRequest) (decision agentevents.PermissionDecision, asked bool, err error) {
	// A shell line is approved one run at a time: there is no rule pattern
	// to record an "always" against.
	req.OfferAlways = false
	switch impl := events.(type) {
	case agentevents.PermissionDecider:
		decision, err = impl.RequestPermissionDecision(req)
	case agentevents.PermissionRequester:
		var granted bool
		granted, err = impl.RequestPermission(req.Tool, req.Reason)
		decision = agentevents.PermissionDenyOnce
		if granted {
			decision = agentevents.PermissionAllowOnce
		}
	default:
		return agentevents.PermissionDenyOnce, false, nil
	}
	if errors.Is(err, agentevents.ErrPermissionUnsupported) {
		return agentevents.PermissionDenyOnce, false, nil
	}
	if err != nil {
		return agentevents.PermissionDenyOnce, true, err
	}
	return decision, true, nil
}

// directCommandInvocation picks the shell for a headless "@command". The
// user's own shell with its rc file comes first, as in the REPL. A client
// that starts the server without the user's environment may leave no
// usable shell or rc file behind; the command then runs in the platform
// shell instead of failing.
func directCommandInvocation(command string) (name string, args []string) {
	userShell := utils.GetUserShell()
	if userShell != "" && userShell != "." {
		if shellPath, err := exec.LookPath(userShell); err == nil {
			script := command
			if rc := utils.GetShellConfigFilePath(userShell); rc != "" {
				if info, statErr := os.Stat(rc); statErr == nil && !info.IsDir() {
					script = directCommandScript(rc, command)
				}
			}
			return shellPath, []string{"-c", script}
		}
	}
	if runtime.GOOS == "windows" {
		return "cmd", []string{"/C", command}
	}
	return "sh", []string{"-c", command}
}

// runDirectCommand runs the approved line in the process working directory
// (the one "@file" paths resolve against) and returns what it printed.
// Cancelling ctx kills the command and everything it started.
func (cli *ChatCLI) runDirectCommand(ctx context.Context, command string) (string, error) {
	name, args := directCommandInvocation(command)
	cmd := exec.CommandContext(ctx, name, args...) //#nosec G204 -- the line passed the policy, danger and permission gate in directCommandGate
	agent.SetProcessGroup(cmd)
	cmd.Cancel = func() error {
		agent.KillProcessTree(cmd)
		return nil
	}
	cmd.WaitDelay = directCommandWaitDelay
	out := &cappedOutput{max: int(agent.DefaultMaxOutputBytes)}
	// stdin stays unset: the child reads the null device, never the
	// protocol channel.
	cmd.Stdout, cmd.Stderr = out, out
	err := cmd.Run()
	return out.String(), err
}

// cappedOutput keeps the first max bytes written to it and counts the rest,
// so a command that prints without end cannot grow the server's memory.
type cappedOutput struct {
	mu      sync.Mutex
	buf     bytes.Buffer
	max     int
	dropped int
}

func (c *cappedOutput) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	room := c.max - c.buf.Len()
	switch {
	case room <= 0:
		c.dropped += len(p)
	case len(p) > room:
		c.buf.Write(p[:room])
		c.dropped += len(p) - room
	default:
		c.buf.Write(p)
	}
	return len(p), nil
}

func (c *cappedOutput) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dropped == 0 {
		return c.buf.String()
	}
	return strings.ToValidUTF8(c.buf.String(), "") + "\n" + i18n.T("acp.direct.output_truncated", c.dropped)
}
