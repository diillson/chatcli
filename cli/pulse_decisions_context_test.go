/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/diillson/chatcli/cli/agent/quality"
	"github.com/diillson/chatcli/cli/agent/workers"
	llmclient "github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/pkg/pulse"
	"go.uber.org/zap"
)

// One agent or several, side by side or alone: the dispatch says which.
func TestDispatchDecisionsSayHowManyAndHow(t *testing.T) {
	a := &AgentMode{}
	read := decisionWatch(t)

	a.decideDispatch([]workers.AgentCall{{Agent: "dx-solo"}})
	solo := pick(read(), pulse.AreaDelegate, "dx-solo")
	if len(solo) != 1 {
		t.Fatalf("one decision: %+v", solo)
	}
	wantDecision(t, solo[0], pulse.VerdictUsed, delegateReasonAgentCall, map[string]string{"of": "1", "mode": "sequential"})

	a.decideDispatch([]workers.AgentCall{{Agent: "dx-pair"}, {Agent: "dx-pair"}})
	pair := pick(read(), pulse.AreaDelegate, "dx-pair")
	if len(pair) != 2 {
		t.Fatalf("one decision per agent: %+v", pair)
	}
	wantDecision(t, pair[1], pulse.VerdictUsed, delegateReasonAgentCall, map[string]string{"call": "2", "of": "2", "mode": "parallel"})
}

// "Why did it not plan?" has two honest answers: planning is off, or the
// task did not score as complex enough — with the score and the bar.
func TestPlanFirstSkipSaysWhy(t *testing.T) {
	read := decisionWatch(t)
	a := &AgentMode{qualityConfig: quality.Config{PlanFirst: quality.PlanFirstConfig{Mode: "off"}}}
	a.decidePlanFirstSkipped("rename a variable")
	a.qualityConfig.PlanFirst = quality.PlanFirstConfig{Mode: "auto", ComplexityThreshold: 99}
	a.decidePlanFirstSkipped("rename a variable")

	got := pick(read(), pulse.AreaRoute, "plan-first")
	if len(got) != 2 {
		t.Fatalf("two decisions: %+v", got)
	}
	wantDecision(t, got[0], pulse.VerdictSkipped, routeReasonPlanFirstOff, nil)
	wantDecision(t, got[1], pulse.VerdictSkipped, routeReasonBelowComplexity, map[string]string{"threshold": "99"})
	if got[1].Attrs["complexity"] == "" {
		t.Fatalf("the score is the evidence: %+v", got[1].Attrs)
	}

	if planFirstReason(true, true) != routeReasonPlanDryRun || planFirstReason(true, false) != routeReasonPlanForced || planFirstReason(false, false) != routeReasonPlanAuto {
		t.Fatal("the reason a plan runs")
	}
}

func TestToolSearchDecisions(t *testing.T) {
	a := deferAgent(t)
	a.deferrableTools = []models.ToolDefinition{deferrable("jira_issue", "Fetch a Jira issue by key")}
	read := decisionWatch(t)

	a.handleFindTools(models.ToolCall{Name: workers.FindToolsName, Arguments: map[string]interface{}{"query": "jira_issue"}})
	a.handleFindTools(models.ToolCall{Name: workers.FindToolsName, Arguments: map[string]interface{}{"query": "quantum teleportation"}})

	got := pick(read(), pulse.AreaTool, workers.FindToolsName)
	if len(got) != 2 {
		t.Fatalf("two searches: %+v", got)
	}
	wantDecision(t, got[0], pulse.VerdictUsed, toolReasonSearched, map[string]string{"loaded": "jira_issue", "deferred_remaining": "0"})
	wantDecision(t, got[1], pulse.VerdictSkipped, toolReasonNoMatch, nil)
	for _, ev := range got {
		for _, v := range ev.Attrs {
			if strings.Contains(v, "quantum") {
				t.Fatal("what the model searched for is not metadata")
			}
		}
	}
}

func TestCoderHandoffDecisions(t *testing.T) {
	cli := &ChatCLI{logger: zap.NewNop()}
	read := decisionWatch(t)
	captureStdout(t, func() {
		cli.noteCoderHandoff("fix the parser tests")
		cli.consumeCoderHandoffAnswer("")
		cli.pendingCoderHandoff = "fix the parser tests"
		cli.consumeCoderHandoffAnswer("n")
		cli.pendingCoderHandoff = "fix the parser tests"
		cli.consumeCoderHandoffAnswer("explain the parser first")
	})
	got := pick(read(), pulse.AreaRoute, "coder")
	if len(got) != 4 {
		t.Fatalf("proposal and three answers: %+v", got)
	}
	wantDecision(t, got[0], pulse.VerdictUsed, routeReasonHandoffProposed, nil)
	wantDecision(t, got[1], pulse.VerdictChanged, routeReasonHandoffAccepted, nil)
	wantDecision(t, got[2], pulse.VerdictSkipped, routeReasonHandoffDeclined, nil)
	wantDecision(t, got[3], pulse.VerdictSkipped, routeReasonHandoffIgnored, nil)
	for _, ev := range got {
		for _, v := range ev.Attrs {
			if strings.Contains(v, "parser") {
				t.Fatal("the task text is not metadata")
			}
		}
	}
}

