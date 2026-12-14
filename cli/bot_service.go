/*
 * ChatCLI - Bots: recurring agent jobs a person manages by name
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * The bot operations, shared by the /bot command and the @bot tool. A bot
 * is a scheduler job marked with scheduler.BotTag; everything here is a
 * thin, typed layer over the scheduler adapter, so a bot lives wherever
 * the jobs live (this session or the daemon) with no code of its own for
 * either.
 *
 * Bots belong to the user. The @bot tool acts with the user's ownership:
 * it is how a person manages their bots by asking for it, in any session
 * and mode, and each changing call still passes the security policy.
 */
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/diillson/chatcli/cli/plugins"
	"github.com/diillson/chatcli/cli/scheduler"
	"github.com/diillson/chatcli/i18n"
)

// BotView is a bot as a person sees it.
type BotView struct {
	Name         string   `json:"name"`
	ID           string   `json:"id"`
	Status       string   `json:"status"`
	Schedule     string   `json:"schedule"`
	Instructions string   `json:"instructions"`
	Description  string   `json:"description,omitempty"`
	Tools        []string `json:"tools,omitempty"`
	Skills       []string `json:"skills,omitempty"`
	Deliver      []string `json:"deliver,omitempty"`
	DeliverOn    string   `json:"deliver_on,omitempty"`
	// DeliverHeaders names the headers sent to the HTTP targets. Their
	// values are never shown.
	DeliverHeaders []string `json:"deliver_headers,omitempty"`
	Recall         int      `json:"recall"`
	// Model is the model the bot runs on; empty means the model the
	// session (or the daemon) is on when it fires. Fallback lists the
	// models tried when that one is refused by its provider.
	Model    string   `json:"model,omitempty"`
	Fallback []string `json:"fallback,omitempty"`
	// Timeout is the time limit of one run.
	Timeout string `json:"timeout,omitempty"`
	// IKnow says the bot's runs may call what the security policy would
	// ask about. Without it such a call fails the run.
	IKnow bool `json:"i_know"`
	// PausedBecause says why a bot was paused by the scheduler itself:
	// too many failed runs in a row. Empty when a person paused it.
	PausedBecause string    `json:"paused_because,omitempty"`
	NextRun       time.Time `json:"next_run,omitzero"`
	// Ends is the moment after which the bot no longer runs and MaxRuns
	// how many runs it makes in all; RunsLeft counts down to that. A bot
	// that reached its end has the status "ended" and EndedBy ("ends" or
	// "max_runs"): it keeps its history and runs again once its end is
	// moved or removed.
	Ends     time.Time `json:"ends,omitzero"`
	MaxRuns  int       `json:"max_runs,omitempty"`
	RunsLeft *int      `json:"runs_left,omitempty"`
	EndedBy  string    `json:"ended_by,omitempty"`
	// Runs counts the runs that finished; one in progress is not one yet.
	Runs    int     `json:"runs"`
	LastRun *BotRun `json:"last_run,omitempty"`
	// History is filled by the logs operation only.
	History []BotRun `json:"history,omitempty"`
}

// BotStatusEnded is the status of a bot held at its end.
const BotStatusEnded = "ended"

// BotRun is one run of a bot.
type BotRun struct {
	At       time.Time `json:"at"`
	Outcome  string    `json:"outcome"`
	Result   string    `json:"result,omitempty"`
	Error    string    `json:"error,omitempty"`
	Delivery string    `json:"delivery,omitempty"`
	// Model is the model the run ended on.
	Model string `json:"model,omitempty"`
	// Transcript is what the run's tools printed before the answer; only
	// the logs carry it.
	Transcript string `json:"transcript,omitempty"`
}

