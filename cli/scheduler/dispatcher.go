/*
 * ChatCLI - Scheduler: per-job dispatch logic (wait → action → finalize).
 *
 * handleJob is the heart of the scheduler. For a single fire:
 *
 *   1. Load the Job and verify it is still eligible (not cancelled
 *      between pump and worker dequeue).
 *
 *   2. If Wait is set, enter the wait loop: poll Condition every
 *      PollInterval until satisfied, timed out, or budget exhausted.
 *      Each poll result is metrics-emitted and the breaker is updated.
 *
 *   3. Run the Action under a bounded timeout. Outcome classification
 *      drives the next transition (success → Completed, transient
 *      failure → retry-with-backoff, permanent → Failed).
 *
 *   4. If the job has Triggers edges, spawn the children and mark them
 *      ready. Children created from a Triggers edge get a fresh ID
 *      (NewJobID) so a recurring parent can fan out a fresh DAG on
 *      every cycle.
 *
 *   5. Recurring schedules (cron / interval) re-enqueue with the
 *      freshly computed next time unless the job itself is terminal.
 */
package scheduler

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/diillson/chatcli/pkg/pulse"
	"github.com/diillson/chatcli/pkg/textfold"
	"go.uber.org/zap"
)

// handleJob drives one fire of the given job ID.
//
// For recurring schedules the dispatcher reuses ONE Job record across
// every cycle (Running→Pending re-arm in runAction's success branch).
// This keeps Job count and WAL footprint bounded even for short-
// interval schedules (e.g. every 30s would otherwise create thousands
// of records/day) and gives the queue a natural anti-overlap property
// — a JobID can only sit in the queue once, so if the action takes
// longer than the interval the next fire window is skipped via
// Schedule.Next instead of stacking concurrent runs.
//
// Each cycle gets its own CycleNum on the resulting ExecutionResult so
// /jobs logs can render them as distinct entries.
func (s *Scheduler) handleJob(ctx context.Context, id JobID, workerID int) {
	s.mu.RLock()
	j, ok := s.jobs[id]
	s.mu.RUnlock()
	if !ok {
		return
	}

	// Cheap pre-check before the per-cycle work. Read the status under the job
	// lock — JobStatus is a string and a concurrent Cancel/transition writes it.
	if st := j.statusSnapshot(); st.IsTerminal() || st == StatusPaused {
		return
	}

	s.logger.Debug("scheduler: handling job",
		zap.String("job_id", string(id)),
		zap.String("name", j.Name),
		zap.Int("worker_id", workerID),
	)

	// Recurring schedules: a fresh fire window means a new cycle.
	// Bump CycleCount only on the first attempt of the cycle so that
	// retries (which re-enter handleJob via scheduleRetryOrFail) don't
	// inflate the counter. A cycle = one logical run; retries within
	// it share a CycleNum.
	if s.endBeforeFire(j) {
		return
	}
	// The job is still Pending, so an edit may be replacing its schedule.
	j.lock()
	if j.Schedule.IsRecurring() && j.Attempts == 0 {
		j.CycleCount++
		_ = s.wal.Write(j)
	}
	j.unlock()

	// Emit "fired" and run the wait + action pipeline.
	s.emit(NewEvent(EventJobFired).WithJob(j).WithMessage("job fire window reached"))

	// Wait phase (if any).
	if j.Wait != nil {
		if !s.runWait(ctx, j) {
			return
		}
	}

	// Action phase. runAction handles recurring re-arm inline on the
	// success path so a Running→Pending transition is taken before the
	// (terminal) Completed state is reached.
	s.runAction(ctx, j)
}

