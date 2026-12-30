/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"regexp"
	"strings"

	"github.com/diillson/chatcli/cli/agent"
	"github.com/diillson/chatcli/cli/agent/workers"
)

// executeFenceRe matches the opening of an execute block, the action syntax
// of /agent mode. /coder never runs it, so there it is always an action
// written in the wrong format, never something handed to the user.
var executeFenceRe = regexp.MustCompile("(?m)^[ \\t]*```execute:")

// planStepRe matches a numbered step of a plan block, the same shape the
// task tracker reads as a task.
var planStepRe = regexp.MustCompile(`^\d+\.?\s*\S`)

// maxLooseCodeCorrections bounds how many times in a row a coder-mode run
// sends back a response that put code where an action was due. Past it the
// response stands: the guard reads shapes, not intent, and a run that keeps
// arguing with what the user asked for is worse than a reply left as text.
const maxLooseCodeCorrections = 2

// codeInsteadOfActionFeedback is the model-facing correction. It names both
// ways out, because the guard cannot tell which one the user wanted, and a
// correction that only said "use a tool call" turned "give me the command"
// into the agent running that command.
const codeInsteadOfActionFeedback = "FORMAT ERROR: your reply announced work (a <plan> or an execute block) but ran nothing. " +
	"In /coder mode an action runs only through <tool_call>. " +
	"If you are doing the work, resend it as <plan> followed by <tool_call> tags; for a shell command: " +
	"<tool_call name=\"@coder\" args='{\"cmd\":\"exec\",\"args\":{\"cmd\":\"your command\"}}' />. " +
	"If the user asked for the command or the code to run or read themselves, do NOT run it: answer with it in a plain fenced block tagged with its language, with no <plan>."

// planAnnouncesWork reports whether a plan block still has something to do:
// a one-line plan, which names the action about to be taken, or a task list
// with at least one step not marked done. A task list with every step done
// is the summary of finished work.
func planAnnouncesWork(plan string) bool {
	if strings.TrimSpace(plan) == "" {
		return false
	}
	steps, pending := 0, 0
	for _, line := range strings.Split(plan, "\n") {
		line = strings.TrimSpace(line)
		if !planStepRe.MatchString(line) {
			continue
		}
		steps++
		low := strings.ToLower(line)
		if !strings.Contains(low, "[x]") && !strings.Contains(low, "[✓]") && !strings.Contains(low, "[✔]") {
			pending++
		}
	}
	return steps == 0 || pending > 0
}

// looksLikeCodeInsteadOfAction reports whether a coder-mode response that
// carried no tool calls put code where an action was due.
//
// A fenced block alone does not count. The user may have asked for a command
// to run themselves or for a snippet to read, and that answer is a fenced
// block with no tool call; rejecting every fence made the run refuse the
// request, and the correction then pushed the model into executing the very
// command the user wanted to run by hand. Two shapes show the model meant to
// act: an execute block, which is /agent's action syntax, and a plan with
// work still to do next to a code block, with none of it run. The plan is
// the declaration of intent: the prompts ask for it before every action and
// tell the model to leave it out when handing something over, and that is
// what the models do.
//
// Responses carrying <agent_call> tags are exempt: their task attributes
// legitimately embed code and markdown fences, and the squad dispatch block
// is the intended consumer of that text. Malformed agent_call tags remain
// covered by the dispatch block's own CountAgentCallTags feedback.
func looksLikeCodeInsteadOfAction(aiResponse string) bool {
	if workers.CountAgentCallTags(aiResponse) > 0 {
		return false
	}
	if !strings.Contains(aiResponse, "```") {
		return false
	}
	if executeFenceRe.MatchString(aiResponse) {
		return true
	}
	return planAnnouncesWork(extractPlanBlock(aiResponse))
}

// coderTurnReminder is the anchor appended to every /coder turn. It opens
// with the choice between handing something over and doing the work, because
// the anchor is the last thing the model reads: with that choice buried
// mid-sentence, a smaller model ran the command, or wrote the example to a
// file, when the user had only asked to be given it.
const coderTurnReminder = "REMINDER (/CODER MODE): First decide what the user asked for. " +
	"(A) A command or a snippet to run or read THEMSELVES (\"give me the command\", \"which command do I use\", \"show me an example\"): answer with it in a fenced code block tagged with its language, with no <plan> and no <tool_call>, and do NOT run it or write it to a file. " +
	"(B) Anything else is work for you to do: you MUST respond with a short <plan> (the actions you will take, 2-6 lines) then emit one or more <tool_call name=\"@coder\" args=\"...\" />, and NEVER put a code block (```) in place of a tool_call. " +
	"CRITICAL: Emit ALL independent tool_calls in a SINGLE response. Do NOT split independent reads/searches/writes into separate turns. " +
	"If you need to read 3 files, emit 3 tool_calls NOW, not one per turn. Use <agent_call> for 3+ independent tasks when available. " +
	"For write/patch: single-line args are MANDATORY; content is a JSON string (\\n for newlines), base64 only for binary or escape-heavy content."

// agentTurnReminder is the anchor appended to every /agent turn.
const agentTurnReminder = "REMINDER (/AGENT MODE): You can use tools via <tool_call name=\"@tool\" args=\"...\" /> when appropriate. " +
	"CRITICAL: Emit ALL independent operations in a SINGLE response. Do NOT waste turns on things that could run in parallel. " +
	"For shell commands, use ```execute:<type>``` blocks (shell/git/docker/kubectl...). " +
	"Avoid destructive commands without clear warnings and alternatives."

// turnReminder returns the anchor for a turn of the given mode.
func turnReminder(coderMode bool) string {
	if coderMode {
		return coderTurnReminder
	}
	return agentTurnReminder
}

// looseCodeGuard counts, within one run, the consecutive responses sent back
// for putting code where an action was due.
type looseCodeGuard struct {
	corrections int
}

// reset clears the count; a turn that acts calls it.
func (g *looseCodeGuard) reset() {
	g.corrections = 0
}

// shouldCorrect reports whether a response that carried no tool calls goes
// back to the model, and counts it. A response that is fine, or one past the
// bound, stands and clears the count.
func (g *looseCodeGuard) shouldCorrect(aiResponse string) bool {
	if g.corrections < maxLooseCodeCorrections && looksLikeCodeInsteadOfAction(aiResponse) {
		g.corrections++
		return true
	}
	g.corrections = 0
	return false
}

// actionCommandBlocks returns the command blocks of a response that the loop
// runs. /coder acts only through tool calls: there a fenced shell block is
// text for the user, a command they asked to run themselves, never something
// to execute, and the format guard already answered an execute block.
func (a *AgentMode) actionCommandBlocks(aiResponse string) []CommandBlock {
	if a.isCoderMode {
		return nil
	}
	return a.extractCommandBlocks(aiResponse)
}

// maxLeakedMarkupCorrections bounds how many times in a row a coder-mode run
// answers a response that leaked tool-call markup with a correction before
// letting the response stand. The detection and the correction are shared
// with the worker loop (scheduled runs, bots, squad workers).
const maxLeakedMarkupCorrections = agent.MaxLeakedMarkupCorrections

// looksLikeLeakedToolMarkup reports whether a coder-mode response that
// carried no tool calls contains function-call markup chatcli does not run.
func looksLikeLeakedToolMarkup(aiResponse string) bool {
	return agent.LooksLikeLeakedToolMarkup(aiResponse)
}

// leakedToolMarkupFeedback is the model-facing correction for such a response.
func leakedToolMarkupFeedback(aiResponse string) string {
	return agent.LeakedToolMarkupFeedback(aiResponse)
}
