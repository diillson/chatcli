/*
 * ChatCLI - Tests for MCP config placeholders
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package mcp

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlaceholders(t *testing.T) {
	file := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(file, []byte("from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MCP_T_SET", "v$1")
	for in, want := range map[string]string{
		"$MCP_T_SET":               "v$1",
		"a ${MCP_T_SET} b":         "a v$1 b",
		"${env:MCP_T_SET}":         "v$1",
		"{env:MCP_T_SET}":          "v$1",
		"${MCP_T_SET:-d}":          "v$1",
		"${MCP_T_UNSET:-d}":        "d",
		"${MCP_T_UNSET}":           "",
		"${file:" + file + "}":     "from-file",
		"${file:" + file + ".no}":  "",
		`{"json":"env:MCP_T_SET"}`: `{"json":"env:MCP_T_SET"}`,
	} {
		if got := expandValue(in); got != want {
			t.Errorf("expandValue(%q) = %q, want %q", in, got, want)
		}
	}
	// What is not ours to resolve reaches the child untouched.
	for _, in := range []string{"^foo$", "$MCP_T_SET", "echo ${MCP_T_UNSET}", "pa$$w"} {
		if got := expandBraced(in); got != in {
			t.Errorf("expandBraced(%q) = %q", in, got)
		}
	}
	cfg := ServerConfig{Command: "${MCP_T_SET}", URL: "https://${MCP_T_UNSET:-h}/mcp", Args: []string{"{env:MCP_T_SET}"}}
	got := cfg.withPlaceholders()
	if got.Command != "v$1" || got.URL != "https://h/mcp" || got.Args[0] != "v$1" || cfg.Args[0] != "{env:MCP_T_SET}" {
		t.Errorf("resolved = %+v, original args = %v", got, cfg.Args)
	}
}
