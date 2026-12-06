/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package pulse

import (
	"sort"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"
)

// A decision is the engine saying why it did what it did: which skill it
// handed to the model and which it held back, what it retrieved and what it
// left out, whether the work was delegated or kept, why the model changed.
// The other kinds say THAT something ran; a decision says what was weighed
// and what tipped it, which is what a person watching an agent wants to
// read.
//
// Decisions are the one kind that is remembered while the bus is off. They
// are few (a handful per turn), and the question "why is it doing that?" is
// asked in the middle of a run, after the choices that explain it were
// made. So every decision is also kept in a small in-memory journal, and
// the journal is replayed when recording starts: a view opened mid-run
// begins from what led up to now instead of from empty. The journal is
// bounded, holds metadata only and never touches the disk on its own.

// KindDecision is the node kind of a decision.
const KindDecision Kind = "decision"

// Areas name what a decision was about. They are the Name of the event, so
// the dashboard draws one node per area and a narrative view groups by it.
const (
	AreaSkill     = "skill"     // skill activation, deferral, aging
	AreaKnowledge = "knowledge" // knowledge base and retrieval
	AreaMemory    = "memory"    // long-term memory recall
	AreaContext   = "context"   // attached contexts, compaction, window curation
	AreaDelegate  = "delegate"  // doing the work alone or handing it to another agent
	AreaRoute     = "route"     // which mode or path the request takes
	AreaModel     = "model"     // which model and how much reasoning effort
	AreaTool      = "tool"      // which tools the model is offered
	AreaLoop      = "loop"      // the run loop itself: stopping, parking, retrying
	// AreaState is not a choice but the standing result of the choices so
	// far: what the model has in front of it this turn.
	AreaState = "state"
	// AreaThought carries the model's own reasoning for a turn. It is
	// content, not metadata, and is only ever emitted under ContentShared.
	AreaThought = "thought"
)

// Verdicts say which way a decision went. The vocabulary is small on
// purpose: every area maps onto it, so a reader learns it once.
const (
	VerdictUsed    = "used"    // went in, or went ahead
	VerdictSkipped = "skipped" // weighed and left out
	VerdictReduced = "reduced" // went in, but as less than the whole
	VerdictDropped = "dropped" // was in, and was taken out
	VerdictBlocked = "blocked" // refused by a limit or a policy
	VerdictChanged = "changed" // switched from one option to another
)

const (
	// journalSize bounds the decisions remembered while nobody is
	// watching. At a handful per turn it covers a long run.
	journalSize = 512
	// decisionValueMax bounds one evidence value. Evidence is names and
	// numbers; anything longer is a mistake at the call site, and the
	// bound keeps a mistake from becoming a payload.
	decisionValueMax = 160
	// StateValueMax bounds one value of an AreaState decision. State values
	// are lists (the skills in play), so they get more room.
	StateValueMax = 1024
	// decisionEvidenceMax bounds how many evidence pairs one decision
	// carries.
	decisionEvidenceMax = 16
	// ThoughtMax bounds the reasoning text one thought event carries, in
	// bytes.
	ThoughtMax = 4000
)

// Decision is one choice the engine made. Subject is what was weighed (a
// skill, a knowledge source, an agent, a model); Reason is a short stable
// tag a view can translate ("cooldown", "over_budget"); Evidence holds the
// numbers and names behind it. All of it is metadata: never prompt text,
// tool arguments or tool output.
type Decision struct {
	Area    string
	Subject string
	// Named is a name the user gave to their own data: a knowledge base,
	// an attached context, a saved session. It says more about the user
	// than a skill or tool name does, so it is treated as content: it
	// travels only while a viewer asked for content, sealed like reasoning
	// text, and is never kept in the journal.
	Named    string
	Verdict  string
	Reason   string
	Parent   string // run the decision belongs to; empty for the session
	Turn     int    // loop turn it was made on; 0 when the surface has no turns
	Evidence map[string]string
}

