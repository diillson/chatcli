/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package utils

import (
	"encoding/json"
	"html"
	"strings"
)

// jsonParsesLeniently reports whether s is JSON as it stands or after the
// salvage passes the tool-argument parser applies: invalid backslash escapes
// from Windows paths ("C:\Users\x") and a missing trailing "}"/"]".
func jsonParsesLeniently(s string) bool {
	if json.Valid([]byte(s)) {
		return true
	}
	escaped := RepairJSONInvalidEscapes(s)
	for _, candidate := range []string{escaped, CloseUnbalancedJSON(s), CloseUnbalancedJSON(escaped)} {
		if candidate != s && json.Valid([]byte(candidate)) {
			return true
		}
	}
	return false
}

// IsToolArgsJSON reports whether tool-call args already are a JSON object or
// array as they stand. Such a payload is authoritative: every character in
// its strings is content the model meant, so no textual repair may touch it.
func IsToolArgsJSON(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || (trimmed[0] != '{' && trimmed[0] != '[') {
		return false
	}
	return json.Valid([]byte(trimmed))
}

// DecodeToolArgEntities undoes the XML-attribute escaping of tool-call args
// (args="{&quot;cmd&quot;:...}") without touching args that are JSON already.
//
// Entities inside a JSON payload are file content, not escaping: a source
// file that mentions &quot; or &#39; (an HTML escaper, a template, a test
// fixture) must reach the disk byte for byte. Decoding them over the raw
// text turned "&quot;" into a bare quote that ended the JSON string early,
// so every write of such a file failed to parse, whatever the model tried.
//
// The payload is left alone when it parses as it stands or after the same
// salvage passes the argument parser applies; only args that need the
// decoding to become readable get it.
func DecodeToolArgEntities(raw string) string {
	if !strings.Contains(raw, "&") {
		return raw
	}
	trimmed := strings.TrimSpace(raw)
	if unescaped, ok := MaybeUnescapeJSONishArgs(trimmed); ok {
		trimmed = unescaped
	}
	if trimmed != "" && (trimmed[0] == '{' || trimmed[0] == '[') {
		if jsonParsesLeniently(trimmed) {
			return raw
		}
	}
	return html.UnescapeString(raw)
}
