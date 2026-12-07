/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diillson/chatcli/pkg/persona"
)

// A remote client gets the whole package: the body, the documents, and the
// references, examples and templates — text only, within the size cap.
func TestSkillInfoFor_ShipsBundledResources(t *testing.T) {
	dir := t.TempDir()
	write := func(rel string, data []byte) string {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	skill := &persona.Skill{
		Name:        "release-notes",
		Description: "write release notes",
		Content:     "Run scripts/merged.sh, fill templates/notes.md",
		Tools:       persona.StringList{"@coder"},
		Subskills:   map[string]string{"glossary.md": write("glossary.md", []byte("# Glossary"))},
		Scripts:     map[string]string{"scripts/merged.sh": write("scripts/merged.sh", []byte("#!/bin/sh\n"))},
		Resources: map[string]string{
			"templates/notes.md": write("templates/notes.md", []byte("## Highlights")),
			"examples/v1.md":     write("examples/v1.md", []byte("# v1")),
			"assets/logo.bin":    write("assets/logo.bin", []byte{0, 1, 2}),
			"references/big.md":  write("references/big.md", []byte(strings.Repeat("x", remoteSkillFileCap+1))),
			"references/gone.md": filepath.Join(dir, "references", "gone.md"),
		},
	}

	info := skillInfoFor(skill)
	if info.Name != "release-notes" || info.Content != skill.Content || len(info.AllowedTools) != 1 {
		t.Fatalf("metadata: %+v", info)
	}
	if info.Subskills["glossary.md"] != "# Glossary" {
		t.Fatalf("documents: %v", info.Subskills)
	}
	if info.Scripts["scripts/merged.sh"] == "" {
		t.Fatalf("scripts: %v", info.Scripts)
	}
	if len(info.Resources) != 2 || info.Resources["templates/notes.md"] != "## Highlights" || info.Resources["examples/v1.md"] != "# v1" {
		t.Fatalf("only the readable text resources are shipped, got %v", keysOf(info.Resources))
	}

	if bare := skillInfoFor(&persona.Skill{Name: "bare"}); bare.Resources != nil || bare.Subskills != nil || bare.Scripts != nil {
		t.Fatalf("a skill without files ships none: %+v", bare)
	}
}

func keysOf(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
