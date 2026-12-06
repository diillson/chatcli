/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package pulse

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"
)

func silent(t *testing.T, ch <-chan Event, what string) {
	t.Helper()
	select {
	case ev := <-ch:
		t.Fatalf("%s: unexpected event %+v", what, ev)
	case <-time.After(40 * time.Millisecond):
	}
}

func TestDecideReportsWhatWasWeighedAndWhy(t *testing.T) {
	b := New("t")
	ch, cancel := b.Subscribe(8)
	defer cancel()
	b.SetEnabled(true)

	b.Decide(Decision{
		Area: AreaSkill, Subject: "go-review", Verdict: VerdictSkipped, Reason: "cooldown",
		Parent: "run-7", Turn: 4,
		Evidence: map[string]string{"until_turn": "9", "": "dropped", "empty": ""},
	})

	ev := recv(t, ch)
	if ev.Kind != KindDecision || ev.Phase != PhasePoint || ev.Name != AreaSkill || ev.Parent != "run-7" {
		t.Fatalf("event = %+v", ev)
	}
	if ev.Status != StatusOK || !strings.HasPrefix(ev.ID, "decision-") || KindOf(ev.ID) != KindDecision {
		t.Fatalf("event = %+v", ev)
	}
	want := map[string]string{"subject": "go-review", "verdict": "skipped", "reason": "cooldown", "turn": "4", "until_turn": "9"}
	if len(ev.Attrs) != len(want) {
		t.Fatalf("attrs = %+v, want %+v", ev.Attrs, want)
	}
	for k, v := range want {
		if ev.Attrs[k] != v {
			t.Fatalf("attrs[%s] = %q, want %q (%+v)", k, ev.Attrs[k], v, ev.Attrs)
		}
	}
}

func TestDecideBlockedReadsAsBlocked(t *testing.T) {
	b := New("t")
	ch, cancel := b.Subscribe(4)
	defer cancel()
	b.SetEnabled(true)
	b.Decide(Decision{Area: AreaDelegate, Subject: "reviewer", Verdict: VerdictBlocked, Reason: "max_depth"})
	if ev := recv(t, ch); ev.Status != StatusBlocked {
		t.Fatalf("status = %q", ev.Status)
	}
}

func TestDecideIgnoresADecisionThatSaysNothing(t *testing.T) {
	b := New("t")
	ch, cancel := b.Subscribe(4)
	defer cancel()
	b.SetEnabled(true)
	b.Decide(Decision{Subject: "x", Verdict: VerdictUsed}) // no area
	b.Decide(Decision{Area: AreaSkill, Subject: "x"})      // no verdict
	silent(t, ch, "empty decisions")
	if got := b.RecentDecisions(0); len(got) != 0 {
		t.Fatalf("journal kept %d empty decisions", len(got))
	}
	var nilBus *Bus
	nilBus.Decide(Decision{Area: AreaSkill, Verdict: VerdictUsed})
	if nilBus.RecentDecisions(1) != nil || nilBus.ContentShared() {
		t.Fatal("a nil bus must stay inert")
	}
	nilBus.SetContentShared(true)
	nilBus.SetContentSealer(nil)
}

func TestDecideBoundsEvidence(t *testing.T) {
	b := New("t")
	ch, cancel := b.Subscribe(4)
	defer cancel()
	b.SetEnabled(true)

	evidence := map[string]string{}
	for i := 0; i < decisionEvidenceMax+10; i++ {
		evidence["k"+strconv.Itoa(100+i)] = "v"
	}
	long := strings.Repeat("é", decisionValueMax) // 2 bytes per rune
	b.Decide(Decision{Area: AreaKnowledge, Subject: long, Verdict: VerdictUsed, Evidence: evidence})

	ev := recv(t, ch)
	if got := len(ev.Attrs); got != decisionEvidenceMax+2 { // + subject, verdict
		t.Fatalf("%d attrs, want %d", got, decisionEvidenceMax+2)
	}
	if _, kept := ev.Attrs["k100"]; !kept {
		t.Fatal("the bound must keep the first keys in order, not a random subset")
	}
	subject := ev.Attrs["subject"]
	if len(subject) > decisionValueMax || !strings.HasPrefix(long, subject) || strings.ContainsRune(subject, '�') {
		t.Fatalf("subject clipped to %d bytes, valid=%v", len(subject), !strings.ContainsRune(subject, '�'))
	}
}

func TestStateIsADecisionWithoutAVerdict(t *testing.T) {
	b := New("t")
	ch, cancel := b.Subscribe(4)
	defer cancel()
	b.SetEnabled(true)
	b.Decide(Decision{Area: AreaState, Parent: "run-1", Turn: 2, Evidence: map[string]string{"skills_active": "a,b"}})
	ev := recv(t, ch)
	if ev.Name != AreaState || ev.Attrs["skills_active"] != "a,b" || ev.Attrs["verdict"] != "" {
		t.Fatalf("state = %+v", ev)
	}
}