// rearmRecurring closes one cycle of a recurring schedule and queues
// the next fire on the same Job record. Called from runAction's success
// branch when j.Schedule.IsRecurring() — the dispatcher takes the
// Running→Pending edge so the JobID, WAL record, name index, and DAG
// edges all keep flowing across cycles.
//
// Resets Attempts to 0 so retry budget applies per cycle, not across
// the lifetime of the job. CycleCount is NOT reset; the next cycle
// will increment it in handleJob.
//
// If Schedule.Next returns the zero time (cron/interval somehow
// exhausted), we fall through to markCompleted so the job terminates
// cleanly instead of dangling forever in Running.
func (s *Scheduler) rearmRecurring(j *Job, r ExecutionResult) {
	j.lock()
	if j.Status.IsTerminal() {
		j.unlock()
		return
	}
	next := j.Schedule.Next(time.Now(), j.CreatedAt)
	if next.IsZero() {
		j.unlock()
		s.markCompleted(j, r)
		return
	}
	if by := j.endDue(next); by != "" {
		reason, ok := s.endLocked(j, by)
		j.unlock()
		if !ok {
			return
		}
		s.emit(NewEvent(EventJobCompleted).WithJob(j).WithExecution(r).
			WithMessage(fmt.Sprintf("cycle %d completed; %s", r.CycleNum, reason)))
		s.emit(NewEvent(EventJobPaused).WithJob(j).WithMessage(reason))
		s.version.Add(1)
		return
	}
	if err := j.transition(StatusPending, "recurring re-arm", s.logger); err != nil {
		j.unlock()
		s.logger.Warn("scheduler: recurring re-arm transition failed",
			zap.String("job_id", string(j.ID)),
			zap.String("name", j.Name),
			zap.Error(err))
		return
	}
	j.NextFireAt = next
	j.Attempts = 0
	j.FailureStreak = 0
	_ = s.wal.Write(j)
	j.unlock()

	s.emit(NewEvent(EventJobCompleted).WithJob(j).WithExecution(r).
		WithMessage(fmt.Sprintf("cycle %d completed; re-armed", r.CycleNum)).
		WithData(nextFireDataKey, next))
	s.queue.Enqueue(j.ID, next)
	s.version.Add(1)
}

// ─── Wait phase ───────────────────────────────────────────────