// event renders the decision as a point event. ok is false for a decision
// that says nothing.
func (d Decision) event() (Event, bool) {
	if d.Area == "" || (d.Verdict == "" && d.Area != AreaState) {
		return Event{}, false
	}
	valueMax := decisionValueMax
	if d.Area == AreaState {
		valueMax = StateValueMax
	}
	attrs := make(map[string]string, len(d.Evidence)+4)
	keys := make([]string, 0, len(d.Evidence))
	for k := range d.Evidence {
		keys = append(keys, k)
	}
	// Sorted so that which pairs survive the bound never depends on map
	// iteration order.
	sort.Strings(keys)
	for i, k := range keys {
		if i == decisionEvidenceMax {
			break
		}
		if v := d.Evidence[k]; k != "" && v != "" {
			attrs[k] = clip(v, valueMax)
		}
	}
	set := func(k, v string) {
		if v != "" {
			attrs[k] = clip(v, decisionValueMax)
		}
	}
	set("subject", d.Subject)
	set("verdict", d.Verdict)
	set("reason", d.Reason)
	if d.Turn > 0 {
		attrs["turn"] = strconv.Itoa(d.Turn)
	}
	status := StatusOK
	if d.Verdict == VerdictBlocked {
		status = StatusBlocked
	}
	return Event{
		TS:     time.Now(),
		Kind:   KindDecision,
		Phase:  PhasePoint,
		ID:     string(KindDecision) + "-" + strconv.FormatUint(spanSeq.Add(1), 10),
		Parent: d.Parent,
		Name:   d.Area,
		Status: status,
		Attrs:  attrs,
	}, true
}

