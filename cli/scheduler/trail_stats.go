/*
 * ChatCLI - Scheduler: runs and numbers read from a trail
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package scheduler

import (
	"sort"
	"time"
)

// TrailRun is the steps of one run, with what its first and last step
// say about it.
type TrailRun struct {
	ID         string       `json:"run"`
	Job        JobID        `json:"job"`
	Name       string       `json:"name,omitempty"`
	Cycle      int          `json:"cycle,omitempty"`
	Attempt    int          `json:"attempt,omitempty"`
	Started    time.Time    `json:"started_at"`
	Ended      time.Time    `json:"ended_at,omitzero"`
	Outcome    Outcome      `json:"outcome,omitempty"`
	Reason     string       `json:"reason,omitempty"`
	Model      string       `json:"model,omitempty"`
	Error      string       `json:"error,omitempty"`
	DurationMS int64        `json:"ms,omitempty"`
	Tokens     int          `json:"tokens,omitempty"`
	Cost       float64      `json:"cost_usd,omitempty"`
	Steps      []TrailEntry `json:"steps"`
}

// Finished says whether the run has ended. One that has not is still
// going, or its process died under it.
func (r TrailRun) Finished() bool { return r.Outcome != "" }

// GroupTrail turns the steps of a job into its runs, oldest first. A step
// written after its run ended (a delivery) stays with that run.
func GroupTrail(entries []TrailEntry) []TrailRun {
	index := map[string]int{}
	var runs []TrailRun
	for _, e := range entries {
		i, ok := index[e.Run]
		if !ok {
			i = len(runs)
			index[e.Run] = i
			runs = append(runs, TrailRun{ID: e.Run, Job: e.Job, Name: e.Name, Cycle: e.Cycle, Attempt: e.Attempt, Started: e.Time})
		}
		r := &runs[i]
		r.Steps = append(r.Steps, e)
		switch e.Kind {
		case TrailRunStarted:
			r.Started = e.Time
		case TrailModel:
			r.Model = e.Model
		case TrailRunEnded:
			r.Ended = e.Time
			r.Outcome = Outcome(e.Status)
			r.Reason = e.Reason
			r.Error = e.Text
			r.DurationMS = e.DurationMS
			r.Tokens = e.Tokens
			r.Cost = e.Cost
			if e.Model != "" {
				r.Model = e.Model
			}
		}
	}
	return runs
}

// LastRuns keeps the n newest runs (all of them when n <= 0).
func LastRuns(runs []TrailRun, n int) []TrailRun {
	if n <= 0 || len(runs) <= n {
		return runs
	}
	return runs[len(runs)-n:]
}

// ToolStat is how one tool was used across the runs counted.
type ToolStat struct {
	Tool    string `json:"tool"`
	Calls   int    `json:"calls"`
	Errors  int    `json:"errors,omitempty"`
	Blocked int    `json:"blocked,omitempty"`
	AvgMS   int64  `json:"avg_ms"`
	MaxMS   int64  `json:"max_ms"`
	totalMS int64
}

// DayStat is the runs of one local day.
type DayStat struct {
	Day    string `json:"day"`
	Runs   int    `json:"runs"`
	Failed int    `json:"failed"`
}

// TrailStats is the numbers of a set of runs.
type TrailStats struct {
	Since     time.Time `json:"since,omitzero"`
	Runs      int       `json:"runs"`
	Succeeded int       `json:"succeeded"`
	Failed    int       `json:"failed"`
	// Unfinished counts runs with no end: one going on now, or one whose
	// process died. They are in no other number.
	Unfinished int `json:"unfinished,omitempty"`
	// SuccessRate is Succeeded over Runs, from 0 to 1.
	SuccessRate float64 `json:"success_rate"`
	AvgMS       int64   `json:"avg_ms"`
	P50MS       int64   `json:"p50_ms"`
	P95MS       int64   `json:"p95_ms"`
	MaxMS       int64   `json:"max_ms"`
	// Reasons counts the failed runs by why they failed.
	Reasons map[string]int `json:"reasons,omitempty"`
	Tools   []ToolStat     `json:"tools,omitempty"`
	// Models counts the runs by the model they ended on; Refusals counts
	// the times a provider refused a run and it had to move on or fail.
	Models   map[string]int `json:"models,omitempty"`
	Refusals int            `json:"refusals,omitempty"`
	Sent     int            `json:"deliveries_sent,omitempty"`
	NotSent  int            `json:"deliveries_failed,omitempty"`
	Tokens   int            `json:"tokens,omitempty"`
	Cost     float64        `json:"cost_usd,omitempty"`
	Days     []DayStat      `json:"days,omitempty"`
	// FailureStreak is how many of the newest runs failed in a row.
	FailureStreak int       `json:"failure_streak,omitempty"`
	LastSuccess   time.Time `json:"last_success,omitzero"`
	LastFailure   time.Time `json:"last_failure,omitzero"`
}

// maxStatDays bounds the per-day series.
const maxStatDays = 31

// SummarizeTrail computes the numbers of the finished runs that started
// at or after since (all of them when since is zero). now fixes the last
// day of the per-day series.
func SummarizeTrail(runs []TrailRun, since, now time.Time) TrailStats {
	st := TrailStats{Since: since, Reasons: map[string]int{}, Models: map[string]int{}}
	tools := map[string]*ToolStat{}
	days := map[string]*DayStat{}
	var durations []int64
	var total int64
	var first time.Time
	for _, r := range runs {
		if !since.IsZero() && r.Started.Before(since) {
			continue
		}
		if !r.Finished() {
			st.Unfinished++
			continue
		}
		if first.IsZero() || r.Started.Before(first) {
			first = r.Started
		}
		st.Runs++
		st.Tokens += r.Tokens
		st.Cost += r.Cost
		durations = append(durations, r.DurationMS)
		total += r.DurationMS
		if r.Model != "" {
			st.Models[r.Model]++
		}
		day := dayOf(days, r.Started)
		day.Runs++
		if r.Outcome == OutcomeSuccess {
			st.Succeeded++
			st.FailureStreak = 0
			st.LastSuccess = r.Started
		} else {
			st.Failed++
			st.FailureStreak++
			st.LastFailure = r.Started
			st.Reasons[r.Reason]++
			day.Failed++
		}
		st.countSteps(r.Steps, tools)
	}
	if st.Runs > 0 {
		st.SuccessRate = float64(st.Succeeded) / float64(st.Runs)
		st.AvgMS = total / int64(st.Runs)
		sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
		st.P50MS = percentile(durations, 50)
		st.P95MS = percentile(durations, 95)
		st.MaxMS = durations[len(durations)-1]
	}
	st.Tools = sortedTools(tools)
	st.Days = daySeries(days, first, now)
	return st
}

func (st *TrailStats) countSteps(steps []TrailEntry, tools map[string]*ToolStat) {
	for _, e := range steps {
		switch e.Kind {
		case TrailModelRefused:
			st.Refusals++
		case TrailDelivery:
			if e.Status == TrailSent {
				st.Sent++
			} else {
				st.NotSent++
			}
		case TrailTool:
			t := tools[e.Tool]
			if t == nil {
				t = &ToolStat{Tool: e.Tool}
				tools[e.Tool] = t
			}
			t.Calls++
			t.totalMS += e.DurationMS
			if e.DurationMS > t.MaxMS {
				t.MaxMS = e.DurationMS
			}
			switch e.Status {
			case TrailBlocked:
				t.Blocked++
			case TrailError:
				t.Errors++
			}
		}
	}
}

const dayLayout = "2006-01-02"

func dayOf(days map[string]*DayStat, t time.Time) *DayStat {
	key := t.Local().Format(dayLayout)
	d := days[key]
	if d == nil {
		d = &DayStat{Day: key}
		days[key] = d
	}
	return d
}

// daySeries is one entry per day from the first run to now, with the days
// nothing ran, so a chart has no holes. It keeps the newest maxStatDays.
func daySeries(days map[string]*DayStat, first, now time.Time) []DayStat {
	if first.IsZero() {
		return nil
	}
	start := first.Local()
	if earliest := now.Local().AddDate(0, 0, -(maxStatDays - 1)); start.Before(earliest) {
		start = earliest
	}
	end := now.Local().Format(dayLayout)
	var out []DayStat
	for d := start; len(out) < maxStatDays; d = d.AddDate(0, 0, 1) {
		key := d.Format(dayLayout)
		if key > end {
			break
		}
		if got := days[key]; got != nil {
			out = append(out, *got)
		} else {
			out = append(out, DayStat{Day: key})
		}
	}
	return out
}

func sortedTools(tools map[string]*ToolStat) []ToolStat {
	out := make([]ToolStat, 0, len(tools))
	for _, t := range tools {
		if t.Calls > 0 {
			t.AvgMS = t.totalMS / int64(t.Calls)
		}
		out = append(out, *t)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Calls != out[j].Calls {
			return out[i].Calls > out[j].Calls
		}
		return out[i].Tool < out[j].Tool
	})
	return out
}

// percentile is the nearest-rank percentile of a sorted, non-empty slice.
func percentile(sorted []int64, p int) int64 {
	rank := (p*len(sorted) + 99) / 100
	if rank < 1 {
		rank = 1
	}
	return sorted[rank-1]
}
