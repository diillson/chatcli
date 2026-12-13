/*
 * ChatCLI - Scheduler: which model a scheduled run uses, and what it says
 * when a provider refuses it
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * A job may name its own model and the ones to try when that one is
 * refused, so a bot does not stop because the model the session happens
 * to be on ran out of credit. This file resolves that choice against the
 * providers this process has, moves a run to the next model when a
 * provider refuses it, and turns a provider's raw refusal into a line a
 * person can act on.
 */
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"

	"github.com/diillson/chatcli/cli/scheduler"
	"github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/utils"
	"go.uber.org/zap"
)

// runRoute is one model a scheduled run can use.
type runRoute struct {
	client   client.LLMClient
	provider string
	model    string
	// session marks the model the session (or the daemon) is on, whose
	// client is shared with it.
	session bool
}

func (r runRoute) label() string { return r.provider + " / " + r.model }

// jobRoutes returns the models the job running under ctx may run on, in
// the order to try them. A job that names no model runs on the session's.
// A named model this process cannot serve is skipped when another one is
// left, and is the error when none is: a job never runs on a model its
// owner did not choose.
func (b *schedulerBridge) jobRoutes(ctx context.Context) ([]runRoute, error) {
	sessionClient, provider, model := b.route()
	session := runRoute{client: sessionClient, provider: provider, model: model, session: true}
	choice := scheduler.JobModelFrom(ctx)
	if choice.IsZero() {
		if sessionClient == nil {
			return nil, errors.New("scheduler: LLM client not initialized")
		}
		return []runRoute{session}, nil
	}
	hints := append([]string{choice.Model}, choice.Fallback...)
	var routes []runRoute
	var skipped []string
	seen := map[string]bool{}
	for _, hint := range hints {
		r, why := b.resolveRoute(session, hint)
		if why != "" {
			skipped = append(skipped, why)
			continue
		}
		if key := strings.ToLower(r.label()); !seen[key] {
			seen[key] = true
			routes = append(routes, r)
		}
	}
	if len(routes) == 0 {
		return nil, fmt.Errorf("scheduler: none of the job's models can run here: %s", strings.Join(skipped, "; "))
	}
	if len(skipped) > 0 && b.cli.logger != nil {
		b.cli.logger.Warn("scheduler: some of the job's models cannot run here", zap.Strings("skipped", skipped))
	}
	return routes, nil
}

// resolveRoute turns one model hint into a route, or says why it cannot.
// An empty hint is the session's model.
func (b *schedulerBridge) resolveRoute(session runRoute, hint string) (runRoute, string) {
	hint = strings.TrimSpace(hint)
	if hint == "" || client.IsInheritHint(hint) {
		if session.client == nil {
			return runRoute{}, "the session has no model"
		}
		return session, ""
	}
	if b.cli.manager == nil {
		return runRoute{}, fmt.Sprintf("%q: no provider is configured in this process", hint)
	}
	res := client.ResolveModelRouting(client.ResolveModelRoutingInput{
		Router:       b.cli.manager,
		UserProvider: session.provider,
		UserModel:    session.model,
		UserClient:   session.client,
		Hint:         hint,
		Logger:       b.cli.logger,
	})
	switch {
	case res.Changed && res.Client != nil:
		return runRoute{client: res.Client, provider: res.Provider, model: res.Model}, ""
	case strings.HasPrefix(res.Note, "fallback-"):
		// The resolver's own fallback is the session's model: right for a
		// skill hint, wrong for a job, whose owner chose this model.
		return runRoute{}, fmt.Sprintf("%q: %s", hint, routeFailure(res.Note))
	case session.client == nil:
		return runRoute{}, fmt.Sprintf("%q: the session has no model", hint)
	}
	return session, "" // the hint is the model the session is already on
}

func routeFailure(note string) string {
	if note == "fallback-unavailable" {
		return "its provider is not configured here"
	}
	return "its client could not be built"
}

// ModelDrift implements scheduler.ModelDriftReporter: inside the daemon,
// it names the model the interactive session switched to when it could
// not be adopted, so the daemon is still on the one before.
func (b *schedulerBridge) ModelDrift() (provider, model, why string) {
	if b.cli == nil || !b.cli.schedulerDaemon {
		return "", "", ""
	}
	_, onProvider, onModel := b.route()
	want, ok := readRuntimeModelState()
	if !ok || (strings.EqualFold(want.Provider, onProvider) && want.Model == onModel) {
		return "", "", ""
	}
	why = scheduler.ModelDriftBuildFailed
	if b.cli.manager != nil && !client.ContainsProvider(b.cli.manager.GetAvailableProviders(), want.Provider) {
		why = scheduler.ModelDriftProviderMissing
	}
	return want.Provider, want.Model, why
}

// providerRefusal is a run that a provider turned down before or while
// the model worked: the task is not what failed.
type providerRefusal struct {
	route  runRoute
	status int
	reason string
	detail string
	cause  error
}

// summary is the refusal without the provider and the model, which the
// step that records it already names.
func (e *providerRefusal) summary() string {
	if e.detail == "" {
		return e.reason
	}
	return e.reason + ": " + e.detail
}

