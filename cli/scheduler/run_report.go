/*
 * ChatCLI - Scheduler: the model of a job and what a run reports back
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * Two things ride the context of a job's action, like its tools do, so no
 * method of the bridge interface changes:
 *
 *   - the model the job asks for (and the ones to try when that one is
 *     refused), so a job does not depend on whatever model the session
 *     happens to be on;
 *   - a report the run fills in: the model it ran on, and everything it
 *     did besides its answer. The answer alone is the job's result: it is
 *     what is delivered, compared for a change and remembered by the next
 *     run. The rest is kept beside it for the logs.
 */
package scheduler

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
)

// Payload keys carrying the model of an agent run or a prompt.
const (
	// PayloadModel is the model the action runs on: a model name
	// ("claude-sonnet-5-5") or a provider-qualified one
	// ("CLAUDEAI:claude-sonnet-5-5"). Absent means the session's model.
	PayloadModel = "model"
	// PayloadFallback lists the models tried, in order, when the one
	// before was refused by its provider.
	PayloadFallback = "fallback"
)

// MaxFallbackModels bounds PayloadFallback: every entry is a whole run.
const MaxFallbackModels = 3

// JobModel is the model choice of a job.
type JobModel struct {
	Model    string
	Fallback []string
}

// IsZero reports whether the job leaves the model to the session.
func (m JobModel) IsZero() bool { return m.Model == "" && len(m.Fallback) == 0 }

// ModelOf reads the model choice from an action payload.
func ModelOf(a Action) JobModel {
	model, _ := a.Payload[PayloadModel].(string)
	return JobModel{Model: strings.TrimSpace(model), Fallback: a.PayloadStringSlice(PayloadFallback)}
}

// usesModel reports whether an action of this type calls a model.
func usesModel(t ActionType) bool { return runsAgent(t) || t == ActionLLMPrompt }

// clearsModel reports whether a model value means "the session's model".
func clearsModel(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "none", "off", "-", "inherit", "default":
		return true
	}
	return false
}

// setJobModel stores (or removes) the model choice on an action payload.
// model and fallback are nil when unchanged.
func setJobModel(act *Action, model *string, fallback *[]string) error {
	if model == nil && fallback == nil {
		return nil
	}
	set := func(key string, value any, remove bool) error {
		if remove {
			delete(act.Payload, key)
			return nil
		}
		if !usesModel(act.Type) {
			return errors.New("model: only a job that runs an agent or a prompt takes a model (do: \"agent: …\", \"/run …\", \"/coder …\" or \"llm: …\")")
		}
		if act.Payload == nil {
			act.Payload = make(map[string]any)
		}
		act.Payload[key] = value
		return nil
	}
	if model != nil {
		name := strings.TrimSpace(*model)
		if strings.ContainsAny(name, " \t\n") || strings.HasSuffix(name, ":") {
			return fmt.Errorf("model: %q is not a model name (a provider needs its model: \"PROVIDER:model\")", name)
		}
		if err := set(PayloadModel, name, clearsModel(name)); err != nil {
			return err
		}
	}
	if fallback != nil {
		names := NormalizeJobTools(*fallback)
		if len(names) > MaxFallbackModels {
			return fmt.Errorf("fallback: at most %d models", MaxFallbackModels)
		}
		for _, n := range names {
			if strings.ContainsAny(n, " \t\n") {
				return fmt.Errorf("fallback: %q is not a model name", n)
			}
		}
		if err := set(PayloadFallback, names, clearsList(names)); err != nil {
			return err
		}
	}
	return nil
}

type jobModelKey struct{}

// WithJobModel attaches the model choice of a job to its action's context.
func WithJobModel(ctx context.Context, m JobModel) context.Context {
	if m.IsZero() {
		return ctx
	}
	m.Fallback = append([]string(nil), m.Fallback...)
	return context.WithValue(ctx, jobModelKey{}, m)
}

// JobModelFrom returns the model choice of the job running under ctx; the
// zero value when the job leaves it to the session.
func JobModelFrom(ctx context.Context) JobModel {
	m, _ := ctx.Value(jobModelKey{}).(JobModel)
	return m
}

// RunReport is what the action of a job tells the scheduler about its run
// besides the result it returns. The bridge fills it; the dispatcher
// stores it with the execution. All methods are safe on a nil report, so a
// bridge called outside a job needs no check.
type RunReport struct {
	mu         sync.Mutex
	model      string
	transcript string
}

// SetModel records the model the run ended on ("PROVIDER / model").
func (r *RunReport) SetModel(provider, model string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.model = strings.TrimSpace(provider + " / " + model)
	r.mu.Unlock()
}

// SetTranscript records everything the run printed: the tool calls with
// their output, then the answer.
func (r *RunReport) SetTranscript(text string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.transcript = text
	r.mu.Unlock()
}

// Snapshot returns what the run reported so far.
func (r *RunReport) Snapshot() (model, transcript string) {
	if r == nil {
		return "", ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.model, r.transcript
}

type runReportKey struct{}

func withRunReport(ctx context.Context) (context.Context, *RunReport) {
	r := &RunReport{}
	return context.WithValue(ctx, runReportKey{}, r), r
}

// NewRunReportContext attaches a fresh report to ctx, as the dispatcher
// does for a job's action. For callers that run an action outside a job
// and still want what it reports.
func NewRunReportContext(ctx context.Context) (context.Context, *RunReport) {
	return withRunReport(ctx)
}

// RunReportFrom returns the report of the job run under ctx, nil when ctx
// is not a job's.
func RunReportFrom(ctx context.Context) *RunReport {
	r, _ := ctx.Value(runReportKey{}).(*RunReport)
	return r
}

// ErrNeedsApproval marks a run that stopped being trustworthy because a
// tool call needed an approval nobody could give: a scheduled run has no
// human to ask. It is a failed run, not a successful one whose answer
// happens to mention the refusal, and retrying it cannot help.
var ErrNeedsApproval = errors.New("a tool call needed approval and a scheduled run has nobody to ask")