// runWait polls the condition until satisfied, timed out, or cancelled.
// Returns true iff the caller should proceed to Action.
func (s *Scheduler) runWait(ctx context.Context, j *Job) bool {
	j.lock()
	if j.Status.IsTerminal() {
		j.unlock()
		return false
	}
	if err := j.transition(StatusWaiting, "begin wait", s.logger); err != nil {
		j.unlock()
		return false
	}
	_ = s.wal.Write(j)
	wait := *j.Wait
	budget := j.Budget
	startAt := time.Now()
	j.unlock()

	s.emit(NewEvent(EventJobWaitStarted).WithJob(j).WithData("condition_type", wait.Condition.Type))

	// Resolve evaluator.
	eval, ok := s.conditions.Get(wait.Condition.Type)
	if !ok {
		s.failJob(j, fmt.Errorf("%w: unknown condition type %q", ErrInvalidCondition, wait.Condition.Type), false)
		return false
	}

	pollInterval := budget.PollInterval
	if pollInterval <= 0 {
		pollInterval = s.cfg.DefaultPollInterval
	}
	timeout := budget.WaitTimeout
	if timeout <= 0 {
		timeout = s.cfg.DefaultWaitTimeout
	}
	maxPolls := budget.MaxPolls // 0 = unlimited

	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	attempt := 0
	for {
		if waitCtx.Err() != nil {
			// Timeout.
			return s.waitTimeout(ctx, j, wait, startAt, attempt)
		}
		// Cancellation check — user may have cancelled the job.
		j.lock()
		cancelled := j.Status == StatusCancelled
		j.unlock()
		if cancelled {
			return false
		}

		attempt++
		pollCtx, pollCancel := context.WithTimeout(waitCtx, pollInterval*3)
		br := s.condBreakers.Get(wait.Condition.Type)
		release, bErr := br.Acquire()
		if bErr != nil {
			// Breaker open — count as failed poll but don't over-slam.
			release(false)
			s.metrics.WaitChecks.WithLabelValues(wait.Condition.Type, "breaker_open").Inc()
			pollCancel()
			select {
			case <-time.After(pollInterval):
			case <-waitCtx.Done():
			}
			if maxPolls > 0 && attempt >= maxPolls {
				return s.waitTimeout(ctx, j, wait, startAt, attempt)
			}
			continue
		}

		pollStart := time.Now()
		out := eval.Evaluate(pollCtx, wait.Condition, &EvalEnv{Logger: s.logger, Bridge: s.bridge, DangerousConfirmed: j.DangerousConfirmed})
		pollCancel()
		pollDur := time.Since(pollStart)
		s.metrics.WaitDuration.WithLabelValues(wait.Condition.Type).Observe(pollDur.Seconds())

		if wait.Condition.Negate {
			out.Satisfied = !out.Satisfied
		}

		satisfiedLabel := "false"
		if out.Satisfied {
			satisfiedLabel = "true"
		}
		if out.Err != nil {
			satisfiedLabel = "error"
		}
		s.metrics.WaitChecks.WithLabelValues(wait.Condition.Type, satisfiedLabel).Inc()

		// Breaker feedback: non-transient error counts as a failure.
		release(out.Err == nil || out.Transient)

		// Record attempt on the job.
		j.lock()
		j.recordExecution(ExecutionResult{
			AttemptNum:         attempt,
			StartedAt:          pollStart,
			FinishedAt:         pollStart.Add(pollDur),
			Duration:           pollDur,
			Outcome:            conditionOutcome(out),
			Output:             truncate(out.Details, 4096),
			Error:              errString(out.Err),
			ConditionSatisfied: out.Satisfied,
			ConditionDetails:   out.Details,
		})
		_ = s.wal.Write(j)
		j.unlock()

		s.emit(NewEvent(EventJobWaitTick).WithJob(j).
			WithData("attempt", attempt).
			WithData("satisfied", out.Satisfied).
			WithData("details", truncate(out.Details, 200)))

		if out.Satisfied {
			s.emit(NewEvent(EventJobWaitSatisfied).WithJob(j).
				WithData("attempt", attempt).
				WithData("duration", time.Since(startAt).String()))
			return true
		}

		if out.Err != nil && !out.Transient {
			s.failJob(j, fmt.Errorf("wait evaluator %q: %w", wait.Condition.Type, out.Err), false)
			return false
		}

		// Non-satisfied, permissible — wait for the next tick.
		if maxPolls > 0 && attempt >= maxPolls {
			return s.waitTimeout(ctx, j, wait, startAt, attempt)
		}
		select {
		case <-time.After(pollInterval):
		case <-waitCtx.Done():
		}
	}
}

// waitTimeout applies the TimeoutBehavior policy. Returns true if the
// caller should still run the Action (TimeoutFireAnyway).
func (s *Scheduler) waitTimeout(ctx context.Context, j *Job, wait WaitSpec, startedAt time.Time, attempts int) bool {
	behavior := wait.OnTimeout
	if behavior == "" {
		behavior = TimeoutFail
	}
	s.emit(NewEvent(EventJobTimedOut).WithJob(j).
		WithData("attempts", attempts).
		WithData("elapsed", time.Since(startedAt).String()).
		WithData("behavior", string(behavior)))

	switch behavior {
	case TimeoutFireAnyway:
		return true
	case TimeoutFallback:
		if wait.Fallback != nil {
			// Clone to avoid leaking the pointer into the executor.
			j.lock()
			origAction := j.Action
			j.Action = *wait.Fallback
			j.unlock()
			s.runAction(ctx, j)
			j.lock()
			j.Action = origAction
			j.unlock()
		}
		s.failJob(j, ErrWaitTimeout, true)
		return false
	default:
		s.failJob(j, ErrWaitTimeout, true)
		return false
	}
}

// ─── Action phase ─────────────────────────────────────────────

