/*
 * ChatCLI - Scheduler: CLIBridge interface.
 *
 * The scheduler lives inside the cli package tree but deliberately does
 * NOT import the top-level cli.ChatCLI struct — that would create a
 * circular dependency with command_handler.go, cli_completer.go,
 * agent_mode.go, and everything else that will in turn want to call
 * the scheduler.
 *
 * Instead, everything the scheduler needs from the host process is
 * abstracted behind CLIBridge. The implementation lives in
 * cli/scheduler_bridge.go (top-level cli package) and is constructed
 * at NewChatCLI time. Unit tests provide a mock implementation.
 *
 * The bridge surface is deliberately wide — a narrow surface would
 * force us to duplicate logic, and the scheduler is already a
 * privileged subsystem (it can fire any slash command the user can).
 */
package scheduler

import (
	"context"
	"time"

	"github.com/diillson/chatcli/cli/hooks"
	"github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/models"
)

// SkillAwareBridge is an optional CLIBridge capability: bridges that can
// re-resolve persona skill names and inject their content into headless
// agent runs implement it. Kept OUT of CLIBridge so adding the capability
// does not break external implementations of the exported interface;
// executors type-assert and fall back to RunAgentTask when absent.
type SkillAwareBridge interface {
	// RunAgentTaskWithSkills is RunAgentTask plus the skill names the
	// creating run carried; unresolvable names are skipped, never fatal.
	RunAgentTaskWithSkills(ctx context.Context, task, systemHint string, dangerousConfirmed bool, skills []string) (string, error)
}

// ModelReporter is an optional CLIBridge capability: a bridge that runs
// agent tasks and prompts names the model it runs them on. A daemon whose
// bridge lacks it cannot run either, and says so in its status.
type ModelReporter interface {
	ActiveModel() (provider, model string)
}

// ModelDriftReporter is an optional CLIBridge capability of a daemon's
// bridge: it names the model the interactive session switched to when the
// daemon could not adopt it and is still on the one before. Without it a
// status that shows the old model reads as a switch that never happened.
type ModelDriftReporter interface {
	// ModelDrift returns the model that was asked for and why it was not
	// adopted (ModelDriftProviderMissing or ModelDriftBuildFailed); empty
	// strings when the daemon is on the model the session is on.
	ModelDrift() (provider, model, why string)
}

// The reasons ModelDrift gives.
const (
	ModelDriftProviderMissing = "provider_missing"
	ModelDriftBuildFailed     = "build_failed"
)

// AsModelDriftReporter finds the ModelDriftReporter capability on b or on
// a bridge it wraps.
func AsModelDriftReporter(b CLIBridge) (ModelDriftReporter, bool) {
	for _, link := range bridgeChain(b) {
		if mr, ok := link.(ModelDriftReporter); ok {
			return mr, true
		}
	}
	return nil, false
}

// bridgeChain returns b followed by every bridge it wraps, outermost
// first. A wrapper embeds the CLIBridge interface, which hides every
// method outside that interface from a plain type assertion: the daemon's
// event fan-out wrapper made a skill-aware bridge look like one that is
// not. Wrappers expose what they wrap through Unwrap, and the finders
// below look along the chain.
func bridgeChain(b CLIBridge) []CLIBridge {
	var chain []CLIBridge
	for b != nil {
		chain = append(chain, b)
		w, ok := b.(interface{ Unwrap() CLIBridge })
		if !ok {
			break
		}
		b = w.Unwrap()
	}
	return chain
}

// AsSkillAware finds the SkillAwareBridge capability on b or on a bridge
// it wraps.
func AsSkillAware(b CLIBridge) (SkillAwareBridge, bool) {
	for _, link := range bridgeChain(b) {
		if sb, ok := link.(SkillAwareBridge); ok {
			return sb, true
		}
	}
	return nil, false
}

// AsModelReporter finds the ModelReporter capability on b or on a bridge
// it wraps.
func AsModelReporter(b CLIBridge) (ModelReporter, bool) {
	for _, link := range bridgeChain(b) {
		if mr, ok := link.(ModelReporter); ok {
			return mr, true
		}
	}
	return nil, false
}