func (e *providerRefusal) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "provider %s (model %s) refused the run: %s", e.route.provider, e.route.model, e.reason)
	if e.status > 0 {
		fmt.Fprintf(&b, " (HTTP %d)", e.status)
	}
	if e.detail != "" {
		b.WriteString(": " + e.detail)
	}
	return b.String()
}

func (e *providerRefusal) Unwrap() error { return e.cause }

var apiErrorStatusRe = regexp.MustCompile(`API error: status (\d{3}) - `)

// asProviderRefusal reports whether err is a provider turning the run
// down, and describes it. A cancelled or timed out run is not one.
func asProviderRefusal(ctx context.Context, err error, route runRoute) (*providerRefusal, bool) {
	if err == nil || ctx.Err() != nil {
		return nil, false
	}
	status, body := 0, ""
	var apiErr *utils.APIError
	switch {
	case errors.As(err, &apiErr):
		status, body = apiErr.StatusCode, apiErr.Message
	default:
		if m := apiErrorStatusRe.FindStringSubmatchIndex(err.Error()); m != nil {
			status, _ = strconv.Atoi(err.Error()[m[2]:m[3]])
			body = err.Error()[m[1]:]
		}
	}
	if status == 0 {
		var ne net.Error
		if !errors.As(err, &ne) {
			return nil, false
		}
		return &providerRefusal{route: route, reason: "the provider could not be reached", detail: clipRunes(err.Error(), providerDetailRunes), cause: err}, true
	}
	detail := providerMessage(body)
	return &providerRefusal{route: route, status: status, reason: refusalReason(status, detail), detail: detail, cause: err}, true
}

// providerDetailRunes bounds what is kept of a provider's own message.
const providerDetailRunes = 240

func refusalReason(status int, detail string) string {
	lower := strings.ToLower(detail)
	billing := status == 402
	for _, word := range []string{"credit", "billing", "insufficient_quota", "insufficient balance", "payment"} {
		billing = billing || strings.Contains(lower, word)
	}
	switch {
	case billing:
		return "out of credit"
	case status == 401 || status == 403:
		return "credentials refused"
	case status == 404:
		return "model not found"
	case status == 429:
		return "rate limited"
	case status >= 500:
		return "provider error"
	}
	return "request refused"
}

// providerMessage keeps the sentence of a provider's error body and drops
// the rest: the body is JSON that carries account identifiers and
// repeats itself, and it is stored with the job and may be sent to a chat.
func providerMessage(body string) string {
	body = strings.TrimSpace(body)
	var doc map[string]json.RawMessage
	if json.Unmarshal([]byte(body), &doc) == nil {
		for _, key := range []string{"error", "message", "detail"} {
			raw, ok := doc[key]
			if !ok {
				continue
			}
			var text string
			if json.Unmarshal(raw, &text) == nil && strings.TrimSpace(text) != "" {
				return clipRunes(strings.TrimSpace(text), providerDetailRunes)
			}
			var inner struct {
				Message string `json:"message"`
			}
			if json.Unmarshal(raw, &inner) == nil && strings.TrimSpace(inner.Message) != "" {
				return clipRunes(strings.TrimSpace(inner.Message), providerDetailRunes)
			}
		}
		return "" // JSON with no sentence in it: the status says enough
	}
	return clipRunes(body, providerDetailRunes)
}

func clipRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// overRoutes runs attempt on each route in order and stops at the first
// one a provider does not refuse. The error of a run every provider
// refused names each of them, so the fix is visible without the logs.
func (b *schedulerBridge) overRoutes(ctx context.Context, routes []runRoute, attempt func(runRoute) error) error {
	var refused []string
	for i, r := range routes {
		err := attempt(r)
		if err == nil {
			return nil
		}
		refusal, ok := asProviderRefusal(ctx, err, r)
		if !ok {
			return err
		}
		refused = append(refused, refusal.Error())
		scheduler.TrailFrom(ctx).ModelRefused(r.provider, r.model, refusal.summary())
		if i == len(routes)-1 {
			break
		}
		if b.cli.logger != nil {
			b.cli.logger.Warn("scheduler: provider refused the run; trying the next model of the job",
				zap.String("refused", r.label()), zap.String("next", routes[i+1].label()), zap.Int("status", refusal.status))
		}
	}
	hint := "give the job a model that can run (--model, --fallback) or fix the provider"
	return fmt.Errorf("scheduler: %s. To fix: %s", strings.Join(refused, "; then "), hint)
}

// approvalLedger remembers the tool calls a scheduled run was refused
// because they needed an approval nobody could give.
type approvalLedger struct {
	calls []string
	seen  map[string]bool
}

func (l *approvalLedger) add(toolName, args string) {
	call := strings.TrimSpace(toolName + " " + clipRunes(strings.Join(strings.Fields(args), " "), 100))
	if l.seen == nil {
		l.seen = map[string]bool{}
	}
	if l.seen[call] || len(l.calls) >= 3 {
		return
	}
	l.seen[call] = true
	l.calls = append(l.calls, call)
}

// needsApprovalError is the failure of a run the policy refused calls of.
func needsApprovalError(calls []string) error {
	return fmt.Errorf("scheduler: %w. Refused: %s. To fix: pre-authorize the job (/bot edit <name> --i-know, "+
		"/jobs edit <id> --i-know, or i_know:true) or allow the call with /config security allow",
		scheduler.ErrNeedsApproval, strings.Join(calls, " | "))
}