func (s *Scheduler) runAction(ctx context.Context, j *Job) {
	j.lock()
	if j.Status.IsTerminal() {
		j.unlock()
		return
	}
	if err := j.transition(StatusRunning, "begin action", s.logger); err != nil {
		j.unlock()
		return
	}
	j.Attempts++
	attempt := j.Attempts
	cycleNum := j.CycleCount
	action := j.Action
	budget := j.Budget
	jobName := j.Name
	delivery := j.Delivery.clone()
	recall := j.recallNotesLocked()
	_ = s.wal.Write(j)
	j.unlock()

	s.emit(NewEvent(EventJobRunning).WithJob(j).WithData("action_type", string(action.Type)))

	// Resolve executor.
	execFn, ok := s.actions.Get(action.Type)
	if !ok {
		s.failJob(j, fmt.Errorf("%w: unknown action type %q", ErrInvalidAction, action.Type), false)
		return
	}

	// Bounded context.
	timeout := budget.ActionTimeout
	if timeout <= 0 {
		timeout = s.cfg.DefaultActionTimeout
	}
	execCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// What the action starts — a resumed agent, a headless run, a tool —
	// hangs from this job's node on the live dashboard.
	execCtx = pulse.WithParent(execCtx, pulseJobNodeID(j.ID))
	execCtx = WithJobTags(execCtx, j.tagsCopy())
	execCtx = WithJobTools(execCtx, action.PayloadStringSlice(PayloadTools))
	execCtx = withJobDelivery(execCtx, delivery)
	execCtx = withJobRecall(execCtx, recall)
	execCtx = WithJobModel(execCtx, ModelOf(action))
	execCtx, report := withRunReport(execCtx)

	br := s.actBreakers.Get(string(action.Type))
	release, bErr := br.Acquire()
	if bErr != nil {
		release(false)
		s.recordActionResult(j, attempt, ExecutionResult{
			AttemptNum: attempt,
			StartedAt:  time.Now(),
			FinishedAt: time.Now(),
			Outcome:    OutcomeBreakerOff,
			Error:      bErr.Error(),
		})
		s.scheduleRetryOrFail(j, bErr)
		return
	}

	startedAt := time.Now()
	execCtx, trail := s.trail.beginRun(execCtx, j.ID, jobName, cycleNum, attempt, startedAt, action.Type)
	env := &ExecEnv{
		Logger:  s.logger,
		Bridge:  s.bridge,
		Job:     j.Summary(),
		Enqueue: s.Enqueue,
	}
	res := execFn.Execute(execCtx, action, env)
	duration := time.Since(startedAt)
	release(res.Err == nil)

	var outcome Outcome
	switch {
	case res.Err == nil:
		outcome = OutcomeSuccess
	case errors.Is(res.Err, context.DeadlineExceeded):
		outcome = OutcomeTimeout
	case errors.Is(res.Err, context.Canceled):
		outcome = OutcomeCancelled
	default:
		outcome = OutcomeFailed
	}

	s.metrics.ActionDuration.WithLabelValues(string(action.Type), string(outcome)).Observe(duration.Seconds())

	exec := ExecutionResult{
		CycleNum:   cycleNum,
		AttemptNum: attempt,
		StartedAt:  startedAt,
		FinishedAt: startedAt.Add(duration),
		Duration:   duration,
		Outcome:    outcome,
		Output:     truncate(res.Output, 1<<15),
		Error:      errString(res.Err),
		Tokens:     res.Tokens,
		Cost:       res.Cost,
	}
	exec.Model, exec.Transcript = report.Snapshot()
	exec.Transcript = truncate(exec.Transcript, 1<<15)
	trail.end(exec, res.Err)
	// A success is delivered now. A failure is delivered by failJob, once:
	// an attempt that will be retried is not news yet.
	if res.Err == nil {
		exec.Delivery = s.deliverResult(ctx, j, exec)
	}
	s.recordActionResult(j, attempt, exec)

	if res.Err == nil {
		// Recurring schedules re-arm here, BEFORE the (terminal)
		// Completed transition. Non-recurring jobs go straight to
		// Completed and run unblockDependents / fireTriggers. An
		// executor that reached its own termination condition opts
		// out of the re-arm via StopRecurrence.
		if j.Schedule.IsRecurring() && !res.StopRecurrence {
			s.rearmRecurring(j, exec)
			return
		}
		s.markCompleted(j, exec)
		return
	}

	// Decide retry vs fail.
	if res.Transient && !errors.Is(res.Err, ErrNeedsApproval) && shouldRetry(budget, attempt) {
		s.scheduleRetryOrFail(j, res.Err)
		return
	}
	s.failRun(j, res.Err)
}

