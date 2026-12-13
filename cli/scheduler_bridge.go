/*
 * ChatCLI - scheduler_bridge.go
 *
 * Implements scheduler.CLIBridge on top of *ChatCLI. Owned by the CLI
 * package so the scheduler subpackage stays free of the circular
 * dependency the top-level struct would introduce.
 *
 * The bridge is stateless except for a back-pointer to ChatCLI. Every
 * method routes through existing chatcli code paths so scheduled work
 * behaves identically to interactive work — hooks fire, quality
 * pipeline runs, session policy applies, etc.
 */
package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/diillson/chatcli/cli/agent/runs"
	"github.com/diillson/chatcli/cli/agent/workers"
	"github.com/diillson/chatcli/cli/coder"
	"github.com/diillson/chatcli/cli/hooks"
	"github.com/diillson/chatcli/cli/scheduler"
	"github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/pkg/persona"
	"github.com/diillson/chatcli/pkg/pulse"
	"github.com/diillson/chatcli/pkg/textfold"
	"go.uber.org/zap"
)

// schedulerBridge is the CLIBridge implementation.
type schedulerBridge struct {
	cli *ChatCLI
	mu  sync.Mutex

	// policyMu guards policyMgr; it's loaded lazily on the first
	// ClassifyShellCommand / RunShell call so an auth-only session
	// that never agendas shell jobs pays zero cost.
	policyMu  sync.RWMutex
	policyMgr *coder.PolicyManager

	// routeMu serializes the daemon's adoption of the operator's model.
	routeMu sync.Mutex
}

// route returns the model client a scheduled run uses, with its provider
// and model names. Inside the daemon it first adopts the model the
// interactive session switched to (the same mirror the gateway reads), so
// a job runs on the model the operator is on now rather than the one the
// daemon booted with. Jobs run in parallel: the adoption is serialized
// here, and runs read the session's client only through this method.
func (b *schedulerBridge) route() (client.LLMClient, string, string) {
	if b.cli == nil {
		return nil, "", ""
	}
	b.routeMu.Lock()
	defer b.routeMu.Unlock()
	if b.cli.schedulerDaemon {
		b.cli.refreshGatewayModel()
	}
	return b.cli.Client, b.cli.Provider, b.cli.Model
}

// ActiveModel implements scheduler.ModelReporter.
func (b *schedulerBridge) ActiveModel() (provider, model string) {
	_, provider, model = b.route()
	return provider, model
}

func newSchedulerBridge(cli *ChatCLI) *schedulerBridge {
	return &schedulerBridge{cli: cli}
}

// getPolicyManager returns a PolicyManager, lazy-loading the coder
// policy from disk on first use. A nil return means the manager
// failed to load (missing config, unreadable home dir) — callers MUST
// treat that as fail-closed (classify every command as Ask).
func (b *schedulerBridge) getPolicyManager() *coder.PolicyManager {
	b.policyMu.RLock()
	pm := b.policyMgr
	b.policyMu.RUnlock()
	if pm != nil {
		return pm
	}

	b.policyMu.Lock()
	defer b.policyMu.Unlock()
	if b.policyMgr != nil {
		return b.policyMgr
	}
	newPM, err := coder.NewPolicyManager(b.cli.logger)
	if err != nil {
		if b.cli.logger != nil {
			b.cli.logger.Warn("scheduler: failed to load coder policy manager; every shell command will be classified as Ask (fail-closed)",
				zap.Error(err))
		}
		return nil
	}
	b.policyMgr = newPM
	return newPM
}

// reloadPolicyManager forces a re-read of the on-disk policy. Used
// before the fire-time re-check so a policy update since the Enqueue
// is picked up (the user may have added a Deny rule minutes ago).
func (b *schedulerBridge) reloadPolicyManager() *coder.PolicyManager {
	b.policyMu.Lock()
	defer b.policyMu.Unlock()
	newPM, err := coder.NewPolicyManager(b.cli.logger)
	if err != nil {
		if b.cli.logger != nil {
			b.cli.logger.Warn("scheduler: failed to reload coder policy manager", zap.Error(err))
		}
		return b.policyMgr
	}
	b.policyMgr = newPM
	return newPM
}

// classifyCommand is the shared classification pipeline used by both
// ClassifyShellCommand (enqueue preflight) and RunShell (fire-time
// re-check). It wraps the raw shell command in the @coder exec
// envelope the PolicyManager expects — the same envelope
// agent_mode.go uses for its own tool-call checks — so scheduler
// allowlist/denylist behavior is identical to interactive coder
// mode.
func (b *schedulerBridge) classifyCommand(pm *coder.PolicyManager, cmd string) scheduler.ShellPolicy {
	if pm == nil {
		return scheduler.ShellPolicyAsk
	}
	args := buildCoderExecArgs(cmd)
	switch pm.Check("@coder", args) {
	case coder.ActionAllow:
		return scheduler.ShellPolicyAllow
	case coder.ActionDeny:
		return scheduler.ShellPolicyDeny
	case coder.ActionAsk:
		return scheduler.ShellPolicyAsk
	default:
		return scheduler.ShellPolicyAsk
	}
}

// buildCoderExecArgs serializes a raw shell command into the JSON
// envelope the coder PolicyManager normalizes against. Matching this
// shape is what lets the scheduler inherit the exact same
// allowlist/denylist the user has configured for /coder.
func buildCoderExecArgs(cmd string) string {
	payload := map[string]any{
		"cmd": "exec",
		"args": map[string]any{
			"cmd": cmd,
		},
	}
	b, err := json.Marshal(payload)
	if err != nil {
		// Unreachable in practice (payload is a static shape);
		// return a syntactically valid empty envelope so Check can
		// still run its deny rules against the tool name.
		return "{}"
	}
	return string(b)
}

