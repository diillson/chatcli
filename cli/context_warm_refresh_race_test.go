/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// An attach starts the embedding warm-up in the background; a refresh that
// lands while it runs rebuilds the same context. The warm-up must work on
// its own view of the context, not on the one the refresh is rewriting.
// Meaningful under -race, which is how the suite runs in CI.
func TestContextWarmupDoesNotRaceWithRefresh(t *testing.T) {
	cli, _ := newContextTestCLI(t)
	a := &contextPluginAdapter{cli: cli}
	mgr := cli.contextHandler.GetManager()
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "note.md"), []byte("# Note\nfirst version"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.CreateTagged("notes", "full", []string{src}, "d", nil, false); err != nil {
		t.Fatalf("CreateTagged: %v", err)
	}
	mgr.AttachEmbeddingProvider(stubEmbeddingProvider{})

	for i := 0; i < 60; i++ {
		if _, err := a.Attach("notes", 0, 0); err != nil {
			t.Fatalf("attach %d: %v", i, err)
		}
		name := filepath.Join(src, fmt.Sprintf("added-%d.md", i))
		if err := os.WriteFile(name, []byte(fmt.Sprintf("# Added %d\nmore text", i)), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := a.Refresh(context.Background(), "notes"); err != nil {
			t.Fatalf("refresh %d: %v", i, err)
		}
		if _, err := a.Detach("notes"); err != nil {
			t.Fatalf("detach %d: %v", i, err)
		}
	}
}
