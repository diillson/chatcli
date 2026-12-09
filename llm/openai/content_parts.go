/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package openai

import "strings"

// messageText returns the reply text of a chat-completions content value.
// The OpenAI API answers with a string. Compatible backends reached through
// this client (a custom endpoint, a provider plugin on the openai-chat
// dialect) may answer with a list of typed parts instead: Mistral's
// reasoning models send a "thinking" part followed by the "text" parts.
// Only the text parts are the reply. ok is false for any other shape.
func messageText(content any) (text string, ok bool) {
	switch c := content.(type) {
	case string:
		return c, true
	case []any:
		var b strings.Builder
		for _, part := range c {
			p, isMap := part.(map[string]any)
			if !isMap {
				continue
			}
			if kind, _ := p["type"].(string); kind != "text" {
				continue
			}
			if s, isText := p["text"].(string); isText {
				b.WriteString(s)
			}
		}
		return b.String(), true
	}
	return "", false
}
