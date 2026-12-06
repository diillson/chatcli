package workers

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/diillson/chatcli/cli/agent/runs"
	"github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/llm/manager"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/pkg/pulse"
	"github.com/diillson/chatcli/pkg/textfold"
	"go.uber.org/zap"
)

// DispatcherConfig holds configuration for the async dispatcher.
type DispatcherConfig struct {
	MaxWorkers    int           // max concurrent worker goroutines
	ParallelMode  bool          // whether parallel dispatch is enabled
	Provider      string        // LLM provider for worker instances
	Model         string        // LLM model for worker instances
	WorkerTimeout time.Duration // timeout per individual worker
}

// DefaultMaxWorkers is the default number of concurrent worker goroutines.
const DefaultMaxWorkers = 4

// DefaultWorkerTimeout is the default timeout for a single worker.
const DefaultWorkerTimeout = 10 * time.Minute

// Dispatcher orchestrates parallel agent execution.
type Dispatcher struct {
	registry      *Registry
	lockMgr       *FileLockManager
	llmMgr        manager.LLMManager
	config        DispatcherConfig
	policyChecker PolicyChecker
	pipeline      ExecutionPipeline
	// usageRecorder/callUsageRecorder/budgetGate are boxed behind pointers
	// so Dispatcher stays a comparable type (bare func fields would break
	// that contract).
	usageRecorder     *usageRecorderBox
	callUsageRecorder *callUsageRecorderBox
	budgetGate        *budgetGateBox
	logger            *zap.Logger
	// configMu guards config.Provider/Model: written by UpdateProviderModel
	// from the orchestrator goroutine, read by executeAgent from workers.
	configMu sync.RWMutex
}

// NewDispatcher creates a Dispatcher with the given dependencies.
func NewDispatcher(
	registry *Registry,
	llmMgr manager.LLMManager,
	config DispatcherConfig,
	logger *zap.Logger,
) *Dispatcher {
	if config.MaxWorkers <= 0 {
		config.MaxWorkers = DefaultMaxWorkers
	}
	if config.WorkerTimeout <= 0 {
		config.WorkerTimeout = DefaultWorkerTimeout
	}
	return &Dispatcher{
		registry: registry,
		lockMgr:  NewFileLockManager(),
		llmMgr:   llmMgr,
		config:   config,
		logger:   logger,
	}
}

// MaxWorkers returns the maximum number of concurrent worker goroutines.
func (d *Dispatcher) MaxWorkers() int {
	return d.config.MaxWorkers
}

// UpdateProviderModel updates the provider and model used by worker instances.
// The orchestrator calls it before every dispatch wave so runtime changes —
// /switch, /model, and the AI's own @model route override taken mid-task —
// reach the workers instead of freezing the values captured at Run() start.
// Guarded because executeAgent reads the pair from worker goroutines.
func (d *Dispatcher) UpdateProviderModel(provider, model string) {
	d.configMu.Lock()
	d.config.Provider = provider
	d.config.Model = model
	d.configMu.Unlock()
}

// ProviderModel returns the provider and model the next dispatched worker
// will be built on (absent a per-agent model hint).
func (d *Dispatcher) ProviderModel() (provider, model string) {
	d.configMu.RLock()
	defer d.configMu.RUnlock()
	return d.config.Provider, d.config.Model
}

// SetPolicyChecker sets the policy checker for enforcing security policies
// on tool calls executed by parallel workers.
func (d *Dispatcher) SetPolicyChecker(pc PolicyChecker) {
	d.policyChecker = pc
}

// SetPipeline wires an execution pipeline (quality.Pipeline et al). When
// non-nil, executeAgent invokes pipeline.Run instead of agent.Execute. nil
// restores the direct-call default.
func (d *Dispatcher) SetPipeline(p ExecutionPipeline) {
	d.pipeline = p
}

// Pipeline returns the currently wired pipeline (may be nil).
func (d *Dispatcher) Pipeline() ExecutionPipeline {
	return d.pipeline
}

// Dispatch executes a batch of agent calls, respecting parallelism settings.
// Independent calls run concurrently (up to MaxWorkers), dependent calls run sequentially.
// Returns results in the same order as the input calls.
func (d *Dispatcher) Dispatch(ctx context.Context, calls []AgentCall) []AgentResult {
	return d.DispatchWithProgress(ctx, calls, nil)
}

// DispatchWithProgress executes a batch of agent calls and sends real-time
// AgentEvent notifications to the provided channel. The channel is closed
// when all agents finish. If progressCh is nil, behaves like Dispatch.
func (d *Dispatcher) DispatchWithProgress(ctx context.Context, calls []AgentCall, progressCh chan<- AgentEvent) []AgentResult {
	if len(calls) == 0 {
		if progressCh != nil {
			close(progressCh)
		}
		return nil
	}
	if !d.config.ParallelMode || len(calls) == 1 {
		results := d.dispatchSequentialWithProgress(ctx, calls, progressCh)
		if progressCh != nil {
			close(progressCh)
		}
		return results
	}
	results := d.dispatchParallelWithProgress(ctx, calls, progressCh)
	if progressCh != nil {
		close(progressCh)
	}
	return results
}

