/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cli

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/diillson/chatcli/cli/agent"
	llmclient "github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/pkg/persona"
	"github.com/diillson/chatcli/pkg/pulse"
	"go.uber.org/zap"
)

// decisionWatch returns a reader of the decisions made after it was
// created. Decisions are journaled whether or not anything records, so the
// tests read the journal and never need the bus on.
func decisionWatch(t *testing.T) func() []pulse.Event {
	t.Helper()
	seq := func(ev pulse.Event) uint64 {
		n, _ := strconv.ParseUint(strings.TrimPrefix(ev.ID, "decision-"), 10, 64)
		return n
	}
	var mark uint64
	for _, ev := range pulse.Default().RecentDecisions(0) {
		if s := seq(ev); s > mark {
			mark = s
		}
	}
	return func() []pulse.Event {
		var out []pulse.Event
		for _, ev := range pulse.Default().RecentDecisions(0) {
			if seq(ev) > mark {
				out = append(out, ev)
			}
		}
		return out
	}
}

// pick returns the decisions about one subject in one area.
func pick(evs []pulse.Event, area, subject string) []pulse.Event {
	var out []pulse.Event
	for _, ev := range evs {
		if ev.Name == area && ev.Attrs["subject"] == subject {
			out = append(out, ev)
		}
	}
	return out
}

func wantDecision(t *testing.T, ev pulse.Event, verdict, reason string, evidence map[string]string) {
	t.Helper()
	if ev.Kind != pulse.KindDecision || ev.Attrs["verdict"] != verdict || ev.Attrs["reason"] != reason {
		t.Fatalf("decision = %s/%s %+v, want %s/%s", ev.Attrs["verdict"], ev.Attrs["reason"], ev.Attrs, verdict, reason)
	}
	for k, v := range evidence {
		if ev.Attrs[k] != v {
			t.Fatalf("evidence %s = %q, want %q (%+v)", k, ev.Attrs[k], v, ev.Attrs)
		}
	}
}

// The life of one skill in a run, as a person watching would read it:
// activated by a trigger, noticed again, aged out, held in cooldown, back.
func TestSkillDecisionsTellTheWholeLifeOfASkill(t *testing.T) {
	a := newRescanFixture(t, map[string]string{"helm-authoring": rescanFixtureHelm})
	read := decisionWatch(t)

	a.rescanSkillsMidLoop("I will write a Helm chart for the service", 0)
	got := pick(read(), pulse.AreaSkill, "helm-authoring")
	if len(got) != 1 {
		t.Fatalf("activation: %d decisions: %+v", len(got), got)
	}
	wantDecision(t, got[0], pulse.VerdictUsed, skillWhyTrigger, map[string]string{
		"at": skillAtMidLoop, "trigger": "helm chart", "body": "inline", "turn": "1",
	})

	// The trigger lingers in the model's reasoning: explained once, not on
	// every turn it stays there.
	a.rescanSkillsMidLoop("the helm chart needs values", 1)
	a.rescanSkillsMidLoop("still on the helm chart", 2)
	got = pick(read(), pulse.AreaSkill, "helm-authoring")
	if len(got) != 2 {
		t.Fatalf("a lingering trigger must be reported once: %+v", got)
	}
	wantDecision(t, got[1], pulse.VerdictSkipped, skillReasonAlreadyActive, map[string]string{"turn": "2"})

	age := agent.DefaultSkillAgingConfig().TurnsBeforeCollapse
	a.releaseCollapsedSkills([]string{"helm-authoring"}, 7)
	got = pick(read(), pulse.AreaSkill, "helm-authoring")
	wantDecision(t, got[2], pulse.VerdictDropped, skillReasonAgedOut, map[string]string{
		"age_turns": strconv.Itoa(age), "until_turn": strconv.Itoa(7 + age + 1), "turn": "8",
	})

	a.rescanSkillsMidLoop("the helm chart again", 8)
	a.rescanSkillsMidLoop("the helm chart again", 9)
	got = pick(read(), pulse.AreaSkill, "helm-authoring")
	if len(got) != 4 {
		t.Fatalf("cooldown must be reported once: %+v", got)
	}
	wantDecision(t, got[3], pulse.VerdictSkipped, skillReasonCooldown, map[string]string{"until_turn": strconv.Itoa(7 + age + 1)})

	a.rescanSkillsMidLoop("back to the helm chart", 7+age)
	got = pick(read(), pulse.AreaSkill, "helm-authoring")
	wantDecision(t, got[len(got)-1], pulse.VerdictUsed, skillWhyTrigger, map[string]string{"turn": strconv.Itoa(7 + age + 1)})
}