// ClassifyShellCommand is the enqueue-time preflight hook. See
// scheduler.CLIBridge for the contract.
func (b *schedulerBridge) ClassifyShellCommand(cmd string) scheduler.ShellPolicy {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		// Empty string cannot be executed anyway; treat as Allow so
		// upstream validation (which catches empties) produces the
		// clearer error instead of a surprising policy rejection.
		return scheduler.ShellPolicyAllow
	}
	return b.classifyCommand(b.getPolicyManager(), cmd)
}

// ExecuteSlashCommand runs a slash command as if the user typed it,
// capturing stdout.
//
// `/run`, `/agent`, `/coder` are intercepted here and routed directly
// to the agent ReAct loop via RunAgentTask / RunCoderTask. The REPL
// implementation of those commands relies on panic-flow control
// (errAgentModeRequest / errCoderModeRequest) to switch the main loop
// into agent mode — that flow is meaningless from the scheduler's
// dispatcher goroutine, so we route through the bridge directly. This
// makes the documented "do: /run X" / "/agent X" / "/coder X" forms
// fire correctly from a scheduled job.
//
// dangerousConfirmed flows from Job.DangerousConfirmed so the headless
// PolicyChecker can admit "Ask" classifications when the job was
// pre-authorized via --i-know / i_know:true.
func (b *schedulerBridge) ExecuteSlashCommand(ctx context.Context, line string, dangerousConfirmed bool) (string, bool, error) {
	ctx = procCtxOfJob(ctx)
	if task, kind, ok := classifyAgentSlash(line); ok {
		if task == "" {
			return "", false, fmt.Errorf(
				"scheduler: slash_cmd %q requires a task argument (e.g. %q)",
				strings.TrimSpace(line), strings.TrimSpace(line)+" do something",
			)
		}
		if kind == agentSlashKindCoder {
			out, err := b.RunCoderTask(ctx, task, dangerousConfirmed)
			return out, false, err
		}
		out, err := b.RunAgentTask(ctx, task, "", dangerousConfirmed)
		return out, false, err
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	// Capture stdout for the duration of the handler.
	origStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		return "", false, err
	}
	os.Stdout = w
	var exit bool
	var panicErr error
	func() {
		defer func() {
			if rec := recover(); rec != nil {
				// errExitRequest / unexpected agent-mode panics are
				// flow-control. classifyAgentSlash already drains
				// /run|/agent|/coder upstream, so reaching the
				// errAgentModeRequest / errCoderModeRequest branch
				// here means a different slash command unexpectedly
				// requested mode-switch — surface it explicitly.
				recErr, _ := rec.(error)
				if errors.Is(recErr, errExitRequest) {
					exit = true
					return
				}
				if errors.Is(recErr, errAgentModeRequest) || errors.Is(recErr, errCoderModeRequest) {
					panicErr = fmt.Errorf(
						"scheduler: slash_cmd %q unexpectedly requested an agent/coder mode switch — "+
							"only /run, /agent, /coder are routed through the agent loop from the scheduler",
						line,
					)
					return
				}
				panicErr = fmt.Errorf("scheduler: slash_cmd panic: %v", rec)
			}
		}()
		if b.cli.commandHandler == nil {
			panicErr = fmt.Errorf("scheduler: commandHandler not initialized")
			return
		}
		if b.cli.commandHandler.HandleCommand(ctx, line) {
			exit = true
		}
	}()

	_ = w.Close()
	os.Stdout = origStdout
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(r)
	return buf.String(), exit, panicErr
}

// agentSlashKind discriminates between the three slash forms that
// boot the agent loop. /run and /agent share the agent profile; /coder
// uses CoderSystemPrompt and the coder execution profile.
type agentSlashKind int

const (
	agentSlashKindAgent agentSlashKind = iota
	agentSlashKindCoder
)

// classifyAgentSlash recognizes "/run …", "/agent …", "/coder …"
// (with whitespace separator) and bare "/run", "/agent", "/coder".
// Returns the task body, the kind (agent vs coder profile), and ok=true.
// `task` is empty when the user passed a bare command without args —
// the caller surfaces a helpful error in that case.
func classifyAgentSlash(line string) (task string, kind agentSlashKind, ok bool) {
	t := strings.TrimSpace(line)
	matchPrefix := func(prefix string) (string, bool) {
		if t == prefix {
			return "", true
		}
		if len(t) > len(prefix) && (t[len(prefix)] == ' ' || t[len(prefix)] == '\t') &&
			strings.HasPrefix(t, prefix) {
			return strings.TrimSpace(t[len(prefix):]), true
		}
		return "", false
	}
	if body, hit := matchPrefix("/coder"); hit {
		return body, agentSlashKindCoder, true
	}
	if body, hit := matchPrefix("/agent"); hit {
		return body, agentSlashKindAgent, true
	}
	if body, hit := matchPrefix("/run"); hit {
		return body, agentSlashKindAgent, true
	}
	return "", 0, false
}

