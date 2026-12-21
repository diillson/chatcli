/*
 * ChatCLI - Scheduler: the trail of a run
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * A job's history says how each run ended. The trail says what the run
 * did on the way, step by step, each step with the time it happened: the
 * run started, the model it went to, a model that was refused, every tool
 * call with its outcome and how long it took, the answer, each delivery,
 * the end.
 *
 * It is one append-only file of JSON lines per job, under the scheduler's
 * data directory, written by whichever process runs the job. Being a file
 * is what lets any other process read it and follow it while the run is
 * still going: a session tails what the daemon is doing without asking
 * the daemon anything.
 *
 * The file is bounded: past trailMaxBytes its oldest runs are dropped. It
 * goes away with the job's record.
 */
package scheduler

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/diillson/chatcli/utils"
	"go.uber.org/zap"
)

// TrailKind names one kind of step.
type TrailKind string

const (
	TrailRunStarted   TrailKind = "run.started"
	TrailModel        TrailKind = "model"
	TrailModelRefused TrailKind = "model.refused"
	TrailTool         TrailKind = "tool"
	TrailAnswer       TrailKind = "answer"
	TrailDelivery     TrailKind = "delivery"
	TrailRunEnded     TrailKind = "run.ended"
)

// Status values of a tool step and of a delivery step. A run.ended step
// carries the run's Outcome instead.
const (
	TrailOK        = "ok"
	TrailError     = "error"
	TrailBlocked   = "blocked"
	TrailCancelled = "cancelled"
	TrailSent      = "sent"
	TrailNotSent   = "failed"
)

// Why a run failed, as one word a chart can group by.
const (
	ReasonTimeout       = "timeout"
	ReasonCancelled     = "cancelled"
	ReasonNeedsApproval = "needs_approval"
	ReasonProvider      = "provider"
	ReasonBreaker       = "breaker"
	ReasonTask          = "task"
)

// TrailEntry is one step of one run.
type TrailEntry struct {
	Time    time.Time `json:"ts"`
	Job     JobID     `json:"job"`
	Name    string    `json:"name,omitempty"`
	Run     string    `json:"run"`
	Cycle   int       `json:"cycle,omitempty"`
	Attempt int       `json:"attempt,omitempty"`
	Kind    TrailKind `json:"kind"`
	Status  string    `json:"status,omitempty"`
	// Tool is the tool of a tool step; Detail is its arguments, the
	// target of a delivery, or the action type of a run.started.
	Tool   string `json:"tool,omitempty"`
	Detail string `json:"detail,omitempty"`
	// Text is what the step produced, clipped: a tool's output, the
	// answer, an error.
	Text       string  `json:"text,omitempty"`
	Model      string  `json:"model,omitempty"`
	Reason     string  `json:"reason,omitempty"`
	DurationMS int64   `json:"ms,omitempty"`
	Tokens     int     `json:"tokens,omitempty"`
	Cost       float64 `json:"cost_usd,omitempty"`
}

const (
	trailMaxBytes   = 2 << 20
	trailKeepBytes  = 1 << 20
	trailDetailClip = 240
	trailTextClip   = 600
	trailAnswerClip = 2000
)

// trailFileID is what a job id must look like to name a file.
var trailFileID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// TrailStore reads and writes the trail files of one data directory.
type TrailStore struct {
	dir    string
	logger *zap.Logger
	mu     sync.Mutex
	// removed holds the jobs whose trail was removed in this process. A run
	// that was already under way when its job was pruned keeps writing its
	// remaining steps, and without this the first of them brought the file
	// back: a trail for a job that no longer exists, which nothing would
	// ever clean up. Job ids are never reused, so an id stays here for good.
	// Held by pointer so the struct stays comparable, as it was.
	removed *removedTrails
}

// removedTrails is the set of jobs whose trail was removed.
type removedTrails struct{ ids map[JobID]struct{} }

func (r *removedTrails) has(id JobID) bool {
	if r == nil {
		return false
	}
	_, ok := r.ids[id]
	return ok
}