// botPatch is a change to a bot: a job patch, with the bot addressed by
// name and its task given as instructions.
type botPatch struct {
	scheduler.JobPatch
	Name         string  `json:"name,omitempty"`
	Instructions *string `json:"instructions,omitempty"`
	// Runs and Days belong to trail and stats: how many runs to show,
	// and the window of days to count.
	Runs looseInt  `json:"runs,omitempty"`
	Days *looseInt `json:"days,omitempty"`
	// Lines and Cursor belong to tail: how many of the latest steps, and
	// where the previous reply stopped.
	Lines  looseInt `json:"lines,omitempty"`
	Cursor string   `json:"cursor,omitempty"`
}

// botResultRunes bounds a result shown in a bot view; the whole output is
// in the logs.
const botResultRunes = 600

func describeBotSchedule(s scheduler.Schedule) string {
	switch {
	case s.Cron != "":
		return s.Cron
	case s.Interval > 0:
		return "every " + s.Interval.String()
	}
	return string(s.Kind)
}

func botRunOf(h scheduler.ExecutionResult, clip int) BotRun {
	out := strings.TrimSpace(h.Output)
	run := BotRun{At: h.FinishedAt, Outcome: string(h.Outcome), Error: h.Error, Delivery: h.Delivery, Model: h.Model}
	if clip > 0 {
		out = clipRunes(out, clip)
	} else {
		run.Transcript = strings.TrimSpace(h.Transcript)
	}
	run.Result = out
	return run
}

func botViewOf(j *scheduler.Job, withHistory bool) BotView {
	task, _ := j.Action.Payload["task"].(string)
	v := BotView{
		Name: j.Name, ID: string(j.ID), Status: string(j.Status),
		Schedule: describeBotSchedule(j.Schedule), Instructions: task, Description: j.Description,
		Tools:  j.Action.PayloadStringSlice(scheduler.PayloadTools),
		Skills: j.Action.PayloadStringSlice("skills"),
		Recall: j.Recall, Runs: j.CycleCount, IKnow: j.DangerousConfirmed,
	}
	model := scheduler.ModelOf(j.Action)
	v.Model, v.Fallback = model.Model, model.Fallback
	if t := j.Budget.ActionTimeout; t > 0 {
		v.Timeout = t.String()
	}
	switch j.Status {
	case scheduler.StatusRunning:
		// The cycle counter moves when a run starts.
		if v.Runs > 0 {
			v.Runs--
		}
	case scheduler.StatusPending:
		v.NextRun = j.NextFireAt
	case scheduler.StatusPaused:
		if j.FailureStreak >= scheduler.FailureStreakLimit {
			v.PausedBecause = j.PauseReason
		}
		if j.EndedBy != "" {
			v.Status, v.EndedBy, v.PausedBecause = BotStatusEnded, j.EndedBy, j.PauseReason
		}
	}
	v.Ends, v.MaxRuns = j.EndAt, j.MaxRuns
	if left := j.RunsLeft(); left >= 0 {
		v.RunsLeft = &left
	}
	if d := j.Delivery; d != nil {
		v.Deliver = scheduler.RedactTargets(d.Targets)
		v.DeliverHeaders = scheduler.HeaderNames(d.Headers)
		v.DeliverOn = d.On
		if v.DeliverOn == "" {
			v.DeliverOn = scheduler.DeliverAlways
		}
	}
	if j.LastResult != nil {
		last := botRunOf(*j.LastResult, botResultRunes)
		v.LastRun = &last
	}
	if withHistory {
		for _, h := range j.History {
			v.History = append(v.History, botRunOf(h, 0))
		}
	}
	return v
}

// botOwner is who bot operations act as: the user of this session.
func (a *schedulerPluginAdapter) botOwner() plugins.SchedulerOwner {
	o := a.cli.currentSchedulerOwner()
	return plugins.SchedulerOwner{Kind: string(o.Kind), ID: o.ID}
}

