/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package workers

import (
	"context"
	"strings"
	"testing"

	"github.com/diillson/chatcli/cli/agent"
	"go.uber.org/zap"
)

// leakedCall is what a model writes when it falls back to the function-call
// markup it saw in training instead of the tool_call tag: text chatcli does
// not execute.
const leakedCall = "<invoke name=\"@coder\">\n<parameter name=\"cmd\">exec</parameter>\n<parameter name=\"args\">{\"cmd\":\"gh release list\"}</parameter>\n</invoke>"

// The run that showed this: a bot whose answer was the markup itself,
// reported as a success and delivered, with no command run.
func TestRunWorkerReAct_LeakedMarkupIsCorrectedThenSucceeds(t *testing.T) {
	client := &mockLLMClient{responses: []string{leakedCall, "the release is v1.2.3"}}
	config := WorkerReActConfig{MaxTurns: 6, SystemPrompt: "test", AllowedCommands: []string{"read"}, ReadOnly: true}

	result, err := RunWorkerReAct(context.Background(), config, "task", client, nil, NewSkillSet(), nil, zap.NewNop())
	if err != nil {
		t.Fatalf("one leaked turn must be recoverable, got: %v", err)
	}
	if strings.Contains(result.Output, "<invoke") {
		t.Fatalf("the markup must not become the answer: %q", result.Output)
	}
	if !strings.Contains(result.Output, "the release is v1.2.3") {
		t.Fatalf("output = %q, want the answer given after the correction", result.Output)
	}
	if client.turn != 2 {
		t.Fatalf("expected 2 LLM calls (leak + corrected), got %d", client.turn)
	}
}

func TestRunWorkerReAct_PersistentLeakedMarkupFailsTheRun(t *testing.T) {
	client := &mockLLMClient{responses: []string{leakedCall, leakedCall, leakedCall, leakedCall, leakedCall, leakedCall}}
	config := WorkerReActConfig{MaxTurns: 10, SystemPrompt: "test", AllowedCommands: []string{"read"}, ReadOnly: true}

	result, err := RunWorkerReAct(context.Background(), config, "task", client, nil, NewSkillSet(), nil, zap.NewNop())
	if err == nil {
		t.Fatal("a worker that never produces a runnable call must fail, not report success")
	}
	if result == nil || result.Error == nil {
		t.Fatalf("result must carry the error, got %+v", result)
	}
	if strings.Contains(result.Output, "<invoke") {
		t.Fatalf("the markup must not be handed back as output: %q", result.Output)
	}
	if !strings.Contains(err.Error(), "format that does not run") || !strings.Contains(err.Error(), "mock") {
		t.Fatalf("error must name the failure and the model, got: %v", err)
	}
	if want := agent.MaxLeakedMarkupCorrections + 1; client.turn != want {
		t.Fatalf("expected %d LLM calls, got %d", want, client.turn)
	}
}

// A turn budget that ends on a leaked turn fails too, instead of handing the
// markup back as the answer.
func TestRunWorkerReAct_LeakedMarkupOnTheLastTurnFails(t *testing.T) {
	client := &mockLLMClient{responses: []string{leakedCall, leakedCall}}
	config := WorkerReActConfig{MaxTurns: 2, SystemPrompt: "test", AllowedCommands: []string{"read"}, ReadOnly: true}

	if _, err := RunWorkerReAct(context.Background(), config, "task", client, nil, NewSkillSet(), nil, zap.NewNop()); err == nil {
		t.Fatal("running out of turns on leaked markup must fail")
	}
}

// An answer that explains the format inside code is an answer.
func TestRunWorkerReAct_MarkupInsideCodeIsAnAnswer(t *testing.T) {
	answer := "Some models write `<invoke name=\"x\">` instead of the tool_call tag."
	client := &mockLLMClient{responses: []string{answer}}
	config := WorkerReActConfig{MaxTurns: 4, SystemPrompt: "test", AllowedCommands: []string{"read"}, ReadOnly: true}

	result, err := RunWorkerReAct(context.Background(), config, "task", client, nil, NewSkillSet(), nil, zap.NewNop())
	if err != nil || !strings.Contains(result.Output, "Some models write") || client.turn != 1 {
		t.Fatalf("err=%v turn=%d output=%q", err, client.turn, result.Output)
	}
}
