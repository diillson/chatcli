/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import "testing"

func TestParseDirectCommand(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want directCommand
	}{
		{"plain command", "ls -la", directCommand{shell: "ls -la"}},
		{"question sends to the model without --ai", "go test ./... > why is this failing?",
			directCommand{shell: "go test ./...", question: "why is this failing?", sendToAI: true}},
		{"--ai alone", "--ai cat /var/log/nginx/error.log", directCommand{shell: "cat /var/log/nginx/error.log", sendToAI: true}},
		{"--ai with question", "--ai kubectl get pods > which ones are failing?",
			directCommand{shell: "kubectl get pods", question: "which ones are failing?", sendToAI: true}},
		{"legacy -ai flag", "-ai ls", directCommand{shell: "ls", sendToAI: true}},
		{"interactive", "-i vim notes.txt", directCommand{shell: "vim notes.txt", interactive: true}},
		{"interactive long form with --ai", "--interactive --ai top", directCommand{shell: "top", interactive: true, sendToAI: true}},
		{"flags in the other order", "--ai -i top", directCommand{shell: "top", interactive: true, sendToAI: true}},

		// Flags are only flags before the command.
		{"-ai inside the command is the command's own flag", "ls -ai /tmp", directCommand{shell: "ls -ai /tmp"}},
		{"-ai inside a word", "docker run my-ai-tool --verbose", directCommand{shell: "docker run my-ai-tool --verbose"}},
		{"-i inside the command", "grep -i error app.log", directCommand{shell: "grep -i error app.log"}},

		// Every other '>' belongs to the shell.
		{"stderr merge", "make build 2>&1", directCommand{shell: "make build 2>&1"}},
		{"glued redirect", "ls >out.txt", directCommand{shell: "ls >out.txt"}},
		{"append redirect", "echo done >> build.log", directCommand{shell: "echo done >> build.log"}},
		{"redirect then question", "make 2>&1 > what broke?", directCommand{shell: "make 2>&1", question: "what broke?", sendToAI: true}},
		{"single-quoted comparison", "awk '$1 > 5' data.txt", directCommand{shell: "awk '$1 > 5' data.txt"}},
		{"double-quoted arrow", `grep "a > b" src.ts`, directCommand{shell: `grep "a > b" src.ts`}},
		{"quoted then question", `grep "a > b" src.ts > where is it used?`,
			directCommand{shell: `grep "a > b" src.ts`, question: "where is it used?", sendToAI: true}},
		{"escaped quote inside double quotes", `echo "say \"hi > there\"" > translate`,
			directCommand{shell: `echo "say \"hi > there\""`, question: "translate", sendToAI: true}},
		{"escaped operator", `echo a \> b`, directCommand{shell: `echo a \> b`}},
		{"backtick substitution", "echo `date > /dev/null`", directCommand{shell: "echo `date > /dev/null`"}},
		{"jsonpath", `kubectl get pods -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}'`,
			directCommand{shell: `kubectl get pods -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}'`}},
		{"question keeps its own >", "git log > is a > b here?", directCommand{shell: "git log", question: "is a > b here?", sendToAI: true}},
		{"trailing operator with no question", "ls >", directCommand{shell: "ls"}},
		{"no command", "> explain", directCommand{question: "explain", sendToAI: true}},
		{"empty", "   ", directCommand{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseDirectCommand(tc.raw); got != tc.want {
				t.Fatalf("parseDirectCommand(%q)\n got %+v\nwant %+v", tc.raw, got, tc.want)
			}
		})
	}
}

func TestDirectCommandLine(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantCmd bool
	}{
		{"@command ls -la", "ls -la", true},
		{"  @command   go test ./...  ", "go test ./...", true},
		{"@COMMAND ls", "ls", true},
		{"@command\tls", "ls", true},
		// Text that only mentions the command is a normal message.
		{"o que o @command ls faz?", "", false},
		{"explique: @command --ai cat x > resuma", "", false},
		{"@command", "", false},
		{"@commands list", "", false},
		{"@commander ls", "", false},
		{"", "", false},
	}
	for _, tc := range cases {
		got, ok := directCommandLine(tc.in)
		if ok != tc.wantCmd || got != tc.want {
			t.Errorf("directCommandLine(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.wantCmd)
		}
	}
}

// An "@command" line with nothing to run reports it instead of handing the
// shell an empty command.
func TestExecuteDirectCommand_EmptyCommandDoesNotRun(t *testing.T) {
	cli := newTestCLI()
	cli.executeDirectCommand("> explain")
	if len(cli.history) != 0 || cli.lastCommandOutput != "" {
		t.Fatalf("nothing must run or be recorded, history=%d output=%q", len(cli.history), cli.lastCommandOutput)
	}
}
