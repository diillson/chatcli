/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package ctxmgr

import (
	"context"
	"strconv"

	"github.com/diillson/chatcli/pkg/pulse"
)

// Live-dashboard nodes of context retrieval. Each is a hub aggregated by
// name, so the names are fixed: which base or query ran never goes in them.
const (
	// pulseKnowledgeSearchNode is an on-demand passage search over the
	// attached knowledge bases (the @knowledge tool's search).
	pulseKnowledgeSearchNode = "knowledge:search"

	// pulseContextRetrieveNode is the per-turn retrieval of the passages
	// relevant to the turn from knowledge and --rag attachments.
	pulseContextRetrieveNode = "context:retrieve"
)

// btoa renders a boolean span attribute.
func btoa(b bool) string { return strconv.FormatBool(b) }

// Reason tags of the per-turn retrieval decisions. A contract with the
// views that translate them.
const (
	reasonRetrieved        = "retrieved"        // passages relevant to the turn were injected
	reasonNoPassages       = "no_passages"      // nothing relevant, or all of it was already injected by another attachment
	reasonRetrievalBudget  = "retrieval_budget" // the turn's retrieval budget was spent by attachments of higher priority
	reasonRetrievalFailed  = "retrieval_failed" // the search failed; the turn went on without it
	reasonNoEmbeddings     = "no_embeddings"    // no embedding provider: the whole content rides in the prompt instead
	subjectKnowledgeBase   = "knowledge base"   // a knowledge attachment; its name travels as content only
	subjectAttachedContext = "attached context" // a --rag attachment; its name travels as content only
)

// decideRetrieval reports what the per-turn retrieval did with one
// attachment. The attachment's name is given by the user, so it travels
// only as content; the subject says what kind of attachment it is.
func decideRetrieval(ctx context.Context, fc *FileContext, verdict, reason string, evidence map[string]string) {
	area, subject := pulse.AreaContext, subjectAttachedContext
	if fc.Mode == ModeKnowledge {
		area, subject = pulse.AreaKnowledge, subjectKnowledgeBase
	}
	pulse.Decide(pulse.Decision{
		Area: area, Subject: subject, Named: fc.Name, Verdict: verdict, Reason: reason,
		Parent: pulse.ParentFrom(ctx), Evidence: evidence,
	})
}
