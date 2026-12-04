/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diillson/chatcli/models"
	"go.uber.org/zap"
)

func TestPrincipalSessionFactory_KeepsEachPrincipalInItsOwnDirectory(t *testing.T) {
	root := t.TempDir()
	open := principalSessionFactory(root, zap.NewNop())

	keyA := strings.Repeat("a", 64)
	keyB := strings.Repeat("b", 64)
	storeA, err := open(keyA)
	if err != nil {
		t.Fatalf("open A: %v", err)
	}
	storeB, err := open(keyB)
	if err != nil {
		t.Fatalf("open B: %v", err)
	}
	if err := storeA.SaveSession("notes", []models.Message{{Role: "user", Content: "a"}}); err != nil {
		t.Fatalf("save A: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, keyA, "sessions", "notes.json")); err != nil {
		t.Fatalf("A's session is not under its own directory: %v", err)
	}
	names, err := storeB.ListSessions()
	if err != nil {
		t.Fatalf("list B: %v", err)
	}
	if len(names) != 0 {
		t.Fatalf("B sees %v", names)
	}
}

// Keys are SHA-512 digests; a store an earlier version created under a
// SHA-256 digest still opens, and the probe finds it without creating
// anything.
func TestPrincipalSessionFactory_BothDigestLengthsAndProbe(t *testing.T) {
	root := t.TempDir()
	open := principalSessionFactory(root, zap.NewNop())
	exists := principalStoreProbe(root)
	current, earlier := strings.Repeat("c", 128), strings.Repeat("d", 64)
	for _, key := range []string{current, earlier} {
		if exists(key) {
			t.Fatalf("%d-character key reported before its store was created", len(key))
		}
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Fatalf("the probe created %v", entries)
	}
	for _, key := range []string{current, earlier} {
		store, err := open(key)
		if err != nil {
			t.Fatalf("open %d-character key: %v", len(key), err)
		}
		if err := store.SaveSession("s", []models.Message{{Role: "user", Content: "x"}}); err != nil {
			t.Fatal(err)
		}
		if !exists(key) {
			t.Fatalf("%d-character key not found after its store was created", len(key))
		}
	}
	for _, key := range []string{"", "..", strings.Repeat("c", 127), strings.Repeat("c", 96), strings.Repeat("C", 128)} {
		if exists(key) {
			t.Errorf("probe accepted %q", key)
		}
		if _, err := open(key); err == nil {
			t.Errorf("factory accepted %q", key)
		}
	}
	// A file is not a store.
	if err := os.WriteFile(filepath.Join(root, strings.Repeat("e", 128)), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if exists(strings.Repeat("e", 128)) {
		t.Error("a regular file was reported as a store")
	}
	t.Setenv("HOME", t.TempDir())
	if serverPrincipalStoreProbe() == nil {
		t.Error("no probe for the server's principals root")
	}
}

func TestPrincipalSessionFactory_RefusesNonDigestKeys(t *testing.T) {
	root := t.TempDir()
	open := principalSessionFactory(root, zap.NewNop())
	for _, key := range []string{"", "..", "../../etc", strings.Repeat("A", 64), strings.Repeat("a", 63), strings.Repeat("a", 63) + "/"} {
		if _, err := open(key); err == nil {
			t.Errorf("key %q accepted", key)
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read root: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("refused keys created directories: %v", entries)
	}
}
