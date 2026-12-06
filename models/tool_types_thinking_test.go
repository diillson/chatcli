/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package models

import "testing"

func TestThinkingTextKeepsOnlyReadableReasoning(t *testing.T) {
	got := ThinkingText([]ThinkingBlock{
		{Type: "thinking", Thinking: "  first step  ", Signature: "s1"},
		{Type: "redacted_thinking", Data: "opaque"},
		{Type: "thought", Thinking: "second step"},
		{Type: "thinking", Thinking: "   "},
	})
	if got != "first step\n\nsecond step" {
		t.Fatalf("text = %q", got)
	}
	if ThinkingText(nil) != "" || ThinkingText([]ThinkingBlock{{Type: "redacted_thinking", Data: "x"}}) != "" {
		t.Fatal("nothing readable is an empty text")
	}
}
