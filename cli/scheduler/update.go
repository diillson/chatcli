/*
 * ChatCLI - Scheduler: changing a job that already exists
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * A job used to be write-once: changing its schedule or its task meant
 * cancelling it and creating another, which loses its history and its
 * identity. Update changes a queued job in place, and RunNow fires one
 * ahead of its schedule.
 *
 * An edit passes the same gates as a new job (action allowlist,
 * validation, the shell policy preflight) before anything is written, so
 * a job can never be edited into something that could not have been
 * created.
 */
package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrJobBusy is returned when a job cannot be changed or fired right now
// because it is in the middle of a run or of a wait.
var ErrJobBusy = errors.New("scheduler: job is busy")

// ErrJobEnded is returned when a job held at its end is asked to run on
// with that end still in place.
var ErrJobEnded = errors.New("scheduler: job reached its end")

// JobPatch describes a change to a job. A nil field leaves that aspect of
// the job as it is; a non-nil one replaces it.
type JobPatch struct {
	// ID is the job's ID, its name, or the start of its ID.
	ID string `json:"id,omitempty"`

	Description *string `json:"description,omitempty"`
	// When is a schedule in the DSL of ToolInput.When.
	When *string `json:"when,omitempty"`
	// Do is an action in the DSL of ToolInput.Do. The tools and skills
	// of the action it replaces are kept when the new one can use them.
	Do *string `json:"do,omitempty"`
	// Tools and Skills replace the agent run's grants; an empty list (or
	// "none") removes them.
	Tools  *FlexStrings `json:"tools,omitempty"`
	Skills *FlexStrings `json:"skills,omitempty"`
	// Deliver replaces the delivery targets; an empty list (or "none")
	// stops the job from delivering. DeliverOn changes only the mode.
	Deliver   *FlexStrings `json:"deliver,omitempty"`
	DeliverOn *string      `json:"deliver_on,omitempty"`
	// DeliverHeaders replaces the headers sent to the HTTP targets;
	// "none" removes them.
	DeliverHeaders *FlexStrings `json:"deliver_headers,omitempty"`
	// Timeout is the action timeout ("90s", "10m").
	Timeout    *string `json:"timeout,omitempty"`
	MaxRetries *int    `json:"max_retries,omitempty"`
	// IKnow pre-authorizes shell commands the policy would ask about.
	IKnow  *bool `json:"i_know,omitempty"`
	Notify *bool `json:"notify,omitempty"`
	// KeepGoing changes whether a recurring job survives a failed run.
	KeepGoing *bool `json:"keep_going,omitempty"`
	// Recall is how many previous results an agent run is shown.
	Recall *int `json:"recall,omitempty"`
	// Model changes the model an agent run or a prompt runs on; "none"
	// goes back to the session's model. Fallback replaces the models
	// tried when that one is refused; an empty list (or "none") removes
	// them.
	Model    *string      `json:"model,omitempty"`
	Fallback *FlexStrings `json:"fallback,omitempty"`
	// Ends and MaxRuns change the end of a recurring job; "none" and 0
	// remove that half of it. A job held at its end runs again when the
	// change leaves it with runs to make.
	Ends    *string `json:"ends,omitempty"`
	MaxRuns *int    `json:"max_runs,omitempty"`
}

// IsEmpty reports whether the patch changes nothing.
func (p *JobPatch) IsEmpty() bool {
	return p.Description == nil && p.When == nil && p.Do == nil && p.Tools == nil &&
		p.Skills == nil && p.Deliver == nil && p.DeliverOn == nil && p.DeliverHeaders == nil && p.Timeout == nil &&
		p.MaxRetries == nil && p.IKnow == nil && p.Notify == nil && p.KeepGoing == nil && p.Recall == nil &&
		p.Model == nil && p.Fallback == nil && p.Ends == nil && p.MaxRuns == nil
}

// clearsList reports whether a patched list means "remove": empty, or the
// single word a person would type for it.
func clearsList(values []string) bool {
	switch len(values) {
	case 0:
		return true
	case 1:
		switch strings.ToLower(strings.TrimSpace(values[0])) {
		case "", "none", "off", "-":
			return true
		}
	}
	return false
}

// runsAgent reports whether an action of this type starts an agent run.
func runsAgent(t ActionType) bool { return t == ActionAgentTask || t == ActionSlashCmd }

