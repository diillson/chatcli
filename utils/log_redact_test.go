/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package utils

import (
	"encoding/json"
	"testing"
)

func TestRedactJSONForLog(t *testing.T) {
	in := json.RawMessage(`{"id":1234567890123456789,"auth":{"user":"x"},"q":"ok"}`)
	if got, want := RedactJSONForLog(in, 0), `{"auth":{"user":"[REDACTED]"},"id":1234567890123456789,"q":"ok"}`; got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if got := RedactJSONForLog(json.RawMessage(`{`), 0); got != "[not JSON]" {
		t.Fatalf("got %s", got)
	}
	if got := RedactTextForLog("abcdef", 4); got != "abcd... [2 more bytes]" {
		t.Fatalf("got %s", got)
	}
}
