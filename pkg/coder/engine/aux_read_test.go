/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package engine

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A read-only aux directory is what makes "read the skill at <path>" a
// promise the tools keep: readable from any workspace, never writable.
func TestAuxReadPath_ReadableNotWritable(t *testing.T) {
	workspace := t.TempDir()
	skills := t.TempDir()
	doc := filepath.Join(skills, "deploy", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(doc), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(doc, []byte("run make release"), 0o600); err != nil {
		t.Fatal(err)
	}
	e := NewEngine(&bytes.Buffer{}, &bytes.Buffer{}, workspace)

	// Control: outside the workspace and not registered, the read is refused.
	if err := e.validatePath(doc); err == nil {
		t.Fatal("a path outside the workspace must be refused before it is registered")
	}

	RegisterAuxReadPath(skills)
	RegisterAuxReadPath(skills) // idempotent
	t.Cleanup(func() { UnregisterAuxReadPath(skills) })

	if err := e.validatePath(doc); err != nil {
		t.Fatalf("read of a registered read-only path refused: %v", err)
	}
	if err := e.validateWritePath(doc); err == nil {
		t.Fatal("a read-only aux path must never be writable")
	}
	if err := e.validateWritePath(filepath.Join(skills, "deploy", "new.md")); err == nil {
		t.Fatal("creating a file under a read-only aux path must be refused")
	}

	// End to end through the read command the model calls.
	var out, errOut bytes.Buffer
	e = NewEngine(&out, &errOut, workspace)
	if err := e.Execute(context.Background(), "read", []string{"--file", doc}); err != nil {
		t.Fatalf("read command failed: %v (%s)", err, errOut.String())
	}
	if !strings.Contains(out.String(), "run make release") {
		t.Fatalf("read did not return the file:\nout=%s\nerr=%s", out.String(), errOut.String())
	}

	UnregisterAuxReadPath(skills)
	if err := e.validatePath(doc); err == nil {
		t.Fatal("an unregistered path must be refused again")
	}
	for _, p := range auxReadPathsSnapshot() {
		if p == skills {
			t.Fatal("path still registered after unregister")
		}
	}
}

// The read-only list must not open what the sensitive-path denylist closes,
// and empty input is ignored rather than registering the current directory.
func TestAuxReadPath_EmptyIsIgnored(t *testing.T) {
	before := len(auxReadPathsSnapshot())
	RegisterAuxReadPath("")
	UnregisterAuxReadPath("")
	if after := len(auxReadPathsSnapshot()); after != before {
		t.Fatalf("empty path changed the registry: %d -> %d", before, after)
	}
}