// applyPatch applies p to job, which the caller owns (a clone). It
// reports whether the schedule and whether the action changed.
func applyPatch(job *Job, p *JobPatch) (scheduleChanged, actionChanged bool, err error) {
	if p.Description != nil {
		job.Description = strings.TrimSpace(*p.Description)
	}
	if p.When != nil {
		sched, parseErr := ParseScheduleDSL(*p.When)
		if parseErr != nil {
			return false, false, fmt.Errorf("schedule parse: %w", parseErr)
		}
		job.Schedule = sched
		scheduleChanged = true
	}
	if actionChanged, err = patchAction(job, p); err != nil {
		return false, false, err
	}
	if err = patchDelivery(job, p); err != nil {
		return false, false, err
	}
	if err = patchBudget(job, p); err != nil {
		return false, false, err
	}
	if p.IKnow != nil {
		job.DangerousConfirmed = *p.IKnow
	}
	if p.Notify != nil {
		applyNotify(&ToolInput{Notify: p.Notify}, job)
	}
	if p.KeepGoing != nil {
		job.KeepGoing = *p.KeepGoing
	}
	if !job.Schedule.IsRecurring() {
		job.KeepGoing = false // only a recurring job has a next time
	}
	if p.Recall != nil {
		if job.Recall, err = checkRecall(*p.Recall); err != nil {
			return false, false, err
		}
	}
	if err := setEnd(job, p.Ends, p.MaxRuns, time.Now()); err != nil {
		return false, false, err
	}
	if !job.Schedule.IsRecurring() {
		job.EndAt, job.MaxRuns = time.Time{}, 0 // only a recurring job has an end
	}
	return scheduleChanged, actionChanged, nil
}

// patchAction replaces the action and its grants. The payload is copied
// before it is touched: the clone shares nothing with the live job.
func patchAction(job *Job, p *JobPatch) (changed bool, err error) {
	if p.Do == nil && p.Tools == nil && p.Skills == nil && p.Model == nil && p.Fallback == nil {
		return false, nil
	}
	act := job.Action
	if p.Do != nil {
		parsed, parseErr := ParseActionDSL(*p.Do)
		if parseErr != nil {
			return false, fmt.Errorf("action parse: %w", parseErr)
		}
		// The grants of the action being replaced follow the job when
		// the new action can use them.
		if runsAgent(parsed.Type) {
			carry(job.Action.Payload, &parsed, PayloadTools)
		}
		if parsed.Type == ActionAgentTask {
			carry(job.Action.Payload, &parsed, payloadSkills)
		}
		if usesModel(parsed.Type) {
			carry(job.Action.Payload, &parsed, PayloadModel)
			carry(job.Action.Payload, &parsed, PayloadFallback)
		}
		act = parsed
	} else {
		act.Payload = make(map[string]any, len(job.Action.Payload))
		for k, v := range job.Action.Payload {
			act.Payload[k] = v
		}
	}
	if p.Tools != nil {
		if err := setGrant(&act, PayloadTools, NormalizeJobTools(*p.Tools), runsAgent(act.Type),
			"tools: only a job that runs an agent takes tools (do: \"/run …\", \"/coder …\" or \"agent: …\")"); err != nil {
			return false, err
		}
	}
	if p.Skills != nil {
		if err := setGrant(&act, payloadSkills, NormalizeJobTools(*p.Skills), act.Type == ActionAgentTask,
			"skills: only an \"agent: …\" job takes skills"); err != nil {
			return false, err
		}
	}
	var fallback *[]string
	if p.Fallback != nil {
		list := []string(*p.Fallback)
		fallback = &list
	}
	if err := setJobModel(&act, p.Model, fallback); err != nil {
		return false, err
	}
	job.Action = act
	return true, nil
}

// payloadSkills is the action payload key carrying the persona skills of
// an agent run.
const payloadSkills = "skills"

// carry copies payload[key] of the replaced action into the new one.
func carry(from map[string]any, to *Action, key string) {
	v, ok := from[key]
	if !ok {
		return
	}
	if to.Payload == nil {
		to.Payload = make(map[string]any)
	}
	to.Payload[key] = v
}

// setGrant stores or removes a list of grants on the action payload.
func setGrant(act *Action, key string, values []string, supported bool, unsupported string) error {
	if clearsList(values) {
		delete(act.Payload, key)
		return nil
	}
	if !supported {
		return errors.New(unsupported)
	}
	if act.Payload == nil {
		act.Payload = make(map[string]any)
	}
	act.Payload[key] = values
	return nil
}

