/*
 * ChatCLI - coder format guard tests.
 * Copyright (c) 2024 Edilson Freitas. License: Apache-2.0.
 */

package cli

import (
	"strings"
	"testing"
)

func TestLooksLikeCodeInsteadOfAction_AgentCallWithHashLinesExempt(t *testing.T) {
	// Real-world shape: squad dispatch whose task embeds Python file contents,
	// including comment lines starting with "# " at column zero. The old
	// inline guard matched ^[$#]\s+ against the whole response and rejected
	// the dispatch with a FORMAT ERROR before it was ever parsed.
	resp := `<agent_call agent="coder" task="Crie os arquivos abaixo.

ARQUIVO app/core/init.py - conteudo:

# core
ARQUIVO app/services/init.py - conteudo:

# services" />`
	if looksLikeCodeInsteadOfAction(resp) {
		t.Fatal("agent_call payload with hash-comment lines must not be flagged as loose code")
	}
}

func TestLooksLikeCodeInsteadOfAction_AgentCallWithFenceExempt(t *testing.T) {
	resp := "<agent_call agent=\"coder\" task=\"Documente com:\n```go\nfunc main() {}\n```\" />"
	if looksLikeCodeInsteadOfAction(resp) {
		t.Fatal("agent_call payload with a markdown fence must not be flagged as loose code")
	}
}

// The reported case: the user asks for a command to run themselves. The
// reply is a fenced block and nothing else, and it must stand.
func TestLooksLikeCodeInsteadOfAction_HandedOverCommandStands(t *testing.T) {
	for name, resp := range map[string]string{
		"bare shell block":    "```bash\nbtop\n```",
		"one line of context": "Open the monitor with:\n```bash\nbtop\n```\nPress q to leave.",
		"snippet to read":     "Here is the shape:\n```go\npackage main\n```",
		"finished task list":  "<plan>\n1. [✓] Read the config\n2. [x] Patch it\n</plan>\nDone. To check:\n```bash\ngo test ./...\n```",
		"markdown heading":    "# Result\nAll files created.",
		"prompt-style line":   "Run this:\n$ go build ./...\nthen check the output",
	} {
		if looksLikeCodeInsteadOfAction(resp) {
			t.Errorf("%s: a reply for the user to run or read must not be flagged", name)
		}
	}
}

func TestLooksLikeCodeInsteadOfAction_ExecuteBlockFlagged(t *testing.T) {
	resp := "I will list the files.\n```execute:shell\nls -la\n```"
	if !looksLikeCodeInsteadOfAction(resp) {
		t.Fatal("an execute block is an action in the wrong format and must be flagged")
	}
}

func TestLooksLikeCodeInsteadOfAction_AnnouncedWorkNotRunFlagged(t *testing.T) {
	resp := "<plan>\n1. Create main.go\n2. Run the tests\n</plan>\n```go\npackage main\n```"
	if !looksLikeCodeInsteadOfAction(resp) {
		t.Fatal("pending steps next to a code block, with nothing run, must be flagged")
	}
	oneLine := "<plan>Create hello.py that prints hi.</plan>\n```python\nprint('hi')\n```"
	if !looksLikeCodeInsteadOfAction(oneLine) {
		t.Fatal("a one-line plan next to a code block, with nothing run, must be flagged")
	}
	legacy := "<reasoning>\n1. [✓] Read the file\n2. Write the fix\n3. Run the tests\n</reasoning>\n```go\npackage main\n```"
	if !looksLikeCodeInsteadOfAction(legacy) {
		t.Fatal("the <reasoning> spelling of the plan must be read too")
	}
}

func TestLooksLikeCodeInsteadOfAction_PlainProseClean(t *testing.T) {
	if looksLikeCodeInsteadOfAction("All files created successfully. The API is ready.") {
		t.Fatal("plain prose must not be flagged")
	}
	if looksLikeCodeInsteadOfAction("<plan>\n1. Create main.go\n2. Run the tests\n</plan>\nWhich module name should I use?") {
		t.Fatal("a question with no code must not be flagged")
	}
}

