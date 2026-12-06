/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cli

import (
	"sort"
	"strconv"
	"strings"

	"github.com/diillson/chatcli/cli/agent"
	llmclient "github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/pkg/persona"
	"github.com/diillson/chatcli/pkg/pulse"
)

// Decisions are how the engine explains itself (pkg/pulse/decision.go). The
// helpers here keep every call site to one line and one vocabulary: the
// reason tags below are a contract with the views that translate them, so a
// tag is added here, never spelled inline.

// Where in the life of a request a skill decision was made.
const (
	skillAtRunStart = "run-start"
	skillAtMidLoop  = "mid-loop"
	skillAtChatTurn = "chat-turn"
	skillAtWorker   = "worker-task"
	skillAtRunEnd   = "run-end"
)

// Why a skill reached the model.
const (
	skillWhyPinned  = "pinned"  // the user pinned it for the session
	skillWhyManual  = "manual"  // the user invoked it by name
	skillWhyTrigger = "trigger" // one of its trigger phrases matched
	skillWhyPath    = "path"    // one of its path globs matched a file in play
	skillWhyMatched = "matched" // it matched, by a rule this site cannot name
)

// Why a skill was held back, reduced or taken out.
const (
	skillReasonAlreadyActive = "already_active"     // delivered earlier in this run
	skillReasonCooldown      = "cooldown"           // aged out recently; may return after the cooldown
	skillReasonTurnCap       = "turn_cap"           // this turn already activated its quota
	skillReasonWorkerCap     = "worker_cap"         // the worker already carries its quota
	skillReasonBlockBudget   = "block_budget"       // the block's body budget was spent
	skillReasonRunBudget     = "run_budget"         // the run's skill budget was spent
	skillReasonInHistory     = "already_in_history" // the conversation still carries this body
	skillReasonAgedOut       = "aged_out"           // unused for too many turns
	skillReasonToolRan       = "declared_tool_ran"  // a tool the skill declares was executed
	skillReasonToolNeverRan  = "declared_tools_never_ran"
)

// Why the run loop stopped, retried or corrected a turn.
const (
	loopReasonStagnation        = "stagnation"          // the same actions repeated turn after turn
	loopReasonMaxTurns          = "max_turns"           // the turn limit was reached
	loopReasonOutputCut         = "output_cut"          // the reply hit the output limit; resent with more room
	loopReasonMissingPlan       = "missing_plan"        // coder acted without writing its plan first
	loopReasonLeakedMarkup      = "leaked_tool_markup"  // tool-call markup arrived as plain text
	loopReasonLooseCode         = "loose_code"          // coder answered with code instead of a tool call
	loopReasonToolGuard         = "tool_guard"          // a failing tool pattern earned the model a correction
	loopReasonReplan            = "replan"              // repeated failures; the model was told to replan
	loopReasonRefusedRetry      = "refused_retry"       // the provider refused; the turn was resent
	loopReasonRefusedNoFallback = "refused_no_fallback" // refused again with no other model to try
	loopReasonRewritesDeferred  = "rewrites_deferred"   // window rewrites wait: the prompt cache is warm
	loopReasonRewritesResumed   = "rewrites_resumed"    // window rewrites run again
	loopReasonCompactionWaits   = "compaction_deferred" // compaction waits: the prompt cache is warm
)

// Why context left the window or shrank.
const (
	contextReasonMicrocompact   = "microcompact"    // old tool results were shortened
	contextReasonSupersededRead = "superseded_read" // an older read of the same file was replaced by a stub
)

// Why a tool call did not run.
const (
	toolReasonAgentsDispatched = "agents_dispatched" // the same turn delegated to agents; they go first
	toolReasonEarlierFailure   = "earlier_failure"   // an earlier action of the batch failed
)

// Why delegation did not happen as asked.
const (
	delegateReasonMalformed = "malformed_call" // the dispatch could not be parsed
)

