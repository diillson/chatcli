/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package webui

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/diillson/chatcli/cli/agent/runs"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/pkg/pulse"
)

// The page's Mind pane: the decisions the agents of this process made,
// newest last, each with the rule that settled it. It reads the journal
// every process keeps in memory, so it needs no dashboard and no recording
// lease, and it shows metadata only: the journal never holds reasoning
// text or the names users give to their data. The full view, with replay
// across processes and the opt-in for reasoning text, is /mind.

// mindPaneLimit bounds one answer. The journal itself is bounded, so this
// is the size of a first load, not a way to lose decisions.
const mindPaneLimit = 200

// mindDecision is one decision as the pane shows it.
type mindDecision struct {
	Seq   uint64            `json:"seq"`
	At    time.Time         `json:"at"`
	Area  string            `json:"area"`
	Agent string            `json:"agent,omitempty"`
	Attrs map[string]string `json:"attrs"`
}

// mindVocabulary is what the pane needs to read a decision aloud: the
// names of the areas and verdicts and a phrase for every reason tag.
func mindVocabulary(lang string) map[string]string {
	out := map[string]string{}
	for key, phrase := range i18n.WithPrefixIn(lang, "mind.ui.") {
		for _, family := range []string{"reason.", "area.", "verdict.", "state."} {
			if strings.HasPrefix(key, family) {
				out[key] = phrase
			}
		}
	}
	return out
}

// mindSeq is the journal's order of a decision, taken from its id.
func mindSeq(ev pulse.Event) uint64 {
	n, _ := strconv.ParseUint(strings.TrimPrefix(ev.ID, string(pulse.KindDecision)+"-"), 10, 64)
	return n
}

// mindDecisions returns the journaled decisions after since, oldest first,
// and the cursor to ask from next.
func mindDecisions(since uint64) ([]mindDecision, uint64) {
	events := pulse.MetadataOnly(pulse.Default().RecentDecisions(0))
	out := make([]mindDecision, 0, len(events))
	next := since
	agents := map[string]string{}
	for _, ev := range events {
		seq := mindSeq(ev)
		if seq <= since {
			continue
		}
		next = max(next, seq)
		agent, known := agents[ev.Parent]
		if !known {
			if info, ok := runs.Default().Get(ev.Parent); ok {
				agent = info.Agent
			}
			agents[ev.Parent] = agent
		}
		out = append(out, mindDecision{Seq: seq, At: ev.TS, Area: ev.Name, Agent: agent, Attrs: ev.Attrs})
	}
	if len(out) > mindPaneLimit {
		out = out[len(out)-mindPaneLimit:]
	}
	return out, next
}

// handleMind answers the pane's poll. The vocabulary rides with the first
// load of a language, so a later poll is only what changed.
func (s *Server) handleMind(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	since, _ := strconv.ParseUint(q.Get("since"), 10, 64)
	decisions, next := mindDecisions(since)
	payload := map[string]interface{}{"decisions": decisions, "next": next}
	if since == 0 {
		payload["phrases"] = mindVocabulary(q.Get("lang"))
	}
	writeJSON(w, http.StatusOK, payload)
}
