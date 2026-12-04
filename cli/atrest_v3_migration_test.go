/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cli

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diillson/chatcli/cli/agent/park"
	"github.com/diillson/chatcli/pkg/atrest"
	"go.uber.org/zap"
	"golang.org/x/crypto/hkdf"
)

// sealVersionTwo is a frozen copy of how releases before format version 3
// sealed a payload with a random secret: AES-256-GCM under
// HKDF-SHA256(SHA-256(secret)), bound to "v2\x00<rel>\x00<tenant>". It
// shares no code with pkg/atrest, so these tests hold the stores an
// upgraded installation really has on disk.
func sealVersionTwo(t *testing.T, secret, rel string, plain []byte) []byte {
	t.Helper()
	master := sha256.Sum256([]byte(secret))
	key := make([]byte, 32)
	if _, err := io.ReadFull(hkdf.New(sha256.New, master[:], nil, []byte("chatcli-session-encryption")), key); err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		t.Fatal(err)
	}
	var aad []byte
	if rel != "" {
		aad = []byte("v2\x00" + rel + "\x00")
	}
	out := append([]byte("CHATCLI_ENC_v2\n"), nonce...)
	return gcm.Seal(out, nonce, plain, aad)
}

// An installation sealed by a release that wrote format version 2 is moved
// to the current format once, in the background: every store keeps its
// content and its modification time, and the marker then names the format.
func TestAtRestMigration_MovesVersionTwoStoresToTheCurrentFormat(t *testing.T) {
	root := t.TempDir()
	park.SetBaseDir(filepath.Join(root, "parked"))
	t.Cleanup(func() { park.SetBaseDir("") })
	history := filepath.Join(root, "history")
	t.Setenv("HISTORY_FILE", history)
	// The default key is 64 hex characters; built here so no key-shaped
	// literal sits in the source.
	secret := strings.Repeat("0123456789abcdef", 4)
	useDefaultKey(t, secret)

	session := filepath.Join(root, "sessions", "old.json")
	journal := filepath.Join(root, "transcripts", "tr-old.jsonl")
	line := func(rel, plain string) string {
		return "enc:" + base64.StdEncoding.EncodeToString(sealVersionTwo(t, secret, rel, []byte(plain)))
	}
	writeOld(t, session, string(sealVersionTwo(t, secret, "sessions/old.json", []byte(`{"name":"old"}`))))
	writeOld(t, journal, line("transcripts/tr-old.jsonl", `{"kind":"msg","n":1}`)+"\n"+line("transcripts/tr-old.jsonl", `{"kind":"msg","n":2}`)+"\n")
	writeOld(t, history, line("", "first prompt")+"\n"+line("", "second prompt")+"\n")
	before, _ := os.Stat(session)

	cli := &ChatCLI{logger: zap.NewNop(), stateRoot: root, historyManager: NewHistoryManager(zap.NewNop())}
	// The marker a version-2 release left: the key fingerprint alone.
	if err := os.WriteFile(cli.atRestMarkerPath(), []byte(atrest.KeyFingerprint()+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if cli.atRestSealedWithCurrentKey() {
		t.Fatal("a marker without the format label must not count as migrated")
	}
	if !cli.dataOpensWith(secret) || cli.dataOpensWith(strings.Repeat("f", 64)) {
		t.Fatal("the version-2 marker must still tell the keys apart")
	}

	cli.startAtRestMigration()
	rep := waitMigration(t, cli)
	if len(rep.Errors) != 0 || rep.Deferred != 0 || rep.Rewritten != 3 || rep.Lines != 4 {
		t.Fatalf("unexpected migration report: %+v", rep)
	}

	raw, _ := os.ReadFile(session)
	if !atrest.IsCurrentFormat(raw) {
		t.Fatal("the session is not in the current format")
	}
	if plain, err := atrest.ReadFile(session); err != nil || string(plain) != `{"name":"old"}` {
		t.Fatalf("session content after the migration: %q %v", plain, err)
	}
	if after, _ := os.Stat(session); !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("the migration must keep the modification time")
	}
	for path, want := range map[string]string{
		journal: `{"kind":"msg","n":1}` + "\n" + `{"kind":"msg","n":2}` + "\n",
		history: "first prompt\nsecond prompt\n",
	} {
		data, _ := os.ReadFile(path)
		if !allLinesCurrent(path, "enc:") {
			t.Fatalf("%s still holds lines of an earlier format", filepath.Base(path))
		}
		opened, err := atrest.OpenLines(path, data, "enc:", path == journal)
		if err != nil || string(opened) != want {
			t.Fatalf("%s content after the migration: %q %v", filepath.Base(path), opened, err)
		}
	}

	marker, _ := os.ReadFile(cli.atRestMarkerPath())
	if strings.TrimSpace(string(marker)) != atrest.SealedMarker() || !cli.atRestSealedWithCurrentKey() {
		t.Fatalf("marker after the migration: %q", marker)
	}
	if !cli.dataOpensWith(secret) || cli.dataOpensWith(strings.Repeat("f", 64)) {
		t.Fatal("the new marker must still tell the keys apart")
	}

	// A second start finds the marker and does not walk the stores again.
	cli2 := &ChatCLI{logger: zap.NewNop(), stateRoot: root, historyManager: NewHistoryManager(zap.NewNop())}
	cli2.startAtRestMigration()
	if running, done, _, _ := cli2.atRestMigrationState.snapshot(); running || done {
		t.Fatal("a migrated installation must not run the pass again")
	}
}

// Without a marker, the key check samples a sealed store of any format.
func TestAtRestDataOpensWith_SamplesVersionTwoStores(t *testing.T) {
	root := t.TempDir()
	park.SetBaseDir(filepath.Join(root, "parked"))
	t.Cleanup(func() { park.SetBaseDir("") })
	t.Setenv(atrest.EnvKey, "")
	right := strings.Repeat("a1", 32)
	session := filepath.Join(root, "sessions", "s.json")
	writeOld(t, session, string(sealVersionTwo(t, right, "sessions/s.json", []byte(`{}`))))
	cli := &ChatCLI{logger: zap.NewNop(), stateRoot: root}
	if !holdsSealedData(session, "s.json") || sealedInCurrentFormat(session, "s.json") {
		t.Fatal("a version-2 store is sealed data, not the current format")
	}
	if !cli.dataOpensWith(right) || cli.dataOpensWith(strings.Repeat("b2", 32)) {
		t.Fatal("the version-2 store did not tell the keys apart")
	}
	if holdsSealedData(filepath.Join(root, "sessions", "missing.json"), "missing.json") {
		t.Fatal("a missing file holds nothing")
	}
}