// RunAgentTask runs a scheduled `/run` or `/agent` task as a HEADLESS
// ReAct loop using the same engine subagents use (workers.RunDelegate).
// Critical: we do NOT call cli.agentMode.Run() — that path is
// interactive (it spawns a stdin reader, prompts for permissions on
// stdin, and writes Bubble-Tea-style UI to the user's terminal). When
// the scheduler dispatcher fires from a background goroutine while the
// user is at the chat/coder prompt, those side-effects fight with the
// active session and lock the terminal. The headless worker has no
// stdin reader, no TUI, and uses a non-prompting PolicyChecker so it
// can fire cleanly while the user keeps typing.
//
// systemHint is currently advisory: workers.RunDelegate composes its
// own subagent system prompt. We pass non-empty hints (e.g. the coder
// system prompt) as `system_preface`.
//
// dangerousConfirmed flows to the PolicyChecker so jobs with --i-know
// can call tools that would otherwise hit ShellPolicyAsk.
func (b *schedulerBridge) RunAgentTask(ctx context.Context, task, systemHint string, dangerousConfirmed bool) (string, error) {
	ctx = procCtxOfJob(ctx)
	return b.runHeadlessAgent(ctx, task, systemHint, "scheduled /run task", dangerousConfirmed, nil)
}

// RunAgentTaskWithSkills implements scheduler.SkillAwareBridge: the job's
// skill names are re-resolved against this process's skills directory and
// injected into the headless run, so a scheduled card fires with the same
// knowledge the creating run had.
func (b *schedulerBridge) RunAgentTaskWithSkills(ctx context.Context, task, systemHint string, dangerousConfirmed bool, skills []string) (string, error) {
	ctx = procCtxOfJob(ctx)
	return b.runHeadlessAgent(ctx, task, systemHint, "scheduled /run task", dangerousConfirmed, skills)
}

// RunCoderTask runs a scheduled `/coder` task headless. Same engine as
// RunAgentTask; the coder personality is conveyed by passing
// CoderSystemPrompt as the subagent's system_preface. We deliberately
// do NOT mutate cli.executionProfile or cli.agentMode.isCoderMode —
// those are user-session globals and the scheduler dispatcher must not
// touch them while the user is interactive.
func (b *schedulerBridge) RunCoderTask(ctx context.Context, task string, dangerousConfirmed bool) (string, error) {
	ctx = procCtxOfJob(ctx)
	return b.runHeadlessAgent(ctx, task, CoderSystemPrompt, "scheduled /coder task", dangerousConfirmed, nil)
}

// runHeadlessAgent runs a scheduler-driven /run|/agent|/coder task as
// a headless ReAct loop. Bypasses workers.RunDelegate because that
// path frames the LLM as "a focused subagent delegated by a parent
// agent" — which makes the model refuse top-level GUI/system tasks
// like "open -a Docker" with hallucinated apologetics ("I'm a CLI
// subagent, I cannot launch desktop applications") even though it
// has the exec tool available. Scheduler-driven tasks have no parent;
// they're top-level firings that need to actually do work.
//
// We compose our own system prompt that: (a) drops the subagent
// framing, (b) explicitly tells the LLM to use the exec tool for
// shell-style work, (c) layers in the user's systemPreface (e.g.
// CoderSystemPrompt for /coder) on top, and (d) lists the same full
// tool set workers/subagent.go grants for read_only=false runs.
func (b *schedulerBridge) runHeadlessAgent(ctx context.Context, task, systemPreface, description string, dangerousConfirmed bool, skillNames []string) (string, error) {
	if b.cli == nil {
		return "", fmt.Errorf("scheduler: LLM client not initialized")
	}
	if strings.TrimSpace(task) == "" {
		return "", fmt.Errorf("scheduler: empty task body")
	}
	// The models the job may run on. One this process cannot serve fails
	// the run here, like a missing tool does below.
	routes, err := b.jobRoutes(ctx)
	if err != nil {
		return "", err
	}

	tools := []string{
		"read", "write", "patch", "tree", "search", "exec",
		"git-status", "git-diff", "git-log", "git-changed", "git-branch", "test",
	}

	// Re-resolve the creating run's skill names against this process's
	// skills directory and layer their content under the preface — the
	// system prompt is the content-carrying surface for skills in a
	// worker loop. Unresolvable names are skipped (the skill may only
	// exist on the machine that scheduled the job).
	if block := b.resolveSkillBlock(skillNames); block != "" {
		if strings.TrimSpace(systemPreface) != "" {
			systemPreface += "\n\n"
		}
		systemPreface += block
	}

	// The session tools the job grants on top of the engine's own. A
	// grant this process cannot serve fails the run here, before the
	// model is asked to work without it.
	grants, err := b.jobToolGrants(ctx)
	if err != nil {
		return "", err
	}
	for _, block := range []string{
		recallPromptBlock(scheduler.JobRecallFrom(ctx)),
		deliveryPromptHint(scheduler.JobDeliveryFrom(ctx)),
	} {
		if block == "" {
			continue
		}
		if strings.TrimSpace(systemPreface) != "" {
			systemPreface += "\n\n"
		}
		systemPreface += block
	}

	cfg := workers.WorkerReActConfig{
		MaxTurns:        15,
		SystemPrompt:    buildSchedulerSystemPrompt(systemPreface, tools),
		AllowedCommands: tools,
		PluginTools:     grants,
		ReadOnly:        false,
	}

	var answer string
	err = b.overRoutes(ctx, routes, func(r runRoute) error {
		var runErr error
		answer, runErr = b.runHeadlessOn(ctx, r, cfg, task, description, dangerousConfirmed, grants)
		return runErr
	})
	return answer, err
}

