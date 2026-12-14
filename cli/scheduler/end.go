/*
 * ChatCLI - Scheduler: bots and the memory of a recurring job
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * A bot is a recurring agent job with a name a person manages it by:
 * instructions, a schedule, the tools it may call, where its result goes
 * and a memory of its last results. It is a job like any other in the
 * queue, the WAL and the daemon, marked with a reserved tag, so every
 * guarantee a job has (durability, policy, retries, delivery) is a bot's
 * too, and nothing about bots is a second engine. A bot keeps going after
 * a failed run (Job.KeepGoing).
 */
package scheduler

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/diillson/chatcli/i18n"
	"go.uber.org/zap"
)

// A recurring job can have an end: a moment after which it no longer fires
// (Job.EndAt), a number of runs after which it stops (Job.MaxRuns), or
// both, whichever comes first. A job that reaches its end is not removed:
// it is held (paused) with Job.EndedBy saying why, keeps its history and
// its trail, and runs again once its end is moved or removed.

// What ended a job, as Job.EndedBy holds it.
const (
	EndedByTime = "ends"
	EndedByRuns = "max_runs"
)

// MaxRunsLimit bounds Job.MaxRuns.
const MaxRunsLimit = 1_000_000

// endLayouts are the ways a moment is written. A date alone means the end
// of that day.
var endLayouts = []struct {
	layout   string
	endOfDay bool
}{
	{"2006-01-02T15:04:05", false}, {"2006-01-02T15:04", false},
	{"2006-01-02 15:04:05", false}, {"2006-01-02 15:04", false},
	{"02/01/2006 15:04:05", false}, {"02/01/2006 15:04", false},
	{"2006-01-02", true}, {"02/01/2006", true},
}

// ParseEnd reads when a job ends, written the way people write it:
//
//	"7d", "36h", "2 weeks"        that long from now
//	"2026-12-31", "31/12/2026"    the end of that day
//	"2026-12-31 18:00"            that moment (also with T, with seconds, RFC 3339)
//	"18:00"                       the next time the clock shows it
//	"0 18 * * 5"                  the next time that cron expression matches
//	"none", "never", "off", ""    no end
//
// A moment without a zone is in the local zone. The zero time means no end.
func ParseEnd(input string, now time.Time) (time.Time, error) {
	in := strings.TrimSpace(input)
	switch strings.ToLower(in) {
	case "", "none", "never", "off", "-", "forever":
		return time.Time{}, nil
	}
	end, err := parseEndMoment(in, now)
	if err != nil {
		return time.Time{}, err
	}
	if !end.After(now) {
		return time.Time{}, fmt.Errorf("ends: %s is in the past", end.Format("2006-01-02 15:04"))
	}
	return end, nil
}

func parseEndMoment(in string, now time.Time) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, in); err == nil {
		return t, nil
	}
	loc := now.Location()
	for _, l := range endLayouts {
		t, err := time.ParseInLocation(l.layout, in, loc)
		if err != nil {
			continue
		}
		if l.endOfDay {
			t = time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, loc)
		}
		return t, nil
	}
	for _, layout := range []string{"15:04", "15:04:05"} {
		if t, err := time.ParseInLocation(layout, in, loc); err == nil {
			at := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), t.Second(), 0, loc)
			if !at.After(now) {
				at = at.AddDate(0, 0, 1)
			}
			return at, nil
		}
	}
	if len(strings.Fields(in)) >= 5 {
		sched := Schedule{Kind: ScheduleCron, Cron: in}
		if err := sched.Validate(); err != nil {
			return time.Time{}, fmt.Errorf("ends: %q is not a cron expression: %w", in, err)
		}
		if next := sched.Next(now, now); !next.IsZero() {
			return next, nil
		}
		return time.Time{}, fmt.Errorf("ends: the cron expression %q never matches", in)
	}
	if d, err := ParseLooseDuration(in); err == nil && d > 0 {
		return now.Add(d), nil
	}
	return time.Time{}, fmt.Errorf("ends: cannot read %q; use a duration (7d), a date (2026-12-31), a date and time (2026-12-31 18:00), a time (18:00) or a cron expression (0 18 * * 5)", in)
}

// checkMaxRuns validates a run limit; 0 means none.
func checkMaxRuns(n int) (int, error) {
	if n < 0 || n > MaxRunsLimit {
		return 0, fmt.Errorf("max_runs: must be between 0 (no limit) and %d", MaxRunsLimit)
	}
	return n, nil
}

