/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * Consultation — one squad agent asks another and waits for the answer.
 *
 * Squad mail is one-way and slow: the recipient reads it at its next turn,
 * if it is running at all. A consultation is the other half of talking: the
 * asker names a specialist and a question, the specialist answers in a run
 * of its own, and the answer comes back as the tool result. Asked as a
 * review, the answer carries a verdict the asker can act on.
 *
 * The specialist that answers is a fresh, read-only run of that agent: its
 * own system prompt and skills, the tools of its allowlist that only read,
 * and none of the asker's history. It never changes a file, so asking is
 * always safe, and it does not take the mail addressed to a working agent
 * of the same name.
 *
 * Four limits keep agents from talking forever: the nesting depth shared
 * with delegated subagents, a refusal to ask an agent that is already
 * waiting on this chain (which also covers asking oneself), a number of
 * questions per run, and a time limit per answer.
 *
 * Both sides of every exchange go on the squad mail record, so /mail and
 * the team room show who asked whom, what was answered and with what
 * verdict.
 */
package workers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/diillson/chatcli/cli/agent/mail"
	"github.com/diillson/chatcli/cli/agent/runs"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/pkg/pulse"
	"go.uber.org/zap"
)

// consultSubcmd is the worker tool subcommand of a consultation.
const consultSubcmd = "ask"

const (
	// ConsultMaxTurns bounds the run of the agent that answers.
	ConsultMaxTurns = 12
	// ConsultMaxPerRun is how many questions one agent run may ask.
	ConsultMaxPerRun = 6
	// consultRecordMaxRunes bounds the text of an exchange kept on the mail
	// record; the asker still receives the whole answer.
	consultRecordMaxRunes = 4000
)

// consultTimeout bounds one answer. A variable so tests can shorten it.
var consultTimeout = 5 * time.Minute

// consultArgs are the arguments of a consultation.
type consultArgs struct {
	To       string
	Question string
	Review   bool
	CardID   string
}

// consultOrchestrator is the mail name of the main loop. It cannot be
// consulted: it is the loop the workers answer to, not a specialist.
const consultOrchestrator = "orchestrator"

// AgentResolver finds a squad agent by its type name.
type AgentResolver func(name string) (WorkerAgent, bool)

// agentNames lists the agents a resolver knows, for the error that tells an
// asker who it can ask.
type agentLister func() []string

var (
	consultResolver AgentResolver
	consultLister   agentLister
	squadRegistry   *Registry
)

// CurrentAgentRegistry returns the squad registered in this process, or nil
// before a squad was set up.
func CurrentAgentRegistry() *Registry {
	workerHooksMu.RLock()
	defer workerHooksMu.RUnlock()
	return squadRegistry
}

// RegisterAgentRegistry makes the squad's agents, the built-in and the
// user's, available to consultations in this process (nil clears it).
func RegisterAgentRegistry(reg *Registry) {
	workerHooksMu.Lock()
	defer workerHooksMu.Unlock()
	squadRegistry = reg
	if reg == nil {
		consultResolver, consultLister = nil, nil
		return
	}
	consultResolver = func(name string) (WorkerAgent, bool) { return reg.Get(AgentType(name)) }
	consultLister = func() []string { return agentTypeNames(reg) }
}

func agentTypeNames(reg *Registry) []string {
	all := reg.All()
	names := make([]string, 0, len(all))
	for _, a := range all {
		names = append(names, string(a.Type()))
	}
	sort.Strings(names)
	return names
}

// currentAgentResolver returns the registered agents, or the built-in
// specialists when no squad registered its own.
func currentAgentResolver() (AgentResolver, agentLister) {
	workerHooksMu.RLock()
	resolve, list := consultResolver, consultLister
	workerHooksMu.RUnlock()
	if resolve != nil {
		return resolve, list
	}
	reg := SetupDefaultRegistry()
	return func(name string) (WorkerAgent, bool) { return reg.Get(AgentType(name)) },
		func() []string { return agentTypeNames(reg) }
}

