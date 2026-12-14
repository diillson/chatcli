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
	"context"
	"fmt"
	"strings"
	"time"
)

// BotTag marks a job as a bot. It is in the reserved namespace: no input
// can set it, only the bot commands (through WithTrustedJobTags).
const BotTag = ReservedTagPrefix + "bot"

// DefaultBotRecall is how many previous results a bot is shown when its
// creator does not say.
const DefaultBotRecall = 3

// MaxRecall bounds Job.Recall: the notes go into the run's prompt.
const MaxRecall = 10

// recallNoteRunes bounds one remembered result.
const recallNoteRunes = 1200

// BotSpec is what a person says to create a bot.
type BotSpec struct {
	Name string `json:"name"`
	// Instructions are the task the bot performs on every run.
	Instructions string `json:"instructions"`
	// When is a recurring schedule: "every 30m", "0 9 * * 1-5".
	When        string      `json:"when"`
	Description string      `json:"description,omitempty"`
	Tools       FlexStrings `json:"tools,omitempty"`
	Skills      FlexStrings `json:"skills,omitempty"`
	Deliver     FlexStrings `json:"deliver,omitempty"`
	DeliverOn   string      `json:"deliver_on,omitempty"`
	// DeliverHeaders are "Name: value" headers for the HTTP targets.
	DeliverHeaders FlexStrings `json:"deliver_headers,omitempty"`
	Timeout        string      `json:"timeout,omitempty"`
	// Recall is how many previous results each run is shown; nil means
	// DefaultBotRecall, 0 means none.
	Recall *int `json:"recall,omitempty"`
	IKnow  bool `json:"i_know,omitempty"`
	// Model is the model the bot runs on; empty means the session's.
	// Fallback lists the models tried when that one is refused.
	Model    string      `json:"model,omitempty"`
	Fallback FlexStrings `json:"fallback,omitempty"`
	// Ends and MaxRuns give the bot an end: a moment (see ParseEnd) and a
	// number of runs. Without them it runs until paused or deleted.
	Ends    string `json:"ends,omitempty"`
	MaxRuns int    `json:"max_runs,omitempty"`
}

// JobInput turns the spec into the input of the job that is the bot.
func (b BotSpec) JobInput() (ToolInput, error) {
	name := strings.TrimSpace(b.Name)
	if name == "" || strings.ContainsAny(name, " \t\n") {
		return ToolInput{}, fmt.Errorf("bot: a name without spaces is required (e.g. \"pr-digest\")")
	}
	if strings.TrimSpace(b.Instructions) == "" {
		return ToolInput{}, fmt.Errorf("bot: instructions are required: what the bot does on every run")
	}
	if err := RecurringSchedule(b.When); err != nil {
		return ToolInput{}, err
	}
	recall := DefaultBotRecall
	if b.Recall != nil {
		recall = *b.Recall
	}
	return ToolInput{
		Name:           name,
		Description:    strings.TrimSpace(b.Description),
		When:           b.When,
		Do:             BotAction(b.Instructions),
		Tools:          b.Tools,
		Skills:         NormalizeJobTools(b.Skills),
		Deliver:        b.Deliver,
		DeliverOn:      b.DeliverOn,
		Timeout:        b.Timeout,
		DeliverHeaders: b.DeliverHeaders,
		Recall:         recall,
		IKnow:          b.IKnow,
		Model:          b.Model,
		Fallback:       b.Fallback,
		Ends:           b.Ends,
		MaxRuns:        b.MaxRuns,
		// A bot outlives a bad run: one outage must not end it. It is
		// paused, and says so, when it fails FailureStreakLimit times in
		// a row.
		KeepGoing: true,
	}, nil
}

// BotAction is the action of a bot with these instructions.
func BotAction(instructions string) string { return "agent: " + strings.TrimSpace(instructions) }

// RecurringSchedule checks that when is a schedule a bot can live on: one
// that fires again and again.
func RecurringSchedule(when string) error {
	if strings.TrimSpace(when) == "" {
		return fmt.Errorf("bot: a schedule is required (e.g. \"every 30m\" or \"0 9 * * 1-5\")")
	}
	sched, err := ParseScheduleDSL(when)
	if err != nil {
		return fmt.Errorf("bot schedule: %w", err)
	}
	if !sched.IsRecurring() {
		return fmt.Errorf("bot schedule: %q fires once; a bot needs a recurring schedule (\"every 30m\", a cron expression). For a one-off use a scheduled job", when)
	}
	return nil
}

// IsBot reports whether the job is a bot.
func IsBot(j *Job) bool { return j != nil && j.Tags[BotTag] != "" }

// checkRecall validates a recall count.
func checkRecall(n int) (int, error) {
	if n < 0 || n > MaxRecall {
		return 0, fmt.Errorf("recall: must be between 0 and %d", MaxRecall)
	}
	return n, nil
}

// RecallNote is one previous result of a job, shown to its next run.
type RecallNote struct {
	At      time.Time `json:"at"`
	Outcome Outcome   `json:"outcome"`
	// Text is the output of a successful run or the error of a failed one.
	Text string `json:"text"`
}

// recallNotesLocked returns the job's last Recall action results, oldest
// first. Wait polls are not results. The caller holds j.mu.
func (j *Job) recallNotesLocked() []RecallNote {
	if j.Recall <= 0 {
		return nil
	}
	var notes []RecallNote
	for i := len(j.History) - 1; i >= 0 && len(notes) < j.Recall; i-- {
		h := j.History[i]
		if h.ConditionSatisfied || h.ConditionDetails != "" {
			continue
		}
		text := strings.TrimSpace(firstNonEmpty(h.Output, h.Error))
		if text == "" {
			continue
		}
		notes = append(notes, RecallNote{At: h.FinishedAt, Outcome: h.Outcome, Text: clipRunes(text, recallNoteRunes)})
	}
	for l, r := 0, len(notes)-1; l < r; l, r = l+1, r-1 {
		notes[l], notes[r] = notes[r], notes[l]
	}
	return notes
}

type jobRecallKey struct{}

func withJobRecall(ctx context.Context, notes []RecallNote) context.Context {
	if len(notes) == 0 {
		return ctx
	}
	return context.WithValue(ctx, jobRecallKey{}, notes)
}

// JobRecallFrom returns the previous results the job running under ctx
// remembers, oldest first; nil when it remembers none.
func JobRecallFrom(ctx context.Context) []RecallNote {
	notes, _ := ctx.Value(jobRecallKey{}).([]RecallNote)
	return notes
}