// FailureStreakLimit is how many runs in a row a keep-going recurring job
// may fail before it is paused: a job that cannot succeed should stop
// spending money and attention until someone looks at it.
const FailureStreakLimit = 5

// failRun ends a run that failed for good (its retries are spent). For a
// keep-going recurring job that is a failed cycle and the job goes on to
// its next time; for any other job it is the end.
func (s *Scheduler) failRun(j *Job, err error) {
	if !s.continueAfterFailure(j, err) {
		s.failJob(j, err, false)
	}
}

// continueAfterFailure re-arms a keep-going recurring job after a failed
// run, or pauses it at FailureStreakLimit. It reports false when the job
// is not one that keeps going, and the caller fails it.
func (s *Scheduler) continueAfterFailure(j *Job, err error) bool {
	j.lock()
	if !j.KeepGoing || !j.Schedule.IsRecurring() || j.Status.IsTerminal() {
		j.unlock()
		return false
	}
	next := j.Schedule.Next(time.Now(), j.CreatedAt)
	if next.IsZero() {
		j.unlock()
		return false
	}
	j.FailureStreak++
	streak := j.FailureStreak
	paused := streak >= FailureStreakLimit
	msg := errString(err)
	if by := j.endDue(next); by != "" {
		// The failed run was its last: held at its end, not for failing.
		reason, ok := s.endLocked(j, by)
		if !ok {
			j.unlock()
			return false
		}
		paused, msg = true, msg+"; "+reason
	} else if paused {
		reason := fmt.Sprintf("paused after %d failed runs in a row; last error: %s", streak, msg)
		if tErr := j.transition(StatusPaused, reason, s.logger); tErr != nil {
			j.unlock()
			return false
		}
		j.PauseReason = reason
		msg = reason
	} else {
		if tErr := j.transition(StatusPending, "re-armed after a failed run", s.logger); tErr != nil {
			j.unlock()
			return false
		}
		j.NextFireAt = next
	}
	j.Attempts = 0
	_ = s.wal.Write(j)
	j.unlock()

	// The failure is told once per cycle, like a job's final failure.
	s.deliverFailure(j, msg, false)
	s.emit(NewEvent(EventJobFailed).WithJob(j).WithMessage(msg).WithData(nextFireDataKey, next))
	if paused {
		s.emit(NewEvent(EventJobPaused).WithJob(j).WithMessage(msg))
	} else {
		s.queue.Enqueue(j.ID, next)
	}
	s.version.Add(1)
	return true
}

// ─── Finalization helpers ────────────────────────────────────

func (s *Scheduler) recordActionResult(j *Job, attempt int, r ExecutionResult) {
	j.lock()
	j.recordExecution(r)
	_ = s.wal.Write(j)
	j.unlock()
	s.metrics.JobsFired.WithLabelValues(string(r.Outcome), string(j.Action.Type)).Inc()
	_ = attempt
}

func (s *Scheduler) markCompleted(j *Job, r ExecutionResult) {
	j.lock()
	if j.Status.IsTerminal() {
		j.unlock()
		return
	}
	_ = j.transition(StatusCompleted, "action succeeded", s.logger)
	_ = s.wal.Write(j)
	triggers := append([]JobID(nil), j.Triggers...)
	j.unlock()

	s.emit(NewEvent(EventJobCompleted).WithJob(j).WithExecution(r))
	s.version.Add(1)

	s.unblockDependents(j.ID)
	s.fireTriggers(j, triggers)
	s.cleanupNameLocked(j)
}