// botReply decodes a scheduler tool reply, turning a refusal into an error.
func botReply(raw string, err error) (*scheduler.ToolOutput, error) {
	if err != nil {
		return nil, err
	}
	var out scheduler.ToolOutput
	if jsonErr := json.Unmarshal([]byte(raw), &out); jsonErr != nil {
		return nil, fmt.Errorf("bot: unreadable scheduler reply: %w", jsonErr)
	}
	if !out.OK {
		return nil, errors.New(firstNonEmptyString(out.Error, "the scheduler refused the request"))
	}
	return &out, nil
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func jobRef(id string) string {
	raw, _ := json.Marshal(map[string]string{"id": id})
	return string(raw)
}

// botJob fetches the job behind a bot name (or ID) and refuses one that
// is not a bot: bot commands never touch an ordinary job.
func (a *schedulerPluginAdapter) botJob(ctx context.Context, ref string) (*scheduler.Job, error) {
	if strings.TrimSpace(ref) == "" {
		return nil, errors.New(i18n.T("bot.need_name"))
	}
	out, err := botReply(a.QueryJob(ctx, a.botOwner(), jobRef(ref)))
	if err != nil {
		return nil, err
	}
	if out.Job == nil || !scheduler.IsBot(out.Job) {
		return nil, errors.New(i18n.T("bot.not_a_bot", ref))
	}
	return out.Job, nil
}

// botCreate creates a bot and returns it.
func (a *schedulerPluginAdapter) botCreate(ctx context.Context, spec scheduler.BotSpec) (*BotView, error) {
	in, err := spec.JobInput()
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(in)
	ctx = scheduler.WithTrustedJobTags(ctx, map[string]string{scheduler.BotTag: "1"})
	out, err := botReply(a.ScheduleJob(ctx, a.botOwner(), string(raw)))
	if err != nil {
		return nil, err
	}
	job, err := a.botJob(ctx, string(out.JobID))
	if err != nil {
		return nil, err
	}
	v := botViewOf(job, false)
	return &v, nil
}

// botList returns the live bots (finished ones too with all), by name.
func (a *schedulerPluginAdapter) botList(ctx context.Context, all bool) ([]BotView, error) {
	filter, _ := json.Marshal(map[string]any{"filter": scheduler.ListFilter{Tag: scheduler.BotTag, IncludeTerminal: all}})
	out, err := botReply(a.ListJobs(ctx, a.botOwner(), string(filter)))
	if err != nil {
		return nil, err
	}
	views := make([]BotView, 0, len(out.Jobs))
	for _, sum := range out.Jobs {
		job, err := a.botJob(ctx, string(sum.ID))
		if err != nil {
			continue // gone between the listing and the read
		}
		views = append(views, botViewOf(job, false))
	}
	return views, nil
}

// botEdit changes a bot in place.
func (a *schedulerPluginAdapter) botEdit(ctx context.Context, ref string, p botPatch) (*BotView, error) {
	job, err := a.botJob(ctx, ref)
	if err != nil {
		return nil, err
	}
	patch := p.JobPatch
	patch.ID = string(job.ID)
	patch.Do = nil // a bot's action is always its instructions
	if p.Instructions != nil {
		if strings.TrimSpace(*p.Instructions) == "" {
			return nil, errors.New(i18n.T("bot.empty_instructions"))
		}
		do := scheduler.BotAction(*p.Instructions)
		patch.Do = &do
	}
	if patch.When != nil {
		if err := scheduler.RecurringSchedule(*patch.When); err != nil {
			return nil, err
		}
	}
	raw, _ := json.Marshal(patch)
	out, err := botReply(a.EditJob(ctx, a.botOwner(), string(raw)))
	if err != nil {
		return nil, err
	}
	v := botViewOf(out.Job, false)
	return &v, nil
}

// botAct pauses, resumes, runs or deletes a bot and returns its new state.
func (a *schedulerPluginAdapter) botAct(ctx context.Context, verb, ref string) (*BotView, error) {
	job, err := a.botJob(ctx, ref)
	if err != nil {
		return nil, err
	}
	owner, in := a.botOwner(), jobRef(string(job.ID))
	switch verb {
	case "pause":
		_, err = botReply(a.PauseJob(ctx, owner, in))
	case "resume":
		_, err = botReply(a.ResumeJob(ctx, owner, in))
	case "run":
		_, err = botReply(a.RunJobNow(ctx, owner, in))
	case "delete":
		raw, _ := json.Marshal(map[string]string{"id": string(job.ID), "reason": "bot deleted"})
		_, err = botReply(a.CancelJob(ctx, owner, string(raw)))
	default:
		err = fmt.Errorf("bot: unknown operation %q", verb)
	}
	if err != nil {
		return nil, err
	}
	if job, err = a.botJob(ctx, string(job.ID)); err != nil {
		return nil, err
	}
	v := botViewOf(job, false)
	return &v, nil
}

// botDaemonNote says what keeps the bots running, when it is only this
// session: a bot is expected to outlive the terminal.
func (a *schedulerPluginAdapter) botDaemonNote(ctx context.Context) string {
	if a.cli.schedulerDaemonState(ctx).Running {
		return ""
	}
	return i18n.T("bot.daemon_hint")
}

// botReplyJSON is the reply of a @bot call.
type botReplyJSON struct {
	OK   bool      `json:"ok"`
	Bot  *BotView  `json:"bot,omitempty"`
	Bots []BotView `json:"bots"`
	// DaemonRunning says whether the bots keep running when this session
	// closes; Note tells the model what to offer the user when not.
	DaemonRunning bool   `json:"daemon_running"`
	Note          string `json:"note,omitempty"`
	// Warning says what will go wrong with the bot as it is, so the
	// person hears it now and not from the first failed run.
	Warning string `json:"warning,omitempty"`
}

// botApprovalWarning says that a bot without i_know fails the runs that
// call what the policy would ask about. Empty for a bot that has it.
func botApprovalWarning(v *BotView) string {
	if v == nil || v.IKnow {
		return ""
	}
	return i18n.T("bot.warn_no_i_know", v.Name, v.Name)
}

// BotCommand implements plugins.SchedulerBotManager: one @bot operation.
func (a *schedulerPluginAdapter) BotCommand(ctx context.Context, verb, inputJSON string) (string, error) {
	if !a.cli.schedulerEnabled() {
		return "", errors.New(i18n.T("scheduler.disabled"))
	}
	var p botPatch
	if strings.TrimSpace(inputJSON) != "" {
		if err := json.Unmarshal([]byte(inputJSON), &p); err != nil {
			return "", fmt.Errorf("bot %s: %w", verb, err)
		}
	}
	ref := firstNonEmptyString(p.Name, p.ID)
	if verb == "tail" {
		return a.botTailReply(ctx, ref, int(p.Lines), p.Cursor)
	}
	if verb == "trail" || verb == "stats" {
		days := 0
		if p.Days != nil {
			days = int(*p.Days)
		}
		return a.botTrailReply(ctx, verb, ref, int(p.Runs), days, p.Days != nil)
	}
	reply := botReplyJSON{OK: true}
	var err error
	switch verb {
	case "create":
		var spec scheduler.BotSpec
		if err = json.Unmarshal([]byte(inputJSON), &spec); err == nil {
			reply.Bot, err = a.botCreate(ctx, spec)
		}
	case "list":
		reply.Bots, err = a.botList(ctx, false)
	case "show", "logs":
		var job *scheduler.Job
		if job, err = a.botJob(ctx, ref); err == nil {
			v := botViewOf(job, verb == "logs")
			reply.Bot = &v
		}
	case "edit":
		reply.Bot, err = a.botEdit(ctx, ref, p)
	default:
		reply.Bot, err = a.botAct(ctx, verb, ref)
	}
	if err != nil {
		return "", err
	}
	if verb == "create" || verb == "edit" {
		reply.Warning = botApprovalWarning(reply.Bot)
	}
	reply.Note = a.botDaemonNote(ctx)
	reply.DaemonRunning = reply.Note == ""
	raw, err := json.MarshalIndent(reply, "", "  ")
	return string(raw), err
}
