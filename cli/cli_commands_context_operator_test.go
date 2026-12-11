/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"context"
	"strings"
	"testing"
)

func TestApplyContextOperator(t *testing.T) {
	cases := []struct {
		name        string
		input, ctx  string
		used        bool
		wantInput   string
		wantContext string
	}{
		{"plain text keeps its >", "const f = (s: string): string =>\n  s", "", false, "const f = (s: string): string =>\n  s", ""},
		{"plain comparison keeps its >", "why is a > b false?", "", false, "why is a > b false?", ""},
		{"operator after a context command", "> summarize the changes", "\ngit info", true, "", "\ngit info summarize the changes\n"},
		{"operator after typed text", "review this > focus on errors", "\nfile", true, "review this ", "\nfile focus on errors\n"},
		{"operator without a space after it", ">explain", "\nfile", true, "", "\nfileexplain\n"},
		{"arrow is not the operator", "why does x => y fail", "\nfile", true, "why does x => y fail", "\nfile"},
		{"tag is not the operator", "what does <br/> do", "\nfile", true, "what does <br/> do", "\nfile"},
		{"first word-initial > wins over an earlier glued one", "x => y > explain a > b", "\nfile", true, "x => y ", "\nfile explain a > b\n"},
		{"no operator at all", "explain this file", "\nfile", true, "explain this file", "\nfile"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotInput, gotCtx := applyContextOperator(tc.input, tc.ctx, tc.used)
			if gotInput != tc.wantInput || gotCtx != tc.wantContext {
				t.Fatalf("got (%q, %q), want (%q, %q)", gotInput, gotCtx, tc.wantInput, tc.wantContext)
			}
		})
	}
}

// A message with no context command reaches the model exactly as typed: the
// first '>' used to be cut out of it, which mangled any pasted code.
func TestProcessSpecialCommands_PlainTextIsUntouched(t *testing.T) {
	cli := newTestCLI()
	for _, in := range []string{
		"export const esc = (s: string): string =>\n  s.split(\">\").join(\"&gt;\");\nconst BR = new RegExp(\"<br\\\\s*/?>\", \"gi\");",
		"por que `if a > b` nunca entra?",
		"git log --oneline > out.txt faz o que?",
		"<div>ola</div>",
	} {
		got, extra, images, docs := cli.processSpecialCommands(context.Background(), in)
		if got != in {
			t.Errorf("input changed:\n got %q\nwant %q", got, in)
		}
		if extra != "" || len(images) != 0 || len(docs) != 0 {
			t.Errorf("plain text produced context %q (%d images, %d docs)", extra, len(images), len(docs))
		}
	}
}

// The documented form still works: a context command, then '>' and the
// question about it.
func TestProcessSpecialCommands_OperatorAfterContextCommand(t *testing.T) {
	t.Setenv("CHATCLI_OPERATOR_PROBE", "marker-in-env")
	cli := newTestCLI()
	got, extra, _, _ := cli.processSpecialCommands(context.Background(), "@env > explain why x => y fails")
	if got != "" {
		t.Errorf("the question must move to the context, input kept %q", got)
	}
	if !strings.Contains(extra, "CHATCLI_OPERATOR_PROBE") {
		t.Fatalf("environment missing from context: %q", extra)
	}
	if !strings.HasSuffix(extra, " explain why x => y fails\n") {
		t.Errorf("question missing or mangled in context: %q", extra[max(0, len(extra)-80):])
	}

	// Without the operator the text stays where it was typed.
	got, _, _, _ = cli.processSpecialCommands(context.Background(), "@env why does x => y fail")
	if got != "why does x => y fail" {
		t.Errorf("input = %q", got)
	}
}