// clip cuts s to at most limit bytes without splitting a rune.
func clip(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// Decide records a decision on the process-wide bus.
func Decide(d Decision) { Default().Decide(d) }

// Decide records a decision: published now when the bus is recording, and
// kept in the journal either way so a view opened later can replay it.
func (b *Bus) Decide(d Decision) {
	if b == nil {
		return
	}
	ev, ok := d.event()
	if !ok {
		return
	}
	live := b.enabled.Load()
	b.journal.add(ev, live)
	if !live {
		return
	}
	if d.Named != "" && b.ContentShared() {
		if stored, sealed, ok := b.sealContent(clip(d.Named, decisionValueMax)); ok {
			ev = ev.With("named", stored)
			if sealed {
				ev = ev.With("named_sealed", "true")
			}
		}
	}
	b.Emit(ev)
}

// sealContent runs text through the installed sealer. ok is false when the
// sealer failed: the caller then records nothing rather than the clear text.
func (b *Bus) sealContent(text string) (stored string, sealed, ok bool) {
	seal := b.sealer.Load()
	if seal == nil {
		return text, false, true
	}
	stored, sealed, err := (*seal)(text)
	if err != nil {
		return "", false, false
	}
	return stored, sealed, true
}

// journal is the bounded memory of recent decisions.
type journal struct {
	mu   sync.Mutex
	buf  [journalSize]journalEntry
	head int // index of the oldest entry
	n    int
}

type journalEntry struct {
	ev Event
	// published is true once the event went out on the bus, so a replay
	// never repeats what a recorder already saw.
	published bool
}

func (j *journal) add(ev Event, published bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	at := (j.head + j.n) % journalSize
	if j.n == journalSize {
		j.head = (j.head + 1) % journalSize
	} else {
		j.n++
	}
	j.buf[at] = journalEntry{ev: ev, published: published}
}

// backlog returns, oldest first, the decisions no recorder has seen, and
// marks them as seen.
func (j *journal) backlog() []Event {
	j.mu.Lock()
	defer j.mu.Unlock()
	var out []Event
	for i := 0; i < j.n; i++ {
		e := &j.buf[(j.head+i)%journalSize]
		if e.published {
			continue
		}
		e.published = true
		out = append(out, e.ev)
	}
	return out
}

// recent returns up to limit of the newest decisions, oldest first,
// regardless of whether they were published. limit <= 0 means all.
func (j *journal) recent(limit int) []Event {
	j.mu.Lock()
	defer j.mu.Unlock()
	n := j.n
	if limit > 0 && limit < n {
		n = limit
	}
	out := make([]Event, 0, n)
	for i := j.n - n; i < j.n; i++ {
		out = append(out, j.buf[(j.head+i)%journalSize].ev)
	}
	return out
}

// RecentDecisions returns up to limit of the newest decisions this process
// made, oldest first, whether or not anything was recording. It backs
// surfaces that answer "why?" from inside the process, without a spool.
func (b *Bus) RecentDecisions(limit int) []Event {
	if b == nil {
		return nil
	}
	return b.journal.recent(limit)
}

// replayJournal publishes the decisions made while nobody was recording.
// They keep the time they were made at and carry replay=true, so a view
// can tell history from what is happening now.
func (b *Bus) replayJournal() {
	for _, ev := range b.journal.backlog() {
		b.Emit(ev.With("replay", "true"))
	}
}

// SetContentShared says whether the model's reasoning may travel on the
// bus. The controller turns it on while a viewer's lease asks for it and
// off the moment that stops.
func (b *Bus) SetContentShared(on bool) {
	if b != nil {
		b.content.Store(on)
	}
}

// ContentShared reports whether reasoning text is being recorded right now:
// the bus is on and a viewer asked for content.
func (b *Bus) ContentShared() bool {
	return b != nil && b.enabled.Load() && b.content.Load()
}

// ContentShared reports whether the process-wide bus records reasoning.
func ContentShared() bool { return Default().ContentShared() }

// ContentSealer protects reasoning text before it is recorded. The spool
// is a file under the user's state directory, and everything else kept
// there is encrypted at rest; the bus is a stdlib leaf and cannot seal on
// its own, so the process that owns the key installs this. sealed reports
// whether stored is ciphertext (a viewer then opens it with the same key)
// or the text itself (the user turned encryption at rest off).
type ContentSealer func(plain string) (stored string, sealed bool, err error)

// SetContentSealer installs (or, with nil, removes) the sealer.
func (b *Bus) SetContentSealer(fn ContentSealer) {
	if b == nil {
		return
	}
	if fn == nil {
		b.sealer.Store(nil)
		return
	}
	b.sealer.Store(&fn)
}

// Thought publishes the model's reasoning for a turn on the process-wide
// bus. See Bus.Thought.
func Thought(parent string, turn int, text string) { Default().Thought(parent, turn, text) }

// Thought publishes the model's reasoning for a turn, cut to ThoughtMax.
// It is the only event that carries model output, so it is the only one
// with gates of its own: nothing is emitted unless a viewer asked for
// content; it is never kept in the journal, so reasoning produced while
// nobody asked can never surface later; and with a sealer installed a
// failure to seal drops the event rather than recording it in the clear.
func (b *Bus) Thought(parent string, turn int, text string) {
	if !b.ContentShared() || text == "" {
		return
	}
	attrs := map[string]string{}
	if len(text) > ThoughtMax {
		text = clip(text, ThoughtMax)
		attrs["clipped"] = "true"
	}
	stored, sealed, ok := b.sealContent(text)
	if !ok {
		return
	}
	if sealed {
		attrs["sealed"] = "true"
	}
	attrs["text"] = stored
	if turn > 0 {
		attrs["turn"] = strconv.Itoa(turn)
	}
	b.Emit(Event{
		Kind:   KindDecision,
		Phase:  PhasePoint,
		ID:     string(KindDecision) + "-" + strconv.FormatUint(spanSeq.Add(1), 10),
		Parent: parent,
		Name:   AreaThought,
		Status: StatusOK,
		Attrs:  attrs,
	})
}

// MetadataOnly returns events with everything that is content taken out:
// reasoning text is dropped whole and user-given names are stripped. The
// spool may hold content while a viewer asked for it; every reader that did
// not ask (the dashboard, the tool the model itself can call) reads through
// this, so asking in one place never shows content in another. The input is
// not modified.
func MetadataOnly(events []Event) []Event {
	out := make([]Event, 0, len(events))
	for _, ev := range events {
		if ev.Kind == KindDecision {
			if ev.Name == AreaThought {
				continue
			}
			if _, named := ev.Attrs["named"]; named {
				attrs := make(map[string]string, len(ev.Attrs))
				for k, v := range ev.Attrs {
					if k != "named" && k != "named_sealed" {
						attrs[k] = v
					}
				}
				ev.Attrs = attrs
			}
		}
		out = append(out, ev)
	}
	return out
}