// Where a turn's model or effort came from.
const (
	modelReasonSkillHint        = "skill_hint"        // a skill's frontmatter asked for it
	modelReasonRouteOverride    = "route_override"    // the model itself chose it (@model use) or a refusal fallback
	modelReasonSession          = "session"           // the user's session choice
	modelReasonThinkingOverride = "thinking_override" // the user's /thinking setting
	modelReasonDefault          = "default"           // nothing asked for anything else
	modelReasonHintUnavailable  = "hint_unavailable"  // the hinted model could not be resolved
)

// decisionTurn renders a zero-based loop index as the turn number people
// read on screen. Negative means "no turn".
func decisionTurn(turn int) int {
	if turn < 0 {
		return 0
	}
	return turn + 1
}

// skillMatch names why a skill matched text and file paths: the trigger
// phrase or the path glob from its own frontmatter. Both are the skill's
// metadata; the text and the paths themselves are never reported.
func skillMatch(s *persona.Skill, text string, filePaths []string) (why string, evidence map[string]string) {
	if s == nil {
		return skillWhyMatched, nil
	}
	if trigger, ok := s.MatchedTrigger(text); ok {
		return skillWhyTrigger, map[string]string{"trigger": trigger}
	}
	if glob, ok := s.MatchedPath(filePaths); ok {
		return skillWhyPath, map[string]string{"glob": glob}
	}
	return skillWhyMatched, nil
}

// skillDelivery describes the block a set of skills is being rendered
// into, so the observer can explain each one.
type skillDelivery struct {
	Parent string
	Turn   int    // zero-based loop turn; -1 when the surface has none
	At     string // skillAt*
	// Why answers "why did this skill activate?" for one skill. Nil means
	// every skill in the block shares FixedWhy.
	Why      func(*persona.Skill) (string, map[string]string)
	FixedWhy string
}

// observer returns the skillCuration.Observe callback that reports each
// rendered skill as a decision.
func (d skillDelivery) observer() func(skillRendering) {
	return func(r skillRendering) {
		if r.Skill == nil {
			return
		}
		why, evidence := d.FixedWhy, map[string]string(nil)
		if d.Why != nil {
			why, evidence = d.Why(r.Skill)
		}
		ev := map[string]string{"at": d.At, "why": why, "body": string(r.Form)}
		for k, v := range evidence {
			ev[k] = v
		}
		dec := pulse.Decision{
			Area: pulse.AreaSkill, Subject: r.Skill.Name, Parent: d.Parent, Turn: decisionTurn(d.Turn),
			Verdict: pulse.VerdictUsed, Reason: why, Evidence: ev,
		}
		switch r.Form {
		case skillBodyPointer:
			dec.Verdict, dec.Reason = pulse.VerdictReduced, skillReasonBlockBudget
			if r.DeferAll {
				dec.Reason = skillReasonRunBudget
			}
			ev["body_chars"] = strconv.Itoa(r.BodyChars)
			if r.Budget > 0 {
				ev["budget"] = strconv.Itoa(r.Budget)
				ev["spent"] = strconv.Itoa(r.Spent)
			}
		case skillBodyRepeat:
			dec.Verdict, dec.Reason = pulse.VerdictReduced, skillReasonInHistory
		}
		pulse.Decide(dec)
	}
}

// decideSkillUsed reports a skill delivered outside a curated block (a
// manual invocation renders its own block).
func decideSkillUsed(parent string, turn int, at, why string, s *persona.Skill) {
	if s == nil {
		return
	}
	pulse.Decide(pulse.Decision{
		Area: pulse.AreaSkill, Subject: s.Name, Parent: parent, Turn: decisionTurn(turn),
		Verdict: pulse.VerdictUsed, Reason: why,
		Evidence: map[string]string{"at": at, "why": why, "body": string(skillBodyInline)},
	})
}

// skillRejection is a skill that matched and was not delivered.
type skillRejection struct {
	Skill  *persona.Skill
	Reason string
}