func patchDelivery(job *Job, p *JobPatch) error {
	if p.Deliver == nil && p.DeliverOn == nil && p.DeliverHeaders == nil {
		return nil
	}
	var targets, headers []string
	on := ""
	if job.Delivery != nil {
		targets, headers, on = job.Delivery.Targets, job.Delivery.Headers, job.Delivery.On
	}
	if p.DeliverHeaders != nil {
		headers = *p.DeliverHeaders
	}
	if p.Deliver != nil {
		targets = *p.Deliver
		if clearsList(targets) {
			targets, headers = nil, nil
			if p.DeliverOn == nil {
				on = "" // the mode goes with the targets it qualified
			}
		}
	}
	if p.DeliverOn != nil {
		on = *p.DeliverOn
	}
	delivery, err := NormalizeDeliveryWithHeaders(targets, headers, on)
	if err != nil {
		return err
	}
	job.Delivery = delivery
	return nil
}

func patchBudget(job *Job, p *JobPatch) error {
	if p.Timeout != nil {
		d, err := ParseLooseDuration(*p.Timeout)
		if err != nil {
			return fmt.Errorf("timeout: %w", err)
		}
		if d <= 0 {
			return fmt.Errorf("timeout: must be longer than zero")
		}
		job.Budget.ActionTimeout = d
	}
	if p.MaxRetries != nil {
		if *p.MaxRetries < 0 {
			return fmt.Errorf("max_retries cannot be negative")
		}
		job.Budget.MaxRetries = *p.MaxRetries
	}
	return nil
}

// editable reports whether a job in this status can be changed: it is
// queued, held or waiting on its dependencies, with nothing in flight.
func editable(st JobStatus) error {
	switch st {
	case StatusPending, StatusPaused, StatusBlocked:
		return nil
	}
	if st.IsTerminal() {
		return ErrJobTerminal
	}
	return fmt.Errorf("%w: it is %s; the change applies between runs, try again when this one ends", ErrJobBusy, st)
}

// Update changes a queued job in place and returns its new state. The
// job keeps its ID, name, history and place in any dependency graph.
func (s *Scheduler) Update(id JobID, patch JobPatch, requester Owner) (*Job, error) {
	if s.closed.Load() {
		return nil, ErrSchedulerClosed
	}
	if patch.IsEmpty() {
		return nil, fmt.Errorf("%w: nothing to change", ErrInvalidJob)
	}
	s.mu.RLock()
	j, ok := s.jobs[id]
	s.mu.RUnlock()
	if !ok {
		return nil, ErrJobNotFound
	}
	if !isAuthorized(requester, j.Owner) {
		return nil, ErrNotAuthorized
	}

	// Build and vet the edited job on a copy; the live one is touched
	// only once the copy has passed every gate a new job passes.
	candidate := j.Clone()
	if err := editable(candidate.Status); err != nil {
		return nil, err
	}
	scheduleChanged, actionChanged, err := applyPatch(candidate, &patch)
	if err != nil {
		return nil, err
	}
	if s.cfg.ActionAllowlist != nil && !s.cfg.ActionAllowlist[candidate.Action.Type] {
		return nil, fmt.Errorf("%w: action=%s", ErrActionDisallowed, candidate.Action.Type)
	}
	if err := candidate.Validate(); err != nil {
		return nil, err
	}
	if err := s.preflightShellPolicy(candidate); err != nil {
		return nil, err
	}

	j.lock()
	// The job may have fired between the copy and now.
	if j.Status != candidate.Status || !j.UpdatedAt.Equal(candidate.UpdatedAt) {
		st := j.Status
		j.unlock()
		if st.IsTerminal() {
			return nil, ErrJobTerminal
		}
		return nil, fmt.Errorf("%w: it changed while being edited (now %s), try again", ErrJobBusy, st)
	}
	j.Schedule = candidate.Schedule
	j.Action = candidate.Action
	j.Description = candidate.Description
	j.Delivery = candidate.Delivery
	j.Budget = candidate.Budget
	j.DangerousConfirmed = candidate.DangerousConfirmed
	j.Tags = candidate.Tags
	j.KeepGoing = candidate.KeepGoing
	j.Recall = candidate.Recall
	j.EndAt, j.MaxRuns = candidate.EndAt, candidate.MaxRuns
	// A job held at its end goes back to work when the edit moved that end.
	reopened := false
	if j.EndedBy != "" && j.Status == StatusPaused {
		next := j.Schedule.Next(time.Now(), j.CreatedAt)
		if !next.IsZero() && j.endDue(next) == "" && j.transition(StatusPending, "its end was changed", s.logger) == nil {
			j.EndedBy, j.PauseReason, j.FailureStreak = "", "", 0
			j.NextFireAt = next
			reopened = true
		}
	}
	if actionChanged {
		// Another task: its first result is a new baseline.
		j.DeliveryDigest = ""
	}
	if scheduleChanged {
		j.NextFireAt = j.Schedule.Next(time.Now(), j.CreatedAt)
		if j.NextFireAt.IsZero() {
			j.NextFireAt = time.Now()
		}
	}
	j.UpdatedAt = time.Now()
	requeue := (scheduleChanged || reopened) && j.Status == StatusPending
	fireAt := j.NextFireAt
	if err := s.wal.Write(j); err != nil {
		j.unlock()
		return nil, fmt.Errorf("scheduler: wal: %w", err)
	}
	j.unlock()

	if requeue {
		s.queue.Remove(id)
		s.queue.Enqueue(id, fireAt)
	}
	s.version.Add(1)
	s.emit(NewEvent(EventJobUpdated).WithJob(j).WithMessage("job edited"))
	if reopened {
		s.emit(NewEvent(EventJobResumed).WithJob(j).WithMessage("its end was changed"))
	}
	return j.Clone(), nil
}

