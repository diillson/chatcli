/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/diillson/chatcli/cli/agent"
	"github.com/diillson/chatcli/cli/coder"
)

// entityContent is source code that mentions HTML entities as data: the
// shape that used to make every write fail with "invalid character '\\'
// after object key:value pair", because the entities were decoded over the
// raw JSON and the resulting bare quote ended the string early.
const entityContent = "export const htmlEscape = (s: string): string =>\n" +
	"  s.split(\"&\").join(\"&amp;\").split(\"<\").join(\"&lt;\").split(\">\").join(\"&gt;\").split(DQ).join(\"&quot;\");\n" +
	"const BR_RE = new RegExp(\"<br\\\\s*/?>\", \"gi\");\n" +
	"t = t.split('&quot;').join(DQ).split(\"&#39;\").join(SQ).split(\"&nbsp;\").join(\" \"); // #{1,6}\n"

func entityWriteJSON(t *testing.T) string {
	t.Helper()
	var buf strings.Builder
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // models emit & < > literally, not as \u0026
	if err := enc.Encode(map[string]any{"cmd": "write", "args": map[string]any{"file": "src/html.ts", "content": entityContent}}); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(buf.String())
}

func assertEntityWriteArgv(t *testing.T, args string) {
	t.Helper()
	argv, err := parseToolArgsWithJSON(sanitizeToolCallArgs(args, nil, "@coder", true))
	if err != nil {
		t.Fatalf("args must parse, got: %v", err)
	}
	if got := findFlagValue(argv, "--content"); got != entityContent {
		t.Fatalf("content changed in transit:\n got %q\nwant %q", got, entityContent)
	}
	if got := findFlagValue(argv, "--file"); got != "src/html.ts" {
		t.Fatalf("file = %q", got)
	}
}

func TestCoderWrite_HTMLEntitiesInContentAreLiteral(t *testing.T) {
	raw := entityWriteJSON(t)

	t.Run("json args", func(t *testing.T) { assertEntityWriteArgv(t, raw) })

	t.Run("pretty-printed json args", func(t *testing.T) {
		var v any
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			t.Fatal(err)
		}
		var buf strings.Builder
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		_ = enc.Encode(v)
		sanitized := sanitizeToolCallArgs(buf.String(), nil, "@coder", true)
		compacted := tryCompactJSON(sanitized)
		if compacted == "" {
			t.Fatalf("pretty JSON must compact, got %q", sanitized)
		}
		assertEntityWriteArgv(t, compacted)
	})

	t.Run("xml tool_call with single-quoted attribute", func(t *testing.T) {
		calls, err := agent.ParseToolCalls(`<tool_call name="@coder" args='` + strings.ReplaceAll(raw, `'`, `\'`) + `' />`)
		if err != nil || len(calls) != 1 {
			t.Fatalf("parse: %v (%d calls)", err, len(calls))
		}
		assertEntityWriteArgv(t, calls[0].Args)
	})

	t.Run("policy sees the subcommand and file", func(t *testing.T) {
		sub, normalized := coder.NormalizeCoderArgs(raw)
		if sub != "write" || !strings.Contains(normalized, "--file src/html.ts") {
			t.Fatalf("policy normalization lost the call: sub=%q normalized=%q", sub, normalized)
		}
	})
}

// The XML-attribute escaping models use for the whole payload still decodes.
func TestCoderArgs_AttributeEscapedPayloadStillDecodes(t *testing.T) {
	args := `{&quot;cmd&quot;:&quot;write&quot;,&quot;args&quot;:{&quot;file&quot;:&quot;a.txt&quot;,&quot;content&quot;:&quot;x &amp;&amp; y&quot;}}`
	argv, err := parseToolArgsWithJSON(sanitizeToolCallArgs(args, nil, "@coder", true))
	if err != nil {
		t.Fatalf("argv: %v", err)
	}
	if got := findFlagValue(argv, "--content"); got != "x && y" {
		t.Fatalf("content = %q, want %q", got, "x && y")
	}

	cli := sanitizeToolCallArgs(`exec --cmd &quot;go test ./...&quot;`, nil, "@coder", true)
	if cli != `exec --cmd "go test ./..."` {
		t.Fatalf("cli-style args = %q", cli)
	}
}

// Salvageable JSON (Windows path, missing closing brace) keeps its entities too.
func TestCoderWrite_EntitiesSurviveLenientRepairs(t *testing.T) {
	for name, args := range map[string]string{
		"windows path":    `{"cmd":"write","args":{"file":"C:\Users\me\h.ts","content":"join(\"&quot;\")"}}`,
		"missing brace":   `{"cmd":"write","args":{"file":"h.ts","content":"join(\"&quot;\")"}`,
		"string envelope": `{"cmd":"write","args":"{\"file\":\"h.ts\",\"content\":\"join('&quot;')\"}"}`,
	} {
		t.Run(name, func(t *testing.T) {
			argv, err := parseToolArgsWithJSON(sanitizeToolCallArgs(args, nil, "@coder", true))
			if err != nil {
				t.Fatalf("argv: %v", err)
			}
			if got := findFlagValue(argv, "--content"); !strings.Contains(got, "&quot;") {
				t.Fatalf("entity was decoded: %q", got)
			}
		})
	}
}