// The reason the journal exists: someone opens the view in the middle of a
// run and must see what led up to now.
func TestJournalReplaysWhatWasDecidedBeforeAnyoneWatched(t *testing.T) {
	b := New("t")
	before := time.Now()
	b.Decide(Decision{Area: AreaSkill, Subject: "first", Verdict: VerdictUsed, Parent: "run-1", Turn: 1})
	b.Decide(Decision{Area: AreaSkill, Subject: "second", Verdict: VerdictSkipped, Reason: "run_budget", Parent: "run-1", Turn: 2})
	if st := b.Stats(); st.Published != 0 {
		t.Fatalf("published %d events while off", st.Published)
	}

	b.RegisterSnapshotter("10-runs", func() []Event {
		return []Event{{Kind: KindAgent, Phase: PhaseStart, ID: "run-1", Name: "coder"}}
	})
	ch, cancel := b.Subscribe(8)
	defer cancel()
	b.SetEnabled(true)

	run, first, second := recv(t, ch), recv(t, ch), recv(t, ch)
	if run.Kind != KindAgent || run.Attrs["snapshot"] != "true" {
		t.Fatalf("the run a decision hangs from must arrive first: %+v", run)
	}
	if first.Attrs["subject"] != "first" || second.Attrs["subject"] != "second" {
		t.Fatalf("replay out of order: %+v, %+v", first, second)
	}
	if first.Attrs["replay"] != "true" || second.Attrs["reason"] != "run_budget" {
		t.Fatalf("replayed decisions = %+v, %+v", first, second)
	}
	if first.TS.Before(before) || first.TS.After(time.Now()) || second.TS.Before(first.TS) {
		t.Fatalf("a replayed decision keeps the time it was made at: %v, %v", first.TS, second.TS)
	}

	// A decision made while recording is published once and never replayed.
	b.Decide(Decision{Area: AreaModel, Subject: "big", Verdict: VerdictChanged})
	if live := recv(t, ch); live.Attrs["replay"] != "" || live.Name != AreaModel {
		t.Fatalf("live decision = %+v", live)
	}
	b.SetEnabled(false)
	b.SetEnabled(true)
	if again := recv(t, ch); again.Kind != KindAgent {
		t.Fatalf("second rising edge replayed %+v", again)
	}
	silent(t, ch, "second rising edge")
}

func TestJournalIsBoundedAndKeepsTheNewest(t *testing.T) {
	b := New("t")
	for i := 0; i < journalSize+25; i++ {
		b.Decide(Decision{Area: AreaTool, Subject: strconv.Itoa(i), Verdict: VerdictUsed})
	}
	all := b.RecentDecisions(0)
	if len(all) != journalSize {
		t.Fatalf("journal holds %d, want %d", len(all), journalSize)
	}
	if all[0].Attrs["subject"] != "25" || all[len(all)-1].Attrs["subject"] != strconv.Itoa(journalSize+24) {
		t.Fatalf("journal spans %s..%s", all[0].Attrs["subject"], all[len(all)-1].Attrs["subject"])
	}
	last := b.RecentDecisions(3)
	if len(last) != 3 || last[0].Attrs["subject"] != strconv.Itoa(journalSize+22) {
		t.Fatalf("recent(3) = %+v", last)
	}
	if got := len(b.journal.backlog()); got != journalSize {
		t.Fatalf("backlog = %d", got)
	}
	if got := len(b.journal.backlog()); got != 0 {
		t.Fatalf("backlog handed out twice: %d", got)
	}
}

// Reasoning text is model output. It may leave the process only while a
// viewer asked for it, and it must never be remembered from before.
func TestThoughtIsGatedOnContentAndNeverJournaled(t *testing.T) {
	b := New("t")
	ch, cancel := b.Subscribe(8)
	defer cancel()

	b.Thought("run-1", 1, "off: bus disabled")
	b.SetEnabled(true)
	b.Thought("run-1", 1, "on, but nobody asked for content")
	silent(t, ch, "thought without content sharing")
	if b.ContentShared() {
		t.Fatal("content must be off by default")
	}

	b.SetContentShared(true)
	b.Thought("run-1", 0, "")
	b.Thought("run-1", 3, "I will read the config first")
	ev := recv(t, ch)
	if ev.Kind != KindDecision || ev.Name != AreaThought || ev.Parent != "run-1" {
		t.Fatalf("thought = %+v", ev)
	}
	if ev.Attrs["text"] != "I will read the config first" || ev.Attrs["turn"] != "3" || ev.Attrs["sealed"] != "" {
		t.Fatalf("thought attrs = %+v", ev.Attrs)
	}
	silent(t, ch, "empty thought")

	if got := b.RecentDecisions(0); len(got) != 0 {
		t.Fatalf("reasoning text reached the journal: %+v", got)
	}

	// Sharing stops with the bus, whatever the content flag says.
	b.SetEnabled(false)
	if b.ContentShared() {
		t.Fatal("content cannot be shared while the bus is off")
	}
}

