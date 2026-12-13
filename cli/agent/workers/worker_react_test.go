package workers

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/diillson/chatcli/cli/agent"
	"github.com/diillson/chatcli/models"
	"go.uber.org/zap"
)

func TestRunWorkerReAct_SingleTurnNoTools(t *testing.T) {
	client := &mockLLMClient{responses: []string{"Here is the final answer."}}
	logger := zap.NewNop()
	config := WorkerReActConfig{
		MaxTurns:        5,
		SystemPrompt:    "You are a test agent.",
		AllowedCommands: []string{"read"},
		ReadOnly:        true,
	}

	result, err := RunWorkerReAct(context.Background(), config, "do something", client, nil, NewSkillSet(), nil, logger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if !strings.Contains(result.Output, "final answer") {
		t.Errorf("expected output to contain final answer, got: %s", result.Output)
	}
	if result.CallID == "" {
		t.Error("expected non-empty CallID")
	}
	if result.Duration <= 0 {
		t.Error("expected positive duration")
	}
}

func TestRunWorkerReAct_DefaultMaxTurns(t *testing.T) {
	client := &mockLLMClient{responses: []string{"done"}}
	logger := zap.NewNop()
	config := WorkerReActConfig{
		MaxTurns:     0, // should default to DefaultWorkerMaxTurns
		SystemPrompt: "test",
	}

	result, err := RunWorkerReAct(context.Background(), config, "task", client, nil, NewSkillSet(), nil, logger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestRunWorkerReAct_LLMError(t *testing.T) {
	client := &errorLLMClient{err: fmt.Errorf("connection refused")}
	logger := zap.NewNop()
	config := WorkerReActConfig{
		MaxTurns:     3,
		SystemPrompt: "test",
	}

	result, err := RunWorkerReAct(context.Background(), config, "task", client, nil, NewSkillSet(), nil, logger)
	if err == nil {
		t.Fatal("expected error")
	}
	if result == nil {
		t.Fatal("expected non-nil result even on error")
	}
	if result.Error == nil {
		t.Error("expected error in result")
	}
}

func TestRunWorkerReAct_ContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	client := &mockLLMClient{responses: []string{"should not reach"}}
	logger := zap.NewNop()
	config := WorkerReActConfig{
		MaxTurns:     5,
		SystemPrompt: "test",
	}

	result, err := RunWorkerReAct(ctx, config, "task", client, nil, NewSkillSet(), nil, logger)
	if err == nil {
		t.Fatal("expected context error")
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestRunWorkerReAct_BlockedCommand(t *testing.T) {
	response := `<tool_call name="@coder" args="exec --cmd ls" />`
	client := &mockLLMClient{responses: []string{response, "Done, command was blocked."}}
	logger := zap.NewNop()
	config := WorkerReActConfig{
		MaxTurns:        5,
		SystemPrompt:    "test",
		AllowedCommands: []string{"read"},
		ReadOnly:        false,
	}

	result, err := RunWorkerReAct(context.Background(), config, "run ls", client, nil, NewSkillSet(), nil, logger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(result.Output, "BLOCKED") {
		t.Errorf("expected BLOCKED in output, got: %s", result.Output)
	}
}

func TestRunWorkerReAct_ReadOnlyBlocksWrite(t *testing.T) {
	response := `<tool_call name="@coder" args="write --file test.go --content hello" />`
	client := &mockLLMClient{responses: []string{response, "Blocked."}}
	logger := zap.NewNop()
	config := WorkerReActConfig{
		MaxTurns:        5,
		SystemPrompt:    "test",
		AllowedCommands: []string{"write", "read"},
		ReadOnly:        true,
	}

	result, err := RunWorkerReAct(context.Background(), config, "write file", client, nil, NewSkillSet(), nil, logger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(result.Output, "read-only") {
		t.Errorf("expected read-only block in output, got: %s", result.Output)
	}
}

func TestRunWorkerReAct_WithToolExecution(t *testing.T) {
	response1 := `<tool_call name="@coder" args="read --file worker_react_test.go" />`
	response2 := "I read the file. Done."
	client := &mockLLMClient{responses: []string{response1, response2}}
	logger := zap.NewNop()
	lockMgr := NewFileLockManager()
	config := WorkerReActConfig{
		MaxTurns:        5,
		SystemPrompt:    "test",
		AllowedCommands: []string{"read"},
		ReadOnly:        true,
	}

	result, err := RunWorkerReAct(context.Background(), config, "read a file", client, lockMgr, NewSkillSet(), nil, logger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected result")
	}
	if len(result.ToolCalls) == 0 {
		t.Error("expected at least one tool call recorded")
	}
}

func TestRunWorkerReAct_WriteLockAcquired(t *testing.T) {
	response1 := `<tool_call name="@coder" args='{"cmd":"write","args":{"file":"/tmp/test_lock.go","content":"pkg"}}' />`
	response2 := "Done writing."
	client := &mockLLMClient{responses: []string{response1, response2}}
	logger := zap.NewNop()
	lockMgr := NewFileLockManager()
	config := WorkerReActConfig{
		MaxTurns:        5,
		SystemPrompt:    "test",
		AllowedCommands: []string{"write", "read"},
		ReadOnly:        false,
	}

	result, err := RunWorkerReAct(context.Background(), config, "write file", client, lockMgr, NewSkillSet(), nil, logger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected result")
	}
}

func TestRunWorkerReAct_MaxTurnsReached(t *testing.T) {
	toolResponse := `<tool_call name="@coder" args="read --file main.go" />`
	responses := make([]string, 20)
	for i := range responses {
		responses[i] = toolResponse
	}
	client := &mockLLMClient{responses: responses}
	logger := zap.NewNop()
	config := WorkerReActConfig{
		MaxTurns:        3,
		SystemPrompt:    "test",
		AllowedCommands: []string{"read"},
		ReadOnly:        true,
	}

	result, err := RunWorkerReAct(context.Background(), config, "infinite task", client, nil, NewSkillSet(), nil, logger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected result")
	}
	if len(result.ToolCalls) != 3 {
		t.Errorf("expected 3 tool calls for 3 turns, got %d", len(result.ToolCalls))
	}
}

// --- parseCoderToolCall tests ---

func TestParseCoderToolCall_JSON(t *testing.T) {
	tc := agent.ToolCall{Name: "@coder", Args: `{"cmd":"read","args":{"file":"main.go"}}`}
	cmd, args, err := parseCoderToolCall(tc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd != "read" {
		t.Errorf("expected cmd 'read', got '%s'", cmd)
	}
	found := false
	for _, a := range args {
		if a == "main.go" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected 'main.go' in args, got %v", args)
	}
}

func TestParseCoderToolCall_JSONCmdOnly(t *testing.T) {
	tc := agent.ToolCall{Name: "@coder", Args: `{"cmd":"tree","args":"invalid"}`}
	cmd, args, err := parseCoderToolCall(tc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd != "tree" {
		t.Errorf("expected cmd 'tree', got '%s'", cmd)
	}
	if args != nil {
		t.Errorf("expected nil args for non-map args, got %v", args)
	}
}

func TestParseCoderToolCall_CLI(t *testing.T) {
	tc := agent.ToolCall{Name: "@coder", Args: "read --file main.go"}
	cmd, args, err := parseCoderToolCall(tc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd != "read" {
		t.Errorf("expected cmd 'read', got '%s'", cmd)
	}
	if len(args) != 2 || args[0] != "--file" || args[1] != "main.go" {
		t.Errorf("expected ['--file', 'main.go'], got %v", args)
	}
}

func TestParseCoderToolCall_Empty(t *testing.T) {
	tc := agent.ToolCall{Name: "@coder", Args: ""}
	_, _, err := parseCoderToolCall(tc)
	if err == nil {
		t.Error("expected error for empty args")
	}
}

func TestParseCoderToolCall_JSONMultipleArgs(t *testing.T) {
	tc := agent.ToolCall{Name: "@coder", Args: `{"cmd":"search","args":{"term":"func","dir":".","glob":"*.go"}}`}
	cmd, args, err := parseCoderToolCall(tc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd != "search" {
		t.Errorf("expected cmd 'search', got '%s'", cmd)
	}
	if len(args) < 4 {
		t.Errorf("expected at least 4 args, got %d: %v", len(args), args)
	}
}

// --- isWriteCommand tests ---

func TestIsWriteCommand(t *testing.T) {
	writeCommands := []string{"write", "patch", "exec", "test", "rollback", "clean"}
	for _, cmd := range writeCommands {
		if !isWriteCommand(cmd) {
			t.Errorf("expected %q to be a write command", cmd)
		}
	}

	readCommands := []string{"read", "tree", "search", "git-status", "git-diff"}
	for _, cmd := range readCommands {
		if isWriteCommand(cmd) {
			t.Errorf("expected %q to NOT be a write command", cmd)
		}
	}
}

// --- extractFilePathFromArgs tests ---

func TestExtractFilePathFromArgs_JSON(t *testing.T) {
	args := `{"cmd":"write","args":{"file":"/tmp/test.go","content":"hello"}}`
	path := extractFilePathFromArgs(args)
	if path != "/tmp/test.go" {
		t.Errorf("expected '/tmp/test.go', got '%s'", path)
	}
}

func TestExtractFilePathFromArgs_CLI(t *testing.T) {
	args := "write --file /tmp/test.go --content hello"
	path := extractFilePathFromArgs(args)
	if path != "/tmp/test.go" {
		t.Errorf("expected '/tmp/test.go', got '%s'", path)
	}
}

func TestExtractFilePathFromArgs_CLIShortFlag(t *testing.T) {
	args := "write -f /tmp/test.go"
	path := extractFilePathFromArgs(args)
	if path != "/tmp/test.go" {
		t.Errorf("expected '/tmp/test.go', got '%s'", path)
	}
}

func TestExtractFilePathFromArgs_NoFile(t *testing.T) {
	args := "tree --dir ."
	path := extractFilePathFromArgs(args)
	if path != "" {
		t.Errorf("expected empty path, got '%s'", path)
	}
}

func TestExtractFilePathFromArgs_FlagAtEnd(t *testing.T) {
	args := "write --file"
	path := extractFilePathFromArgs(args)
	if path != "" {
		t.Errorf("expected empty path for flag at end, got '%s'", path)
	}
}

// --- helpers ---

// errorLLMClient always returns an error.
type errorLLMClient struct {
	err error
}

func (c *errorLLMClient) GetModelName() string { return "error-mock" }
func (c *errorLLMClient) SendPrompt(_ context.Context, _ string, _ []models.Message, _ int) (string, error) {
	return "", c.err
}

// Ensure imports are used.
var _ = time.Millisecond

// The answer is kept apart from what the tools printed.
func TestRunWorkerReAct_KeepsTheFinalAnswerApart(t *testing.T) {
	client := &mockLLMClient{responses: []string{
		`<tool_call name="@coder" args='{"cmd":"exec","args":{"cmd":"echo hi"}}' />`,
		"the answer",
	}}
	config := WorkerReActConfig{MaxTurns: 5, SystemPrompt: "test", AllowedCommands: []string{"exec"}}
	result, err := RunWorkerReAct(context.Background(), config, "do it", client, NewFileLockManager(), NewSkillSet(), denyAllPolicy{}, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	if got := result.Metadata[MetadataFinalAnswer]; got != "the answer" {
		t.Errorf("final answer = %q", got)
	}
	if !strings.Contains(result.Output, "BLOCKED BY POLICY") || !strings.Contains(result.Output, "the answer") {
		t.Errorf("the output still carries everything, got %q", result.Output)
	}
}

// Whoever starts a loop can watch its tool calls: what was called, how it
// ended, when and for how long.
func TestRunWorkerReAct_ReportsItsToolCalls(t *testing.T) {
	run := func(policy PolicyChecker) []ToolEvent {
		var mu sync.Mutex
		var seen []ToolEvent
		ctx := WithToolObserver(context.Background(), func(e ToolEvent) {
			mu.Lock()
			seen = append(seen, e)
			mu.Unlock()
		})
		client := &mockLLMClient{responses: []string{
			`<tool_call name="@coder" args='{"cmd":"exec","args":{"cmd":"echo hi"}}' />`,
			"the answer",
		}}
		config := WorkerReActConfig{MaxTurns: 5, SystemPrompt: "test", AllowedCommands: []string{"exec"}}
		if _, err := RunWorkerReAct(ctx, config, "do it", client, NewFileLockManager(), NewSkillSet(), policy, zap.NewNop()); err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		defer mu.Unlock()
		return seen
	}
	blocked := run(denyAllPolicy{})
	if len(blocked) != 1 || blocked[0].Tool != "@coder exec" || blocked[0].Status != ToolStatusBlocked ||
		blocked[0].Args != "echo hi" || blocked[0].Started.IsZero() {
		t.Fatalf("a refused call is reported as blocked, got %+v", blocked)
	}
	if ran := run(nil); len(ran) != 1 || ran[0].Status != ToolStatusOK || !strings.Contains(ran[0].Output, "hi") {
		t.Fatalf("a call that ran is reported with what it printed, got %+v", ran)
	}
	for raw, want := range map[string]string{
		`{"cmd":"read","args":{"file":"a.go","start":1}}`: `{"file":"a.go","start":1}`,
		`--file a.go`:    `--file a.go`,
		`{"cmd":"tree"}`: `{"cmd":"tree"}`,
	} {
		if got := observedToolArgs(resolvedToolCall{RawArgs: raw}); got != want {
			t.Errorf("args of %s: got %s, want %s", raw, got, want)
		}
	}
	if got := observedToolArgs(resolvedToolCall{Args: []string{"--file", "a.go"}}); got != "--file a.go" {
		t.Errorf("a call with no raw text is its argv, got %q", got)
	}
	if WithToolObserver(context.Background(), nil) != context.Background() {
		t.Error("no observer, no new context")
	}
}

type denyAllPolicy struct{}

func (denyAllPolicy) CheckAndPrompt(context.Context, string, string) (bool, string) {
	return false, "refused for the test"
}
