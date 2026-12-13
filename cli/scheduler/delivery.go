/*
 * ChatCLI - Scheduler: delivering a job's result to a chat
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * A job can send what it produced to a chat: the Telegram, Slack, Discord,
 * WhatsApp or webhook conversations the gateway is configured for. The
 * scheduler decides whether a result is worth sending and renders the
 * message; the host process sends it (see Deliverer), because the
 * platform credentials are its own.
 *
 * Delivery never changes how a job ends. A message that cannot be sent is
 * recorded on the execution and logged, and the job stays what its action
 * made it.
 */
package scheduler

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"go.uber.org/zap"
)

// When a job delivers its result.
const (
	// DeliverAlways sends every result, good or bad.
	DeliverAlways = "always"
	// DeliverOnSuccess sends only what a successful run produced.
	DeliverOnSuccess = "success"
	// DeliverOnFailure sends only failures.
	DeliverOnFailure = "failure"
	// DeliverOnChange sends a successful result only when it differs from
	// the successful result before it: a monitor that reports changes.
	DeliverOnChange = "change"
)

// SilentMarker is what an agent run answers when it has nothing worth
// sending. A result that is exactly this marker is never delivered, in
// any mode: the run decided to stay quiet.
const SilentMarker = "[SILENT]"

// deliveryMaxRunes bounds a delivered message. Chat platforms refuse or
// split longer ones; the whole output stays in the job's history.
const deliveryMaxRunes = 3500

// Delivery says where a job sends its result and when.
type Delivery struct {
	// Targets are "platform" (its home channel), "platform:chat_id", or
	// the address of a sink: "file:~/out.jsonl", "https://…",
	// "sqlite:~/bots.db", "redis://…" (see delivery_sink.go).
	Targets []string `json:"targets"`
	// Headers are "Name: value" headers sent with the result to every
	// HTTP target.
	Headers []string `json:"headers,omitempty"`
	// On is one of the Deliver* modes; empty means DeliverAlways.
	On string `json:"on,omitempty"`
}

// Deliverer is an optional CLIBridge capability: a bridge that can send a
// message to a chat platform implements it.
type Deliverer interface {
	// DeliverMessage sends text to target ("platform" or
	// "platform:chat_id").
	DeliverMessage(ctx context.Context, target, text string) error
}

// AsDeliverer finds the Deliverer capability on b or on a bridge it wraps.
func AsDeliverer(b CLIBridge) (Deliverer, bool) {
	for _, link := range bridgeChain(b) {
		if d, ok := link.(Deliverer); ok {
			return d, true
		}
	}
	return nil, false
}

// NormalizeDelivery cleans a delivery request: targets trimmed, lowercased
// on the platform part and deduplicated, the mode checked. A request with
// no target is no delivery at all (nil, nil).
func NormalizeDelivery(targets []string, on string) (*Delivery, error) {
	return NormalizeDeliveryWithHeaders(targets, nil, on)
}

// NormalizeDeliveryWithHeaders is NormalizeDelivery for a delivery that
// also sends headers to its HTTP targets.
func NormalizeDeliveryWithHeaders(targets, headers []string, on string) (*Delivery, error) {
	seen := make(map[string]bool, len(targets))
	var clean []string
	for _, raw := range targets {
		// The address of a sink is one target, kept as written: a URL or
		// a path may hold a comma and is case-sensitive.
		if sink, ok := sinkOf(raw); ok {
			t := strings.TrimSpace(raw)
			if strings.Contains(t, ":"+redactedPassword+"@") {
				return nil, fmt.Errorf("deliver: the password of %s is hidden: write it again, or as ${%sNAME}", t, DeliveryEnvPrefix)
			}
			if err := checkDeliveryVars(t); err != nil {
				return nil, err
			}
			t, err := sink.Check(t)
			if err != nil {
				return nil, fmt.Errorf("deliver: %w", err)
			}
			if !seen[t] {
				seen[t] = true
				clean = append(clean, t)
			}
			continue
		}
		// "telegram, slack:C1" in one value is two targets.
		for _, part := range strings.Split(raw, ",") {
			t := strings.TrimSpace(part)
			if t == "" {
				continue
			}
			platform, chat, hasChat := strings.Cut(t, ":")
			platform = strings.ToLower(strings.TrimSpace(platform))
			if platform == "" || (hasChat && strings.TrimSpace(chat) == "") {
				return nil, fmt.Errorf("deliver: %q is not a target (use \"platform\" or \"platform:chat_id\")", t)
			}
			t = platform
			if hasChat {
				t += ":" + strings.TrimSpace(chat)
			}
			if !seen[t] {
				seen[t] = true
				clean = append(clean, t)
			}
		}
	}
	mode := strings.ToLower(strings.TrimSpace(on))
	switch mode {
	case "", DeliverAlways:
		mode = ""
	case DeliverOnSuccess, DeliverOnFailure, DeliverOnChange:
	case "ok", "succeeded":
		mode = DeliverOnSuccess
	case "error", "fail", "failed":
		mode = DeliverOnFailure
	case "changed", "changes", "diff":
		mode = DeliverOnChange
	default:
		return nil, fmt.Errorf("deliver_on: %q is not one of always, success, failure, change", on)
	}
	sendHeaders, err := normalizeDeliveryHeaders(headers)
	if err != nil {
		return nil, err
	}
	if len(clean) == 0 {
		if mode != "" {
			return nil, fmt.Errorf("deliver_on needs a deliver target")
		}
		if len(sendHeaders) > 0 {
			return nil, fmt.Errorf("deliver_headers needs an http(s) deliver target")
		}
		return nil, nil
	}
	return &Delivery{Targets: clean, Headers: sendHeaders, On: mode}, nil
}

