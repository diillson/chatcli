/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package workers

import (
	"context"
	"strings"

	"github.com/diillson/chatcli/cli/agent/runs"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/pkg/pulse"
)

// Reason tags of the decisions this package makes. They are a contract with
// the views that translate them: a tag is added here, never spelled inline.
const (
	reasonUnknownAgent       = "unknown_agent"       // no agent has that name
	reasonAgentHint          = "agent_hint"          // the agent's own definition asked for this model
	reasonHintUnavailable    = "hint_unavailable"    // the hinted model could not be resolved
	reasonDelegateTool       = "delegate_tool"       // the model handed the task to a subagent
	reasonMaxDepth           = "max_depth"           // agents may not nest any deeper
	reasonAsked              = "asked"               // one agent asked another and waits for the answer
	reasonNotConsultable     = "not_consultable"     // the orchestrator cannot be asked
	reasonSelf               = "self"                // an agent cannot ask itself
	reasonCycle              = "cycle"               // the agent asked is already waiting on this chain
	reasonQuestionCap        = "question_cap"        // the run already asked its quota of questions
	reasonTimeout            = "timeout"             // no answer within the time limit
	reasonNoAnswer           = "no_answer"           // the agent asked returned nothing
	reasonNotAllowed         = "not_allowed"         // the tool is not in this agent's allow list
	reasonReadOnly           = "read_only"           // a read-only agent tried to write
	reasonPermanentlyBlocked = "permanently_blocked" // the same call failed too many times
	reasonTaskMatched        = "task_matched"        // memory, earlier sessions or skills matched the worker's task
	reasonNothingRelevant    = "nothing_relevant"    // nothing matched the worker's task
)

// subjectSessionContext is the block of recalled memory, earlier sessions
// and skills a worker starts with.
const subjectSessionContext = "session context"

// decide reports a decision made on behalf of the run carried by ctx.
func decide(ctx context.Context, area, subject, verdict, reason string, evidence map[string]string) {
	run := runs.FromContext(ctx)
	pulse.Decide(pulse.Decision{
		Area: area, Subject: subject, Verdict: verdict, Reason: reason,
		Parent: run.ID(), Turn: run.Snapshot().Turn, Evidence: evidence,
	})
}

// decideBlockedTools reports the tool calls of a turn that were refused
// before running, each with the rule that refused it.
func decideBlockedTools(ctx context.Context, validated []validatedTC) {
	for _, v := range validated {
		if v.blocked && v.reason != "" {
			decide(ctx, pulse.AreaTool, v.rtc.Subcmd, pulse.VerdictBlocked, v.reason, nil)
		}
	}
}

// shareWorkerThinking publishes a worker's reasoning for one round trip to
// the decisions page: the model's own reasoning blocks and, when the reply
// came with tool calls, what the worker wrote before acting (with no call
// the text is its answer, not its reasoning). The bus drops both unless
// the user asked a viewer for reasoning text; the check comes first so a
// round trip nobody watches pays one atomic load.
func shareWorkerThinking(ctx context.Context, blocks []models.ThinkingBlock, said string, acted bool) {
	if !pulse.ContentShared() {
		return
	}
	run := runs.FromContext(ctx)
	turn := run.Snapshot().Turn
	pulse.Thought(run.ID(), turn, models.ThinkingText(blocks))
	if acted {
		pulse.Thought(run.ID(), turn, strings.TrimSpace(said))
	}
}