// runHeadlessOn is one attempt of a scheduled agent run, on one model. It
// returns the run's answer; everything the tools printed goes to the
// job's run report.
func (b *schedulerBridge) runHeadlessOn(ctx context.Context, route runRoute, cfg workers.WorkerReActConfig, task, description string, dangerousConfirmed bool, grants []string) (string, error) {
	report := scheduler.RunReportFrom(ctx)
	report.SetModel(route.provider, route.model)
	trail := scheduler.TrailFrom(ctx)
	trail.Model(route.provider, route.model)
	ctx = workers.WithToolObserver(ctx, func(e workers.ToolEvent) {
		trail.Tool(scheduler.ToolStep{Tool: e.Tool, Args: e.Args, Status: e.Status, Output: e.Output, Started: e.Started, Duration: e.Duration})
	})
	pc := newSchedulerPolicyChecker(b, b.cli.logger, dangerousConfirmed, grants)
	// Register in the run registry so /agents and @agents can observe (and
	// cancel) scheduler-driven executions like any other agent run.
	// CallID names the job that fired this run, so its agent node on the
	// live dashboard links back to the scheduler job node.
	runCtx, liveRun := runs.Default().Begin(ctx, runs.Info{
		Kind:   runs.KindHeadless,
		Agent:  "scheduler",
		Task:   description + ": " + task,
		Origin: "scheduler",
		CallID: schedulerJobNodeFrom(ctx),
	})
	res, err := workers.RunWorkerReAct(
		runCtx,
		cfg,
		task,
		route.client,
		workers.NewFileLockManager(),
		nil, // skills — not propagated to scheduled tasks for now
		pc,
		b.cli.logger,
	)
	liveRun.End(err)
	if err != nil {
		return "", err
	}
	if res == nil {
		return "", fmt.Errorf("scheduler: headless agent returned nil result")
	}
	// The answer is the job's result: it is what is delivered, compared
	// for a change and shown to the next run. What the tools printed on
	// the way is kept beside it. A run that ended without an answer (it
	// ran out of turns) has only what it printed.
	answer := strings.TrimSpace(res.Metadata[workers.MetadataFinalAnswer])
	if answer == "" {
		answer = res.Output
	} else if strings.TrimSpace(res.Output) != answer {
		report.SetTranscript(res.Output)
	}
	// A call that needed an approval nobody could give makes the run a
	// failed one: its answer was written without the work it was asked
	// to do, and every next run would hit the same refusal.
	if refused := pc.refusedForApproval(); len(refused) > 0 {
		report.SetTranscript(res.Output)
		return "", needsApprovalError(refused)
	}
	trail.Answer(answer)
	return answer, nil
}

// schedulerJobNodeFrom returns the dashboard node of the scheduler job whose
// action runs under ctx, "" when ctx is not a job's.
func schedulerJobNodeFrom(ctx context.Context) string {
	if id := pulse.ParentFrom(ctx); strings.HasPrefix(id, scheduler.PulseJobNodePrefix) {
		return id
	}
	return ""
}

// resolveSkillBlock re-resolves persona skill names into an injection
// block. Names that no longer resolve (skill deleted, or the job was
// created on another machine) are skipped — skill propagation is
// best-effort context, never a reason to fail a scheduled run.
func (b *schedulerBridge) resolveSkillBlock(skillNames []string) string {
	if len(skillNames) == 0 || b.cli == nil || b.cli.personaHandler == nil {
		return ""
	}
	mgr := b.cli.personaHandler.GetManager()
	if mgr == nil {
		return ""
	}
	resolved := make([]*persona.Skill, 0, len(skillNames))
	for _, name := range skillNames {
		if skill, err := mgr.GetSkillByName(name); err == nil && skill != nil {
			resolved = append(resolved, skill)
		}
	}
	return buildSkillInjectionBlock(resolved)
}