// dispatchSequentialWithProgress executes agent calls one by one, emitting progress events.
func (d *Dispatcher) dispatchSequentialWithProgress(ctx context.Context, calls []AgentCall, progressCh chan<- AgentEvent) []AgentResult {
	results := make([]AgentResult, len(calls))
	total := len(calls)

	for i, call := range calls {
		d.logger.Info("Dispatching agent (sequential)",
			zap.String("agent", string(call.Agent)),
			zap.String("task", truncateStr(call.Task, 80)),
			zap.String("callID", call.ID),
		)

		if progressCh != nil {
			progressCh <- AgentEvent{
				Type:   AgentEventStarted,
				CallID: call.ID,
				Agent:  call.Agent,
				Task:   call.Task,
				Index:  i,
				Total:  total,
			}
		}

		result := d.executeAgent(ctx, call)
		results[i] = result

		d.logger.Info("Agent completed (sequential)",
			zap.String("agent", string(call.Agent)),
			zap.String("callID", call.ID),
			zap.Duration("duration", result.Duration),
			zap.Bool("hasError", result.Error != nil),
		)

		if progressCh != nil {
			evtType := AgentEventCompleted
			if result.Error != nil {
				evtType = AgentEventFailed
			}
			progressCh <- AgentEvent{
				Type:     evtType,
				CallID:   result.CallID,
				Agent:    result.Agent,
				Task:     result.Task,
				Duration: result.Duration,
				Error:    result.Error,
				Index:    i,
				Total:    total,
			}
		}
	}

	return results
}

// dispatchParallelWithProgress executes agent calls concurrently, emitting progress events.
func (d *Dispatcher) dispatchParallelWithProgress(ctx context.Context, calls []AgentCall, progressCh chan<- AgentEvent) []AgentResult {
	results := make([]AgentResult, len(calls))
	sem := make(chan struct{}, d.config.MaxWorkers) // semaphore
	var wg sync.WaitGroup
	total := len(calls)

	for i, call := range calls {
		wg.Add(1)
		go func(idx int, ac AgentCall) {
			defer wg.Done()

			// Acquire semaphore slot
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				result := AgentResult{
					CallID: ac.ID,
					Agent:  ac.Agent,
					Task:   ac.Task,
					Error:  ctx.Err(),
				}
				results[idx] = result
				if progressCh != nil {
					progressCh <- AgentEvent{
						Type:   AgentEventFailed,
						CallID: ac.ID,
						Agent:  ac.Agent,
						Task:   ac.Task,
						Error:  ctx.Err(),
						Index:  idx,
						Total:  total,
					}
				}
				return
			}

			d.logger.Info("Dispatching agent (parallel)",
				zap.String("agent", string(ac.Agent)),
				zap.String("task", truncateStr(ac.Task, 80)),
				zap.String("callID", ac.ID),
				zap.Int("workerSlot", idx),
			)

			if progressCh != nil {
				progressCh <- AgentEvent{
					Type:   AgentEventStarted,
					CallID: ac.ID,
					Agent:  ac.Agent,
					Task:   ac.Task,
					Index:  idx,
					Total:  total,
				}
			}

			result := d.executeAgent(ctx, ac)
			results[idx] = result

			d.logger.Info("Agent completed (parallel)",
				zap.String("agent", string(ac.Agent)),
				zap.String("callID", ac.ID),
				zap.Duration("duration", result.Duration),
				zap.Bool("hasError", result.Error != nil),
			)

			if progressCh != nil {
				evtType := AgentEventCompleted
				if result.Error != nil {
					evtType = AgentEventFailed
				}
				progressCh <- AgentEvent{
					Type:     evtType,
					CallID:   result.CallID,
					Agent:    result.Agent,
					Task:     result.Task,
					Duration: result.Duration,
					Error:    result.Error,
					Index:    idx,
					Total:    total,
				}
			}
		}(i, call)
	}

	wg.Wait()
	return results
}