func TestChatEffortDecisionOnlyWhenTheEngineLoweredIt(t *testing.T) {
	read := decisionWatch(t)
	if decideChatEffort(context.Background(), llmclient.EffortUnset, llmclient.EffortUnset) != llmclient.EffortUnset {
		t.Fatal("unchanged effort passes through")
	}
	if got := pick(read(), pulse.AreaModel, "effort"); len(got) != 0 {
		t.Fatalf("nothing changed, nothing to explain: %+v", got)
	}
	if decideChatEffort(context.Background(), llmclient.EffortUnset, llmclient.EffortLow) != llmclient.EffortLow {
		t.Fatal("routed effort passes through")
	}
	got := pick(read(), pulse.AreaModel, "effort")
	if len(got) != 1 {
		t.Fatalf("one decision: %+v", got)
	}
	wantDecision(t, got[0], pulse.VerdictChanged, routeReasonTrivialPrompt, map[string]string{"effort": string(llmclient.EffortLow)})
}

// Memory that stayed out says which of the four reasons kept it out.
func TestAutoRecallDecisionsSayWhyMemoryStayedOut(t *testing.T) {
	cli := newAutoRecallCLI(t)
	read := decisionWatch(t)

	cli.memoryAutoRecallBlock([]string{"embed", "windows", "paths"})
	cli.memoryAutoRecallBlock(nil)
	cli.memoryAutoRecallBlock([]string{"kubernetes", "istio"})
	t.Setenv("CHATCLI_MEMORY_AUTORECALL", "off")
	cli.memoryAutoRecallBlock([]string{"embed"})

	got := pick(read(), pulse.AreaMemory, recallSubjectMemory)
	if len(got) != 4 {
		t.Fatalf("four turns, four decisions: %+v", got)
	}
	wantDecision(t, got[0], pulse.VerdictUsed, recallReasonRecalled, nil)
	if got[0].Attrs["facts"] == "0" || got[0].Attrs["chars"] == "0" {
		t.Fatalf("what was injected, by count: %+v", got[0].Attrs)
	}
	wantDecision(t, got[1], pulse.VerdictSkipped, recallReasonNoHints, nil)
	wantDecision(t, got[2], pulse.VerdictSkipped, recallReasonNothingRelevant, map[string]string{"chars": "0"})
	wantDecision(t, got[3], pulse.VerdictSkipped, recallReasonOff, nil)
	for _, ev := range got {
		for _, v := range ev.Attrs {
			if strings.Contains(v, "forward slashes") || strings.Contains(v, "istio") {
				t.Fatal("recalled facts and hints are not metadata")
			}
		}
	}
}

func TestSessionRecallDecisions(t *testing.T) {
	c := newSessionRecallCLI(t)
	read := decisionWatch(t)

	if c.sessionAutoRecallBlock(nil, "o que a gente fez na sessão anterior sobre o delegate?") == "" {
		t.Fatal("fixture: a referential question recalls")
	}
	c.sessionAutoRecallBlock([]string{"zzqx-nothing-matches-this"}, "")

	got := pick(read(), pulse.AreaMemory, recallSubjectSessions)
	if len(got) != 2 {
		t.Fatalf("two turns, two decisions: %+v", got)
	}
	wantDecision(t, got[0], pulse.VerdictUsed, recallReasonRecalled, map[string]string{"referential": "true"})
	if got[1].Attrs["verdict"] != pulse.VerdictSkipped {
		t.Fatalf("nothing matched: %+v", got[1])
	}
	for _, v := range got[0].Attrs {
		if strings.Contains(v, "autosave") || strings.Contains(v, "delegate") {
			t.Fatal("session names and the question are not metadata")
		}
	}
}

func TestFoldedAttachmentsNameOnlyAsContent(t *testing.T) {
	read := decisionWatch(t)
	decideFolded("run-dx", 3, []string{"private-notes", "private-kb"})
	got := pick(read(), pulse.AreaContext, "attached context")
	if len(got) != 2 {
		t.Fatalf("one decision per folded attachment: %+v", got)
	}
	wantDecision(t, got[0], pulse.VerdictReduced, contextReasonPrefixBudget, map[string]string{"turn": "3"})
	if got[0].Parent != "run-dx" {
		t.Fatalf("parent: %+v", got[0])
	}
	for _, ev := range got {
		for _, v := range ev.Attrs {
			if strings.Contains(v, "private") {
				t.Fatalf("a name the user gave travels only as content: %+v", ev.Attrs)
			}
		}
	}
}

func TestChatRoundCapsAndMemoryMode(t *testing.T) {
	read := decisionWatch(t)
	decideChatRoundCaps(context.Background(), chatExceptionCalls{kb: `{"q":"SECRET"}`, pull: "{}"})
	decideChatRoundCaps(context.Background(), chatExceptionCalls{})
	evs := read()
	kb, pull := pick(evs, pulse.AreaTool, "knowledge"), pick(evs, pulse.AreaTool, "context_pull")
	if len(kb) != 1 || len(pull) != 1 || len(pick(evs, pulse.AreaTool, "memory")) != 0 {
		t.Fatalf("only the calls left pending were capped: %+v", evs)
	}
	wantDecision(t, kb[0], pulse.VerdictBlocked, toolReasonRoundCap, nil)
	for _, v := range kb[0].Attrs {
		if strings.Contains(v, "SECRET") {
			t.Fatal("tool arguments are not metadata")
		}
	}

	decideMemoryMode(context.Background(), memModeIndex, memModeIndex)
	decideMemoryMode(context.Background(), memModeIndex, "full")
	mode := pick(read(), pulse.AreaMemory, "mode")
	if len(mode) != 1 {
		t.Fatalf("only a mode that could not be honored is a decision: %+v", mode)
	}
	wantDecision(t, mode[0], pulse.VerdictChanged, recallReasonIndexNeedsTool, map[string]string{"mode": "full"})
}