// buildSchedulerSystemPrompt frames the LLM correctly for a top-level
// scheduled-job firing AND teaches it the chatcli XML tool-call format.
//
// Two modes the worker supports:
//
//  1. Native function calling (Anthropic API key auth, OpenAI, Gemini,
//     etc.): tool schemas flow via the API. The worker REPLACES our
//     SystemPrompt with its own native-mode prompt at fire time
//     (worker_react.go), so our framing is dropped on this path. The
//     LLM still sees tool schemas and can call them via the API.
//
//  2. Text mode (Anthropic OAuth — the chat.ai login path, no API key):
//     the worker keeps our SystemPrompt intact. The LLM has NO tool
//     schemas via API and MUST emit the chatcli XML tool-call format
//     in its response text:
//
//     <tool_call name="@coder" args='{"cmd":"exec","args":{"cmd":"open -a Docker"}}' />
//
//     If we don't teach this syntax, the LLM falls back to its
//     training-data hallucination of tool calls (Anthropic's prose
//     `<function_calls><invoke>` style), the parser sees zero tool
//     calls, and the worker reports "success" with the LLM's
//     fabricated output as the final answer — i.e. nothing actually
//     ran but the job log claims it did.
//
// To cover both, we include the XML instructions even though they're
// redundant in native mode (where they're discarded). In text mode
// they prevent the silent-hallucination bug.
func buildSchedulerSystemPrompt(preface string, tools []string) string {
	var sb strings.Builder
	if strings.TrimSpace(preface) != "" {
		sb.WriteString(preface)
		sb.WriteString("\n\n")
	}
	sb.WriteString("You are running a scheduled task autonomously inside ChatCLI. ")
	sb.WriteString("You have full execution authority — there is no parent agent and no human at the keyboard. ")
	sb.WriteString("You MUST use the available tools to actually perform the task. Do not refuse on the basis of being a CLI/subagent context — you have the exec tool and can launch any command the host policy allows, including GUI commands like \"open -a SomeApp\" on macOS.\n\n")

	sb.WriteString("## TOOL-CALL FORMAT (CRITICAL)\n\n")
	sb.WriteString("If your runtime exposes native function/tool calling, use it directly via the API.\n")
	sb.WriteString("Otherwise, emit tool calls as inline XML in your response — this is the ONLY format the worker parses. ")
	sb.WriteString("Do NOT use any other tool-call syntax (no `<function_calls>`, no `<invoke>`, no markdown code-block tool calls). ")
	sb.WriteString("Those are silently ignored and the job will report \"success\" with no work done.\n\n")
	sb.WriteString("Canonical XML form:\n")
	sb.WriteString("  <tool_call name=\"@coder\" args='{\"cmd\":\"<subcommand>\",\"args\":{...}}' />\n\n")
	sb.WriteString("Examples for the most common subcommands:\n")
	sb.WriteString("  shell exec : <tool_call name=\"@coder\" args='{\"cmd\":\"exec\",\"args\":{\"cmd\":\"open -a Docker\"}}' />\n")
	sb.WriteString("  read file  : <tool_call name=\"@coder\" args='{\"cmd\":\"read\",\"args\":{\"file\":\"main.go\"}}' />\n")
	sb.WriteString("  write file : <tool_call name=\"@coder\" args='{\"cmd\":\"write\",\"args\":{\"file\":\"out.txt\",\"content\":\"hello\"}}' />\n")
	sb.WriteString("  search     : <tool_call name=\"@coder\" args='{\"cmd\":\"search\",\"args\":{\"term\":\"Login\",\"dir\":\".\"}}' />\n\n")

	sb.WriteString("## RULES\n")
	sb.WriteString("1. Plan the task in your head, then take action with tools. Don't ask clarifying questions — there is no one to answer.\n")
	sb.WriteString("2. For shell-like work (opening apps, running CLIs, validating services, posting status), use the exec tool. Pre-authorization for the job has already been handled by the scheduler.\n")
	sb.WriteString("3. Emit tool calls one per response (or several in parallel if independent), then wait for the tool result before continuing. The worker injects the result and re-prompts you.\n")
	sb.WriteString("4. After all tools have run, produce a short, structured final summary describing what you did and the outcome — that summary becomes the job's history entry shown via /jobs logs.\n")
	sb.WriteString("5. If a tool fails, surface the error in your summary instead of looping silently. Never fabricate tool output: only describe results that came back from real tool calls.\n")
	fmt.Fprintf(&sb, "\nAvailable @coder subcommands: %s\n", strings.Join(tools, ", "))
	if tmp := os.Getenv("CHATCLI_AGENT_TMPDIR"); tmp != "" {
		fmt.Fprintf(&sb, "\nScratch dir (read/write allowed): %s  (exposed as $CHATCLI_AGENT_TMPDIR to exec)\n", tmp)
	}
	return sb.String()
}

// schedulerPolicyChecker satisfies workers.PolicyChecker for headless
// scheduled tasks. It NEVER prompts — the scheduler runs without a
// human at the keyboard, so any "Ask" classification must fail closed
// unless the job pre-authorized via i_know. This mirrors the same
// semantics used by ClassifyShellCommand at enqueue/fire time.
//
// dangerousConfirmed mirrors Job.DangerousConfirmed (set by --i-know
// on /schedule or i_know:true on @scheduler) and is threaded all the
// way down from action.Execute → bridge.ExecuteSlashCommand /
// RunAgentTask → runHeadlessAgent → here. Ask + dangerousConfirmed
// admits; denylist still rejects regardless (deny beats --i-know).
type schedulerPolicyChecker struct {
	bridge             *schedulerBridge
	logger             *zap.Logger
	dangerousConfirmed bool
	// granted holds the session tools the job names explicitly. Naming a
	// tool on the job is the creator's go-ahead for the run to call it,
	// so an "Ask" on it is admitted; a "Deny" still rejects.
	granted map[string]bool

	// ledger holds the calls refused for want of an approval. Tool calls
	// of one turn may run in parallel.
	ledgerMu sync.Mutex
	ledger   approvalLedger
}

// refusedForApproval returns the calls this run was refused because they
// needed an approval and nobody could give it.
func (p *schedulerPolicyChecker) refusedForApproval() []string {
	p.ledgerMu.Lock()
	defer p.ledgerMu.Unlock()
	return append([]string(nil), p.ledger.calls...)
}

func newSchedulerPolicyChecker(b *schedulerBridge, logger *zap.Logger, dangerousConfirmed bool, grants []string) *schedulerPolicyChecker {
	granted := make(map[string]bool, len(grants))
	for _, g := range grants {
		granted[strings.ToLower(g)] = true
	}
	return &schedulerPolicyChecker{bridge: b, logger: logger, dangerousConfirmed: dangerousConfirmed, granted: granted}
}

// CheckAndPrompt classifies a tool call against the live coder policy.
// Allow → permit. Deny → reject with the classification reason. Ask →
// admit when the job pre-authorized via i_know; otherwise reject with
// a hint pointing at /config security allow or shell:/--i-know.
// Never blocks on stdin.
func (p *schedulerPolicyChecker) CheckAndPrompt(_ context.Context, toolName, args string) (bool, string) {
	pm := p.bridge.getPolicyManager()
	if pm == nil {
		return false, "scheduler: policy manager unavailable; refusing tool call (fail-closed)"
	}
	switch pm.Check(toolName, args) {
	case coder.ActionAllow:
		return true, ""
	case coder.ActionDeny:
		// Denylist always wins — even with i_know.
		return false, fmt.Sprintf("scheduler: tool %q denied by coder policy", toolName)
	case coder.ActionAsk:
		if p.dangerousConfirmed || p.granted[strings.ToLower(strings.TrimSpace(toolName))] {
			return true, ""
		}
		p.ledgerMu.Lock()
		p.ledger.add(toolName, args)
		p.ledgerMu.Unlock()
		return false, fmt.Sprintf(
			"scheduler: tool %q requires user confirmation (\"Ask\") — scheduled tasks have no human to prompt. "+
				"Pre-authorize this job at enqueue with i_know:true (e.g. {\"cmd\":\"schedule\",\"args\":{...,\"i_know\":true}}) "+
				"or add a persistent allow rule via /config security allow.",
			toolName,
		)
	default:
		return false, fmt.Sprintf("scheduler: tool %q has unrecognized policy classification", toolName)
	}
}