func (s *Scheduler) failJob(j *Job, err error, timedOut bool) {
	j.lock()
	if j.Status.IsTerminal() {
		j.unlock()
		return
	}
	target := StatusFailed
	if timedOut {
		target = StatusTimedOut
	}
	msg := errString(err)
	_ = j.transition(target, msg, s.logger)
	_ = s.wal.Write(j)
	j.unlock()

	s.deliverFailure(j, msg, timedOut)

	var ev Event
	if timedOut {
		ev = NewEvent(EventJobTimedOut).WithJob(j).WithMessage(msg)
	} else {
		ev = NewEvent(EventJobFailed).WithJob(j).WithMessage(msg)
	}
	s.emit(ev)
	s.version.Add(1)
	s.cleanupNameLocked(j)
}

// deliverFailure sends a job's final failure to its delivery targets and
// notes the outcome on the job's last execution.
func (s *Scheduler) deliverFailure(j *Job, msg string, timedOut bool) {
	outcome := OutcomeFailed
	if timedOut {
		outcome = OutcomeTimeout
	}
	// s.ctx is set by Start; a scheduler that never started fires nothing
	// and has nobody to tell.
	if s.ctx == nil {
		return
	}
	note := s.deliverResult(s.ctx, j, ExecutionResult{Outcome: outcome, Error: msg})
	if note == "" {
		return
	}
	j.lock()
	if j.LastResult != nil {
		j.LastResult.Delivery = note
		if n := len(j.History); n > 0 {
			j.History[n-1].Delivery = note
		}
	}
	_ = s.wal.Write(j)
	j.unlock()
}

func (s *Scheduler) scheduleRetryOrFail(j *Job, err error) {
	j.lock()
	if j.Status.IsTerminal() {
		j.unlock()
		return
	}
	attempts := j.Attempts
	budget := j.Budget
	j.unlock()

	if !shouldRetry(budget, attempts) {
		s.failRun(j, fmt.Errorf("retries exhausted: %w", err))
		return
	}

	s.rngMu.Lock()
	delay := nextDelay(budget, attempts, s.rng)
	s.rngMu.Unlock()

	j.lock()
	// Back to Pending so the main loop re-fires after the delay.
	_ = j.transition(StatusPending, fmt.Sprintf("retry after %s", delay), s.logger)
	retryAt := time.Now().Add(delay)
	j.NextFireAt = retryAt
	_ = s.wal.Write(j)
	j.unlock()

	s.queue.Enqueue(j.ID, retryAt)
	s.metrics.RetryCount.WithLabelValues(retryBucket(attempts)).Inc()
	s.emit(NewEvent(EventJobRetryQueued).WithJob(j).
		WithData("attempt", attempts).
		WithData("delay", delay.String()).
		WithMessage(errString(err)))
}

// unblockDependents scans for any Blocked jobs that had this one in
// their DependsOn list; if all their deps are now terminal-successful,
// they become Pending. Event emission and queue enqueue happen after
// the dep lock is released — emit internally reacquires Job.mu and
// would otherwise deadlock.
func (s *Scheduler) unblockDependents(finished JobID) {
	s.mu.RLock()
	candidates := make([]*Job, 0)
	for _, j := range s.jobs {
		if j.statusSnapshot() != StatusBlocked {
			continue
		}
		for _, dep := range j.DependsOn {
			if dep == finished {
				candidates = append(candidates, j)
				break
			}
		}
	}
	s.mu.RUnlock()

	for _, dep := range candidates {
		outcome := depOutcome{}
		s.resolveDependency(dep, &outcome)

		switch outcome.kind {
		case depBecamePending:
			s.queue.Enqueue(dep.ID, outcome.fireAt)
			s.emit(NewEvent(EventJobDependency).WithJob(dep).WithMessage("dependencies resolved"))
			s.version.Add(1)
		case depFailed:
			s.emit(NewEvent(EventJobFailed).WithJob(dep).WithMessage(outcome.message))
			s.version.Add(1)
			s.cleanupNameLocked(dep)
		}
	}
}