// executeAgent runs a single agent call with timeout and error handling.
func (d *Dispatcher) executeAgent(ctx context.Context, call AgentCall) AgentResult {
	startTime := time.Now()

	// Look up the agent
	agent, ok := d.registry.Get(call.Agent)
	if !ok {
		decide(ctx, pulse.AreaDelegate, string(call.Agent), pulse.VerdictBlocked, reasonUnknownAgent, nil)
		return AgentResult{
			CallID:   call.ID,
			Agent:    call.Agent,
			Task:     call.Task,
			Error:    fmt.Errorf("unknown agent type: %s", call.Agent),
			Duration: time.Since(startTime),
		}
	}

	// Resolve the effective client+effort for this worker:
	//   - agent.Model() non-empty → route through the shared model
	//     resolver (API cache → catalog → family heuristic → optimistic);
	//     cross-provider swaps are honored when the target provider is
	//     configured, otherwise the worker stays on the dispatcher's
	//     default model and the UserMessage is logged.
	//   - agent.Effort() non-empty → attached to ctx via WithEffortHint,
	//     so the provider's SendPrompt opts into extended thinking /
	//     reasoning_effort for every LLM call in this worker's ReAct loop.
	//
	// The dispatcher's config.Provider/Model are NOT mutated — swap is
	// scoped to this single worker invocation. Snapshot the session pair
	// under the lock: the orchestrator refreshes it before each wave.
	sessionProvider, sessionModel := d.ProviderModel()
	effProvider := sessionProvider
	effModel := sessionModel

	var llmClient client.LLMClient
	if hint := strings.TrimSpace(agent.Model()); hint != "" {
		resolution := client.ResolveModelRouting(client.ResolveModelRoutingInput{
			Router:       d.llmMgr,
			UserProvider: sessionProvider,
			UserModel:    sessionModel,
			Hint:         hint,
			Logger:       d.logger,
		})
		if resolution.Changed {
			llmClient = resolution.Client
			effProvider = resolution.Provider
			effModel = resolution.Model
			decide(ctx, pulse.AreaModel, strings.ToUpper(effProvider)+":"+effModel, pulse.VerdictChanged, reasonAgentHint,
				map[string]string{"agent": string(call.Agent)})
			d.logger.Info("worker model hint honored",
				zap.String("agent", string(call.Agent)),
				zap.String("note", resolution.Note),
				zap.String("from_provider", sessionProvider),
				zap.String("to_provider", effProvider),
				zap.String("from_model", sessionModel),
				zap.String("to_model", effModel))
		} else if resolution.UserMessage != "" {
			decide(ctx, pulse.AreaModel, strings.ToUpper(sessionProvider)+":"+sessionModel, pulse.VerdictSkipped, reasonHintUnavailable,
				map[string]string{"agent": string(call.Agent)})
			d.logger.Warn("worker model hint fell back",
				zap.String("agent", string(call.Agent)),
				zap.String("note", resolution.Note),
				zap.String("user_message", resolution.UserMessage))
		}
	}
	if llmClient == nil {
		var err error
		llmClient, err = d.llmMgr.GetClient(effProvider, effModel)
		if err != nil {
			return AgentResult{
				CallID:   call.ID,
				Agent:    call.Agent,
				Task:     call.Task,
				Error:    fmt.Errorf("failed to create LLM client for worker: %w", err),
				Duration: time.Since(startTime),
			}
		}
	}

	// Embed agent metadata in context so the policy checker can show
	// meaningful context (agent name, task description) in security prompts.
	agentCtx := context.WithValue(ctx, CtxKeyAgentName, string(call.Agent))
	agentCtx = context.WithValue(agentCtx, CtxKeyAgentTask, call.Task)
	if call.Plugins != nil && len(call.Plugins.Plugins) > 0 {
		agentCtx = context.WithValue(agentCtx, CtxKeyPluginGrant, call.Plugins)
	}

	// Attach effort hint to ctx (no-op when agent.Effort() is empty).
	if effort := client.NormalizeEffort(agent.Effort()); effort != client.EffortUnset {
		agentCtx = client.WithEffortHint(agentCtx, effort)
	}

	// Register this execution in the process-wide run registry so the live
	// panel, /agents and @agents can observe (and cancel) it. The registry
	// context sits UNDER the timeout wrapper so Registry.Cancel(id) also
	// cancels everything this worker spawns (subagents inherit the ctx).
	runCtx, liveRun := runs.Default().Begin(agentCtx, runs.Info{
		CallID: call.ID,
		Kind:   runs.KindWorker,
		Agent:  string(call.Agent),
		Task:   call.Task,
	})

	// Create worker context with timeout
	workerCtx, cancel := context.WithTimeout(runCtx, d.config.WorkerTimeout)
	defer cancel()

	// Decorate the worker's client so every LLM round-trip it makes lands in
	// the session cost tracker AS IT HAPPENS, attributed to the
	// provider+model that served this worker — per-call recording keeps the
	// provider-billed accounting correct and lets the budget gate see live
	// spend. The gate itself refuses further calls once the session budget
	// hard stop trips, so an in-flight dispatch wave stops mid-run instead
	// of finishing its ReAct loops on borrowed money.
	if rec, callRec, gate := d.usageRecorder, d.callUsageRecorder, d.budgetGate; rec != nil || callRec != nil || gate != nil {
		record := func(*models.UsageInfo) {}
		if rec != nil || callRec != nil {
			record = func(u *models.UsageInfo) {
				if rec != nil {
					rec.fn(effProvider, effModel, u)
				}
				if callRec != nil {
					callRec.fn(call.ID, effProvider, effModel, u)
				}
			}
		}
		var gateFn func() error
		if gate != nil {
			gateFn = gate.fn
		}
		llmClient = wrapWithUsageRecording(llmClient, record, gateFn)
	}

	deps := &WorkerDeps{
		LLMClient:     llmClient,
		LockMgr:       d.lockMgr,
		PolicyChecker: d.policyChecker,
		Logger:        d.logger.With(zap.String("agent", string(call.Agent)), zap.String("callID", call.ID)),
	}

	// Execute the agent. When a quality pipeline is wired, route through
	// it so registered pre/post hooks (Self-Refine, CoVe, Reflexion, …)
	// can wrap the call. When nil, behavior is identical to a direct
	// agent.Execute — the no-pipeline performance contract.
	var (
		result  *AgentResult
		execErr error
	)
	if d.pipeline != nil {
		result, execErr = d.pipeline.Run(workerCtx, agent, call.Task, deps)
	} else {
		result, execErr = agent.Execute(workerCtx, call.Task, deps)
	}
	if result == nil {
		result = &AgentResult{}
	}

	result.CallID = call.ID
	result.Agent = call.Agent
	result.Task = call.Task
	result.Duration = time.Since(startTime)
	if execErr != nil && result.Error == nil {
		result.Error = execErr
	}
	// Keep an excerpt of the final output on the run's activity log so a
	// finished worker can still be reviewed via @agents transcript.
	if out := strings.TrimSpace(result.Output); out != "" {
		liveRun.Note("output: " + out)
	}
	liveRun.End(result.Error)
	// Expose the registry run ID so the orchestrator can link this
	// execution to a board card (@board link) and inspect it (@agents show).
	if id := liveRun.ID(); id != "" {
		result.SetMetadata("run_id", id)
	}

	return *result
}