func TestSkillDecisionSaysWhenABodyWasHeldBackByTheRunBudget(t *testing.T) {
	a := newRescanFixture(t, map[string]string{"helm-authoring": rescanFixtureHelm})
	a.skillCharsInjected = skillRunBudget() + 1
	read := decisionWatch(t)

	a.rescanSkillsMidLoop("writing a helm chart", 3)
	got := pick(read(), pulse.AreaSkill, "helm-authoring")
	if len(got) != 1 {
		t.Fatalf("decisions = %+v", got)
	}
	wantDecision(t, got[0], pulse.VerdictReduced, skillReasonRunBudget, map[string]string{"body": "pointer", "why": skillWhyTrigger})
	if got[0].Attrs["body_chars"] == "" || got[0].Attrs["budget"] == "" {
		t.Fatalf("a held-back body reports its size and the budget: %+v", got[0].Attrs)
	}
}

func TestSkillDecisionNamesThePathGlobAndTheTurnCap(t *testing.T) {
	skills := map[string]string{"go-test-style": rescanFixtureGoTest}
	for i := 0; i < maxSkillsPerMidLoopInjection+1; i++ {
		name := "cap-" + strconv.Itoa(i)
		skills[name] = "---\nname: " + name + "\ndescription: d\ntriggers:\n  - zebra\n---\nbody " + name
	}
	a := newRescanFixture(t, skills)
	read := decisionWatch(t)

	a.rescanSkillsMidLoop(`{"file":"pkg/x/thing_test.go"}`, 0)
	got := pick(read(), pulse.AreaSkill, "go-test-style")
	if len(got) != 1 {
		t.Fatalf("decisions = %+v", got)
	}
	wantDecision(t, got[0], pulse.VerdictUsed, skillWhyPath, map[string]string{"glob": "**/*_test.go"})
	for k, v := range got[0].Attrs {
		if strings.Contains(v, "thing_test.go") {
			t.Fatalf("the file that matched is not metadata and must not be reported: %s=%s", k, v)
		}
	}

	a.rescanSkillsMidLoop("a zebra appears", 1)
	var used, capped int
	for _, ev := range read() {
		if !strings.HasPrefix(ev.Attrs["subject"], "cap-") {
			continue
		}
		switch ev.Attrs["reason"] {
		case skillWhyTrigger:
			used++
		case skillReasonTurnCap:
			capped++
			if ev.Attrs["cap"] != strconv.Itoa(maxSkillsPerMidLoopInjection) {
				t.Fatalf("cap evidence = %+v", ev.Attrs)
			}
		}
	}
	if used != maxSkillsPerMidLoopInjection || capped != 1 {
		t.Fatalf("used=%d capped=%d", used, capped)
	}
}

func TestRunStartSkillDecisionsSeparatePinnedFromMatched(t *testing.T) {
	cli, _ := newPipelineCLI(t, map[string]string{
		"alpha": "---\nname: alpha\ndescription: trigger on alpha\ntriggers: [\"alpha\"]\n---\nalpha body\n",
		"bravo": "---\nname: bravo\ndescription: pinned skill\n---\nbravo body\n",
	})
	cli.skillHandler.Pin("bravo")
	a := &AgentMode{cli: cli, logger: zap.NewNop()}
	read := decisionWatch(t)

	a.buildAgentSkillBlocks("query mentioning alpha", "")
	evs := read()
	bravo, alpha := pick(evs, pulse.AreaSkill, "bravo"), pick(evs, pulse.AreaSkill, "alpha")
	if len(bravo) != 1 || len(alpha) != 1 {
		t.Fatalf("bravo=%+v alpha=%+v", bravo, alpha)
	}
	wantDecision(t, bravo[0], pulse.VerdictUsed, skillWhyPinned, map[string]string{"at": skillAtRunStart, "body": "inline"})
	wantDecision(t, alpha[0], pulse.VerdictUsed, skillWhyTrigger, map[string]string{"at": skillAtRunStart, "trigger": "alpha"})
	if bravo[0].Attrs["turn"] != "" {
		t.Fatalf("a run-start decision has no turn: %+v", bravo[0].Attrs)
	}

	// The same run again in the same conversation: the body is still on
	// screen, so the skill activates but its body is not paid for twice.
	cli.history = []models.Message{{Role: "system", Content: "alpha body"}}
	a.buildAgentSkillBlocks("query mentioning alpha", "")
	alpha = pick(read(), pulse.AreaSkill, "alpha")
	wantDecision(t, alpha[len(alpha)-1], pulse.VerdictReduced, skillReasonInHistory, map[string]string{"body": "repeat"})
}