// DispatchWorker runs a single worker. Not exposed yet — stub returns
// an explanatory error so scheduled agent_task actions still work.
func (b *schedulerBridge) DispatchWorker(_ context.Context, agentType, task string) (string, error) {
	// Route through the agent mode's orchestrator if available; else
	// fall back to a plain agent_task message.
	_ = agentType
	_ = task
	return "", fmt.Errorf("scheduler: worker_dispatch routed through agent_task (use RunAgentTask)")
}

// SendLLMPrompt runs a single LLM call using the currently-configured
// client.
func (b *schedulerBridge) SendLLMPrompt(ctx context.Context, system, prompt string, maxTokens int) (string, int, float64, error) {
	// Budget hard stop covers scheduled runs too — unattended recurring
	// jobs are exactly the runaway-spend case the gate exists for.
	if err := b.cli.budgetBlockedErr(); err != nil {
		return "", 0, 0, err
	}
	routes, err := b.jobRoutes(ctx)
	if err != nil {
		return "", 0, 0, err
	}
	if maxTokens <= 0 {
		maxTokens = 512
	}
	hist := []models.Message{}
	if strings.TrimSpace(system) != "" {
		hist = append(hist, models.Message{Role: "system", Content: system})
	}
	var text string
	var used runRoute
	err = b.overRoutes(ctx, routes, func(r runRoute) error {
		var sendErr error
		used = r
		scheduler.RunReportFrom(ctx).SetModel(r.provider, r.model)
		scheduler.TrailFrom(ctx).Model(r.provider, r.model)
		text, sendErr = b.dedicatedClient(r).SendPrompt(ctx, prompt, hist, maxTokens)
		return sendErr
	})
	if err != nil {
		return "", 0, 0, err
	}
	// Token/cost accounting: scheduled runs spend real money like any other
	// turn — record them in the session tracker and report the figures back
	// to the scheduler. Deliberately a character estimate, NOT
	// GetUsageOrEstimate: even on a dedicated client the estimate is
	// self-contained and immune to any state sharing a fallback path keeps.
	usage := models.EstimateFromChars(len(system)+len(prompt), len(text))
	cost := estimateTurnCostUSD(used.provider, used.model, usage)
	if b.cli.costTracker != nil {
		b.cli.costTracker.RecordRealUsage(used.provider, used.model, usage)
	}
	return text, usage.TotalTokens, cost, nil
}

// dedicatedClient returns a client of the route that is not the
// interactive session's: provider clients keep last-write usage state,
// and a scheduled call sharing the session's client would clobber (and be
// clobbered by) a concurrent interactive turn's usage. A route the job
// named already has its own; the session's falls back to the shared one
// rather than failing the job.
func (b *schedulerBridge) dedicatedClient(r runRoute) client.LLMClient {
	if !r.session || b.cli.manager == nil {
		return r.client
	}
	if c, err := b.cli.manager.GetClient(r.provider, r.model); err == nil && c != nil {
		return c
	}
	return r.client
}

// FireHook dispatches a hook event synchronously.
func (b *schedulerBridge) FireHook(event hooks.HookEvent) *hooks.HookResult {
	if b.cli.hookManager == nil {
		return nil
	}
	return b.cli.hookManager.Fire(context.Background(), event)
}

// RunShell executes a shell command with scheduler-scoped safety. When
// coderSafetyBypass is true and the operator permitted it via
// CHATCLI_SCHEDULER_SHELL_ALLOW_BYPASS=true, the command runs without
// the coder policy allowlist.
//
// dangerousConfirmed mirrors Job.DangerousConfirmed (set by --i-know
// on /schedule or i_know:true on @scheduler). When true, the fire-time
// recheck admits "Ask" classifications — the user already pre-authorized
// at enqueue. Denylist still rejects regardless (deny beats --i-know).
//
// Defense-in-depth: even though Enqueue already preflight-checked this
// command via ClassifyShellCommand, we reload the on-disk policy here
// and re-check. This catches the case where the operator adds a deny
// rule (or removes an allow) between a cron job's schedule and its
// fire — the job fails instead of running something that's now
// disallowed.
func (b *schedulerBridge) RunShell(ctx context.Context, cmd string, envOverrides map[string]string, coderSafetyBypass, dangerousConfirmed bool) (string, string, int, error) {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return "", "", -1, fmt.Errorf("scheduler shell: empty command")
	}
	allowBypass := strings.EqualFold(strings.TrimSpace(os.Getenv("CHATCLI_SCHEDULER_SHELL_ALLOW_BYPASS")), "true")
	if coderSafetyBypass && !allowBypass {
		return "", "", -1, fmt.Errorf("scheduler shell: bypass_safety requires CHATCLI_SCHEDULER_SHELL_ALLOW_BYPASS=true")
	}

	// Fire-time policy re-check (skipped only when an operator
	// explicitly authorized the bypass above).
	if !coderSafetyBypass {
		switch b.classifyCommand(b.reloadPolicyManager(), cmd) {
		case scheduler.ShellPolicyDeny:
			// Deny always wins — even with --i-know.
			return "", "", -1, fmt.Errorf("%w: policy denies %q at fire time",
				scheduler.ErrShellPolicyDeny, truncateBridge(cmd, 120))
		case scheduler.ShellPolicyAsk:
			if !dangerousConfirmed {
				return "", "", -1, fmt.Errorf("%w: policy requires approval for %q at fire time",
					scheduler.ErrShellPolicyAsk, truncateBridge(cmd, 120))
			}
			// dangerousConfirmed=true: user pre-authorized at
			// enqueue via --i-know / i_know:true. Proceed.
		case scheduler.ShellPolicyAllow:
			// proceed
		}
	}

	shellCmd := "/bin/sh"
	shellFlag := "-c"
	if runtime.GOOS == "windows" {
		shellCmd = "cmd.exe"
		shellFlag = "/C"
	}
	execCmd := exec.CommandContext(ctx, shellCmd, shellFlag, cmd) //#nosec G204 -- operator-scheduled; preflight + fire-time policy checks gate arbitrary input
	if len(envOverrides) > 0 {
		env := os.Environ()
		for k, v := range envOverrides {
			env = append(env, k+"="+v)
		}
		execCmd.Env = env
	}
	var stdout, stderr bytes.Buffer
	execCmd.Stdout = &stdout
	execCmd.Stderr = &stderr
	err := execCmd.Run()
	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code = exitErr.ExitCode()
			// Completed process — err is not a transport error.
			return stdout.String(), stderr.String(), code, nil
		}
		return stdout.String(), stderr.String(), -1, err
	}
	return stdout.String(), stderr.String(), 0, nil
}