// NewTrailStore returns the store of the scheduler data directory
// dataDir. A reader in another process opens the same directory.
func NewTrailStore(dataDir string, logger *zap.Logger) *TrailStore {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &TrailStore{dir: filepath.Join(dataDir, "trails"), logger: logger}
}

// path is the trail file of job id, or "" for an id that cannot name one.
func (t *TrailStore) path(id JobID) string {
	if t == nil || !trailFileID.MatchString(string(id)) {
		return ""
	}
	return filepath.Join(t.dir, string(id)+".jsonl")
}

// trailText makes a text safe and short enough to keep: secrets masked,
// one clip.
func trailText(s string, clip int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	return clipRunes(utils.SanitizeSensitiveText(s), clip)
}

// Append writes one step. A trail that cannot be written never fails the
// run it describes.
func (t *TrailStore) Append(e TrailEntry) {
	path := t.path(e.Job)
	if path == "" {
		return
	}
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	line, err := json.Marshal(e)
	if err != nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.removed.has(e.Job) {
		return
	}
	if e.Kind == TrailRunStarted {
		t.compactLocked(path)
	}
	if err := os.MkdirAll(t.dir, 0o700); err != nil {
		t.logger.Warn("scheduler trail: cannot create the directory", zap.Error(err))
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600) // #nosec G304 -- path is the data dir plus a validated job id
	if err != nil {
		t.logger.Warn("scheduler trail: cannot open", zap.String("job", string(e.Job)), zap.Error(err))
		return
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Write(append(line, '\n')); err != nil {
		t.logger.Warn("scheduler trail: cannot write", zap.String("job", string(e.Job)), zap.Error(err))
	}
}

// compactLocked drops the oldest runs of a file that grew past
// trailMaxBytes, keeping whole runs from the newest trailKeepBytes.
func (t *TrailStore) compactLocked(path string) {
	info, err := os.Stat(path)
	if err != nil || info.Size() <= trailMaxBytes {
		return
	}
	data, err := os.ReadFile(path) // #nosec G304 -- path is the data dir plus a validated job id
	if err != nil {
		return
	}
	tail := data[len(data)-trailKeepBytes:]
	marker := []byte(`"kind":"` + string(TrailRunStarted) + `"`)
	for {
		nl := bytes.IndexByte(tail, '\n')
		if nl < 0 {
			return
		}
		tail = tail[nl+1:]
		end := bytes.IndexByte(tail, '\n')
		if end < 0 {
			return
		}
		if bytes.Contains(tail[:end], marker) {
			break
		}
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, tail, 0o600); err != nil { // #nosec G703 -- path is the data dir plus a job id matched against trailFileID (no separators, no dots)
		return
	}
	if err := os.Rename(tmp, path); err != nil { // #nosec G703 -- same validated path
		_ = os.Remove(tmp)
	}
}

// Remove deletes the trail of a job whose record is gone, and keeps it
// gone: steps a run still in flight writes afterwards are dropped.
func (t *TrailStore) Remove(id JobID) {
	if path := t.path(id); path != "" {
		t.mu.Lock()
		if t.removed == nil {
			t.removed = &removedTrails{ids: make(map[JobID]struct{})}
		}
		t.removed.ids[id] = struct{}{}
		_ = os.Remove(path)
		t.mu.Unlock()
	}
}

// Read returns the steps of job id written so far, oldest first, and the
// offset a follower continues from. A job with no trail yet has none.
func (t *TrailStore) Read(id JobID) ([]TrailEntry, int64, error) {
	return t.readFrom(id, 0)
}

// readFrom reads the complete lines after offset from.
func (t *TrailStore) readFrom(id JobID, from int64) ([]TrailEntry, int64, error) {
	path := t.path(id)
	if path == "" {
		return nil, from, nil
	}
	f, err := os.Open(path) // #nosec G304 -- path is the data dir plus a validated job id
	if errors.Is(err, os.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, from, err
	}
	defer func() { _ = f.Close() }()
	if info, statErr := f.Stat(); statErr == nil && info.Size() < from {
		// The file was compacted under the reader: what is left is all
		// older than what it has already shown, except the end.
		from = info.Size()
	}
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return nil, from, err
	}
	var out []TrailEntry
	r := bufio.NewReaderSize(f, 64<<10)
	offset := from
	for {
		line, readErr := r.ReadBytes('\n')
		if readErr != nil {
			// A line still being written is read on the next pass.
			break
		}
		offset += int64(len(line))
		var e TrailEntry
		if json.Unmarshal(bytes.TrimSpace(line), &e) == nil && e.Kind != "" {
			out = append(out, e)
		}
	}
	return out, offset, nil
}

