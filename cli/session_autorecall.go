/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
/*
 * ChatCLI - session_autorecall.go
 *
 * Proactive recall for SAVED SESSIONS, the sibling of the fact auto-recall
 * in memory_autorecall.go. Autosave made every conversation retrievable, but
 * retrieval relied on the model CHOOSING to call @session — and models
 * routinely answer "I don't have that context" while the relevant autosave
 * sits unread in the store. Each agent/coder turn, this ranks the recent
 * sessions against the turn's hints (or against the user's own words when
 * they explicitly reference a past conversation) and floats the top matches
 * as a compact pointer block; the model then pulls detail via @session get.
 *
 * Cache discipline: hint-driven text changes turn to turn, so the block
 * rides in the UNCACHED trailing dynamic block, exactly like the fact
 * auto-recall — never in the stable workspace block.
 *
 * Gated by CHATCLI_SESSION_AUTORECALL (default on). Search is scoped to the
 * most recent sessions (they are what "ontem"/"where we left off" point at)
 * and served from the corpus cache, so the per-turn cost is bounded.
 */
package cli

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/diillson/chatcli/cli/workspace/memory"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/pkg/pulse"
	"github.com/diillson/chatcli/utils"
)

const (
	// sessionAutoRecallMaxHits caps how many sessions ride per turn — this
	// is a pointer, not a retrieval; the model pulls detail via @session.
	sessionAutoRecallMaxHits = 2

	// sessionAutoRecallBudget caps the block size in bytes.
	sessionAutoRecallBudget = 900

	// sessionAutoRecallRecentWindow bounds the AMBIENT (hint-driven) per-turn
	// search to the N most recently saved sessions — ranking the whole store
	// on every turn would be wasteful. Explicit recall questions (referential
	// or temporal) search the ENTIRE store: "lembra do que fizemos há 2
	// semanas?" must reach a two-week-old autosave, not just the tail.
	// 60, not 30: with autosave-per-exit plus MCP mirrors, 30 files can be
	// just a few days of use — too short for "that thing from last week".
	sessionAutoRecallRecentWindow = 60

	// sessionAutoRecallMinMatches is the evidence floor for HINT-driven
	// recall (no explicit reference by the user): at least this many
	// messages of the candidate session must match before the pointer is
	// worth its tokens. Explicit references skip the floor.
	sessionAutoRecallMinMatches = 2
)

// sessionAutoRecallHeader is an English model-facing constant, like
// autoRecallHeader in memory_autorecall.go. Agent/coder wording: those modes
// carry the @session tool and can read the sessions themselves.
const sessionAutoRecallHeader = "[SESSION RECALL]\n" +
	"Saved past conversations that look relevant. Read them with " +
	`@session get {"name":"...","query":"..."} before claiming you lack that context:` + "\n"

// chatSessionAutoRecallHeader is the chat-mode wording. Chat has NO @session
// tool (it is not part of the sanctioned chat exceptions), so the block must
// never instruct the model to call one — an uncallable-tool directive
// degrades answer quality. Instead the model surfaces the pointer to the
// user, who can attach the session in one command.
const chatSessionAutoRecallHeader = "[SESSION RECALL]\n" +
	"Saved past conversations that look relevant. You cannot open them " +
	"yourself in chat mode: when one matters for the answer, tell the user " +
	"it exists and suggest attaching it with /session attach <name>. Never " +
	"claim the past context is lost:\n"

// sessionReferentialRe detects the user explicitly asking about a past
// conversation (PT/EN). A match widens the recall and switches the search
// query to the user's own words, which carry the anchor terms.
var sessionReferentialRe = regexp.MustCompile(`(?i)` +
	`sess[aã]o (anterior|passada)|[uú]ltima sess[aã]o|outra sess[aã]o|` +
	`previous session|last session|other session|` +
	`de onde paramos|onde (a gente|n[oó]s) parou|retomar|continuar de onde|` +
	`where we left off|pick up where|` +
	`o que (a gente|n[oó]s)? ?(fez|fizemos|discutimos|falamos|conversamos|decidimos|vimos)|` +
	`what (did we|we were|have we)|` +
	`lembra (do|da|de|que)|você lembra|do you remember|` +
	`na [uú]ltima (conversa|vez)|last time we`)

