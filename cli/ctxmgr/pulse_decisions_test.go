/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package ctxmgr

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/diillson/chatcli/llm/embedding"
	"github.com/diillson/chatcli/pkg/pulse"
)

// retrievalWatch returns a reader of the retrieval decisions made after it
// was created. The journal is a bounded ring, so the mark is a decision id,
// never a position.
func retrievalWatch(t *testing.T) func() []pulse.Event {
	t.Helper()
	seq := func(ev pulse.Event) uint64 {
		n, _ := strconv.ParseUint(strings.TrimPrefix(ev.ID, "decision-"), 10, 64)
		return n
	}
	var mark uint64
	for _, ev := range pulse.Default().RecentDecisions(0) {
		mark = max(mark, seq(ev))
	}
	return func() []pulse.Event {
		var out []pulse.Event
		for _, ev := range pulse.Default().RecentDecisions(0) {
			if seq(ev) > mark && (ev.Attrs["subject"] == subjectKnowledgeBase || ev.Attrs["subject"] == subjectAttachedContext) {
				out = append(out, ev)
			}
		}
		return out
	}
}

// Per-turn retrieval says what it did with each attachment, and the name
// the user gave the base never rides in a decision that is only metadata.
func TestRetrievalDecisionsExplainEachAttachment(t *testing.T) {
	m := newTestManager(t)
	m.AttachEmbeddingProvider(embedding.NewNull())
	fc := knowledgeTestContext()
	m.contexts[fc.ID] = fc
	if err := m.AttachContext("sess", fc.ID, 1); err != nil {
		t.Fatal(err)
	}
	read := retrievalWatch(t)

	if _, err := m.BuildRetrievedContextMessages(context.Background(), "sess", "how do I install with homebrew?"); err != nil {
		t.Fatal(err)
	}
	got := read()
	if len(got) != 1 {
		t.Fatalf("one decision for the one attachment: %+v", got)
	}
	ev := got[0]
	if ev.Name != pulse.AreaKnowledge || ev.Attrs["reason"] != reasonRetrieved || ev.Attrs["passages"] == "" || ev.Attrs["passages"] == "0" {
		t.Fatalf("retrieved decision: %+v", ev)
	}
	wire, _ := json.Marshal(ev)
	if strings.Contains(string(wire), fc.Name) || strings.Contains(string(wire), "homebrew") {
		t.Fatalf("base name or query leaked: %s", wire)
	}

	// A budget too small for the passages: fewer travel, and it says so.
	m.SetRetrievedBudget(40)
	if _, err := m.BuildRetrievedContextMessages(context.Background(), "sess", "how do I install with homebrew?"); err != nil {
		t.Fatal(err)
	}
	got = read()
	if len(got) != 2 || got[1].Attrs["verdict"] == pulse.VerdictUsed && got[1].Attrs["found"] != got[1].Attrs["passages"] {
		t.Fatalf("a tight budget is reported: %+v", got)
	}
}

func TestDecideRetrievalTellsKnowledgeFromRAG(t *testing.T) {
	read := retrievalWatch(t)
	decideRetrieval(context.Background(), &FileContext{Name: "private-notes"}, pulse.VerdictSkipped, reasonNoEmbeddings, nil)
	decideRetrieval(context.Background(), &FileContext{Name: "private-kb", Mode: ModeKnowledge}, pulse.VerdictDropped, reasonRetrievalBudget, map[string]string{"budget_chars": "10"})
	got := read()
	if len(got) != 2 {
		t.Fatalf("two decisions: %+v", got)
	}
	if got[0].Name != pulse.AreaContext || got[0].Attrs["subject"] != subjectAttachedContext || got[0].Attrs["reason"] != reasonNoEmbeddings {
		t.Fatalf("rag attachment: %+v", got[0])
	}
	if got[1].Name != pulse.AreaKnowledge || got[1].Attrs["verdict"] != pulse.VerdictDropped || got[1].Attrs["budget_chars"] != "10" {
		t.Fatalf("knowledge attachment: %+v", got[1])
	}
	for _, ev := range got {
		if _, named := ev.Attrs["named"]; named {
			t.Fatalf("a name travels only while content is shared: %+v", ev.Attrs)
		}
	}
}