func TestThoughtIsClippedOnARuneBoundary(t *testing.T) {
	b := New("t")
	ch, cancel := b.Subscribe(4)
	defer cancel()
	b.SetEnabled(true)
	b.SetContentShared(true)

	b.Thought("", 0, strings.Repeat("ã", ThoughtMax)) // twice the bound in bytes
	ev := recv(t, ch)
	text := ev.Attrs["text"]
	if len(text) > ThoughtMax || len(text) < ThoughtMax-3 || ev.Attrs["clipped"] != "true" {
		t.Fatalf("clipped to %d bytes, attrs clipped=%q", len(text), ev.Attrs["clipped"])
	}
	if strings.ContainsRune(text, '�') {
		t.Fatal("clip split a rune")
	}
}

func TestThoughtIsSealedAndFailsClosed(t *testing.T) {
	b := New("t")
	ch, cancel := b.Subscribe(4)
	defer cancel()
	b.SetEnabled(true)
	b.SetContentShared(true)

	b.SetContentSealer(func(plain string) (string, bool, error) { return "sealed(" + plain + ")", true, nil })
	b.Thought("run-1", 1, "secret plan")
	ev := recv(t, ch)
	if ev.Attrs["text"] != "sealed(secret plan)" || ev.Attrs["sealed"] != "true" {
		t.Fatalf("attrs = %+v", ev.Attrs)
	}

	// Encryption at rest turned off by the user: the sealer hands the text
	// back and says so.
	b.SetContentSealer(func(plain string) (string, bool, error) { return plain, false, nil })
	b.Thought("run-1", 1, "plain by choice")
	if ev := recv(t, ch); ev.Attrs["text"] != "plain by choice" || ev.Attrs["sealed"] != "" {
		t.Fatalf("attrs = %+v", ev.Attrs)
	}

	// The key is unavailable: nothing is recorded in the clear.
	b.SetContentSealer(func(string) (string, bool, error) { return "", false, errors.New("no key") })
	b.Thought("run-1", 1, "must not leak")
	silent(t, ch, "thought with a failing sealer")

	b.SetContentSealer(nil)
	b.Thought("run-1", 1, "no sealer")
	if ev := recv(t, ch); ev.Attrs["text"] != "no sealer" {
		t.Fatalf("attrs = %+v", ev.Attrs)
	}
}

func TestPackageLevelDecisionHelpersFollowTheDefaultBus(t *testing.T) {
	bus := Default()
	was := bus.Enabled()
	ch, cancel := bus.Subscribe(64)
	defer cancel()
	bus.SetEnabled(true)
	bus.SetContentShared(true)
	t.Cleanup(func() {
		bus.SetContentShared(false)
		bus.SetEnabled(was)
	})

	if !ContentShared() {
		t.Fatal("ContentShared must read the default bus")
	}
	Decide(Decision{Area: AreaRoute, Subject: "chat", Verdict: VerdictChanged, Reason: "pkg-level-probe"})
	Thought("", 0, "pkg-level-thought")
	var sawDecision, sawThought bool
	deadline := time.After(2 * time.Second)
	for !sawDecision || !sawThought {
		select {
		case ev := <-ch:
			sawDecision = sawDecision || ev.Attrs["reason"] == "pkg-level-probe"
			sawThought = sawThought || ev.Attrs["text"] == "pkg-level-thought"
		case <-deadline:
			t.Fatalf("decision=%v thought=%v", sawDecision, sawThought)
		}
	}
}