// RunNow fires a queued job at once instead of at its next scheduled
// time. A recurring job goes back to its schedule afterwards.
func (s *Scheduler) RunNow(id JobID, requester Owner) (*Job, error) {
	if s.closed.Load() {
		return nil, ErrSchedulerClosed
	}
	if s.draining.Load() {
		return nil, ErrSchedulerDraining
	}
	s.mu.RLock()
	j, ok := s.jobs[id]
	s.mu.RUnlock()
	if !ok {
		return nil, ErrJobNotFound
	}
	if !isAuthorized(requester, j.Owner) {
		return nil, ErrNotAuthorized
	}
	j.lock()
	switch st := j.Status; {
	case st == StatusPending:
	case st == StatusPaused && j.EndedBy != "":
		reason := j.PauseReason
		j.unlock()
		return nil, fmt.Errorf("%w: %s; change or remove its end to run it again", ErrJobEnded, strings.TrimPrefix(reason, "ended: "))
	case st == StatusPaused:
		j.unlock()
		return nil, fmt.Errorf("%w: it is paused; resume it first", ErrJobBusy)
	case st == StatusBlocked:
		j.unlock()
		return nil, fmt.Errorf("%w: it waits on jobs that have not finished", ErrJobBusy)
	case st.IsTerminal():
		j.unlock()
		return nil, ErrJobTerminal
	default:
		j.unlock()
		return nil, fmt.Errorf("%w: it is already %s", ErrJobBusy, st)
	}
	now := time.Now()
	j.NextFireAt = now
	j.UpdatedAt = now
	_ = s.wal.Write(j)
	j.unlock()

	s.queue.Remove(id)
	s.queue.Enqueue(id, now)
	s.version.Add(1)
	s.emit(NewEvent(EventJobScheduled).WithJob(j).WithMessage("fired ahead of schedule"))
	return j.Clone(), nil
}

// EditJob implements the edit_job tool: rawIn is a JobPatch with the job
// reference in "id".
func (t *ToolAdapter) EditJob(_ context.Context, owner Owner, rawIn string) (string, error) {
	var patch JobPatch
	if err := json.Unmarshal([]byte(rawIn), &patch); err != nil {
		return jsonError(err)
	}
	if patch.ID == "" {
		return jsonError(fmt.Errorf("edit_job: id is required"))
	}
	ref, err := t.s.ResolveRef(patch.ID)
	if err != nil {
		return jsonError(err)
	}
	job, err := t.s.Update(ref, patch, owner)
	if err != nil {
		return jsonError(err)
	}
	return jsonOK(ToolOutput{OK: true, JobID: job.ID, Status: job.Status, Job: job})
}

// RunJobNow implements the run_job tool: fire a queued job at once.
func (t *ToolAdapter) RunJobNow(_ context.Context, owner Owner, rawIn string) (string, error) {
	var in ToolInput
	if err := json.Unmarshal([]byte(rawIn), &in); err != nil {
		return jsonError(err)
	}
	if in.ID == "" {
		return jsonError(fmt.Errorf("run_job: id is required"))
	}
	ref, err := t.s.ResolveRef(in.ID)
	if err != nil {
		return jsonError(err)
	}
	job, err := t.s.RunNow(ref, owner)
	if err != nil {
		return jsonError(err)
	}
	return jsonOK(ToolOutput{OK: true, JobID: job.ID, Status: job.Status, Job: job})
}
