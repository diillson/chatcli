/*
 * ChatCLI - Scheduler: delivering a result to something that is not a chat
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * A delivery target used to be a chat: "telegram", "slack:C123". A sink is
 * any other place a result can go — a file, an HTTP API, a database. A
 * target that starts with the scheme of a registered sink ("file:",
 * "https://", "sqlite:", "redis://") goes to that sink; everything else is
 * a chat, as before.
 *
 * A sink receives the result as a record, not as a chat message, so each
 * one stores it in its own shape: a row, a document, a line.
 *
 * Secrets stay out of the job: "${CHATCLI_DELIVER_NAME}" in a target or
 * in a header is replaced, when the result is sent, by that variable of
 * the process that runs the job. Only variables with that prefix are
 * read, so a job cannot be made to send out any other variable of the
 * environment.
 */
package scheduler

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// DeliveryRecord is one result as a sink receives it.
type DeliveryRecord struct {
	Job         string    `json:"job"`
	JobID       JobID     `json:"job_id"`
	Run         string    `json:"run"`
	Cycle       int       `json:"cycle,omitempty"`
	Attempt     int       `json:"attempt,omitempty"`
	Outcome     Outcome   `json:"outcome"`
	StartedAt   time.Time `json:"started_at"`
	FinishedAt  time.Time `json:"finished_at"`
	DurationMS  int64     `json:"duration_ms"`
	Model       string    `json:"model,omitempty"`
	Result      string    `json:"result,omitempty"`
	Error       string    `json:"error,omitempty"`
	DeliveredAt time.Time `json:"delivered_at"`
	// Text is the result as a chat would receive it: what an incoming
	// webhook of a chat tool reads.
	Text string `json:"text"`
}

// Sink delivers results to one kind of place.
type Sink interface {
	// Schemes are the target prefixes this sink owns, without the colon.
	Schemes() []string
	// Check validates a target when a job is created or edited and
	// returns it in its canonical form.
	Check(target string) (string, error)
	// Deliver sends one record. target and headers arrive with their
	// variables already replaced.
	Deliver(ctx context.Context, target string, headers []string, rec DeliveryRecord) error
}

var (
	sinkMu sync.RWMutex
	sinks  = map[string]Sink{}
)

// RegisterSink makes a sink available to every scheduler of the process.
// A later registration of the same scheme replaces the earlier one.
func RegisterSink(s Sink) {
	sinkMu.Lock()
	defer sinkMu.Unlock()
	for _, scheme := range s.Schemes() {
		sinks[strings.ToLower(scheme)] = s
	}
}

// SinkSchemes lists the registered schemes, sorted.
func SinkSchemes() []string {
	sinkMu.RLock()
	defer sinkMu.RUnlock()
	out := make([]string, 0, len(sinks))
	for scheme := range sinks {
		out = append(out, scheme)
	}
	sort.Strings(out)
	return out
}

// sinkOf returns the sink that owns target, when one does.
func sinkOf(target string) (Sink, bool) {
	scheme, _, found := strings.Cut(strings.TrimSpace(target), ":")
	if !found {
		return nil, false
	}
	sinkMu.RLock()
	defer sinkMu.RUnlock()
	s, ok := sinks[strings.ToLower(scheme)]
	return s, ok
}

// IsSinkTarget reports whether target goes to a sink and not to a chat.
func IsSinkTarget(target string) bool {
	_, ok := sinkOf(target)
	return ok
}

// DeliveryEnvPrefix is the prefix of the only variables a target or a
// header may refer to.
const DeliveryEnvPrefix = "CHATCLI_DELIVER_"

var deliveryVar = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// checkDeliveryVars refuses a reference to a variable a job may not read.
func checkDeliveryVars(s string) error {
	for _, m := range deliveryVar.FindAllStringSubmatch(s, -1) {
		if !strings.HasPrefix(m[1], DeliveryEnvPrefix) {
			return fmt.Errorf("deliver: ${%s} cannot be used: only variables named %s* are read", m[1], DeliveryEnvPrefix)
		}
	}
	return nil
}