func TestManualSkillIsADecisionOfItsOwn(t *testing.T) {
	cli, _ := newPipelineCLI(t, nil)
	cli.pendingManualSkill = &persona.Skill{Name: "release-notes", Content: "write them"}
	a := &AgentMode{cli: cli, logger: zap.NewNop()}
	read := decisionWatch(t)

	a.applyManualSkillAndCommandHints("")
	got := pick(read(), pulse.AreaSkill, "release-notes")
	if len(got) != 1 {
		t.Fatalf("decisions = %+v", got)
	}
	wantDecision(t, got[0], pulse.VerdictUsed, skillWhyManual, map[string]string{"at": skillAtRunStart})
	decideSkillUsed("", 0, skillAtChatTurn, skillWhyManual, nil) // nil skill: nothing to say
}

func TestChatSkillBlocksReportDeliveryAndBudget(t *testing.T) {
	read := decisionWatch(t)
	big := &persona.Skill{Name: "big-one", Content: strings.Repeat("x", 500)}
	small := &persona.Skill{Name: "small-one", Content: "tiny"}
	bare := &persona.Skill{Name: "bare-one"}

	delivery := skillDelivery{Parent: "turn-9", Turn: -1, At: skillAtChatTurn, FixedWhy: skillWhyPinned}
	if _, ok := pinnedSkillBlockObserved([]*persona.Skill{small, big, bare}, 100, delivery.observer(), skillFilesOnDisk); !ok {
		t.Fatal("expected a block")
	}
	evs := read()
	wantDecision(t, pick(evs, pulse.AreaSkill, "small-one")[0], pulse.VerdictUsed, skillWhyPinned, map[string]string{"body": "inline"})
	held := pick(evs, pulse.AreaSkill, "big-one")[0]
	wantDecision(t, held, pulse.VerdictReduced, skillReasonBlockBudget, map[string]string{"body": "pointer", "budget": "100", "spent": "4", "body_chars": "500"})
	if held.Parent != "turn-9" {
		t.Fatalf("a chat decision hangs from its turn: %+v", held)
	}
	wantDecision(t, pick(evs, pulse.AreaSkill, "bare-one")[0], pulse.VerdictUsed, skillWhyPinned, map[string]string{"body": "none"})

	// Unobserved rendering stays silent and identical.
	if a, b := buildPinnedSkillInjectionBlockLimited([]*persona.Skill{small}, 100), mustBlock(t, small); a != b {
		t.Fatalf("observing changed the block:\n%s\n---\n%s", a, b)
	}
}

func mustBlock(t *testing.T, s *persona.Skill) string {
	t.Helper()
	block, ok := pinnedSkillBlockObserved([]*persona.Skill{s}, 100, func(skillRendering) {}, skillFilesOnDisk)
	if !ok {
		t.Fatal("expected a block")
	}
	return block.Text
}

func TestSkillMatchFallsBackWhenNoRuleCanBeNamed(t *testing.T) {
	why, ev := skillMatch(nil, "x", nil)
	if why != skillWhyMatched || ev != nil {
		t.Fatalf("nil skill = %q %+v", why, ev)
	}
	why, ev = skillMatch(&persona.Skill{Name: "n", Triggers: persona.StringList{"deploy"}}, "nothing relevant", nil)
	if why != skillWhyMatched || ev != nil {
		t.Fatalf("no match = %q %+v", why, ev)
	}
}