func TestLeaseContentIsItsOwnDeadline(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	if LeaseContent(root, now) {
		t.Fatal("no lease, no content")
	}

	// A plain dashboard records without asking for content.
	if err := RenewLease(root, "dash", time.Minute); err != nil {
		t.Fatal(err)
	}
	if !LeaseActive(root, now) || LeaseContent(root, now) {
		t.Fatal("a plain renewal must not grant content")
	}

	// A viewer asks for it; the plain dashboard renewing afterwards must
	// neither revoke it early nor extend it.
	if err := RenewLeaseWithContent(root, "mind", 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if !LeaseContent(root, time.Now()) {
		t.Fatal("content was asked for")
	}
	if err := RenewLease(root, "dash", time.Minute); err != nil {
		t.Fatal(err)
	}
	if !LeaseContent(root, time.Now()) {
		t.Fatal("another viewer's renewal revoked content")
	}
	later := time.Now().Add(3 * time.Second)
	if !LeaseActive(root, later) || LeaseContent(root, later) {
		t.Fatal("content must run out on its own deadline while recording goes on")
	}

	// Content never outlives recording.
	if err := RenewLeaseWithContent(root, "mind", 0); err != nil {
		t.Fatal(err)
	}
	if LeaseContent(root, time.Now().Add(2*DefaultLeaseTTL)) {
		t.Fatal("content outlived the lease")
	}
	ReleaseLease(root)
	if LeaseContent(root, time.Now()) {
		t.Fatal("released lease still shares content")
	}
}

func TestControllerSharesContentOnlyWhileALeaseAsks(t *testing.T) {
	root := t.TempDir()
	bus := New("ctl")
	c := Start(t.Context(), Options{Bus: bus, Root: root, Poll: 10 * time.Millisecond, Forced: true})
	defer c.Close()

	waitFor(t, "forced recording", bus.Enabled)
	time.Sleep(40 * time.Millisecond)
	if bus.ContentShared() {
		t.Fatal("forcing recording on must never grant content")
	}

	if err := RenewLeaseWithContent(root, "mind", time.Minute); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "content shared", bus.ContentShared)

	ReleaseLease(root)
	waitFor(t, "content revoked", func() bool { return !bus.ContentShared() })
	if !bus.Enabled() {
		t.Fatal("forced recording must go on after the viewer left")
	}
}

// A name the user gave to their own data is content: it follows the same
// gates as reasoning text.
func TestNamedTravelsOnlyAsContent(t *testing.T) {
	b := New("t")
	ch, cancel := b.Subscribe(8)
	defer cancel()
	d := Decision{Area: AreaKnowledge, Subject: "base", Named: "acme-contracts", Verdict: VerdictReduced, Reason: "prefix_budget"}

	b.Decide(d) // off: journaled, without the name
	b.SetEnabled(true)
	if ev := recv(t, ch); ev.Attrs["named"] != "" || ev.Attrs["replay"] != "true" {
		t.Fatalf("replayed decision = %+v", ev.Attrs)
	}
	b.Decide(d) // recording, nobody asked for content
	if ev := recv(t, ch); ev.Attrs["named"] != "" || ev.Attrs["subject"] != "base" {
		t.Fatalf("decision without content sharing = %+v", ev.Attrs)
	}

	b.SetContentShared(true)
	b.Decide(d)
	if ev := recv(t, ch); ev.Attrs["named"] != "acme-contracts" || ev.Attrs["named_sealed"] != "" {
		t.Fatalf("decision with content sharing = %+v", ev.Attrs)
	}
	b.SetContentSealer(func(plain string) (string, bool, error) { return "x:" + plain, true, nil })
	b.Decide(d)
	if ev := recv(t, ch); ev.Attrs["named"] != "x:acme-contracts" || ev.Attrs["named_sealed"] != "true" {
		t.Fatalf("sealed name = %+v", ev.Attrs)
	}
	b.SetContentSealer(func(string) (string, bool, error) { return "", false, errors.New("no key") })
	b.Decide(d)
	if ev := recv(t, ch); ev.Attrs["named"] != "" || ev.Attrs["verdict"] != VerdictReduced {
		t.Fatalf("a failing sealer must drop the name and keep the decision: %+v", ev.Attrs)
	}
	for _, ev := range b.RecentDecisions(0) {
		if ev.Attrs["named"] != "" {
			t.Fatalf("a name reached the journal: %+v", ev.Attrs)
		}
	}
}

func TestMetadataOnlyTakesContentOutAndLeavesTheInputAlone(t *testing.T) {
	in := []Event{
		{Kind: KindTool, Name: "@read", Attrs: map[string]string{"named": "a tool may use any key"}},
		{Kind: KindDecision, Name: AreaThought, Attrs: map[string]string{"text": "private reasoning"}},
		{Kind: KindDecision, Name: AreaKnowledge, Attrs: map[string]string{"subject": "base", "named": "acme", "named_sealed": "true", "verdict": VerdictUsed}},
		{Kind: KindDecision, Name: AreaSkill, Attrs: map[string]string{"subject": "go-review"}},
	}
	out := MetadataOnly(in)
	if len(out) != 3 {
		t.Fatalf("%d events, want 3 (the thought is dropped): %+v", len(out), out)
	}
	if out[0].Attrs["named"] == "" {
		t.Fatal("only decisions carry content; other kinds are left alone")
	}
	if kb := out[1].Attrs; kb["named"] != "" || kb["named_sealed"] != "" || kb["subject"] != "base" || kb["verdict"] != VerdictUsed {
		t.Fatalf("knowledge decision = %+v", kb)
	}
	if in[2].Attrs["named"] != "acme" {
		t.Fatal("the input was modified")
	}
	if got := MetadataOnly(nil); got == nil || len(got) != 0 {
		t.Fatalf("nil input = %#v, want an empty slice", got)
	}
}