// sessionAutoRecallEnabled reads CHATCLI_SESSION_AUTORECALL; unset means on.
func sessionAutoRecallEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("CHATCLI_SESSION_AUTORECALL"))) {
	case "false", "0", "off", "no", "disabled":
		return false
	}
	return true
}

// sessionAutoRecallBlock ranks recent saved sessions against the turn and
// renders the top matches as a compact pointer block, or "" when nothing
// relevant (or the gate is off). lastUserMsg is the newest user message —
// when it explicitly references a past conversation, it becomes the query
// and the evidence floor is waived. Uses the agent/coder header (@session
// pull); chat mode goes through chatSessionAutoRecallBlock.
func (cli *ChatCLI) sessionAutoRecallBlock(hints []string, lastUserMsg string) string {
	return cli.sessionAutoRecallBlockWithHeader(hints, lastUserMsg, sessionAutoRecallHeader)
}

// chatSessionAutoRecallBlock is the chat-mode variant: same ranking, but the
// header instructs the model to surface the pointer to the user instead of
// calling a tool chat does not have.
func (cli *ChatCLI) chatSessionAutoRecallBlock(hints []string, lastUserMsg string) string {
	return cli.sessionAutoRecallBlockWithHeader(hints, lastUserMsg, chatSessionAutoRecallHeader)
}

func (cli *ChatCLI) sessionAutoRecallBlockWithHeader(hints []string, lastUserMsg, header string) string {
	if !sessionAutoRecallEnabled() || cli.sessionManager == nil {
		return ""
	}

	referential := sessionReferentialRe.MatchString(lastUserMsg)

	// A temporal expression in the user's words ("há 2 semanas", "last
	// week", "em 2026-07-05") is an explicit recall request too: scope the
	// search to that date window and drop the expression from the query.
	from, to, cleaned, temporal := memory.ParseTemporalRange(lastUserMsg, utils.ReferenceNow())

	query := strings.Join(hints, " ")
	if (referential || temporal) && strings.TrimSpace(lastUserMsg) != "" {
		query = lastUserMsg
		if temporal && strings.TrimSpace(cleaned) != "" {
			query = cleaned
		}
	}
	if strings.TrimSpace(query) == "" {
		return ""
	}

	// Ambient recall stays cheap (recent window); explicit recall reaches
	// the whole store, optionally date-filtered.
	window := sessionAutoRecallRecentWindow
	if referential || temporal {
		window = 0
	}
	if !temporal {
		from, to = time.Time{}, time.Time{}
	}
	span := pulse.Begin(pulse.KindBackground, pulseSessionRecallNode, "").
		With("referential", strconv.FormatBool(referential)).
		With("temporal", strconv.FormatBool(temporal))
	hits, err := cli.sessionManager.searchSessionsFiltered(query, 1, window, from, to)
	span.With("hits", strconv.Itoa(len(hits)))
	if err != nil {
		span.EndErr(err)
		decideSession(pulse.AreaMemory, recallSubjectSessions, pulse.VerdictSkipped, recallReasonSearchFailed, nil)
		return ""
	}
	if len(hits) == 0 {
		span.Outcome(pulse.StatusOK, "nothing relevant")
		decideSession(pulse.AreaMemory, recallSubjectSessions, pulse.VerdictSkipped, recallReasonNothingRelevant, nil)
		return ""
	}
	referential = referential || temporal

	maxHits := 1
	if referential {
		maxHits = sessionAutoRecallMaxHits
	}

	var b strings.Builder
	b.WriteString(header)
	written := 0
	for _, h := range hits {
		if written >= maxHits {
			break
		}
		// The live session's own autosave (or MCP mirror) can match the
		// conversation that is already in context — skip it.
		if h.Session == cli.currentSessionName {
			continue
		}
		if !referential && h.Matches < sessionAutoRecallMinMatches {
			continue
		}
		line := "- " + h.Session + " (" + formatSessionAge(h.SavedAt)
		if h.Title != "" {
			line += ", \"" + h.Title + "\""
		}
		line += ")"
		if len(h.Snippets) > 0 {
			line += ": " + strings.TrimSpace(h.Snippets[0])
		}
		if b.Len()+len(line)+1 > sessionAutoRecallBudget {
			break
		}
		b.WriteString(line)
		b.WriteByte('\n')
		written++
	}
	span.With("sessions", strconv.Itoa(written))
	if written == 0 {
		span.Outcome(pulse.StatusOK, "nothing relevant")
		decideSession(pulse.AreaMemory, recallSubjectSessions, pulse.VerdictSkipped, recallReasonBelowFloor,
			map[string]string{"hits": strconv.Itoa(len(hits))})
		return ""
	}
	decideSession(pulse.AreaMemory, recallSubjectSessions, pulse.VerdictUsed, recallReasonRecalled, map[string]string{
		"hits": strconv.Itoa(len(hits)), "sessions": strconv.Itoa(written),
		"referential": strconv.FormatBool(referential), "temporal": strconv.FormatBool(temporal),
	})
	out := strings.TrimRight(b.String(), "\n")
	span.With("chars", strconv.Itoa(len(out))).Outcome(pulse.StatusOK, "injected")
	return out
}