// decideSkillSkipped reports a skill that matched and was held back.
func decideSkillSkipped(parent string, turn int, at, name, reason string, evidence map[string]string) {
	ev := map[string]string{"at": at}
	for k, v := range evidence {
		ev[k] = v
	}
	pulse.Decide(pulse.Decision{
		Area: pulse.AreaSkill, Subject: name, Parent: parent, Turn: decisionTurn(turn),
		Verdict: pulse.VerdictSkipped, Reason: reason, Evidence: ev,
	})
}

// decideSkillsCollapsed reports skills whose guidance aged out of the
// window, and the turn from which they may activate again.
func decideSkillsCollapsed(parent string, turn, ageTurns int, names []string) {
	for _, name := range names {
		if name == "" {
			continue
		}
		pulse.Decide(pulse.Decision{
			Area: pulse.AreaSkill, Subject: name, Parent: parent, Turn: decisionTurn(turn),
			Verdict: pulse.VerdictDropped, Reason: skillReasonAgedOut,
			Evidence: map[string]string{
				"age_turns":  strconv.Itoa(ageTurns),
				"until_turn": strconv.Itoa(decisionTurn(turn + ageTurns)),
			},
		})
	}
}

// joinNames renders a set of names as one sorted, comma-separated value.
// State values are lists, and a list longer than an attribute may be is cut
// at a name boundary with a count of what was left out.
func joinNames(names []string, limit int) string {
	if len(names) == 0 {
		return ""
	}
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)
	var b strings.Builder
	for i, n := range sorted {
		sep := 0
		if i > 0 {
			sep = 1
		}
		if b.Len()+sep+len(n) > limit-8 { // room for the "+N" tail
			b.WriteString(" +" + strconv.Itoa(len(sorted)-i))
			break
		}
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(n)
	}
	return b.String()
}