// CLIBridge is implemented by the top-level cli.ChatCLI so the
// scheduler can invoke slash commands, dispatch agent tasks, query the
// LLM, fire hooks, and read K8s / workspace state.
type CLIBridge interface {
	// ExecuteSlashCommand runs a /foo command as if the user typed it.
	// Returns the output captured and whether the command asked to
	// exit the CLI loop. dangerousConfirmed mirrors
	// Job.DangerousConfirmed so the scheduler's headless policy
	// checker can admit "Ask" classifications when the job was
	// pre-authorized via --i-know / i_know:true.
	ExecuteSlashCommand(ctx context.Context, line string, dangerousConfirmed bool) (output string, exit bool, err error)

	// RunAgentTask boots a ReAct loop with the given task + system
	// prompt hint (same API as ChatCLI.agentMode.Run). Returns the
	// final assistant message. dangerousConfirmed has the same
	// semantics as on ExecuteSlashCommand.
	RunAgentTask(ctx context.Context, task, systemHint string, dangerousConfirmed bool) (string, error)

	// DispatchWorker runs a single worker (see cli/agent/workers) with
	// the named agent type and task. Useful as a lightweight action
	// when the user wants one-shot behavior without full ReAct state.
	DispatchWorker(ctx context.Context, agentType, task string) (string, error)

	// SendLLMPrompt calls the currently-configured LLM client outside
	// the chat history. Used by ActionLLMPrompt and llm_check
	// evaluator.
	SendLLMPrompt(ctx context.Context, system, prompt string, maxTokens int) (text string, tokens int, cost float64, err error)

	// FireHook dispatches a chatcli hook event synchronously and
	// returns the HookResult (for scheduler use of action_type=hook).
	FireHook(event hooks.HookEvent) *hooks.HookResult

	// RunShell executes a shell command under CoderMode safety rules
	// (same allowlist the agent mode enforces). When coderSafetyBypass
	// is true and the operator has explicitly granted it, the command
	// runs without the allowlist — reserved for trusted automation.
	//
	// dangerousConfirmed mirrors Job.DangerousConfirmed (set by
	// --i-know on /schedule or i_know:true on @scheduler). When true,
	// the fire-time recheck admits "Ask" classifications — the user
	// already pre-authorized at enqueue. Denylist still rejects (deny
	// always beats --i-know). Action executors that hold an env.Job
	// (e.g. action/shell.go) MUST pass env.Job.DangerousConfirmed
	// here; otherwise jobs admitted via i_know fail their re-check.
	//
	// Defense in depth: even though Enqueue already preflight-checked
	// every shell command via ClassifyShellCommand, RunShell re-checks
	// at fire time so policy changes between schedule and execution
	// propagate — a command that was Allowed when enqueued but that
	// now hits a new Deny rule must fail instead of running.
	RunShell(ctx context.Context, cmd string, envOverrides map[string]string, coderSafetyBypass, dangerousConfirmed bool) (stdout string, stderr string, exitCode int, err error)

	// ClassifyShellCommand asks the host's CoderMode policy whether a
	// raw shell command would be allowed, denied, or require
	// interactive approval. Called by Scheduler.Enqueue to pre-flight
	// every shell command in a Job (action + wait condition + nested
	// composites) before the job is even admitted — so daemon-mode
	// jobs can never hit an interactive prompt downstream.
	//
	// The scheduler never itself prompts the user; this method is the
	// one chance to classify. Returning ShellPolicyAsk means "would
	// normally prompt" and causes the scheduler to reject the enqueue
	// unless the job is explicitly marked DangerousConfirmed (user
	// passed --i-know, or the agent passed i_know:true in its tool
	// call with explicit user blessing upstream).
	ClassifyShellCommand(cmd string) ShellPolicy

	// KubeconfigPath returns the path the K8s evaluator should use
	// (honors CHATCLI_KUBECONFIG, KUBECONFIG, or the watcher's config).
	KubeconfigPath() string

	// DockerSocketPath returns the docker engine socket (env
	// DOCKER_HOST or unix:///var/run/docker.sock).
	DockerSocketPath() string

	// WorkspaceDir returns the chatcli workspace root (project dir or
	// CWD), used for resolving relative paths in conditions/actions.
	WorkspaceDir() string

	// LLMClient returns the currently-configured LLM client for
	// evaluators that want to issue their own prompts (llm_check).
	LLMClient() client.LLMClient

	// AppendHistory lets async actions add a message to the chat
	// history (tagged ownership=scheduler so compaction recognizes it).
	AppendHistory(msg models.Message)

	// PublishEvent forwards a scheduler Event to the live cli.bus
	// so the Ctrl+J overlay and the status line can react.
	PublishEvent(evt Event)

	// NotifyParkComplete is called by ActionAgentResume when a parked
	// agent's wait condition is satisfied (timer elapsed, probe matched,
	// or deadline reached). The bridge resolves the snapshot, restores
	// the interactive agent loop, and injects parkResult as the synthetic
	// tool-call result that the @park invocation would have returned.
	//
	// outcome is one of "elapsed", "matched", "timeout", "cancelled" —
	// short tags driven by the action that fired this notify.
	// detail carries the raw probe output (HTTP body, stdout) when
	// relevant; passed through verbatim to the agent's system prompt.
	NotifyParkComplete(ctx context.Context, token, outcome, detail string) error

	// RunHTTPProbe issues a single HTTP request against url with the
	// given method and headers, and returns the status code, body
	// (capped to a sane size), and error. Used by ActionParkPoll. The
	// bridge implementation centralizes timeout, redirect policy, TLS
	// and proxy semantics so action executors stay terse.
	RunHTTPProbe(ctx context.Context, url, method string, headers map[string]string, timeout time.Duration) (status int, body string, err error)
}

