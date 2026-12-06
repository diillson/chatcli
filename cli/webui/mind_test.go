/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package webui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/diillson/chatcli/cli/agent/runs"
	"github.com/diillson/chatcli/pkg/pulse"
)

func mindPoll(t *testing.T, query string) (decisions []mindDecision, next uint64, phrases map[string]string, raw string) {
	t.Helper()
	rec := httptest.NewRecorder()
	(&Server{}).handleMind(rec, httptest.NewRequest(http.MethodGet, "/api/mind?"+query, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Decisions []mindDecision    `json:"decisions"`
		Next      uint64            `json:"next"`
		Phrases   map[string]string `json:"phrases"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out.Decisions, out.Next, out.Phrases, rec.Body.String()
}

// The pane reads the journal: no dashboard, no lease, and only metadata.
func TestMindPaneServesJournaledDecisionsAfterTheCursor(t *testing.T) {
	// One decision first, so the cursor the test starts from is not zero.
	pulse.Decide(pulse.Decision{Area: pulse.AreaLoop, Subject: "run", Verdict: pulse.VerdictUsed, Reason: "replan"})
	_, mark, first, _ := mindPoll(t, "since=0")
	if mark == 0 || first["reason.replan"] == "" {
		t.Fatalf("a first load carries the cursor and the vocabulary: %d", mark)
	}
	_, run := runs.Default().Begin(context.Background(), runs.Info{Kind: runs.KindOrchestrator, Agent: "coder-web"})
	defer run.End(nil)

	pulse.Decide(pulse.Decision{Area: pulse.AreaSkill, Subject: "helm-web", Verdict: pulse.VerdictUsed, Reason: "trigger", Parent: run.ID(), Turn: 2})
	pulse.Decide(pulse.Decision{Area: pulse.AreaKnowledge, Subject: "knowledge base", Named: "PRIVATE-BASE", Verdict: pulse.VerdictSkipped, Reason: "no_passages"})

	got, next, phrases, raw := mindPoll(t, "since="+jsonNumber(mark))
	if len(got) != 2 || next <= mark {
		t.Fatalf("two new decisions and a moved cursor: %d, next=%d", len(got), next)
	}
	if got[0].Area != pulse.AreaSkill || got[0].Agent != "coder-web" || got[0].Attrs["turn"] != "2" || got[0].Attrs["reason"] != "trigger" {
		t.Fatalf("decision with its agent: %+v", got[0])
	}
	if got[1].Agent != "" || strings.Contains(raw, "PRIVATE-BASE") {
		t.Fatalf("a session decision has no agent, and a user-given name never reaches the page: %s", raw)
	}
	if phrases != nil {
		t.Fatal("the vocabulary rides only with a first load")
	}
	if again, same, _, _ := mindPoll(t, "since="+jsonNumber(next)); len(again) != 0 || same != next {
		t.Fatalf("nothing new: %d decisions, cursor %d", len(again), same)
	}
}

func TestMindPaneVocabularyFollowsTheLanguage(t *testing.T) {
	_, _, en, _ := mindPoll(t, "since=0&lang=en")
	_, _, pt, _ := mindPoll(t, "since=0&lang=pt-BR")
	if en["reason.cooldown"] == "" || en["area.memory"] != "memory" || pt["area.memory"] != "memória" || pt["verdict.blocked"] == en["verdict.blocked"] {
		t.Fatalf("phrases per language: en=%q pt=%q", en["area.memory"], pt["area.memory"])
	}
	for key := range en {
		if !strings.HasPrefix(key, "reason.") && !strings.HasPrefix(key, "area.") && !strings.HasPrefix(key, "verdict.") && !strings.HasPrefix(key, "state.") {
			t.Fatalf("%q is not vocabulary of a decision", key)
		}
	}
	if _, _, fallback, _ := mindPoll(t, "since=0&lang=zz-not-a-language"); fallback["area.memory"] != "memory" {
		t.Fatal("an unknown language reads in the default one")
	}
}

func jsonNumber(n uint64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