func TestTurnStateIsEmittedOnlyWhenItChanges(t *testing.T) {
	cliObj, _ := newRoutingTestCLI()
	a := &AgentMode{cli: cliObj, logger: zap.NewNop(), isCoderMode: true}
	a.injectedSkillNames = map[string]bool{"zeta": true, "alpha": true}
	a.skillCollapseTurn = map[string]int{"old": 0, "ancient": -100}
	a.skillCharsInjected = 1234
	a.skillEffortHint = llmclient.EffortHigh
	read := decisionWatch(t)

	a.decideTurnState(2)
	a.decideTurnState(2) // nothing changed: nothing new to read
	states := pick(read(), pulse.AreaState, "")
	if len(states) != 1 {
		t.Fatalf("%d state events, want 1: %+v", len(states), states)
	}
	st := states[0].Attrs
	want := map[string]string{
		"mode": "coder", "team": "solo", "effort": "high", "skills_active": "alpha,zeta", "skills_cooldown": "old",
		"skill_chars": "1234", "skill_budget": strconv.Itoa(skillRunBudget()), "agents_launched": "0", "turn": "3",
	}
	for k, v := range want {
		if st[k] != v {
			t.Fatalf("state[%s] = %q, want %q (%+v)", k, st[k], v, st)
		}
	}
	if !strings.Contains(st["model"], ":") || st["verdict"] != "" {
		t.Fatalf("state = %+v", st)
	}

	a.injectedSkillNames["new-skill"] = true
	a.decideTurnState(3)
	if states = pick(read(), pulse.AreaState, ""); len(states) != 2 || !strings.Contains(states[1].Attrs["skills_active"], "new-skill") {
		t.Fatalf("a change in what the model sees must be reported: %+v", states)
	}
	(*AgentMode)(nil).decideTurnState(0)
	(*AgentMode)(nil).decide(pulse.AreaLoop, "run", pulse.VerdictBlocked, loopReasonMaxTurns, nil)
}

func TestJoinNamesIsSortedAndBounded(t *testing.T) {
	if joinNames(nil, 100) != "" {
		t.Fatal("no names, no value")
	}
	if got := joinNames([]string{"b", "a"}, 100); got != "a,b" {
		t.Fatalf("got %q", got)
	}
	var many []string
	for i := 0; i < 50; i++ {
		many = append(many, "skill-"+strconv.Itoa(100+i))
	}
	got := joinNames(many, 64)
	if len(got) > 64 || !strings.HasPrefix(got, "skill-100,skill-101") || !strings.Contains(got, " +") {
		t.Fatalf("got %q (%d bytes)", got, len(got))
	}
	left, _ := strconv.Atoi(got[strings.LastIndex(got, "+")+1:])
	if shown := strings.Count(got, "skill-"); shown+left != 50 {
		t.Fatalf("shown %d + left out %d != 50", shown, left)
	}
}

func TestTurnModelAndEffortAreReportedWhenTheyChange(t *testing.T) {
	cliObj, _ := newRoutingTestCLI()
	a := &AgentMode{cli: cliObj, logger: zap.NewNop()}
	read := decisionWatch(t)
	ctx := context.Background()

	a.clientAndCtxForTurn(ctx)
	a.clientAndCtxForTurn(ctx)
	evs := read()
	var models []pulse.Event
	for _, ev := range evs {
		if ev.Name == pulse.AreaModel {
			models = append(models, ev)
		}
	}
	if len(models) != 1 {
		t.Fatalf("a steady session model is one decision and no effort: %+v", models)
	}
	wantDecision(t, models[0], pulse.VerdictUsed, modelReasonSession, map[string]string{"source": pulseRouteSession})

	a.decideTurnModel(pulseRouteSkill, llmclient.ModelRoutingResolution{Provider: "openai", Model: "gpt-x", Changed: true})
	a.decideTurnModel(pulseRouteSkill, llmclient.ModelRoutingResolution{UserMessage: "model not available"})
	a.decideTurnModel(pulseRouteOverride, llmclient.ModelRoutingResolution{Provider: "openai", Model: "gpt-y", Changed: true})
	a.decideTurnEffort("high", modelReasonSkillHint)
	a.decideTurnEffort("high", modelReasonSkillHint)
	a.decideTurnEffort("", modelReasonThinkingOverride)

	evs = read()
	swapped := pick(evs, pulse.AreaModel, "OPENAI:gpt-x")
	wantDecision(t, swapped[0], pulse.VerdictChanged, modelReasonSkillHint, nil)
	var dropped, override bool
	for _, ev := range evs {
		dropped = dropped || (ev.Attrs["verdict"] == pulse.VerdictSkipped && ev.Attrs["reason"] == modelReasonHintUnavailable)
		override = override || (ev.Attrs["subject"] == "OPENAI:gpt-y" && ev.Attrs["reason"] == modelReasonRouteOverride)
	}
	if !dropped || !override {
		t.Fatalf("dropped=%v override=%v in %+v", dropped, override, evs)
	}
	effort := pick(evs, pulse.AreaModel, "effort")
	if len(effort) != 2 {
		t.Fatalf("effort decisions = %+v", effort)
	}
	// The run began on the provider's default, so the hint is a change.
	wantDecision(t, effort[0], pulse.VerdictChanged, modelReasonSkillHint, map[string]string{"effort": "high"})
	wantDecision(t, effort[1], pulse.VerdictChanged, modelReasonThinkingOverride, map[string]string{"effort": "provider-default"})
}