// ConsultToolDefinition is the native tool definition of a consultation.
// Like squad mail it joins every worker's toolset, whatever its allowlist.
func ConsultToolDefinition() models.ToolDefinition {
	return models.ToolDefinition{
		Type: "function",
		Function: models.ToolFunctionDef{
			Name: "ask_agent",
			Description: "Ask another squad agent a question and get its answer now, as this tool's result. " +
				"The agent answers in a read-only run of its own: it can read the code but never changes it, and it sees only what you write in the question, so include the paths and facts it needs. " +
				"Use it when a specialist can settle something faster than you can (ask the reviewer whether an approach is sound, the planner how to split a change, the search agent where something lives). " +
				"With kind=\"review\" the agent validates work you describe and its answer carries a verdict, PASS or FAIL, with findings: ask for one before you report risky work as done. " +
				"Use send_mail instead when you only need to tell an agent something and do not need a reply.",
			Parameters: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"to": map[string]interface{}{
						"type":        "string",
						"description": "The agent to ask: a worker agent type (reviewer, planner, tester, search, ...). Not yourself, and not \"orchestrator\".",
					},
					"question": map[string]interface{}{
						"type":        "string",
						"description": "The question, or for a review what to validate and against what. Self-contained: name files and state what you already know.",
					},
					"kind": map[string]interface{}{
						"type":        "string",
						"enum":        []string{"question", "review"},
						"description": "\"question\" (default) for an answer, \"review\" for a PASS or FAIL verdict with findings.",
					},
					"card_id": map[string]interface{}{
						"type":        "string",
						"description": "Optional board card this is about (e.g. card-3).",
					},
				},
				"required": []string{"to", "question"},
			},
		},
	}
}

// consultTextModeGuidance documents the consultation for workers that call
// tools through text, where no tool definition carries the description.
const consultTextModeGuidance = `## ASKING ANOTHER AGENT
You can ask another squad agent and get its answer as the tool result:
<tool_call name="@coder" args='{"cmd":"ask","args":{"to":"reviewer","question":"...","kind":"question"}}' />
The agent answers in a read-only run of its own and sees only your question, so name the files and facts it needs. kind "review" returns a verdict, PASS or FAIL, with findings: ask for one before you report risky work as done.`