// noopBridge is used when scheduler runs without a host (daemon mode
// before any CLI has attached). Actions that require the bridge
// return an explanatory error via the specific executor.
type noopBridge struct{}

// NewNoopBridge returns a bridge whose methods all return stubs. Used
// in tests and by the daemon when no CLI is attached.
func NewNoopBridge() CLIBridge { return noopBridge{} }

func (noopBridge) ExecuteSlashCommand(_ context.Context, _ string, _ bool) (string, bool, error) {
	return "", false, ErrNoDaemon
}
func (noopBridge) RunAgentTask(_ context.Context, _, _ string, _ bool) (string, error) {
	return "", ErrNoDaemon
}
func (noopBridge) DispatchWorker(_ context.Context, _, _ string) (string, error) {
	return "", ErrNoDaemon
}
func (noopBridge) SendLLMPrompt(_ context.Context, _, _ string, _ int) (string, int, float64, error) {
	return "", 0, 0, ErrNoDaemon
}
func (noopBridge) FireHook(_ hooks.HookEvent) *hooks.HookResult { return nil }
func (noopBridge) RunShell(_ context.Context, _ string, _ map[string]string, _, _ bool) (string, string, int, error) {
	return "", "", -1, ErrNoDaemon
}
func (noopBridge) KubeconfigPath() string         { return "" }
func (noopBridge) DockerSocketPath() string       { return "" }
func (noopBridge) WorkspaceDir() string           { return "" }
func (noopBridge) LLMClient() client.LLMClient    { return nil }
func (noopBridge) AppendHistory(_ models.Message) {}
func (noopBridge) PublishEvent(_ Event)           {}
func (noopBridge) NotifyParkComplete(_ context.Context, _, _, _ string) error {
	return ErrNoDaemon
}
func (noopBridge) RunHTTPProbe(_ context.Context, _, _ string, _ map[string]string, _ time.Duration) (int, string, error) {
	return 0, "", ErrNoDaemon
}

// Without a real bridge (daemon pre-attach, test stubs), classify as
// Ask so every shell preflight rejects unless the job is explicitly
// DangerousConfirmed. Fail-closed default.
func (noopBridge) ClassifyShellCommand(_ string) ShellPolicy { return ShellPolicyAsk }