// decideTurnState reports what the model has in front of it as a turn
// begins: the skills in play and the ones cooling down, how much of the
// skill budget is spent, which model is answering and whether the run is
// working alone or with a team. It is the standing result of the decisions
// so far, emitted only when it changed.
func (a *AgentMode) decideTurnState(turn int) {
	if a == nil || a.cli == nil {
		return
	}
	cooldownTurns := agent.DefaultSkillAgingConfig().TurnsBeforeCollapse
	var cooling []string
	for name, collapsedAt := range a.skillCollapseTurn {
		if turn-collapsedAt < cooldownTurns {
			cooling = append(cooling, name)
		}
	}
	provider, model := a.effectiveRoute()
	mode := "agent"
	if a.isCoderMode {
		mode = "coder"
	}
	team := "solo"
	if a.parallelMode && a.agentDispatcher != nil {
		team = "multi-agent"
	}
	state := map[string]string{
		"mode":            mode,
		"team":            team,
		"model":           pulseModelNode(provider, model),
		"effort":          string(a.skillEffortHint),
		"skills_active":   joinNames(a.InjectedSkillNames(), pulse.StateValueMax),
		"skills_cooldown": joinNames(cooling, pulse.StateValueMax),
		"skill_chars":     strconv.Itoa(a.skillCharsInjected),
		"skill_budget":    strconv.Itoa(skillRunBudget()),
		"agents_launched": strconv.Itoa(a.agentsLaunched),
	}
	keys := make([]string, 0, len(state))
	for k := range state {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sig strings.Builder
	for _, k := range keys {
		sig.WriteString(k + "=" + state[k] + ";")
	}
	if sig.String() == a.lastTurnState {
		return
	}
	a.lastTurnState = sig.String()
	pulse.Decide(pulse.Decision{Area: pulse.AreaState, Parent: a.orchRun.ID(), Turn: decisionTurn(turn), Evidence: state})
}

// decideSkillUse reports, at the end of a run, whether each skill that
// declares tools saw one of them executed. It is evidence of the model
// following a skill or ignoring it, not proof: a skill may be followed
// without any of its tools running.
func (a *AgentMode) decideSkillUse(uses map[string]skillUse) {
	names := make([]string, 0, len(uses))
	for name := range uses {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		use := uses[name]
		if !use.Measurable {
			continue
		}
		verdict, reason := pulse.VerdictSkipped, skillReasonToolNeverRan
		if use.Used {
			verdict, reason = pulse.VerdictUsed, skillReasonToolRan
		}
		pulse.Decide(pulse.Decision{
			Area: pulse.AreaSkill, Subject: name, Parent: a.orchRun.ID(), Turn: a.runTurns,
			Verdict: verdict, Reason: reason, Evidence: map[string]string{"at": skillAtRunEnd},
		})
	}
}

// decide reports a decision of the run in flight, on its current turn.
func (a *AgentMode) decide(area, subject, verdict, reason string, evidence map[string]string) {
	if a == nil {
		return
	}
	pulse.Decide(pulse.Decision{
		Area: area, Subject: subject, Verdict: verdict, Reason: reason,
		Parent: a.orchRun.ID(), Turn: a.runTurns, Evidence: evidence,
	})
}

// decideTurnModel reports which model answers the turn and where that
// choice came from, when it differs from the previous turn's.
func (a *AgentMode) decideTurnModel(source string, res llmclient.ModelRoutingResolution) {
	reason := modelReasonSession
	switch source {
	case pulseRouteSkill:
		reason = modelReasonSkillHint
	case pulseRouteOverride:
		reason = modelReasonRouteOverride
	}
	verdict := pulse.VerdictUsed
	provider, model := res.Provider, res.Model
	if source != pulseRouteSession && !res.Changed && res.UserMessage != "" {
		// A hint that could not be honored: the turn runs on the session's
		// model and the reader should know the hint was dropped.
		verdict, reason = pulse.VerdictSkipped, modelReasonHintUnavailable
	}
	if provider == "" || model == "" {
		provider, model = a.cli.Provider, a.cli.Model
	}
	subject := pulseModelNode(provider, model)
	sig := subject + "|" + verdict + "|" + reason
	if sig == a.lastTurnModel {
		return
	}
	first := a.lastTurnModel == ""
	a.lastTurnModel = sig
	if !first && verdict == pulse.VerdictUsed {
		verdict = pulse.VerdictChanged
	}
	a.decide(pulse.AreaModel, subject, verdict, reason, map[string]string{"source": source})
}

// decideTurnEffort reports the reasoning effort the turn asks for and where
// it came from, when it differs from the previous turn's.
func (a *AgentMode) decideTurnEffort(effort, reason string) {
	if effort == "" {
		effort = "provider-default"
	}
	sig := effort + "|" + reason
	if sig == a.lastTurnEffort {
		return
	}
	first := a.lastTurnEffort == ""
	a.lastTurnEffort = sig
	if first && reason == modelReasonDefault {
		return // nothing was decided: no hint, no override
	}
	verdict := pulse.VerdictUsed
	if !first {
		verdict = pulse.VerdictChanged
	}
	a.decide(pulse.AreaModel, "effort", verdict, reason, map[string]string{"effort": effort})
}

// decideRewritePressure reports the window rewrites (shortening old tool
// results, aging skills) being put on hold or resumed. It is reported when
// it flips, not on every turn it holds.
func (a *AgentMode) decideRewritePressure(allowed bool) {
	deferred := !allowed
	if deferred == a.rewritesDeferred {
		return
	}
	a.rewritesDeferred = deferred
	if deferred {
		a.decide(pulse.AreaContext, "window_rewrites", pulse.VerdictSkipped, loopReasonRewritesDeferred, nil)
		return
	}
	a.decide(pulse.AreaContext, "window_rewrites", pulse.VerdictUsed, loopReasonRewritesResumed, nil)
}

// compactionDeferred reports whether a due compaction waits for the warm
// prompt cache, and says so the first turn it does.
func (a *AgentMode) compactionDeferred(cfg CompactConfig) bool {
	deferred := a.cli.deferCompactionForWarmCache(a.cli.history, cfg)
	if deferred && !a.lastCompactionDefer {
		a.decide(pulse.AreaContext, "compaction", pulse.VerdictSkipped, loopReasonCompactionWaits,
			map[string]string{"history_chars": strconv.Itoa(totalChars(a.cli.history))})
	}
	a.lastCompactionDefer = deferred
	return deferred
}