// depOutcomeKind classifies the result of resolveDependency so
// emission stays outside the lock.
type depOutcomeKind int

const (
	depUnchanged depOutcomeKind = iota
	depBecamePending
	depFailed
)

// depOutcome bundles a resolution result.
type depOutcome struct {
	kind    depOutcomeKind
	fireAt  time.Time
	message string
}

// resolveDependency holds dep.lock while inspecting the DAG and
// possibly transitioning dep. Out-of-lock side effects are encoded in
// outcome so the caller can emit / enqueue safely.
func (s *Scheduler) resolveDependency(dep *Job, outcome *depOutcome) {
	dep.lock()
	defer dep.unlock()
	for _, d := range dep.DependsOn {
		s.mu.RLock()
		jj, ok := s.jobs[d]
		s.mu.RUnlock()
		if !ok {
			continue
		}
		// Snapshot the dependency's status safely.
		jj.lock()
		jjStatus := jj.Status
		jj.unlock()
		if !jjStatus.IsTerminal() {
			return
		}
		if jjStatus != StatusCompleted {
			if err := dep.transition(StatusFailed, fmt.Sprintf("dependency %s ended in %s", d, jjStatus), s.logger); err == nil {
				_ = s.wal.Write(dep)
				outcome.kind = depFailed
				outcome.message = "dependency failed"
			}
			return
		}
	}
	if err := dep.transition(StatusPending, "dependencies resolved", s.logger); err == nil {
		if dep.NextFireAt.IsZero() || dep.NextFireAt.Before(time.Now()) {
			dep.NextFireAt = time.Now()
		}
		_ = s.wal.Write(dep)
		outcome.kind = depBecamePending
		outcome.fireAt = dep.NextFireAt
	}
}

// fireTriggers spawns the children listed in triggers. Each child is a
// fresh clone of the referenced template with a new ID, scheduled to
// fire immediately.
func (s *Scheduler) fireTriggers(parent *Job, triggers []JobID) {
	for _, tid := range triggers {
		s.mu.RLock()
		template, ok := s.jobs[tid]
		s.mu.RUnlock()
		if !ok {
			continue
		}
		clone := template.Clone()
		clone.ID = NewJobID()
		clone.ParentID = parent.ID
		clone.Status = StatusPending
		clone.CreatedAt = time.Now()
		clone.UpdatedAt = clone.CreatedAt
		clone.FinishedAt = time.Time{}
		clone.NextFireAt = time.Now()
		clone.Attempts = 0
		clone.History = nil
		clone.Transitions = nil
		clone.LastResult = nil
		clone.Triggers = nil
		// Name must be unique among live jobs; append a short suffix.
		clone.Name = fmt.Sprintf("%s.t%d", template.Name, time.Now().UnixNano()%10000)
		if _, err := s.Enqueue(s.ctx, clone); err != nil {
			s.logger.Warn("scheduler: trigger enqueue failed",
				zap.String("parent", string(parent.ID)),
				zap.String("template", string(tid)),
				zap.Error(err))
		}
	}
}

// conditionOutcome maps an EvalOutcome to an Outcome for history.
func conditionOutcome(o EvalOutcome) Outcome {
	if o.Err != nil {
		if o.Transient {
			return OutcomeFailed
		}
		return OutcomeFailed
	}
	if o.Satisfied {
		return OutcomeSuccess
	}
	return OutcomeSkipped
}

// ─── small helpers ────────────────────────────────────────────

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return textfold.Cut(s, n) + "…"
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return strings.TrimSpace(err.Error())
}