// Since returns the steps of the jobs ids written after the cursors, and
// the cursors to continue from. With nil cursors it returns everything
// kept. It is Follow for a caller that comes back instead of waiting.
func (t *TrailStore) Since(ids []JobID, cursors map[JobID]int64) ([]TrailEntry, map[JobID]int64) {
	next := make(map[JobID]int64, len(ids))
	var out []TrailEntry
	for _, id := range ids {
		entries, offset, err := t.readFrom(id, cursors[id])
		if err != nil {
			next[id] = cursors[id]
			continue
		}
		next[id] = offset
		out = append(out, entries...)
	}
	return out, next
}

// Follow calls emit for every step written after the cursors, until ctx
// ends. ids is asked on every pass, so a job created while following is
// picked up; a job with no cursor is read from its start.
func (t *TrailStore) Follow(ctx context.Context, cursors map[JobID]int64, ids func() []JobID, poll time.Duration, emit func(TrailEntry)) {
	if poll <= 0 {
		poll = 300 * time.Millisecond
	}
	if cursors == nil {
		cursors = map[JobID]int64{}
	}
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	for {
		for _, id := range ids() {
			entries, next, err := t.readFrom(id, cursors[id])
			if err != nil {
				continue
			}
			cursors[id] = next
			for _, e := range entries {
				emit(e)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// ─── The trail of one run ──────────────────────────────────────

// RunTrail writes the steps of one run. All its methods are safe on a
// nil receiver and from several goroutines: tool calls of one turn run in
// parallel.
type RunTrail struct {
	store *TrailStore
	base  TrailEntry

	mu       sync.Mutex
	refused  bool
	answered bool
	// model is the model of the last attempt, as the steps name it.
	model string
}

func (r *RunTrail) add(e TrailEntry) {
	if r == nil || r.store == nil {
		return
	}
	e.Job, e.Name, e.Run, e.Cycle, e.Attempt = r.base.Job, r.base.Name, r.base.Run, r.base.Cycle, r.base.Attempt
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	r.store.Append(e)
}

// Model records the model an attempt of the run goes to.
func (r *RunTrail) Model(provider, model string) {
	if r == nil {
		return
	}
	name := joinModel(provider, model)
	r.mu.Lock()
	r.refused = false
	r.model = name
	r.mu.Unlock()
	r.add(TrailEntry{Kind: TrailModel, Model: name})
}

// ModelRefused records that a provider refused the run, and why.
func (r *RunTrail) ModelRefused(provider, model, reason string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.refused = true
	r.mu.Unlock()
	r.add(TrailEntry{Kind: TrailModelRefused, Model: joinModel(provider, model), Status: TrailError, Text: trailText(reason, trailTextClip)})
}

// ToolStep is one tool call of a run, as the run's loop saw it.
type ToolStep struct {
	Tool     string
	Args     string
	Status   string
	Output   string
	Started  time.Time
	Duration time.Duration
}

// Tool records one tool call. The step is stamped with the time the call
// started.
func (r *RunTrail) Tool(s ToolStep) {
	r.add(TrailEntry{
		Time:       s.Started,
		Kind:       TrailTool,
		Tool:       s.Tool,
		Detail:     trailText(s.Args, trailDetailClip),
		Status:     s.Status,
		Text:       trailText(s.Output, trailTextClip),
		DurationMS: s.Duration.Milliseconds(),
	})
}

// Answer records the run's answer.
func (r *RunTrail) Answer(text string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.answered = true
	r.mu.Unlock()
	r.add(TrailEntry{Kind: TrailAnswer, Text: trailText(text, trailAnswerClip)})
}

// providerRefused says whether the last thing a provider did in this run
// was refuse it.
func (r *RunTrail) providerRefused() bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.refused
}

func joinModel(provider, model string) string {
	switch {
	case provider == "":
		return model
	case model == "":
		return provider
	}
	return provider + ":" + model
}

// runID names a run within its job: the millisecond it started.
func runID(startedAt time.Time) string {
	return strconv.FormatInt(startedAt.UnixMilli(), 36)
}

type trailKey struct{}

// TrailFrom returns the trail of the run ctx belongs to, or nil. Whatever
// runs the action reports its steps to it.
func TrailFrom(ctx context.Context) *RunTrail {
	r, _ := ctx.Value(trailKey{}).(*RunTrail)
	return r
}

// beginRun opens the trail of one run and writes its first step.
func (t *TrailStore) beginRun(ctx context.Context, id JobID, name string, cycle, attempt int, startedAt time.Time, action ActionType) (context.Context, *RunTrail) {
	r := &RunTrail{store: t, base: TrailEntry{Job: id, Name: name, Run: runID(startedAt), Cycle: cycle, Attempt: attempt}}
	r.add(TrailEntry{Time: startedAt, Kind: TrailRunStarted, Detail: string(action)})
	return context.WithValue(ctx, trailKey{}, r), r
}

// NewRunTrailContext opens a trail for a run started outside the
// dispatcher. It is what a test of a bridge uses to read what the run
// reported.
func (t *TrailStore) NewRunTrailContext(ctx context.Context, id JobID, name string) (context.Context, *RunTrail) {
	return t.beginRun(ctx, id, name, 0, 1, time.Now(), ActionAgentTask)
}

// end writes the last step of the run: how it ended, and why when it
// failed.
func (r *RunTrail) end(x ExecutionResult, err error) {
	if r == nil {
		return
	}
	if x.Outcome == OutcomeSuccess && x.Output != "" && !r.hasAnswer() {
		// An action that is not an agent has no loop to report its
		// answer: its output is the answer.
		r.Answer(x.Output)
	}
	r.add(TrailEntry{
		Time:       x.FinishedAt,
		Kind:       TrailRunEnded,
		Status:     string(x.Outcome),
		Reason:     failureReason(x.Outcome, err, r.providerRefused()),
		Text:       trailText(x.Error, trailTextClip),
		Model:      r.lastModel(),
		DurationMS: x.Duration.Milliseconds(),
		Tokens:     x.Tokens,
		Cost:       x.Cost,
	})
}

// lastModel is the model the run ended on, written the same way in every
// step.
func (r *RunTrail) lastModel() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.model
}

func (r *RunTrail) hasAnswer() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.answered
}

// failureReason classifies a run that did not succeed.
func failureReason(o Outcome, err error, providerRefused bool) string {
	switch {
	case o == OutcomeSuccess:
		return ""
	case o == OutcomeTimeout:
		return ReasonTimeout
	case o == OutcomeCancelled:
		return ReasonCancelled
	case o == OutcomeBreakerOff:
		return ReasonBreaker
	case errors.Is(err, ErrNeedsApproval):
		return ReasonNeedsApproval
	case providerRefused:
		return ReasonProvider
	}
	return ReasonTask
}

// delivery records what became of sending one result to one target. The
// run it belongs to is found by when it started.
func (t *TrailStore) delivery(id JobID, name string, x ExecutionResult, target, status, detail string) {
	t.Append(TrailEntry{
		Job: id, Name: name, Run: runID(x.StartedAt), Cycle: x.CycleNum, Attempt: x.AttemptNum,
		Kind: TrailDelivery, Detail: target, Status: status, Text: trailText(detail, trailTextClip),
	})
}

// Trail returns the scheduler's trail store.
func (s *Scheduler) Trail() *TrailStore { return s.trail }