// KubeconfigPath resolves the kubeconfig for evaluators.
func (b *schedulerBridge) KubeconfigPath() string {
	for _, env := range []string{"CHATCLI_KUBECONFIG", "KUBECONFIG"} {
		if v := strings.TrimSpace(os.Getenv(env)); v != "" {
			return v
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidate := filepath.Join(home, ".kube", "config")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

// DockerSocketPath resolves the Docker engine socket.
func (b *schedulerBridge) DockerSocketPath() string {
	if v := strings.TrimSpace(os.Getenv("DOCKER_HOST")); v != "" {
		return v
	}
	return ""
}

// WorkspaceDir resolves the chatcli workspace root.
func (b *schedulerBridge) WorkspaceDir() string {
	if wd := detectProjectDir(); wd != "" {
		return wd
	}
	wd, _ := os.Getwd()
	return wd
}

// LLMClient exposes the live client.
func (b *schedulerBridge) LLMClient() client.LLMClient {
	c, _, _ := b.route()
	return c
}

// AppendHistory inserts a message into chat history.
func (b *schedulerBridge) AppendHistory(msg models.Message) {
	b.cli.mu.Lock()
	defer b.cli.mu.Unlock()
	b.cli.history = append(b.cli.history, msg)
}

// PublishEvent forwards scheduler events into the CLI event bus /
// status line. The Ctrl+J overlay listens to version bumps; this hook
// is where we'd also push into a dedicated channel if desired.
func (b *schedulerBridge) PublishEvent(evt scheduler.Event) {
	// Ensure the status-line refresh cycle notices fresh events by
	// force-refreshing the go-prompt prefix. Cheap no-op if not in an
	// interactive loop.
	b.cli.markSchedulerDirty()

	// Tell the terminal about jobs that asked to be announced (/wait,
	// /schedule --notify) now that waits no longer hold the prompt.
	b.cli.onSchedulerEvent(evt)

	// Safety net: a park job that dies OUTSIDE its executor (action
	// timeout, breaker open, retries exhausted, WAL write error) never
	// reaches the executor's own wake-up fallbacks — without this hook
	// the parked agent stays suspended forever and the user is told
	// nothing unless they run /parked. Wake the agent with an error
	// outcome; the resume path is idempotent per token.
	if token, outcome, detail, ok := parkWakeupFromEvent(evt); ok {
		if err := b.wakeParkedAgent(token, outcome, detail); err != nil && b.cli.logger != nil {
			b.cli.logger.Warn("park: failed to wake agent after scheduler job failure",
				zap.String("token", token),
				zap.String("job_id", string(evt.JobID)),
				zap.Error(err))
		}
	}
	_ = time.Now
}

// parkWakeupFromEvent decides whether a scheduler event represents a
// park job dying without having resumed its agent, and if so, how to
// wake it. Park jobs carry the resume token in Owner.Tag. Cancellation
// is deliberately excluded — /cancel-park owns that conversation.
func parkWakeupFromEvent(evt scheduler.Event) (token, outcome, detail string, ok bool) {
	if evt.Type != scheduler.EventJobFailed && evt.Type != scheduler.EventJobTimedOut {
		return "", "", "", false
	}
	if evt.Owner.Kind != "park" || evt.Owner.Tag == "" {
		return "", "", "", false
	}
	outcome = "error"
	if evt.Type == scheduler.EventJobTimedOut {
		outcome = "timeout"
	}
	detail = fmt.Sprintf("scheduler job %q (%s) ended without resuming: %s", evt.Name, evt.JobID, evt.Message)
	return evt.Owner.Tag, outcome, detail, true
}

// truncateBridge mirrors scheduler.truncate but lives here so we
// don't export a helper from the scheduler package for one caller.
func truncateBridge(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return textfold.Cut(s, n) + "…"
}

// NotifyParkComplete is called by the AgentResume scheduler action when
// a parked agent's wait condition is satisfied. The bridge enqueues the
// resume token onto the CLI's pending queue and prints a banner; the
// outer Run() loop in cli.go consumes the queue between user prompts
// and re-enters the agent loop via AgentMode.RunResumed.
//
// The implementation is deliberately decoupled from any synchronous
// agent invocation — the scheduler dispatcher must not block waiting
// on the user's interactive loop.
func (b *schedulerBridge) NotifyParkComplete(_ context.Context, token, outcome, detail string) error {
	return b.wakeParkedAgent(token, outcome, detail)
}

// wakeParkedAgent is the context-free body of NotifyParkComplete — the
// operation is fire-and-forget by design (queue + banner + TTY inject)
// and must never block on a caller's lifetime, so no context
// participates. PublishEvent's park wake-up net calls this directly.
func (b *schedulerBridge) wakeParkedAgent(token, outcome, detail string) error {
	if b.cli == nil {
		return fmt.Errorf("park: bridge not bound to CLI")
	}

	// In-turn waiter first (unattended surfaces): the park's own turn is
	// blocked in runParkedInline waiting for this wake — deliver directly
	// and skip the REPL machinery (queue, banner, TTY inject), none of
	// which can reach a remote client. Buffered(1) send never blocks; a
	// duplicate wake for the same token is dropped on the floor, matching
	// the idempotent-resume semantics of the queue path.
	if ch := b.cli.parkWaiter(token); ch != nil {
		select {
		case ch <- parkOutcome{Outcome: outcome, Detail: detail}:
		default:
		}
		b.cli.logger.Info("park: wake delivered to in-turn waiter",
			zap.String("token", token),
			zap.String("outcome", outcome))
		b.cli.markSchedulerDirty()
		return nil
	}

	b.cli.pendingResumeMu.Lock()
	b.cli.pendingResumeQueue = append(b.cli.pendingResumeQueue, token)
	b.cli.pendingResumeMu.Unlock()

	// Stash the outcome+detail on a per-token map so the resume code
	// (cli.go consumer) can pass them to AgentMode.RunResumed without
	// re-reading the scheduler job. This is in-memory only — if the
	// process restarts before the resume runs, the snapshot's stored
	// LastResumeAt + scheduler audit log carry the forensic record.
	b.cli.parkOutcomeMu.Lock()
	if b.cli.parkOutcomes == nil {
		b.cli.parkOutcomes = map[string]parkOutcome{}
	}
	b.cli.parkOutcomes[token] = parkOutcome{Outcome: outcome, Detail: detail}
	b.cli.parkOutcomeMu.Unlock()

	// Print a banner so the user sees the readiness immediately. fmt
	// writes from this goroutine appear above the go-prompt input line
	// — go-prompt redraws the prompt at the bottom on its next tick.
	// Never on unattended surfaces: there stdout is a protocol channel
	// or a quarantine pipe, and there is no prompt to redraw.
	if !b.cli.unattended {
		fmt.Println()
		fmt.Println(colorize("  🔔 "+
			fmt.Sprintf("park ready: token=%s outcome=%s — auto-resuming…",
				token, outcome),
			ColorCyan+ColorBold))
		fmt.Println()
	}

	b.cli.markSchedulerDirty()
	b.cli.logger.Info("park: notified ready",
		zap.String("token", token),
		zap.String("outcome", outcome))

	// Foreground takeover: inject "/resume <token>\r" into the
	// controlling TTY so go-prompt sees a real submit and the executor
	// fires. The executor calls drainPendingResumes() first — which
	// consumes the token we already queued above, runs RunResumed, and
	// deletes the snapshot — and only then routes the user's typed
	// command. handleResumeCommand checks recentlyResumedTokens and
	// silently no-ops when the drain already won the race, so the
	// injection is not double-fired and the user does not see a
	// "snapshot not found" error.
	//
	// On platforms where TIOCSTI is unavailable or restricted (macOS
	// since Ventura without legacy_pty_emulation, sandboxed envs), the
	// inject returns errTTYInjectUnsupported; the executor-hook drain
	// still consumes the queue when the user types any character.
	// While a run is active (agent/coder loop), skip the injection
	// entirely: the injected line would land on the ACTIVE loop's stdin
	// reader and be delivered to the LLM as a bogus user instruction.
	// The token is already queued, so drainPendingResumes picks it up
	// as soon as the foreground work returns to the idle prompt.
	if b.cli.isExecuting.Load() {
		b.cli.logger.Debug("park: run active, skipping TTY inject (resume stays queued)",
			zap.String("token", token))
		return nil
	}
	if b.cli.unattended {
		// No controlling TTY and no REPL drain — the token stays queued for
		// forensics, but injecting would write into the protocol channel.
		b.cli.logger.Debug("park: unattended surface, skipping TTY inject",
			zap.String("token", token))
		return nil
	}
	if err := injectTTYLine("/resume " + token); err != nil {
		b.cli.logger.Debug("park: TTY inject failed (auto-resume requires user keypress)",
			zap.String("token", token), zap.Error(err))
	}
	return nil
}

// RunHTTPProbe performs the HTTP request used by ActionParkPoll. It
// keeps the per-action executor thin and centralizes timeout / TLS /
// redirect policy so future hardening lands in one place. The body is
// length-capped to keep snapshot/event payloads bounded.
func (b *schedulerBridge) RunHTTPProbe(ctx context.Context, url, method string, headers map[string]string, timeout time.Duration) (int, string, error) {
	if strings.TrimSpace(url) == "" {
		return 0, "", fmt.Errorf("park_poll: empty url")
	}
	if method == "" {
		method = "GET"
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	hc := &httpProbeClient{Timeout: timeout}
	return hc.Do(ctx, method, url, headers)
}
