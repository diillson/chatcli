/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package pulsedash

import (
	"net/http"
	"strconv"
	"time"

	"github.com/diillson/chatcli/pkg/pulse"
)

// mindPath is the page that tells, decision by decision, why a running
// agent did what it did. It reads the same spool as the dashboard.
const mindPath = "/mind"

// MindURL is the address of the decisions page, token included.
func (s *Server) MindURL() string { return "http://" + s.host + mindPath + "?t=" + s.token }

// ShareContent turns the model's reasoning text on or off for this server.
// On, the recording processes are asked to include it and the decisions
// page shows it; off, the ask is no longer renewed and lapses with the
// lease. The dashboard page never shows content either way.
func (s *Server) ShareContent(on bool) {
	if s.content.Swap(on) == on {
		return
	}
	// The change must reach the recording processes now, not at the next
	// renewal the page's polling happens to trigger.
	s.mu.Lock()
	closed := s.closed
	s.lastRenew = time.Time{}
	s.mu.Unlock()
	if !closed {
		s.renewLease()
	}
}

// ContentShared reports whether this server asks for reasoning text.
func (s *Server) ContentShared() bool { return s.content.Load() }

func (s *Server) handleMind(w http.ResponseWriter, r *http.Request) {
	s.servePage(w, r, mindPath, s.mind, s.opts.MindStrings, nil)
}

// handleMindEvents serves the spool to the decisions page. Content is
// included only while the user asked this server for it; otherwise the page
// reads exactly what the dashboard reads.
func (s *Server) handleMindEvents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	since, _ := strconv.ParseUint(q.Get("since"), 10, 64)
	// The instance value is only compared against enumerated spool
	// directories inside ReadSince; no path is ever built from it.
	events, next, err := pulse.ReadSince(s.opts.Root, q.Get("instance"), since, maxEventsPerPoll)
	if err != nil {
		http.Error(w, "unknown instance", http.StatusNotFound)
		return
	}
	shared := s.content.Load()
	if shared {
		events = s.openContent(events)
	} else {
		events = pulse.MetadataOnly(events)
	}
	writeJSON(w, map[string]interface{}{"events": events, "next": next, "content": shared})
}

// openContent returns events with sealed content opened for display. An
// event whose content cannot be opened (sealed with a key this process does
// not hold) keeps its metadata and loses the content: never ciphertext on
// the page, never a failed poll.
func (s *Server) openContent(events []pulse.Event) []pulse.Event {
	out := make([]pulse.Event, 0, len(events))
	for _, ev := range events {
		if ev.Kind != pulse.KindDecision {
			out = append(out, ev)
			continue
		}
		if ev.Name == pulse.AreaThought {
			text, ok := s.open(ev.Attrs["text"], ev.Attrs["sealed"] == "true")
			if !ok {
				continue
			}
			ev.Attrs = replaceAttr(ev.Attrs, "text", text, "sealed")
		} else if named, has := ev.Attrs["named"]; has {
			text, ok := s.open(named, ev.Attrs["named_sealed"] == "true")
			if !ok {
				text = ""
			}
			ev.Attrs = replaceAttr(ev.Attrs, "named", text, "named_sealed")
		}
		out = append(out, ev)
	}
	return out
}

func (s *Server) open(stored string, sealed bool) (string, bool) {
	if !sealed {
		return stored, stored != ""
	}
	if s.opts.Open == nil {
		return "", false
	}
	plain, err := s.opts.Open(stored)
	return plain, err == nil && plain != ""
}

// replaceAttr returns a copy of attrs with key set to value (removed when
// value is empty) and drop removed. Events are shared with the spool
// reader's batch, so the map is never edited in place.
func replaceAttr(attrs map[string]string, key, value, drop string) map[string]string {
	out := make(map[string]string, len(attrs))
	for k, v := range attrs {
		if k != key && k != drop {
			out[k] = v
		}
	}
	if value != "" {
		out[key] = value
	}
	return out
}