// expandDeliveryVars replaces the variables of s. A variable that is not
// set is an error that names it: sending a result with a hole in its
// address or its credentials helps nobody.
func expandDeliveryVars(s string) (string, error) {
	if err := checkDeliveryVars(s); err != nil {
		return "", err
	}
	var missing string
	out := deliveryVar.ReplaceAllStringFunc(s, func(ref string) string {
		name := ref[2 : len(ref)-1]
		v, ok := os.LookupEnv(name)
		if !ok || v == "" {
			missing = name
		}
		return v
	})
	if missing != "" {
		return "", fmt.Errorf("the variable %s is not set in the process that runs the job", missing)
	}
	return out, nil
}

// FillDeliveryVars replaces every variable reference of s with fill. A
// sink uses it to check the shape of an address whose secrets are not
// known yet.
func FillDeliveryVars(s, fill string) string {
	return deliveryVar.ReplaceAllString(s, fill)
}

// RedactTarget is a target fit to show: the password of a URL is hidden.
// A reference to a variable is shown as written, since it holds no secret.
func RedactTarget(target string) string {
	if !strings.Contains(target, "@") || !strings.Contains(target, "://") {
		return target
	}
	u, err := url.Parse(target)
	if err != nil || u.User == nil {
		return target
	}
	pass, has := u.User.Password()
	if !has || deliveryVar.MatchString(pass) {
		return target
	}
	return strings.Replace(target, ":"+pass+"@", ":"+redactedPassword+"@", 1)
}

// redactedPassword stands where a password was. A target that comes back
// with it (a view read and sent again as an edit) is refused: saving it
// would put the mask in place of the password.
const redactedPassword = "***"

// RedactTargets is RedactTarget over a list.
func RedactTargets(targets []string) []string {
	out := make([]string, len(targets))
	for i, t := range targets {
		out[i] = RedactTarget(t)
	}
	return out
}

var headerName = regexp.MustCompile(`^[A-Za-z0-9!#$%&'*+.^_|~-]+$`)

// normalizeDeliveryHeaders checks "Name: value" headers. "none" alone
// removes them.
func normalizeDeliveryHeaders(headers []string) ([]string, error) {
	if clearsList(headers) {
		return nil, nil
	}
	var out []string
	for _, h := range headers {
		h = strings.TrimSpace(h)
		if h == "" {
			continue
		}
		name, value, ok := strings.Cut(h, ":")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !ok || !headerName.MatchString(name) || value == "" || strings.ContainsAny(value, "\r\n") {
			return nil, fmt.Errorf("deliver_headers: %q is not a header (use \"Name: value\")", clipRunes(h, 60))
		}
		if err := checkDeliveryVars(value); err != nil {
			return nil, err
		}
		out = append(out, name+": "+value)
	}
	return out, nil
}

// HeaderNames lists the names of "Name: value" headers: what is safe to
// show of them.
func HeaderNames(headers []string) []string {
	out := make([]string, 0, len(headers))
	for _, h := range headers {
		name, _, _ := strings.Cut(h, ":")
		out = append(out, strings.TrimSpace(name))
	}
	return out
}

// deliveryRecord builds what a sink receives for result r of job j.
func deliveryRecord(id JobID, name string, r ExecutionResult) DeliveryRecord {
	return DeliveryRecord{
		Job: name, JobID: id, Run: runID(r.StartedAt), Cycle: r.CycleNum, Attempt: r.AttemptNum,
		Outcome: r.Outcome, StartedAt: r.StartedAt, FinishedAt: r.FinishedAt, DurationMS: r.Duration.Milliseconds(),
		// The model as "PROVIDER:model": the form --model takes.
		Model: strings.Replace(r.Model, " / ", ":", 1), Result: strings.TrimSpace(r.Output), Error: r.Error,
		DeliveredAt: time.Now(), Text: deliveryText(name, r),
	}
}

// sendToSink delivers rec to one sink target.
func sendToSink(ctx context.Context, sink Sink, target string, headers []string, rec DeliveryRecord) error {
	expanded, err := expandDeliveryVars(target)
	if err != nil {
		return err
	}
	sent := make([]string, 0, len(headers))
	for _, h := range headers {
		v, err := expandDeliveryVars(h)
		if err != nil {
			return err
		}
		sent = append(sent, v)
	}
	return sink.Deliver(ctx, expanded, sent, rec)
}
