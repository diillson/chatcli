/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package agent

import (
	"fmt"
	"regexp"
	"strings"
)

// MaxLeakedMarkupCorrections bounds how many times in a row a run answers a
// response that leaked tool-call markup with a correction. A model that
// cannot produce the tool-call format after a few reminders is not helped by
// more of them.
const MaxLeakedMarkupCorrections = 3

var (
	// leakedOpenRe matches the opening tag of a function-call block in the
	// format some models fall back to when they have seen it in training:
	// <invoke name="..."> / <parameter name="...">, with or without a
	// namespace prefix.
	leakedOpenRe = regexp.MustCompile(`<(?:[a-z]+:)?(?:invoke|parameter)\s+name\s*=\s*"([^"]*)"`)
	// leakedCloseRe matches the closers of those blocks.
	leakedCloseRe = regexp.MustCompile(`</(?:[a-z]+:)?(?:invoke|parameter|function_calls)>`)
	fencedCodeRe  = regexp.MustCompile("(?s)```.*?```")
	inlineCodeRe  = regexp.MustCompile("`[^`\n]*`")
)

// leakedMarkupOutsideCode returns the response without fenced code and inline
// code spans, where tool-call markup is being discussed, not emitted.
func leakedMarkupOutsideCode(response string) string {
	return inlineCodeRe.ReplaceAllString(fencedCodeRe.ReplaceAllString(response, " "), " ")
}

// LooksLikeLeakedToolMarkup reports whether a response that carried no tool
// calls contains function-call markup in a format chatcli does not execute:
// an <invoke name="..."> or <parameter name="..."> opening, or at least two
// stray closers (the degenerate form is a response that is nothing but
// repeated </invoke>). Taken as a final answer, such a response ends the
// task with the action never run.
//
// Markup inside code fences or inline code is exempt, since an answer that
// explains the format is not an attempt to call a tool.
func LooksLikeLeakedToolMarkup(response string) bool {
	t := leakedMarkupOutsideCode(response)
	if leakedOpenRe.MatchString(t) {
		return true
	}
	return len(leakedCloseRe.FindAllString(t, -1)) >= 2
}

// LeakedToolMarkupFeedback is the model-facing correction for a response that
// leaked tool-call markup. It states that nothing ran, names the tool the
// markup pointed at when there is one, and shows the format that executes.
// The markup is deliberately not converted into a call: text that merely
// looks like a call (quoted from a file or a tool result, say) must never run
// because it appeared in a response.
func LeakedToolMarkupFeedback(response string) string {
	var b strings.Builder
	b.WriteString("FORMAT ERROR: your last message contained function-call markup (invoke/parameter tags) that is NOT the tool-call format. ")
	b.WriteString("Nothing was executed: no command ran and no file was written. ")
	if m := leakedOpenRe.FindStringSubmatch(leakedMarkupOutsideCode(response)); m != nil && m[1] != "" {
		fmt.Fprintf(&b, "The markup named %q; ", m[1])
	}
	b.WriteString("send the action again as a <tool_call> tag, for example: ")
	b.WriteString("<tool_call name=\"@coder\" args='{\"cmd\":\"exec\",\"args\":{\"cmd\":\"your command\"}}' />")
	return b.String()
}
