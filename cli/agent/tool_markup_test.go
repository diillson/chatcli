/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package agent

import (
	"strings"
	"testing"
)

func TestLooksLikeLeakedToolMarkup(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"invoke block", "<invoke name=\"@coder\">\n<parameter name=\"cmd\">exec</parameter>\n</invoke>", true},
		{"namespaced", "<invoke name=\"@coder\">", true},
		{"only closers", "</invoke>\n</invoke>", true},
		{"one stray closer", "see </invoke> above", false},
		{"plain answer", "The release is v1.2.3.", false},
		{"inside inline code", "write `<invoke name=\"x\">` like this", false},
		{"inside a fence", "```\n<invoke name=\"x\">\n```", false},
	}
	for _, c := range cases {
		if got := LooksLikeLeakedToolMarkup(c.in); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestLeakedToolMarkupFeedback(t *testing.T) {
	got := LeakedToolMarkupFeedback("<invoke name=\"@coder\">")
	for _, want := range []string{"Nothing was executed", "\"@coder\"", "<tool_call name="} {
		if !strings.Contains(got, want) {
			t.Errorf("feedback misses %q: %s", want, got)
		}
	}
	if strings.Contains(LeakedToolMarkupFeedback("</invoke></invoke>"), "The markup named") {
		t.Error("no tool name to report when the markup carries none")
	}
}
