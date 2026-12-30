/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/diillson/chatcli/cli/agentevents"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/pkg/stateroot"
	"go.uber.org/zap"
)

// directSink records the tool-call lifecycle. It offers no permission
// dialog: a surface that cannot ask.
type directSink struct {
	mu     sync.Mutex
	starts []agentevents.ToolCall
	ends   []agentevents.ToolCall
}

func (s *directSink) Thought(string)              {}
func (s *directSink) Message(string)              {}
func (s *directSink) PlanUpdate(agentevents.Plan) {}
func (s *directSink) ToolStart(tc agentevents.ToolCall) {
	s.mu.Lock()
	s.starts = append(s.starts, tc)
	s.mu.Unlock()
}
func (s *directSink) ToolEnd(tc agentevents.ToolCall) {
	s.mu.Lock()
	s.ends = append(s.ends, tc)
	s.mu.Unlock()
}

// askingSink is a directSink whose client has a permission dialog.
type askingSink struct {
	directSink
	decision agentevents.PermissionDecision
	err      error
	requests []agentevents.PermissionRequest
}

func (s *askingSink) RequestPermissionDecision(req agentevents.PermissionRequest) (agentevents.PermissionDecision, error) {
	s.mu.Lock()
	s.requests = append(s.requests, req)
	s.mu.Unlock()
	return s.decision, s.err
}

// directCommandCLI builds a ChatCLI for "@command" runs in a throwaway home
// and working directory, with a plain POSIX shell.
func directCommandCLI(t *testing.T) (*ChatCLI, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fixtures are POSIX shell lines")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(stateroot.Env, "")
	t.Setenv("SHELL", "/bin/sh")
	work := t.TempDir()
	t.Chdir(work)
	return &ChatCLI{logger: zap.NewNop()}, work
}

