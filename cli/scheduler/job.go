/*
 * ChatCLI - Scheduler: Job struct + lifecycle primitives.
 *
 * A Job is the durable record the scheduler works on. It holds:
 *   - Identity       (ID, Name, Owner, Tags)
 *   - Schedule       (when to fire)
 *   - Action         (what to run)
 *   - WaitSpec       (optional gating condition)
 *   - Budget         (timeouts, retries, poll limits)
 *   - DAG edges      (DependsOn, Triggers)
 *   - State          (Status + transitions history)
 *   - Results        (LastResult, History)
 *
 * The struct is serialized verbatim to the WAL (one record per job),
 * the audit log, and the IPC protocol. Schema migration is handled via
 * the Version field — new fields use omitempty so old records remain
 * readable.
 */
package scheduler

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// ensureSyncImport keeps the sync dependency used (mu field).
var _ = sync.Mutex{}

// SchemaVersion increments whenever Job gains a required field. Tests
// assert the WAL is forward-compatible via the /testdata fixtures.
const SchemaVersion = 1

// Job is the unit of scheduling. See the state machine in
// state_machine.go for legal transitions.
type Job struct {
	// ─── Identity ──────────────────────────────────────────
	ID      JobID             `json:"id"`
	Name    string            `json:"name"`
	Owner   Owner             `json:"owner"`
	Tags    map[string]string `json:"tags,omitempty"`
	Version int               `json:"version"`

	// ─── Scheduling ────────────────────────────────────────
	Schedule Schedule  `json:"schedule"`
	Action   Action    `json:"action"`
	Wait     *WaitSpec `json:"wait,omitempty"`

	// ─── DAG ───────────────────────────────────────────────
	DependsOn []JobID `json:"depends_on,omitempty"`
	Triggers  []JobID `json:"triggers,omitempty"`
	// ParentID is non-empty for jobs spawned by a Triggers edge, so
	// /jobs tree can render the provenance.
	ParentID JobID `json:"parent_id,omitempty"`

	// ─── Execution budget ──────────────────────────────────
	Budget Budget        `json:"budget,omitempty"`
	TTL    time.Duration `json:"ttl,omitempty"`

	// ─── State machine ─────────────────────────────────────
	Status       JobStatus          `json:"status"`
	NextFireAt   time.Time          `json:"next_fire_at,omitempty"`
	CreatedAt    time.Time          `json:"created_at"`
	UpdatedAt    time.Time          `json:"updated_at"`
	FinishedAt   time.Time          `json:"finished_at,omitempty"`
	Transitions  []TransitionReason `json:"transitions,omitempty"`
	PauseReason  string             `json:"pause_reason,omitempty"`
	CancelReason string             `json:"cancel_reason,omitempty"`

	// ─── Execution history ─────────────────────────────────
	LastResult   *ExecutionResult  `json:"last_result,omitempty"`
	History      []ExecutionResult `json:"history,omitempty"`
	HistoryLimit int               `json:"history_limit,omitempty"`
	Attempts     int               `json:"attempts,omitempty"`
	// CycleCount is incremented on a recurring template every time it
	// spawns a child cycle. Always zero on a non-recurring or one-shot
	// (cycle) Job — it identifies templates and gives /jobs show a
	// cheap count of how many fires have happened so far.
	CycleCount int `json:"cycle_count,omitempty"`

	// ─── Flags ─────────────────────────────────────────────
	// DangerousConfirmed marks a job whose action is otherwise filtered
	// by the shell safety filter but the creator passed --i-know.
	DangerousConfirmed bool `json:"dangerous_confirmed,omitempty"`
	// Description is a free-form label shown in `/jobs show`.
	Description string `json:"description,omitempty"`

	// ─── Delivery ──────────────────────────────────────────
	// Delivery says where the job sends its result and when; nil means it
	// sends nothing. DeliveryDigest identifies the last successful output,
	// the baseline of the "change" mode.
	Delivery       *Delivery `json:"delivery,omitempty"`
	DeliveryDigest string    `json:"delivery_digest,omitempty"`

	// ─── Failure handling of a recurring job ───────────────
	// KeepGoing makes a failed run of a recurring job a failed cycle
	// instead of the end of the job: it fires again at its next time.
	// FailureStreak counts the failed cycles in a row; at
	// FailureStreakLimit the job is paused.
	KeepGoing     bool `json:"keep_going,omitempty"`
	FailureStreak int  `json:"failure_streak,omitempty"`

	// Recall is how many of the job's previous results an agent run of it
	// is shown before it starts (0 = none): the memory of a recurring job.
	Recall int `json:"recall,omitempty"`

	// ─── The end of a recurring job ────────────────────────
	// EndAt is the moment after which the job no longer fires; MaxRuns is
	// how many runs it makes in all (0 = no limit). At its end the job is
	// held, not removed, and EndedBy says which of the two it was.
	EndAt   time.Time `json:"end_at,omitempty"`
	MaxRuns int       `json:"max_runs,omitempty"`
	EndedBy string    `json:"ended_by,omitempty"`

	// ─── Concurrency guard ─────────────────────────────────
	// mu serializes Job state transitions inside the scheduler.
	// Exported via UnsafeLock only for tests that need to construct a
	// job in a specific state. Normal consumers use Scheduler methods
	// which take the lock for them.
	mu sync.Mutex
}