// shouldDeliver decides whether result r is sent. baseline is the digest
// of the last successful output ("" when the job has not succeeded yet).
func (d *Delivery) shouldDeliver(r ExecutionResult, baseline string) bool {
	if d == nil || len(d.Targets) == 0 {
		return false
	}
	ok := r.Outcome == OutcomeSuccess
	if ok && strings.TrimSpace(r.Output) == SilentMarker {
		return false
	}
	switch d.On {
	case DeliverOnSuccess:
		return ok
	case DeliverOnFailure:
		return !ok
	case DeliverOnChange:
		// A failure is always a change worth hearing about. The first
		// success has nothing to differ from: it is the baseline.
		if !ok {
			return true
		}
		return baseline != "" && outputDigest(r.Output) != baseline
	}
	return true
}

// outputDigest identifies an output for the "change" mode. The digest, not
// the output, is kept on the job: it survives however many wait polls roll
// the history ring between two runs.
func outputDigest(output string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(output)))
	return hex.EncodeToString(sum[:])
}

// deliveryText renders the message for result r of the job named name.
func deliveryText(name string, r ExecutionResult) string {
	var b strings.Builder
	if r.Outcome == OutcomeSuccess {
		fmt.Fprintf(&b, "[%s]\n", name)
		b.WriteString(strings.TrimSpace(r.Output))
	} else {
		fmt.Fprintf(&b, "[%s] %s\n", name, r.Outcome)
		b.WriteString(strings.TrimSpace(firstNonEmpty(r.Error, r.Output)))
	}
	return clipRunes(strings.TrimSpace(b.String()), deliveryMaxRunes)
}

// clipRunes cuts s to at most n runes, marking the cut.
func clipRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	runes := []rune(s)
	return string(runes[:n-1]) + "…"
}

// deliveryTimeout bounds the sending of one result to all its targets.
const deliveryTimeout = 45 * time.Second

// deliverResult sends result r of job j to the job's targets when it asks
// for it, and returns the note to record on the execution ("" when
// nothing was due). A successful result becomes the new baseline of the
// "change" mode. It performs network I/O: the caller must not hold j's
// lock.
func (s *Scheduler) deliverResult(ctx context.Context, j *Job, r ExecutionResult) string {
	j.lock()
	var d *Delivery
	if j.Delivery != nil {
		d = j.Delivery.clone()
	}
	name, baseline := j.Name, j.DeliveryDigest
	// A run that chose to stay quiet reported nothing: it neither sends
	// nor moves the baseline the next result is compared with.
	if d != nil && r.Outcome == OutcomeSuccess && strings.TrimSpace(r.Output) != SilentMarker {
		j.DeliveryDigest = outputDigest(r.Output)
	}
	j.unlock()
	if !d.shouldDeliver(r, baseline) {
		return ""
	}
	sender, _ := AsDeliverer(s.bridge)
	sendCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), deliveryTimeout)
	defer cancel()
	text := deliveryText(name, r)
	record := deliveryRecord(j.ID, name, r)
	var sent, failed []string
	for _, target := range d.Targets {
		shown := RedactTarget(target)
		var err error
		switch sink, isSink := sinkOf(target); {
		case isSink:
			err = sendToSink(sendCtx, sink, target, d.Headers, record)
		case sender == nil:
			s.logger.Warn("scheduler: a job asks to deliver its result, but this process cannot send to a chat",
				zap.String("job", name))
			err = errors.New("this process cannot send to a chat")
		default:
			err = sender.DeliverMessage(sendCtx, target, text)
		}
		if err != nil {
			failed = append(failed, shown+" ("+err.Error()+")")
			s.metrics.Deliveries.WithLabelValues("failed").Inc()
			s.trail.delivery(j.ID, name, r, shown, TrailNotSent, err.Error())
			continue
		}
		s.trail.delivery(j.ID, name, r, shown, TrailSent, "")
		sent = append(sent, shown)
		s.metrics.Deliveries.WithLabelValues("sent").Inc()
	}
	var note []string
	if len(sent) > 0 {
		note = append(note, "sent to "+strings.Join(sent, ", "))
	}
	if len(failed) > 0 {
		note = append(note, "not sent to "+strings.Join(failed, ", "))
		s.logger.Warn("scheduler: could not deliver a job's result",
			zap.String("job", name), zap.Strings("targets", failed))
		s.emit(NewEvent(EventJobDeliveryFailed).WithJob(j).WithMessage(strings.Join(failed, "; ")))
	}
	return strings.Join(note, "; ")
}

// clone copies the delivery so a caller can use it without the job's lock.
func (d *Delivery) clone() *Delivery {
	if d == nil {
		return nil
	}
	return &Delivery{Targets: append([]string(nil), d.Targets...), Headers: append([]string(nil), d.Headers...), On: d.On}
}