// The correction must offer the way out for a command the user wants to run
// themselves; the old text only said "use a tool call", which made the agent
// execute it.
func TestCodeInsteadOfActionFeedback_NamesBothWaysOut(t *testing.T) {
	if !strings.HasPrefix(codeInsteadOfActionFeedback, "FORMAT ERROR:") {
		t.Fatal("the history trimmer deduplicates corrections by the FORMAT ERROR prefix")
	}
	for _, want := range []string{"<tool_call", "do NOT run it", "fenced block"} {
		if !strings.Contains(codeInsteadOfActionFeedback, want) {
			t.Errorf("correction is missing %q", want)
		}
	}
}

// A run that keeps putting code where an action was due is corrected a
// bounded number of times, then the reply stands; a turn that acts or a clean
// reply starts the count again.
func TestLooseCodeGuard_BoundedAndReset(t *testing.T) {
	bad := "```execute:shell\nls\n```"
	var g looseCodeGuard
	for i := 1; i <= maxLooseCodeCorrections; i++ {
		if !g.shouldCorrect(bad) {
			t.Fatalf("correction %d must be sent", i)
		}
		if g.corrections != i {
			t.Fatalf("count = %d, want %d", g.corrections, i)
		}
	}
	if g.shouldCorrect(bad) {
		t.Fatal("past the bound the reply must stand")
	}
	if !g.shouldCorrect(bad) {
		t.Fatal("a reply that stood starts the count again")
	}
	g.reset()
	if g.corrections != 0 {
		t.Fatal("reset must clear the count")
	}
	if g.shouldCorrect("```bash\nbtop\n```") {
		t.Fatal("a command handed to the user must never be corrected")
	}
}

// In /coder a fenced shell block is text for the user; in /agent it is the
// action syntax and still becomes a command block.
func TestActionCommandBlocks_CoderLeavesShellBlocksAsText(t *testing.T) {
	resp := "```bash\nbtop\n```"
	coder := &AgentMode{cli: &ChatCLI{}, isCoderMode: true}
	if blocks := coder.actionCommandBlocks(resp); len(blocks) != 0 {
		t.Fatalf("coder mode must not turn a shell block into a command, got %d", len(blocks))
	}
	agentMode := &AgentMode{cli: &ChatCLI{}}
	if blocks := agentMode.actionCommandBlocks(resp); len(blocks) != 1 {
		t.Fatalf("agent mode must keep reading shell blocks as commands, got %d", len(blocks))
	}
}

// The per-turn reminder opens with the choice between handing over and
// doing the work, and keeps the rules for acting.
func TestCoderTurnReminder_LeadsWithTheChoice(t *testing.T) {
	handOver := strings.Index(coderTurnReminder, "run or read THEMSELVES")
	act := strings.Index(coderTurnReminder, "you MUST respond with a short <plan>")
	if handOver < 0 || act < 0 || handOver > act {
		t.Fatalf("hand-over must come before the rules for acting (hand-over=%d, act=%d)", handOver, act)
	}
	for _, want := range []string{"do NOT run it or write it to a file", "NEVER put a code block", "SINGLE response", "single-line args"} {
		if !strings.Contains(coderTurnReminder, want) {
			t.Errorf("reminder is missing %q", want)
		}
	}
}

// Each mode gets its own reminder: /agent keeps execute blocks as its action
// syntax and must not be told to hand commands over.
func TestTurnReminder_PerMode(t *testing.T) {
	if got := turnReminder(true); got != coderTurnReminder {
		t.Fatal("coder mode must get the coder reminder")
	}
	agentText := turnReminder(false)
	if !strings.Contains(agentText, "/AGENT MODE") || !strings.Contains(agentText, "execute:<type>") {
		t.Fatalf("agent mode must keep its own reminder, got %q", agentText)
	}
	if strings.Contains(agentText, "THEMSELVES") {
		t.Fatal("the hand-over rule belongs to coder mode only")
	}
}

// The prompts must teach the hand-over, or the guard is the only thing that
// knows about it.
func TestCoderPrompts_TeachHandingOver(t *testing.T) {
	for name, prompt := range map[string]string{"full": CoderSystemPrompt, "persona": CoderFormatInstructions} {
		low := strings.ToLower(prompt)
		if !strings.Contains(low, "run or read themselves") || !strings.Contains(low, "do not run it") {
			t.Errorf("%s coder prompt does not describe handing a command over to the user", name)
		}
	}
}