func writeDirectPolicy(t *testing.T, body string) {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := stateroot.Under(home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "coder_policy.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestRunDirectCommandRPC_NotADirectCommand(t *testing.T) {
	c, _ := directCommandCLI(t)
	for _, text := range []string{"hello", "run @command ls", "@command", "@commandls", "/coder x"} {
		if _, handled := c.RunDirectCommandRPC(context.Background(), text, nil); handled {
			t.Errorf("%q is not an @command line", text)
		}
		if IsDirectCommandLine(text) {
			t.Errorf("IsDirectCommandLine(%q) = true", text)
		}
	}
}

// With the default policy every shell line asks, read-only ones included,
// as a coder exec does.
func TestRunDirectCommandRPC_DefaultPolicyAsks(t *testing.T) {
	c, _ := directCommandCLI(t)
	sink := &askingSink{decision: agentevents.PermissionAllowOnce}
	c.RunDirectCommandRPC(context.Background(), "@command ls", sink)
	if len(sink.requests) != 1 {
		t.Fatalf("the default policy asks before any shell line, got %d requests", len(sink.requests))
	}
}

// Where the operator's policy has no rule for exec, a read-only command is
// allowed as a coder exec is: it runs without a dialog, in the working
// directory, and joins the conversation.
func TestRunDirectCommandRPC_ReadOnlyRunsAndIsRecorded(t *testing.T) {
	c, work := directCommandCLI(t)
	writeDirectPolicy(t, `{"rules":[{"pattern":"@coder read","action":"allow"}]}`)
	if err := os.WriteFile(filepath.Join(work, "marker-file.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	sink := &askingSink{decision: agentevents.PermissionDenyOnce}

	res, handled := c.RunDirectCommandRPC(context.Background(), "@command ls", sink)
	if !handled {
		t.Fatal("must be handled")
	}
	if len(sink.requests) != 0 {
		t.Fatalf("a read-only command must not open a dialog, got %+v", sink.requests)
	}
	if !strings.Contains(res.Message, "$ ls") || !strings.Contains(res.Message, "marker-file.txt") {
		t.Fatalf("message must show the command and its output (run in the working directory): %q", res.Message)
	}
	if len(res.History) != 1 || res.History[0].Role != "system" ||
		res.History[0].Content != directCommandHistoryMessage("ls", "marker-file.txt\n").Content {
		t.Fatalf("history must be the REPL's record, got %+v", res.History)
	}
	if res.FollowUp != "" || res.Canceled {
		t.Fatalf("unexpected follow-up/cancel: %+v", res)
	}
	if len(sink.starts) != 1 || len(sink.ends) != 1 {
		t.Fatalf("tool-call lifecycle: starts %d ends %d", len(sink.starts), len(sink.ends))
	}
	start, end := sink.starts[0], sink.ends[0]
	if start.ID == "" || start.ID != end.ID || start.Kind != agentevents.KindExecute ||
		start.Title != "@command ls" || end.Status != agentevents.StatusCompleted || !end.OmitContent {
		t.Fatalf("tool call: start %+v end %+v", start, end)
	}
}

// A command the policy asks about runs only after the client approves it.
func TestRunDirectCommandRPC_AskIsApprovedByTheDialog(t *testing.T) {
	c, work := directCommandCLI(t)
	sink := &askingSink{decision: agentevents.PermissionAllowOnce}

	res, _ := c.RunDirectCommandRPC(context.Background(), "@command touch made.txt", sink)
	if len(sink.requests) != 1 {
		t.Fatalf("want one permission request, got %d", len(sink.requests))
	}
	req := sink.requests[0]
	if req.OfferAlways {
		t.Error("a shell line never offers a persistent choice")
	}
	if req.Tool.Title != "@command touch made.txt" || req.Tool.Kind != agentevents.KindExecute ||
		req.Tool.RawInput != "touch made.txt" || req.Tool.Status != agentevents.StatusPending || req.Tool.ID == "" {
		t.Errorf("request tool: %+v", req.Tool)
	}
	if req.Reason != i18n.T("agent.permission.policy_ask", "@command") {
		t.Errorf("reason = %q", req.Reason)
	}
	if !exists(filepath.Join(work, "made.txt")) {
		t.Fatalf("an approved command must run; message %q", res.Message)
	}
	if len(sink.starts) != 1 || sink.starts[0].ID != req.Tool.ID {
		t.Fatalf("the run must carry the dialog's tool-call id: %+v", sink.starts)
	}
	if len(res.History) != 1 {
		t.Fatalf("history: %+v", res.History)
	}
}

func TestRunDirectCommandRPC_Refusals(t *testing.T) {
	const line = "@command touch made.txt"
	const title = "@command touch made.txt"
	cases := []struct {
		name   string
		events func() agentevents.Sink
		setup  func(t *testing.T, c *ChatCLI)
		line   string
		want   func() string
	}{
		{
			name:   "denied in the dialog",
			events: func() agentevents.Sink { return &askingSink{decision: agentevents.PermissionDenyOnce} },
			want:   func() string { return i18n.T("agent.policy.ask_denied", title) },
		},
		{
			name:   "no dialog on this surface",
			events: func() agentevents.Sink { return &directSink{} },
			want:   func() string { return i18n.T("agent.policy.unattended_denied", title) },
		},
		{
			name:   "no sink at all",
			events: func() agentevents.Sink { return nil },
			want:   func() string { return i18n.T("agent.policy.unattended_denied", title) },
		},
		{
			name: "client without the permission round-trip",
			events: func() agentevents.Sink {
				return &askingSink{err: agentevents.ErrPermissionUnsupported}
			},
			want: func() string { return i18n.T("agent.policy.unattended_denied", title) },
		},
		{
			name: "dialog never answered",
			events: func() agentevents.Sink {
				return &askingSink{decision: agentevents.PermissionAllowOnce, err: agentevents.ErrPermissionTimeout}
			},
			want: func() string { return i18n.T("agent.policy.ask_timeout", title) },
		},
		{
			name: "dialog round-trip failed",
			events: func() agentevents.Sink {
				return &askingSink{decision: agentevents.PermissionAllowOnce, err: errors.New("client went away")}
			},
			want: func() string { return i18n.T("agent.policy.ask_failed", title) },
		},
		{
			name:   "deny rule wins over an approving client and automode",
			events: func() agentevents.Sink { return &askingSink{decision: agentevents.PermissionAllowOnce} },
			setup: func(t *testing.T, c *ChatCLI) {
				writeDirectPolicy(t, `{"rules":[{"pattern":"@coder exec --cmd touch","action":"deny"}]}`)
				c.SetPolicyAutoMode(true)
			},
			want: func() string { return i18n.T("acp.direct.denied_by_policy", "touch made.txt") },
		},
		{
			name:   "dangerous command with the operator's block",
			events: func() agentevents.Sink { return &askingSink{decision: agentevents.PermissionAllowOnce} },
			setup:  func(_ *testing.T, c *ChatCLI) { c.SetRPCDangerPolicy(true) },
			line:   "@command sudo touch made.txt",
			want:   func() string { return i18n.T("acp.direct.dangerous_blocked", "sudo touch made.txt") },
		},
		{
			name:   "interactive flag",
			events: func() agentevents.Sink { return &askingSink{decision: agentevents.PermissionAllowOnce} },
			line:   "@command -i touch made.txt",
			want:   func() string { return i18n.T("acp.direct.interactive_unsupported") },
		},
		{
			name:   "interactive flag, long form, with --ai",
			events: func() agentevents.Sink { return &askingSink{decision: agentevents.PermissionAllowOnce} },
			line:   "@command --ai --interactive touch made.txt",
			want:   func() string { return i18n.T("acp.direct.interactive_unsupported") },
		},
		{
			name:   "no command",
			events: func() agentevents.Sink { return &askingSink{decision: agentevents.PermissionAllowOnce} },
			line:   "@command --ai",
			want: func() string {
				return i18n.T("command.error.execution") + " " + i18n.T("command.error.empty")
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, work := directCommandCLI(t)
			if tc.setup != nil {
				tc.setup(t, c)
			}
			text := tc.line
			if text == "" {
				text = line
			}
			res, handled := c.RunDirectCommandRPC(context.Background(), text, tc.events())
			if !handled {
				t.Fatal("must be handled")
			}
			if res.Message != tc.want() {
				t.Fatalf("message = %q\nwant      %q", res.Message, tc.want())
			}
			if exists(filepath.Join(work, "made.txt")) {
				t.Fatal("a refused command must not run")
			}
			if len(res.History) != 0 || res.FollowUp != "" {
				t.Fatalf("a refused command leaves nothing behind: %+v", res)
			}
		})
	}
}

// Session automode approves an "ask", as it does for a coder exec; it never
// approves a dangerous command, which still needs the dialog.
func TestRunDirectCommandRPC_Automode(t *testing.T) {
	c, work := directCommandCLI(t)
	c.SetPolicyAutoMode(true)
	sink := &askingSink{decision: agentevents.PermissionDenyOnce}

	c.RunDirectCommandRPC(context.Background(), "@command touch made.txt", sink)
	if len(sink.requests) != 0 || !exists(filepath.Join(work, "made.txt")) {
		t.Fatalf("automode must approve an ask without a dialog (requests %d)", len(sink.requests))
	}

	res, _ := c.RunDirectCommandRPC(context.Background(), "@command sudo touch other.txt", sink)
	if len(sink.requests) != 1 {
		t.Fatalf("a dangerous command must reach the dialog even in automode, got %d requests", len(sink.requests))
	}
	if got := sink.requests[0].Reason; got != i18n.T("acp.direct.dangerous_reason", "sudo touch other.txt") {
		t.Errorf("reason = %q", got)
	}
	if res.Message != i18n.T("agent.policy.ask_denied", "@command sudo touch other.txt") {
		t.Errorf("message = %q", res.Message)
	}
}

// An allow rule does not cover a dangerous command either.
func TestRunDirectCommandRPC_DangerousIgnoresAllowRule(t *testing.T) {
	c, _ := directCommandCLI(t)
	writeDirectPolicy(t, `{"rules":[{"pattern":"@coder exec","action":"allow"}]}`)
	res, _ := c.RunDirectCommandRPC(context.Background(), "@command sudo true", &directSink{})
	if res.Message != i18n.T("agent.policy.unattended_denied", "@command sudo true") {
		t.Fatalf("message = %q", res.Message)
	}
}

// --ai and a question after the context operator ask the model about the
// output; the prompt carries the question, the output is in the history.
func TestRunDirectCommandRPC_FollowUp(t *testing.T) {
	c, _ := directCommandCLI(t)
	c.SetPolicyAutoMode(true)

	res, _ := c.RunDirectCommandRPC(context.Background(), "@command --ai pwd", nil)
	if res.FollowUp != i18n.T("acp.direct.ai_default_question") || len(res.History) != 1 {
		t.Fatalf("--ai: %+v", res)
	}
	res, _ = c.RunDirectCommandRPC(context.Background(), "@command pwd > where am I?", nil)
	if res.FollowUp != "where am I?" {
		t.Fatalf("question: %+v", res)
	}
	if strings.Contains(res.History[0].Content, "where am I") {
		t.Fatalf("the question is not part of the command: %q", res.History[0].Content)
	}
	res, _ = c.RunDirectCommandRPC(context.Background(), "@command pwd", nil)
	if res.FollowUp != "" {
		t.Fatalf("no flag, no question: %+v", res)
	}
}

// A failing command still reports what it printed, and that it failed.
func TestRunDirectCommandRPC_FailureIsReported(t *testing.T) {
	c, _ := directCommandCLI(t)
	sink := &askingSink{decision: agentevents.PermissionAllowOnce}
	res, _ := c.RunDirectCommandRPC(context.Background(), "@command ls no-such-entry-here", sink)
	if !strings.Contains(res.Message, i18n.T("command.error.execution")) || !strings.Contains(res.Message, "no-such-entry-here") {
		t.Fatalf("message = %q", res.Message)
	}
	if len(sink.ends) != 1 || sink.ends[0].Status != agentevents.StatusFailed {
		t.Fatalf("tool call must end failed: %+v", sink.ends)
	}
	if len(res.History) != 1 {
		t.Fatal("a command that ran and failed is still part of the conversation")
	}
}

// Cancelling the turn kills the command and what it started.
func TestRunDirectCommandRPC_CancelStopsTheCommand(t *testing.T) {
	c, work := directCommandCLI(t)
	c.SetPolicyAutoMode(true)
	sink := &directSink{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan DirectCommandRPCResult, 1)
	startedAt := time.Now()
	go func() {
		// The child of the shell outlives a kill of the shell alone.
		res, _ := c.RunDirectCommandRPC(ctx, "@command touch started.txt; sleep 60; touch finished.txt", sink)
		done <- res
	}()
	deadline := time.Now().Add(10 * time.Second)
	for !exists(filepath.Join(work, "started.txt")) {
		if time.Now().After(deadline) {
			t.Fatal("the command never started")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case res := <-done:
		if !res.Canceled || res.Message != "" || len(res.History) != 0 {
			t.Fatalf("a cancelled run reports nothing: %+v", res)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("cancel did not stop the command")
	}
	if time.Since(startedAt) > 30*time.Second {
		t.Fatal("the run waited for the command instead of stopping it")
	}
	if exists(filepath.Join(work, "finished.txt")) {
		t.Fatal("the command kept running after the cancel")
	}
	if len(sink.ends) != 1 || sink.ends[0].Status != agentevents.StatusFailed {
		t.Fatalf("the tool call must be closed: %+v", sink.ends)
	}
}

// A turn cancelled while the dialog is open runs nothing.
func TestRunDirectCommandRPC_CancelledBeforeApproval(t *testing.T) {
	c, work := directCommandCLI(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, _ := c.RunDirectCommandRPC(ctx, "@command touch made.txt", &askingSink{decision: agentevents.PermissionAllowOnce})
	if !res.Canceled || exists(filepath.Join(work, "made.txt")) {
		t.Fatalf("cancelled turn: %+v", res)
	}
}

func TestDirectCommandMessage_FencesOutputWithBackticks(t *testing.T) {
	msg := directCommandMessage("cat doc.md", "```go\nx\n```\n", nil)
	if !strings.HasPrefix(msg, "````\n$ cat doc.md\n") || !strings.HasSuffix(msg, "\n````") {
		t.Fatalf("message = %q", msg)
	}
	if got := directCommandMessage("true", "", nil); !strings.Contains(got, i18n.T("acp.command_empty_output")) {
		t.Fatalf("empty output: %q", got)
	}
}

func TestCappedOutput_KeepsTheHeadAndCountsTheRest(t *testing.T) {
	out := &cappedOutput{max: 5}
	for _, chunk := range []string{"abc", "defg", "hij"} {
		if n, err := out.Write([]byte(chunk)); n != len(chunk) || err != nil {
			t.Fatalf("Write(%q) = %d, %v", chunk, n, err)
		}
	}
	got := out.String()
	if !strings.HasPrefix(got, "abcde\n") || !strings.Contains(got, i18n.T("acp.direct.output_truncated", 5)) {
		t.Fatalf("got %q", got)
	}
}

// Without a usable user shell the command still runs, in the platform shell.
func TestDirectCommandInvocation_FallsBackWithoutAUserShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX fallback")
	}
	t.Setenv("SHELL", "")
	name, args := directCommandInvocation("echo hi")
	if name != "sh" || len(args) != 2 || args[0] != "-c" || args[1] != "echo hi" {
		t.Fatalf("got %q %q", name, args)
	}
	t.Setenv("SHELL", "/no/such/shell-binary")
	if name, _ := directCommandInvocation("echo hi"); name != "sh" {
		t.Fatalf("got %q", name)
	}
}