// parseConsultArgs reads the arguments in either calling mode, accepting
// the names models commonly use for each.
func parseConsultArgs(native map[string]interface{}, raw string) (consultArgs, error) {
	args := native
	if len(args) == 0 && raw != "" {
		var parsed map[string]interface{}
		if err := json.Unmarshal([]byte(raw), &parsed); err == nil {
			// Text mode wraps the arguments: {"cmd":"ask","args":{...}}.
			if inner, ok := parsed["args"].(map[string]interface{}); ok {
				parsed = inner
			}
			args = parsed
		}
	}
	get := func(keys ...string) string {
		for _, k := range keys {
			if s, ok := args[k].(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
		return ""
	}
	out := consultArgs{
		To:       strings.ToLower(get("to", "agent", "recipient")),
		Question: get("question", "text", "prompt", "message"),
		CardID:   get("card_id", "cardId", "card"),
	}
	switch strings.ToLower(get("kind", "mode", "type")) {
	case "review", "validate", "validation", "verify":
		out.Review = true
	}
	if out.To == "" || out.Question == "" {
		return out, errors.New(`ask requires "to" and "question"`)
	}
	return out, nil
}

// consultChainKey carries the agents waiting for an answer on this chain.
type consultChainKey struct{}

func consultChain(ctx context.Context) []string {
	chain, _ := ctx.Value(consultChainKey{}).([]string)
	return chain
}

// consultBudgetKey carries the questions the current agent run has asked.
type consultBudgetKey struct{}

// withConsultBudget gives an agent run a question count of its own.
func withConsultBudget(ctx context.Context) context.Context {
	return context.WithValue(ctx, consultBudgetKey{}, new(atomic.Int32))
}

// takeConsultBudget counts one question against the run and reports whether
// the run may still ask. A context without a count has no limit to enforce.
func takeConsultBudget(ctx context.Context) bool {
	n, ok := ctx.Value(consultBudgetKey{}).(*atomic.Int32)
	if !ok {
		return true
	}
	return n.Add(1) <= ConsultMaxPerRun
}

// subagentMaxDepth is the nesting limit delegated subagents and
// consultations share.
func subagentMaxDepth() int {
	if v := os.Getenv("CHATCLI_AGENT_SUBAGENT_MAX_DEPTH"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return DefaultSubagentMaxDepth
}

// consultTools is the part of an agent's allowlist that only reads. An
// agent whose allowlist has nothing that reads gets the read-only default.
func consultTools(agent WorkerAgent) []string {
	var tools []string
	for _, cmd := range agent.AllowedCommands() {
		if !isWriteCommand(cmd) && cmd != "delegate" {
			tools = append(tools, cmd)
		}
	}
	if len(tools) == 0 {
		tools = append(tools, defaultSubagentReadOnlyTools...)
	}
	return tools
}

// consultSystemPrompt is the answering agent's own prompt followed by the
// terms of a consultation.
func consultSystemPrompt(agent WorkerAgent, asker string, review bool) string {
	var b strings.Builder
	if p := strings.TrimSpace(agent.SystemPrompt()); p != "" {
		b.WriteString(p)
		b.WriteString("\n\n")
	}
	fmt.Fprintf(&b, "## YOU ARE BEING CONSULTED\nThe squad agent %q asked you the question below and is waiting for your answer. Your final text is returned to it as is.\n", asker)
	b.WriteString("1. Answer the question. Do not do the asker's task for it and do not widen the scope.\n")
	b.WriteString("2. This run is READ-ONLY: you may read and search, never write or execute. Anything you write in a file would be blocked.\n")
	b.WriteString("3. You see only the question, not the asker's history. Read what you need; if something essential is missing, say exactly what.\n")
	b.WriteString("4. Be concrete and brief: name files and lines, give the reason, skip the preamble.\n")
	if review {
		b.WriteString("5. This is a REVIEW. Check the work described against what it was meant to do, then end your answer with one line that is exactly `VERDICT: PASS` or `VERDICT: FAIL`. FAIL when anything must change before the work is done, and list each finding above the verdict.\n")
	}
	return b.String()
}

// verdictLine finds the verdict a review answer ends with.
var verdictLine = regexp.MustCompile(`(?im)^[^\w\n]*VERDICT[^\w\n]*(PASS|FAIL)\b`)

// parseVerdict returns the last verdict of an answer, or "" when it has none.
func parseVerdict(answer string) string {
	all := verdictLine.FindAllStringSubmatch(answer, -1)
	if len(all) == 0 {
		return ""
	}
	if strings.EqualFold(all[len(all)-1][1], "PASS") {
		return mail.VerdictPass
	}
	return mail.VerdictFail
}

func truncateRunes(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit]) + " […]"
}

// consultRefusal checks the limits before anything runs.
func consultRefusal(ctx context.Context, asker string, args consultArgs, sc subagentContext) error {
	reason, err := consultRefusalReason(ctx, asker, args, sc)
	if reason != "" {
		decide(ctx, pulse.AreaDelegate, args.To, pulse.VerdictBlocked, reason, map[string]string{"asker": asker})
	}
	return err
}

// consultRefusalReason is the check behind consultRefusal: the error the
// asking agent reads and the stable tag of the limit that was hit. A call
// made outside an agent loop is a wiring error, not a limit, and has no tag.
func consultRefusalReason(ctx context.Context, asker string, args consultArgs, sc subagentContext) (string, error) {
	if sc.LLMClient == nil {
		return "", errors.New("ask used outside an active agent loop (no LLM client bound to context)")
	}
	if args.To == consultOrchestrator {
		return reasonNotConsultable, errors.New(`the orchestrator cannot be consulted: put what it must know in your final answer, or use send_mail`)
	}
	chain := append(append([]string{}, consultChain(ctx)...), strings.ToLower(asker))
	for _, waiting := range chain {
		if waiting == args.To {
			if args.To == strings.ToLower(asker) {
				return reasonSelf, errors.New("an agent cannot ask itself")
			}
			return reasonCycle, fmt.Errorf("%s is already waiting for an answer on this chain (%s): asking it would loop. Answer with what you know", args.To, strings.Join(chain, " -> "))
		}
	}
	if limit := subagentMaxDepth(); sc.Depth >= limit {
		return reasonMaxDepth, fmt.Errorf("consultation depth %d exceeds the maximum %d: answer with what you know instead of asking further", sc.Depth+1, limit)
	}
	if !takeConsultBudget(ctx) {
		return reasonQuestionCap, fmt.Errorf("this run already asked %d questions, the limit: decide with what you have", ConsultMaxPerRun)
	}
	return "", nil
}

// runConsult asks the named agent and returns its answer and verdict.
func runConsult(ctx context.Context, args consultArgs) (answer, verdict string, err error) {
	sc := getSubagentContext(ctx)
	asker := "worker"
	if snap := runs.FromContext(ctx).Snapshot(); snap.Agent != "" {
		asker = snap.Agent
	}
	if err := consultRefusal(ctx, asker, args, sc); err != nil {
		return "", "", err
	}
	resolve, list := currentAgentResolver()
	agent, ok := resolve(args.To)
	if !ok {
		decide(ctx, pulse.AreaDelegate, args.To, pulse.VerdictBlocked, reasonUnknownAgent, map[string]string{"asker": asker})
		return "", "", fmt.Errorf("no squad agent is named %q. Agents you can ask: %s", args.To, strings.Join(list(), ", "))
	}
	decide(ctx, pulse.AreaDelegate, args.To, pulse.VerdictUsed, reasonAsked,
		map[string]string{"asker": asker, "review": strconv.FormatBool(args.Review)})

	kind := mail.KindQuestion
	if args.Review {
		kind = mail.KindReview
	}
	question, _ := mail.Default().Record(mail.Message{
		From: asker, To: args.To, CardID: args.CardID, Kind: kind,
		Text: truncateRunes(args.Question, consultRecordMaxRunes),
	})

	logger := sc.Logger
	if logger == nil {
		logger = zap.NewNop()
	}
	config := WorkerReActConfig{
		MaxTurns:        ConsultMaxTurns,
		SystemPrompt:    consultSystemPrompt(agent, asker, args.Review),
		AllowedCommands: consultTools(agent),
		ReadOnly:        true,
		NoInbox:         true,
	}
	skills := agent.Skills()
	if skills == nil {
		skills = sc.Skills
	}

	subCtx := withSubagentContext(ctx, subagentContext{
		Depth:         sc.Depth + 1,
		LLMClient:     sc.LLMClient,
		LockManager:   sc.LockManager,
		Skills:        skills,
		PolicyChecker: sc.PolicyChecker,
		Logger:        logger,
	})
	subCtx = context.WithValue(subCtx, consultChainKey{}, append(append([]string{}, consultChain(ctx)...), strings.ToLower(asker)))
	subCtx, cancel := context.WithTimeout(subCtx, consultTimeout)
	defer cancel()
	subCtx, liveRun := runs.Default().Begin(subCtx, runs.Info{
		Kind:  runs.KindConsult,
		Agent: args.To,
		Task:  truncateRunes(args.Question, 200),
	})

	start := time.Now()
	result, runErr := RunWorkerReAct(subCtx, config, args.Question, sc.LLMClient, sc.LockManager, skills, sc.PolicyChecker, logger)
	liveRun.End(runErr)
	logger.Info("Consultation finished",
		zap.String("asker", asker), zap.String("agent", args.To), zap.Bool("review", args.Review),
		zap.Duration("elapsed", time.Since(start)), zap.Error(runErr))

	if result != nil {
		answer = strings.TrimSpace(result.Output)
	}
	if runErr != nil && errors.Is(subCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		runErr = fmt.Errorf("%s did not answer within %s", args.To, consultTimeout)
		decide(ctx, pulse.AreaDelegate, args.To, pulse.VerdictBlocked, reasonTimeout, map[string]string{"asker": asker})
	}
	if runErr == nil && answer == "" {
		runErr = fmt.Errorf("%s returned no answer", args.To)
		decide(ctx, pulse.AreaDelegate, args.To, pulse.VerdictBlocked, reasonNoAnswer, map[string]string{"asker": asker})
	}

	recorded := answer
	if runErr != nil {
		recorded = strings.TrimSpace(recorded + "\n[no answer: " + runErr.Error() + "]")
	} else if args.Review {
		verdict = parseVerdict(answer)
	}
	_, _ = mail.Default().Record(mail.Message{
		From: args.To, To: asker, CardID: args.CardID, Kind: mail.KindAnswer,
		ReplyTo: question.ID, Verdict: verdict,
		Text: truncateRunes(recorded, consultRecordMaxRunes),
	})
	return answer, verdict, runErr
}

// executeConsult handles the ask tool call.
func executeConsult(ctx context.Context, v validatedTC) execResult {
	fail := func(err error, partial string) execResult {
		record := ToolCallRecord{Name: consultSubcmd, Args: v.rtc.RawArgs, Output: partial, Error: err}
		out := fmt.Sprintf("[ask] %v\n", err)
		if partial != "" {
			out += partial + "\n"
		}
		return execResult{index: v.index, record: record, output: out, failed: true, toolID: v.rtc.ID}
	}
	args, err := parseConsultArgs(v.rtc.NativeArgs, v.rtc.RawArgs)
	if err != nil {
		return fail(err, "")
	}
	answer, verdict, err := runConsult(ctx, args)
	if err != nil {
		return fail(err, TruncateToolResult(consultSubcmd, answer))
	}
	header := "[answer from " + args.To
	if args.Review {
		switch verdict {
		case mail.VerdictPass:
			header += ", verdict=PASS"
		case mail.VerdictFail:
			header += ", verdict=FAIL"
		default:
			header += ", verdict=NONE (the answer carries no verdict line: treat the work as not validated)"
		}
	}
	out := header + "]\n" + TruncateToolResult(consultSubcmd, answer)
	record := ToolCallRecord{Name: consultSubcmd, Args: v.rtc.RawArgs, Output: out}
	return execResult{index: v.index, record: record, output: "[ask] " + out + "\n", toolID: v.rtc.ID}
}
