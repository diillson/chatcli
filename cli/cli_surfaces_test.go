/*
 * ChatCLI - Commands that only read, on the surfaces with no prompt
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"context"
	"testing"

	"github.com/diillson/chatcli/cli/plugins"
	"go.uber.org/zap"
)

// An argv call reaches the capability check joined into one string. Read
// as one word, no plugin recognized its subcommand, and `chatcli tool @bot
// show --name x` asked for an approval a read never needs.
func TestCapabilityArgsLetAReadBeRecognized(t *testing.T) {
	bot := plugins.NewBuiltinBotPlugin()
	for raw, readOnly := range map[string]bool{
		"list":                               true,
		"show --name repo-pulse":             true,
		"logs --name repo-pulse":             true,
		`show {"name":"a b"}`:                true,
		`{"cmd":"logs","args":{"name":"x"}}`: true,
		"run --name repo-pulse":              false,
		"delete --name repo-pulse":           false,
		`create {"name":"x","when":"every 1h","instructions":"y"}`: false,
		"": false,
	} {
		if got := plugins.IsReadOnly(bot, capabilityArgs(raw)); got != readOnly {
			t.Errorf("%q: read-only = %v, want %v (args %q)", raw, got, readOnly, capabilityArgs(raw))
		}
	}
	if got := capabilityArgs(`{"cmd":"list"}`); len(got) != 1 {
		t.Errorf("a JSON envelope stays one element, got %q", got)
	}
	if got := capabilityArgs(`query --id "unterminated`); len(got) != 1 {
		t.Errorf("args that cannot be split stay whole, got %q", got)
	}
}

func TestOneShotRunsBuiltinCommandsFromThePromptOnly(t *testing.T) {
	for prompt, want := range map[string]string{
		"/bot list":          "/bot list",
		"  /jobs  ":          "/jobs",
		"/switch":            "/provider",
		"/switch --model x":  "/switch --model x",
		"/moa compare this":  "",
		"/agent do it":       "",
		"/coder fix it":      "",
		"/exit":              "",
		"/not-a-command":     "",
		"what does /bot do?": "",
		"":                   "",
	} {
		line, ok := oneShotBuiltin(prompt)
		if ok != (want != "") || line != want {
			t.Errorf("%q: got %q, %v; want %q", prompt, line, ok, want)
		}
	}
	c := &ChatCLI{logger: zap.NewNop()}
	if err := c.runOneShotBuiltin(context.Background(), "/bot list"); err == nil {
		t.Error("with no command handler the command cannot run, and says so")
	}
}

func TestGatewayLightCommandKnowsItsSubcommands(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, sub := range []string{"status", "platforms", "stop"} {
		if !GatewayLightCommand(sub) {
			t.Errorf("%s only reads or signals the gateway and must be served", sub)
		}
	}
	for _, sub := range []string{"", "start", "serve", "--status"} {
		if GatewayLightCommand(sub) {
			t.Errorf("%q is not a light command: the caller must refuse it, not start a gateway", sub)
		}
	}
}

// The command runs through the same handler as at the prompt, prints, and
// returns; one that would switch the prompt into a mode cannot run here
// and says so instead of crashing the run.
func TestOneShotBuiltinRunsThroughTheCommandHandler(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	c, _ := newCommandsTestCLI(t)
	var runErr error
	out := captureStdout(t, func() { runErr = c.runOneShotBuiltin(context.Background(), "/help") })
	if runErr != nil || len(out) == 0 {
		t.Fatalf("/help must run and print, got %d bytes, %v", len(out), runErr)
	}
	for _, line := range []string{"/agent do it", "/coder fix it"} {
		_ = captureStdout(t, func() { runErr = c.runOneShotBuiltin(context.Background(), line) })
		if runErr == nil {
			t.Errorf("%s asks for a mode of the prompt: it must be refused with an error", line)
		}
	}
	_ = captureStdout(t, func() { runErr = c.runOneShotBuiltin(context.Background(), "/exit") })
	if runErr != nil {
		t.Errorf("a command that asks to leave is no error on a run that leaves anyway: %v", runErr)
	}
}
