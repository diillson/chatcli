/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package pulsedash

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/diillson/chatcli/pkg/pulse"
)

// contentSpool writes one of everything the decisions page may show: a
// plain decision, sealed and unsealed reasoning, and a named decision.
func contentSpool(t *testing.T, root string) {
	t.Helper()
	sp, err := pulse.OpenSpool(root, pulse.Meta{Instance: "proc-m", PID: 9, Surface: "repl"})
	if err != nil {
		t.Fatal(err)
	}
	point := func(seq uint64, area string, attrs map[string]string) pulse.Event {
		return pulse.Event{Seq: seq, Instance: "proc-m", Kind: pulse.KindDecision, Phase: pulse.PhasePoint,
			ID: "decision-" + string(rune('0'+seq)), Name: area, Attrs: attrs}
	}
	err = sp.Append(
		point(1, pulse.AreaSkill, map[string]string{"subject": "helm", "verdict": pulse.VerdictUsed, "reason": "trigger"}),
		point(2, pulse.AreaThought, map[string]string{"text": "sealed:REASONING", "sealed": "true", "turn": "2"}),
		point(3, pulse.AreaThought, map[string]string{"text": "PLAIN-REASONING"}),
		point(4, pulse.AreaKnowledge, map[string]string{"subject": "knowledge base", "named": "sealed:BASE-NAME", "named_sealed": "true", "verdict": pulse.VerdictUsed}),
		point(5, pulse.AreaThought, map[string]string{"text": "sealed:broken", "sealed": "true"}),
		point(6, pulse.AreaContext, map[string]string{"subject": "attached context", "named": "sealed:broken", "named_sealed": "true", "verdict": pulse.VerdictReduced}),
	)
	if err != nil {
		t.Fatal(err)
	}
}

// fakeOpen undoes the "sealed:" prefix and fails on what it cannot open,
// the way a payload sealed with another key fails.
func fakeOpen(stored string) (string, error) {
	plain := strings.TrimPrefix(stored, "sealed:")
	if plain == "broken" {
		return "", errors.New("wrong key")
	}
	return plain, nil
}

func TestMindPageIsServedWithItsOwnStrings(t *testing.T) {
	s, _ := startDash(t, Options{Strings: map[string]string{"title": "DASH-TITLE"}, MindStrings: map[string]string{"title": "MIND-TITLE"}})
	if !strings.HasSuffix(strings.Split(s.MindURL(), "?")[0], mindPath) || !strings.Contains(s.MindURL(), "t="+s.token) {
		t.Fatalf("mind url = %s", s.MindURL())
	}
	code, body, hdr := call(t, s, mindPath, "", "")
	if code != http.StatusOK || !strings.Contains(body, "MIND-TITLE") || strings.Contains(body, "DASH-TITLE") {
		t.Fatalf("mind page: %d", code)
	}
	if strings.Contains(body, bootPlaceholder) || hdr.Get("Content-Security-Policy") == "" || hdr.Get("X-Frame-Options") != "DENY" {
		t.Fatal("the page gets its boot data and the same headers as the dashboard")
	}
	if code, _, _ = call(t, s, mindPath, "", "evil.example"); code != http.StatusForbidden {
		t.Fatalf("another Host must be refused: %d", code)
	}
	if code, _, _ = call(t, s, mindPath+"/x", "", ""); code != http.StatusNotFound {
		t.Fatalf("only the exact path is the page: %d", code)
	}
	if code, _, _ = call(t, s, "/api/mind/events?instance=x&since=0", "wrong", ""); code != http.StatusForbidden {
		t.Fatalf("the API needs the token: %d", code)
	}
	if code, _, _ = call(t, s, "/api/mind/events?instance=../x&since=0", s.token, ""); code != http.StatusNotFound {
		t.Fatalf("an unknown instance is not found: %d", code)
	}
}

// Until the user asks, the decisions page reads what the dashboard reads.
func TestMindServesNoContentUntilAsked(t *testing.T) {
	s, root := startDash(t, Options{Open: fakeOpen})
	contentSpool(t, root)
	_, body, _ := call(t, s, "/api/mind/events?instance=proc-m&since=0", s.token, "")
	for _, private := range []string{"REASONING", "BASE-NAME", "sealed:"} {
		if strings.Contains(body, private) {
			t.Fatalf("%s served without being asked: %s", private, body)
		}
	}
	if !strings.Contains(body, `"content":false`) || !strings.Contains(body, `"subject":"helm"`) || !strings.Contains(body, `"next":6`) {
		t.Fatalf("decisions still flow: %s", body)
	}
	if pulse.LeaseContent(root, time.Now()) {
		t.Fatal("a server that was not asked must not ask the recorders for content")
	}
}

func TestMindOpensContentWhenAsked(t *testing.T) {
	s, root := startDash(t, Options{Open: fakeOpen})
	contentSpool(t, root)
	s.ShareContent(true)
	if !s.ContentShared() || !pulse.LeaseContent(root, time.Now()) {
		t.Fatal("asking reaches the recorders at once, through the lease")
	}
	_, body, _ := call(t, s, "/api/mind/events?instance=proc-m&since=0", s.token, "")
	for _, want := range []string{`"content":true`, `"text":"REASONING"`, `"text":"PLAIN-REASONING"`, `"named":"BASE-NAME"`, `"subject":"attached context"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in %s", want, body)
		}
	}
	// What cannot be opened is left out: never ciphertext, never an error.
	for _, never := range []string{"sealed:", "broken", `"sealed"`, `"named_sealed"`} {
		if strings.Contains(body, never) {
			t.Fatalf("%s reached the page: %s", never, body)
		}
	}

	// The dashboard on the same server still shows none of it.
	_, dash, _ := call(t, s, "/api/events?instance=proc-m&since=0", s.token, "")
	if strings.Contains(dash, "REASONING") || strings.Contains(dash, "BASE-NAME") {
		t.Fatalf("content reached the dashboard: %s", dash)
	}

	s.ShareContent(false)
	_, body, _ = call(t, s, "/api/mind/events?instance=proc-m&since=0", s.token, "")
	if strings.Contains(body, "REASONING") || !strings.Contains(body, `"content":false`) {
		t.Fatalf("turning it off hides content at once: %s", body)
	}
}

// Sealed content with no way to open it is not shown as it is stored.
func TestMindWithoutAnOpenerShowsOnlyUnsealedContent(t *testing.T) {
	s, root := startDash(t, Options{})
	contentSpool(t, root)
	s.ShareContent(true)
	_, body, _ := call(t, s, "/api/mind/events?instance=proc-m&since=0", s.token, "")
	if !strings.Contains(body, "PLAIN-REASONING") || strings.Contains(body, "sealed:") {
		t.Fatalf("only what was stored in the clear: %s", body)
	}
}