// setEnd gives job the end written in ends and maxRuns: a nil pointer
// leaves that half as it is. It is refused on a job that fires once, and
// when the new end has already been reached.
func setEnd(job *Job, ends *string, maxRuns *int, now time.Time) error {
	if ends == nil && maxRuns == nil {
		return nil
	}
	if ends != nil {
		end, err := ParseEnd(*ends, now)
		if err != nil {
			return err
		}
		job.EndAt = end
	}
	if maxRuns != nil {
		n, err := checkMaxRuns(*maxRuns)
		if err != nil {
			return err
		}
		if n > 0 && n <= job.CycleCount {
			return fmt.Errorf("max_runs: it already ran %d time(s); the limit counts every run, so it must be higher (or 0 for none)", job.CycleCount)
		}
		job.MaxRuns = n
	}
	if (job.MaxRuns > 0 || !job.EndAt.IsZero()) && !job.Schedule.IsRecurring() {
		return fmt.Errorf("an end (ends, max_runs) is for a job that repeats; this one fires once")
	}
	return nil
}

// setEndFromInput gives a new job the end its input asks for, if any.
func setEndFromInput(job *Job, in *ToolInput) error {
	if in.Ends == "" && in.MaxRuns == 0 {
		return nil
	}
	return setEnd(job, &in.Ends, &in.MaxRuns, time.Now())
}

// endDue says what ends the job before a fire at next: "" when nothing
// does. A fire exactly at the end still happens.
func (j *Job) endDue(next time.Time) string {
	if j.MaxRuns > 0 && j.CycleCount >= j.MaxRuns {
		return EndedByRuns
	}
	if !j.EndAt.IsZero() && next.After(j.EndAt) {
		return EndedByTime
	}
	return ""
}

// RunsLeft is how many runs the job still has under its limit; -1 when it
// has no limit.
func (j *Job) RunsLeft() int {
	if j.MaxRuns <= 0 {
		return -1
	}
	if left := j.MaxRuns - j.CycleCount; left > 0 {
		return left
	}
	return 0
}

// endReasonText is the reason a job that reached its end is held with.
func endReasonText(j *Job, by string) string {
	if by == EndedByRuns {
		return fmt.Sprintf("ended: it ran %d time(s), its limit", j.MaxRuns)
	}
	return "ended: it reached its end, " + j.EndAt.Format("2006-01-02 15:04")
}

// endLocked holds the job because it reached its end. The caller owns
// j's lock; it reports false when the job could not be held.
func (s *Scheduler) endLocked(j *Job, by string) (string, bool) {
	reason := endReasonText(j, by)
	if err := j.transition(StatusPaused, reason, s.logger); err != nil {
		s.logger.Warn("scheduler: could not hold a job at its end",
			zap.String("job_id", string(j.ID)), zap.String("name", j.Name), zap.Error(err))
		return "", false
	}
	j.PauseReason = reason
	j.EndedBy = by
	j.Attempts = 0
	j.NextFireAt = time.Time{}
	_ = s.wal.Write(j)
	return reason, true
}

// endBeforeFire holds a recurring job whose end has passed when its fire
// comes up (the machine was off, or the end was the clock and not a run).
// It reports true when the job was held and must not run.
func (s *Scheduler) endBeforeFire(j *Job) bool {
	j.lock()
	if !j.Schedule.IsRecurring() || j.Attempts != 0 {
		j.unlock()
		return false
	}
	by := j.endDue(time.Now())
	if by == "" {
		j.unlock()
		return false
	}
	reason, ok := s.endLocked(j, by)
	j.unlock()
	if !ok {
		return false
	}
	s.queue.Remove(j.ID)
	s.emit(NewEvent(EventJobPaused).WithJob(j).WithMessage(reason))
	s.version.Add(1)
	return true
}

// DescribeEnd says when a job ends, for a person: "on 2026-12-31 18:00",
// "after 10 runs (3 left)", both, or "" for a job with no end.
func DescribeEnd(endAt time.Time, maxRuns, runsLeft int) string {
	var parts []string
	if !endAt.IsZero() {
		parts = append(parts, i18n.T("scheduler.end.at", endAt.Local().Format("2006-01-02 15:04")))
	}
	if maxRuns > 0 {
		parts = append(parts, i18n.T("scheduler.end.runs", strconv.Itoa(maxRuns), strconv.Itoa(runsLeft)))
	}
	return strings.Join(parts, " · ")
}