// FormatResults formats a slice of AgentResult into a feedback string
// for injection into the orchestrator's LLM history.
func FormatResults(results []AgentResult) string {
	var b strings.Builder
	b.WriteString("--- Agent Results ---\n\n")

	failed := 0
	for i, r := range results {
		// A worker that ended with neither an error nor any output did not
		// do the task; rendering it as OK told the orchestrator the
		// delegation succeeded with nothing to show, which is exactly the
		// shape that made it loop or absorb the work itself. It counts as a
		// failure so the re-dispatch nudge below fires.
		emptyOK := r.Error == nil && strings.TrimSpace(r.Output) == ""
		if r.Error != nil || emptyOK {
			failed++
		}
		fmt.Fprintf(&b, "[%s] (call %s, %s)\n", r.Agent, r.CallID, r.Duration.Round(time.Millisecond))
		if runID := r.Metadata["run_id"]; runID != "" {
			fmt.Fprintf(&b, "Run: %s\n", runID)
		}
		fmt.Fprintf(&b, "Task: %s\n", r.Task)
		switch {
		case r.Error != nil:
			fmt.Fprintf(&b, "Status: FAILED — %v\n", r.Error)
		case emptyOK:
			b.WriteString("Status: EMPTY — the worker returned no output (no text, no tool calls); treat as failed\n")
		default:
			b.WriteString("Status: OK\n")
		}
		if r.Output != "" {
			b.WriteString("Output:\n")
			b.WriteString(r.Output)
			if !strings.HasSuffix(r.Output, "\n") {
				b.WriteString("\n")
			}
		}
		if i < len(results)-1 {
			b.WriteString("\n---\n\n")
		}
	}

	// A failed dispatch must pull the orchestrator BACK into the delegation
	// flow, not out of it — the observed drift is the model absorbing a
	// failed specialist's job into its own direct tool calls and never
	// delegating again.
	if failed > 0 {
		fmt.Fprintf(&b, "\n⚠ SQUAD FLOW — %d task(s) FAILED. For EACH failed task: diagnose the cause from its error above, "+
			"fix the task description (or pick a better-suited agent) and RE-DISPATCH it with a new <agent_call>. "+
			"Do NOT absorb a failed specialist's task into your own direct tool calls — direct execution is reserved "+
			"for small glue and verification steps. Update the board card (note + keep it in doing) before re-dispatching.\n", failed)
	}

	return b.String()
}

// truncateStr truncates a string to maxLen and appends "..." if needed.
func truncateStr(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return textfold.Cut(s, maxLen) + "..."
}