func invokeBlock(tool, params string) string {
	return "<" + "invoke name=\"" + tool + "\">\n" + params + "\n</" + "invoke>"
}

func param(name, value string) string {
	return "<" + "parameter name=\"" + name + "\">" + value + "</" + "parameter>"
}

// The shapes a coder-mode response took when function-call markup leaked
// instead of a tool call: a call in the right structure but the wrong format,
// a tool that does not exist, noise between the blocks, a write cut short and
// a degenerate run of closers.
func TestLooksLikeLeakedToolMarkup_ObservedShapes(t *testing.T) {
	closer := "</" + "invoke>"
	cases := map[string]string{
		"valid structure, wrong format": invokeBlock("@coder", param("cmd", "exec")+"\n"+param("args", `{"cmd":"ls trajectories | head"}`)),
		"tool that does not exist":      invokeBlock("bash", param("command", "cd trajectories/abc && jq . trajectory.json")) + "\n_placeholder\n",
		"noise between blocks": invokeBlock("@coder", param("cmd", "exec")) + "\n_placeholder\n\n\n" +
			invokeBlock("@coder", param("cmd", "exec")) + "\n_placeholder",
		"truncated write":    `..."end_state_index": 3}]}` + "\nEOF\"}</" + "parameter>\n" + closer + "\n_placeholder\n",
		"only stray closers": "\n" + strings.Repeat(closer+"\n", 6),
		"namespaced":         "<" + "ns:invoke name=\"@coder\">" + param("cmd", "exec") + "</" + "ns:invoke>",
	}
	for name, resp := range cases {
		if !looksLikeLeakedToolMarkup(resp) {
			t.Errorf("%s: leaked markup not detected in %q", name, resp)
		}
	}
}

// Responses that talk about the format, or use the right one, must not be
// treated as leaks: an explanation inside code, a valid tool call, plain prose
// that mentions the word, and a single stray closer.
func TestLooksLikeLeakedToolMarkup_NotFlagged(t *testing.T) {
	block := invokeBlock("@coder", param("cmd", "exec"))
	cases := map[string]string{
		"plain prose":            "I will invoke the build and then report the parameters it printed.",
		"valid tool call":        `<tool_call name="@coder" args='{"cmd":"exec","args":{"cmd":"ls"}}' />`,
		"fenced explanation":     "The older format looks like this:\n```xml\n" + block + "\n```\nChatCLI uses <tool_call> instead.",
		"inline code mention":    "Do not write `<" + "invoke name=\"x\">` here; use a tool_call tag.",
		"one stray closer":       "done </" + "invoke> end",
		"empty":                  "",
		"final answer with tags": "<plan>\n- [x] 1. Read the file\n</plan>\nThe value is 42.",
	}
	for name, resp := range cases {
		if looksLikeLeakedToolMarkup(resp) {
			t.Errorf("%s: wrongly flagged: %q", name, resp)
		}
	}
}

// The correction tells the model nothing ran, names the tool the markup
// pointed at, and shows the format that executes; it never repeats the markup.
func TestLeakedToolMarkupFeedback(t *testing.T) {
	resp := invokeBlock("bash", param("command", "ls"))
	got := leakedToolMarkupFeedback(resp)
	for _, want := range []string{"FORMAT ERROR", "Nothing was executed", `"bash"`, "<tool_call", `"cmd":"exec"`} {
		if !strings.Contains(got, want) {
			t.Errorf("feedback missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "<"+"invoke") || strings.Contains(got, "</"+"invoke") {
		t.Errorf("feedback must not echo the leaked markup:\n%s", got)
	}
	// Without a named tool (a bare run of closers) it still corrects.
	if g := leakedToolMarkupFeedback(strings.Repeat("</"+"invoke>\n", 4)); !strings.Contains(g, "Nothing was executed") || strings.Contains(g, "named") {
		t.Errorf("unexpected feedback for bare closers: %s", g)
	}
}

func TestMaxLeakedMarkupCorrectionsIsBounded(t *testing.T) {
	if maxLeakedMarkupCorrections < 1 || maxLeakedMarkupCorrections > 5 {
		t.Fatalf("the bound must stay small, got %d", maxLeakedMarkupCorrections)
	}
}