// NewJob builds a Job with sensible defaults. The Validate pass runs
// inside Scheduler.Enqueue; callers don't need to invoke it directly.
func NewJob(name string, owner Owner, sched Schedule, action Action) *Job {
	now := time.Now()
	return &Job{
		Name:      strings.TrimSpace(name),
		Owner:     owner,
		Schedule:  sched,
		Action:    action,
		Status:    StatusPending,
		CreatedAt: now,
		UpdatedAt: now,
		Version:   SchemaVersion,
	}
}

// Clone returns a deep-ish copy suitable for returning to callers via
// `/jobs show` / IPC without exposing the internal mutex. Maps and
// slices are duplicated so mutations on the copy don't leak into the
// scheduler's working set.
func (j *Job) Clone() *Job {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.cloneLocked()
}

func (j *Job) cloneLocked() *Job {
	// Build the clone field-by-field to avoid copying j.mu (sync.Mutex
	// forbids copy-after-use — `go vet` would flag a struct assignment
	// even though the caller is holding the lock).
	dup := &Job{
		ID:                 j.ID,
		Name:               j.Name,
		Owner:              j.Owner,
		Version:            j.Version,
		Schedule:           j.Schedule,
		Action:             j.Action,
		ParentID:           j.ParentID,
		Budget:             j.Budget,
		TTL:                j.TTL,
		Status:             j.Status,
		NextFireAt:         j.NextFireAt,
		CreatedAt:          j.CreatedAt,
		UpdatedAt:          j.UpdatedAt,
		FinishedAt:         j.FinishedAt,
		PauseReason:        j.PauseReason,
		CancelReason:       j.CancelReason,
		HistoryLimit:       j.HistoryLimit,
		Attempts:           j.Attempts,
		CycleCount:         j.CycleCount,
		DangerousConfirmed: j.DangerousConfirmed,
		Description:        j.Description,
		Delivery:           j.Delivery.clone(),
		DeliveryDigest:     j.DeliveryDigest,
		KeepGoing:          j.KeepGoing,
		FailureStreak:      j.FailureStreak,
		Recall:             j.Recall,
		EndAt:              j.EndAt,
		MaxRuns:            j.MaxRuns,
		EndedBy:            j.EndedBy,
	}
	if len(j.Tags) > 0 {
		dup.Tags = make(map[string]string, len(j.Tags))
		for k, v := range j.Tags {
			dup.Tags[k] = v
		}
	}
	if len(j.DependsOn) > 0 {
		dup.DependsOn = append([]JobID(nil), j.DependsOn...)
	}
	if len(j.Triggers) > 0 {
		dup.Triggers = append([]JobID(nil), j.Triggers...)
	}
	if len(j.Transitions) > 0 {
		dup.Transitions = append([]TransitionReason(nil), j.Transitions...)
	}
	if len(j.History) > 0 {
		dup.History = append([]ExecutionResult(nil), j.History...)
	}
	if j.LastResult != nil {
		lr := *j.LastResult
		dup.LastResult = &lr
	}
	if j.Wait != nil {
		w := *j.Wait
		dup.Wait = &w
	}
	return dup
}

// Validate runs admission-time checks. Called from Scheduler.Enqueue.
func (j *Job) Validate() error {
	if strings.TrimSpace(j.Name) == "" {
		return fmt.Errorf("%w: name is required", ErrInvalidJob)
	}
	if j.Owner.Kind == "" {
		return fmt.Errorf("%w: owner.kind is required", ErrInvalidJob)
	}
	if err := j.Schedule.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidSchedule, err)
	}
	if err := j.Action.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidAction, err)
	}
	if j.Wait != nil {
		if err := j.Wait.Validate(); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidCondition, err)
		}
	}
	if j.Budget.BackoffMult > 0 && j.Budget.BackoffMult < 1 {
		return fmt.Errorf("%w: backoff_mult must be >= 1", ErrInvalidJob)
	}
	if j.Budget.BackoffJitter < 0 || j.Budget.BackoffJitter > 0.5 {
		return fmt.Errorf("%w: backoff_jitter must be in [0, 0.5]", ErrInvalidJob)
	}
	return nil
}

// Lock and Unlock expose the Job mutex for Scheduler methods living in
// the same package. Not part of the public Go API because external
// callers interact through Scheduler.
func (j *Job) lock()   { j.mu.Lock() }
func (j *Job) unlock() { j.mu.Unlock() }