func TestSkillUseIsEvidenceAtRunEnd(t *testing.T) {
	a := &AgentMode{logger: zap.NewNop(), runTurns: 6}
	read := decisionWatch(t)
	a.decideSkillUse(map[string]skillUse{
		"followed":     {Measurable: true, Used: true},
		"ignored":      {Measurable: true},
		"unmeasurable": {},
	})
	evs := read()
	wantDecision(t, pick(evs, pulse.AreaSkill, "followed")[0], pulse.VerdictUsed, skillReasonToolRan, map[string]string{"at": skillAtRunEnd, "turn": "6"})
	wantDecision(t, pick(evs, pulse.AreaSkill, "ignored")[0], pulse.VerdictSkipped, skillReasonToolNeverRan, nil)
	if len(pick(evs, pulse.AreaSkill, "unmeasurable")) != 0 {
		t.Fatal("a skill that declares no tools gives no evidence either way")
	}
}

func TestRefusalDecisionsExplainTheResendAndTheGiveUp(t *testing.T) {
	t.Setenv(refusalFallbackEnv, "off")
	cliObj, _ := newRoutingTestCLI()
	cliObj.unattended = true
	a := &AgentMode{cli: cliObj, logger: zap.NewNop(), runTurns: 4}
	read := decisionWatch(t)

	for i := 0; i < agentRefusalMaxRetries; i++ {
		if !a.resendTurnAfter(context.Background(), refusalErr(), nil) {
			t.Fatalf("refusal %d should resend", i+1)
		}
	}
	if a.resendTurnAfter(context.Background(), refusalErr(), nil) {
		t.Fatal("past the budget the run gives up")
	}
	evs := read()
	retries := pick(evs, pulse.AreaLoop, "turn")
	if len(retries) != agentRefusalMaxRetries {
		t.Fatalf("retries = %+v", retries)
	}
	wantDecision(t, retries[0], pulse.VerdictChanged, loopReasonRefusedRetry, map[string]string{"attempt": "1", "turn": "4"})
	gaveUp := pick(evs, pulse.AreaLoop, "run")
	if len(gaveUp) != 1 {
		t.Fatalf("give-up = %+v", gaveUp)
	}
	wantDecision(t, gaveUp[0], pulse.VerdictBlocked, loopReasonRefusedNoFallback, nil)
	if gaveUp[0].Status != pulse.StatusBlocked {
		t.Fatalf("status = %q", gaveUp[0].Status)
	}
}

func TestWindowPressureDecisionsAreReportedWhenTheyFlip(t *testing.T) {
	a := &AgentMode{cli: &ChatCLI{}, logger: zap.NewNop()}
	read := decisionWatch(t)

	a.decideRewritePressure(true) // allowed and was allowed: nothing to say
	a.decideRewritePressure(false)
	a.decideRewritePressure(false)
	a.decideRewritePressure(true)
	got := pick(read(), pulse.AreaContext, "window_rewrites")
	if len(got) != 2 {
		t.Fatalf("decisions = %+v", got)
	}
	wantDecision(t, got[0], pulse.VerdictSkipped, loopReasonRewritesDeferred, nil)
	wantDecision(t, got[1], pulse.VerdictUsed, loopReasonRewritesResumed, nil)

	// No cost tracker: nothing is warm, so compaction is never deferred.
	if a.compactionDeferred(CompactConfig{}) {
		t.Fatal("no warm cache, no deferral")
	}
	if len(pick(read(), pulse.AreaContext, "compaction")) != 0 {
		t.Fatal("a compaction that is not deferred is not a decision here")
	}
}

func TestSkipAfterFailureIsADecision(t *testing.T) {
	a := &AgentMode{cli: &ChatCLI{}, logger: zap.NewNop(), runTurns: 2}
	read := decisionWatch(t)
	var out strings.Builder
	a.skipAfterFailure(1, agent.ToolCall{Name: "@coder"}, &out, nil)
	got := pick(read(), pulse.AreaTool, "@coder")
	if len(got) != 1 {
		t.Fatalf("decisions = %+v", got)
	}
	wantDecision(t, got[0], pulse.VerdictSkipped, toolReasonEarlierFailure, map[string]string{"turn": "2"})
}
