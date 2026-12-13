/*
 * ChatCLI - Scheduler: delivering a result to a sink
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package scheduler

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
)

// memSink stands for a database: it keeps what it is sent.
type memSink struct {
	mu      sync.Mutex
	targets []string
	headers [][]string
	records []DeliveryRecord
}

func (*memSink) Schemes() []string { return []string{"mem", "memfail"} }
func (*memSink) Check(target string) (string, error) {
	if strings.HasSuffix(target, ":") {
		return "", errors.New("mem needs a name")
	}
	return target, nil
}
func (m *memSink) Deliver(_ context.Context, target string, headers []string, rec DeliveryRecord) error {
	if strings.HasPrefix(target, "memfail:") {
		return errors.New("the store is down")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.targets = append(m.targets, target)
	m.headers = append(m.headers, headers)
	m.records = append(m.records, rec)
	return nil
}

func (m *memSink) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.records)
}

// A result goes to a sink and to a chat side by side; the sink gets a
// record, with its secrets filled in at the last moment, and what is
// shown of the delivery never carries them.
func TestResultIsDeliveredToASinkAndAChat(t *testing.T) {
	sink := &memSink{}
	RegisterSink(sink)
	t.Setenv("CHATCLI_DELIVER_DB_PASS", "hunter2")
	t.Setenv("CHATCLI_DELIVER_TOKEN", "tok-123")
	bridge := &chatBridge{CLIBridge: NewNoopBridge()}
	act := &scriptedAct{script: []ActionResult{{Output: "3 open PRs"}}}
	s := newDeliveryScheduler(t, bridge, act)
	out, err := NewToolAdapter(s).ScheduleJob(context.Background(), tester, `{"name":"digest","when":"+10ms","do":"agent: go",
		"deliver":["mem://app:${CHATCLI_DELIVER_DB_PASS}@db/results, with a comma","telegram","memfail:x"],
		"deliver_headers":"Authorization: Bearer ${CHATCLI_DELIVER_TOKEN}"}`)
	if err != nil || !decodeOut(t, out).OK {
		t.Fatalf("schedule: %s, %v", out, err)
	}
	id := decodeOut(t, out).JobID
	j := waitForStatus(t, s, id, StatusCompleted)
	if sink.count() != 1 || len(bridge.messages()) != 1 {
		t.Fatalf("one record to the sink and one message to the chat, got %d and %d", sink.count(), len(bridge.messages()))
	}
	rec := sink.records[0]
	if rec.Job != "digest" || rec.JobID != id || rec.Result != "3 open PRs" || rec.Outcome != OutcomeSuccess || rec.Run == "" || !strings.Contains(rec.Text, "[digest]") {
		t.Errorf("the record: %+v", rec)
	}
	if sink.targets[0] != "mem://app:hunter2@db/results, with a comma" || sink.headers[0][0] != "Authorization: Bearer tok-123" {
		t.Errorf("the sink is handed its secrets: %q %q", sink.targets[0], sink.headers[0])
	}
	// The job keeps the reference, never the value.
	if got := strings.Join(j.Delivery.Targets, " | "); strings.Contains(got, "hunter2") || !strings.Contains(got, "${CHATCLI_DELIVER_DB_PASS}") {
		t.Errorf("the job stores the reference: %s", got)
	}
	note := j.LastResult.Delivery
	if !strings.Contains(note, "sent to mem://") || !strings.Contains(note, "telegram") || !strings.Contains(note, "not sent to memfail:x (the store is down)") || strings.Contains(note, "hunter2") {
		t.Errorf("the note says what went where, without a secret: %s", note)
	}
	steps, _, _ := s.Trail().Read(id)
	var deliveries []string
	for _, e := range steps {
		if e.Kind == TrailDelivery {
			deliveries = append(deliveries, e.Status)
		}
	}
	if strings.Join(deliveries, " ") != "sent sent failed" {
		t.Errorf("each target leaves its step in the trail: %v", deliveries)
	}

}

func TestDeliveryTargetsAndHeadersAreChecked(t *testing.T) {
	RegisterSink(&memSink{})
	d, err := NormalizeDeliveryWithHeaders([]string{" mem://A/B ", "mem://A/B", "Telegram, slack:C1"}, []string{"X-Api-Key: ${CHATCLI_DELIVER_KEY}", ""}, "change")
	if err != nil || strings.Join(d.Targets, " | ") != "mem://A/B | telegram | slack:C1" || len(d.Headers) != 1 || d.On != DeliverOnChange {
		t.Fatalf("a sink address is kept as written, once: %+v, %v", d, err)
	}
	if c := d.clone(); len(c.Headers) != 1 || &c.Headers[0] == &d.Headers[0] {
		t.Error("a copy of the delivery has its own headers")
	}
	for name, call := range map[string]func() error{
		"a sink that refuses the address": func() error { _, err := NormalizeDelivery([]string{"mem:"}, ""); return err },
		"a variable outside the prefix":   func() error { _, err := NormalizeDelivery([]string{"mem://x/${HOME}"}, ""); return err },
		"a header with no value": func() error {
			_, err := NormalizeDeliveryWithHeaders([]string{"mem://x"}, []string{"Authorization"}, "")
			return err
		},
		"a header that reads the environment": func() error {
			_, err := NormalizeDeliveryWithHeaders([]string{"mem://x"}, []string{"X: ${ANTHROPIC_API_KEY}"}, "")
			return err
		},
		"a header with a line break": func() error {
			_, err := NormalizeDeliveryWithHeaders([]string{"mem://x"}, []string{"X: a\r\nY: b"}, "")
			return err
		},
		"headers with no target": func() error { _, err := NormalizeDeliveryWithHeaders(nil, []string{"X: y"}, ""); return err },
	} {
		if call() == nil {
			t.Errorf("%s must be refused", name)
		}
	}
	if d, err := NormalizeDeliveryWithHeaders([]string{"mem://x"}, []string{"none"}, ""); err != nil || len(d.Headers) != 0 {
		t.Errorf("none removes the headers: %+v, %v", d, err)
	}
	if _, err := expandDeliveryVars("mem://${CHATCLI_DELIVER_NOT_SET}"); err == nil || !strings.Contains(err.Error(), "CHATCLI_DELIVER_NOT_SET") {
		t.Errorf("a variable that is not set is named: %v", err)
	}
	for in, want := range map[string]string{
		"https://app:hunter2@db.example.com/x":            "https://app:***@db.example.com/x",
		"https://app:${CHATCLI_DELIVER_P}@db.example.com": "https://app:${CHATCLI_DELIVER_P}@db.example.com",
		"file:~/out.jsonl":                                "file:~/out.jsonl",
		"telegram":                                        "telegram",
	} {
		if got := RedactTarget(in); got != want {
			t.Errorf("RedactTarget(%q) = %q, want %q", in, got, want)
		}
	}
	if got := HeaderNames([]string{"Authorization: Bearer x", "X-Api-Key: y"}); strings.Join(got, ",") != "Authorization,X-Api-Key" {
		t.Errorf("only the names of the headers are shown: %v", got)
	}
	if !IsSinkTarget("MEM://x") || IsSinkTarget("telegram") || IsSinkTarget("slack:C1") {
		t.Error("a sink is told from a chat by its scheme")
	}
}

func TestEditChangesTheHeadersOfADelivery(t *testing.T) {
	RegisterSink(&memSink{})
	s := newDeliveryScheduler(t, NewNoopBridge(), &scriptedAct{})
	out, _ := NewToolAdapter(s).ScheduleJob(context.Background(), tester,
		`{"name":"later","when":"+1h","do":"agent: go","deliver":"mem://x","deliver_headers":["X-A: 1"]}`)
	id := decodeOut(t, out).JobID
	headers := FlexStrings{"X-B: 2"}
	job, err := s.Update(id, JobPatch{DeliverHeaders: &headers}, tester)
	if err != nil || len(job.Delivery.Headers) != 1 || job.Delivery.Headers[0] != "X-B: 2" || job.Delivery.Targets[0] != "mem://x" {
		t.Fatalf("the headers change alone: %+v, %v", job.Delivery, err)
	}
	none := FlexStrings{"none"}
	job, err = s.Update(id, JobPatch{Deliver: &none}, tester)
	if err != nil || job.Delivery != nil {
		t.Fatalf("removing the targets removes the delivery, headers included: %+v, %v", job.Delivery, err)
	}
}