// pulseSessionRecallNode is the live-dashboard node of per-turn saved-session
// recall.
const pulseSessionRecallNode = "memory:session-recall"

// formatSessionAge renders a save time as a compact model-facing age label,
// measured from the reference time (CHATCLI_NOW) like every other date the
// model reasons about. A save after the reference time reads as just now.
func formatSessionAge(saved time.Time) string {
	return formatSessionAgeAt(saved, utils.ReferenceNow())
}

// formatSessionAgeAt is formatSessionAge measured from now (an as_of anchor).
//
// Under a day the label is elapsed time; from the next calendar date on it
// counts calendar days, which is how people count them ("saved on the 15th,
// today the 18th" is 3 days ago even when only 55 hours have passed).
// Flooring elapsed hours instead reads one day short whenever the save time
// of day is later than the current one, and a model asked "how many days
// ago" quotes the label it was given.
func formatSessionAgeAt(saved, now time.Time) string {
	if saved.IsZero() {
		return "age unknown"
	}
	age := max(now.Sub(saved), 0)
	if age < time.Hour {
		return fmt.Sprintf("%dm ago", int(age.Minutes()))
	}
	days := calendarDaysBetween(saved, now)
	switch {
	case days <= 0:
		return fmt.Sprintf("%dh ago", int(age.Hours()))
	case days == 1:
		return "yesterday"
	default:
		return fmt.Sprintf("%dd ago", days)
	}
}

// calendarDaysBetween counts the calendar dates from `from` to `to`, both read
// in to's location, so a save late one evening and a question early the next
// morning are one day apart. Never negative.
func calendarDaysBetween(from, to time.Time) int {
	loc := to.Location()
	f := from.In(loc)
	fy, fm, fd := f.Date()
	ty, tm, td := to.Date()
	a := time.Date(fy, fm, fd, 12, 0, 0, 0, time.UTC)
	b := time.Date(ty, tm, td, 12, 0, 0, 0, time.UTC)
	return max(int(b.Sub(a).Hours()/24+0.5), 0)
}

// lastUserMessage returns the newest user-role message content in history,
// or "" when there is none.
func lastUserMessage(history []models.Message) string {
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "user" && !history[i].IsInjectedContext() {
			return history[i].Content
		}
	}
	return ""
}