// statusSnapshot returns the job's status under its lock. JobStatus is a
// string, and transitions write j.Status under j.lock(), so any read of the
// field from another goroutine must hold the lock too — an unsynchronized read
// can tear against a concurrent write. Read-only callers that only need a
// point-in-time status (fire pre-checks, registry scans) go through here
// instead of touching the field directly. Mirrors the inline snapshot already
// used in resolveDependency.
func (j *Job) statusSnapshot() JobStatus {
	j.lock()
	defer j.unlock()
	return j.Status
}

// JobSummary is the compact view returned by List and the status line.
// Stripping history and transitions keeps the JSON small for IPC.
type JobSummary struct {
	ID          JobID     `json:"id"`
	Name        string    `json:"name"`
	Owner       Owner     `json:"owner"`
	Status      JobStatus `json:"status"`
	Type        string    `json:"type"`
	NextFireAt  time.Time `json:"next_fire_at,omitempty"`
	LastOutcome Outcome   `json:"last_outcome,omitempty"`
	Attempts    int       `json:"attempts,omitempty"`
	Description string    `json:"description,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	Tags        []string  `json:"tags,omitempty"`
	// DangerousConfirmed mirrors Job.DangerousConfirmed so action
	// executors (notably action/shell.go) can pass it through to
	// CLIBridge.RunShell at fire time. Without this, a job that was
	// admitted to the queue with --i-know / i_know:true still failed
	// its fire-time policy re-check because the bridge had no way to
	// see the per-job authorization.
	DangerousConfirmed bool `json:"dangerous_confirmed,omitempty"`

	// Wait-phase projection, filled only while Status is waiting. Without
	// it a listing can only show the fire time (long past, since the job
	// already fired and is polling) and the outcome of the latest poll,
	// which read as "overdue" and "failed" for a wait that is healthy.
	//
	// WaitPolls is how many times the condition was checked in this wait;
	// WaitDeadline is when the wait gives up; WaitDetail is the first line
	// of what the latest check reported.
	WaitPolls    int       `json:"wait_polls,omitempty"`
	WaitDeadline time.Time `json:"wait_deadline,omitzero"`
	WaitDetail   string    `json:"wait_detail,omitempty"`
}

// Summary projects a Job to a JobSummary.
func (j *Job) Summary() JobSummary {
	j.mu.Lock()
	defer j.mu.Unlock()
	var lastOut Outcome
	if j.LastResult != nil {
		lastOut = j.LastResult.Outcome
	}
	kind := string(j.Schedule.Kind)
	if j.Wait != nil {
		kind += "+wait"
	}
	tags := make([]string, 0, len(j.Tags))
	for k, v := range j.Tags {
		if v == "" {
			tags = append(tags, k)
		} else {
			tags = append(tags, k+"="+v)
		}
	}
	sum := JobSummary{
		ID:                 j.ID,
		Name:               j.Name,
		Owner:              j.Owner,
		Status:             j.Status,
		Type:               kind,
		NextFireAt:         j.NextFireAt,
		LastOutcome:        lastOut,
		Attempts:           j.Attempts,
		Description:        j.Description,
		CreatedAt:          j.CreatedAt,
		UpdatedAt:          j.UpdatedAt,
		Tags:               tags,
		DangerousConfirmed: j.DangerousConfirmed,
	}
	if j.Status == StatusWaiting {
		sum.WaitPolls, sum.WaitDeadline, sum.WaitDetail = j.waitProgressLocked()
	}
	return sum
}

// waitProgressLocked reports where the current wait stands: checks made,
// when it gives up, and the first line of the latest check's report. The
// caller holds j.mu. The wait began at the latest transition into waiting;
// a result older than that belongs to an earlier phase (an action attempt
// before a retry re-entered the wait) and is not counted.
func (j *Job) waitProgressLocked() (polls int, deadline time.Time, detail string) {
	var began time.Time
	for i := len(j.Transitions) - 1; i >= 0; i-- {
		if j.Transitions[i].To == StatusWaiting {
			began = j.Transitions[i].At
			break
		}
	}
	if !began.IsZero() && j.Budget.WaitTimeout > 0 {
		deadline = began.Add(j.Budget.WaitTimeout)
	}
	if r := j.LastResult; r != nil && !r.StartedAt.Before(began) {
		polls = r.AttemptNum
		detail = r.ConditionDetails
		if detail == "" {
			detail = r.Error
		}
		if i := strings.IndexByte(detail, '\n'); i >= 0 {
			detail = detail[:i]
		}
		detail = truncate(strings.TrimSpace(detail), 160)
	}
	return polls, deadline, detail
}

// IsExpired returns true when the job's TTL has elapsed since it
// reached a terminal state. Scheduler.gc prunes expired records.
func (j *Job) IsExpired(now time.Time) bool {
	if j.TTL <= 0 || !j.Status.IsTerminal() || j.FinishedAt.IsZero() {
		return false
	}
	return now.Sub(j.FinishedAt) >= j.TTL
}
