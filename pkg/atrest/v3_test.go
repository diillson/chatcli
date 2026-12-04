/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package atrest

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha512"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	xhkdf "golang.org/x/crypto/hkdf"
)

const v3TestSecret = "0123456789abcdef0123456789abcdef-long-random-key"

// sealV2ForTest writes a payload the way releases before version 3 did.
func sealV2ForTest(t *testing.T, secret, path string, plain []byte) []byte {
	t.Helper()
	enc, err := v2Encryptor(secret)
	if err != nil {
		t.Fatal(err)
	}
	var aad []byte
	if path != "" {
		aad = aadFor(v2Label, path)
	}
	out, err := enc.encryptV2(plain, aad)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestV3_LayoutAndIndependentDerivation opens a sealed payload with a
// derivation written from the format description alone (another HKDF
// implementation, no code shared with the package), so a change to the
// layout or to the derivation cannot pass unnoticed.
func TestV3_LayoutAndIndependentDerivation(t *testing.T) {
	t.Setenv(EnvKey, v3TestSecret)
	path := "/home/u/.chatcli/sessions/work.json"
	sealed, err := SealAt(path, []byte("payload"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(sealed, []byte("CHATCLI_ENC_v3\n")) {
		t.Fatalf("header: %q", sealed[:15])
	}
	body := sealed[len("CHATCLI_ENC_v3\n"):]
	if want := 32 + len("payload") + 16; len(body) != want {
		t.Fatalf("body is %d bytes, want salt+ciphertext+tag = %d", len(body), want)
	}
	master := sha512.Sum512([]byte(v3TestSecret))
	okm := make([]byte, 44)
	if _, err := io.ReadFull(xhkdf.New(sha512.New, master[:], body[:32], []byte("chatcli-atrest-v3")), okm); err != nil {
		t.Fatal(err)
	}
	block, _ := aes.NewCipher(okm[:32])
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, okm[32:], body[32:], []byte("v3\x00sessions/work.json\x00"))
	if err != nil || string(plain) != "payload" {
		t.Fatalf("independent open: %q %v", plain, err)
	}
}

func TestV3_EveryPayloadHasItsOwnKey(t *testing.T) {
	t.Setenv(EnvKey, v3TestSecret)
	a, _ := Seal([]byte("same"))
	b, _ := Seal([]byte("same"))
	saltA, saltB := a[len(MagicV3):len(MagicV3)+v3SaltSize], b[len(MagicV3):len(MagicV3)+v3SaltSize]
	if bytes.Equal(saltA, saltB) {
		t.Fatal("two payloads share a salt")
	}
	master, _ := v3Master(v3TestSecret)
	_, nonceA, _ := v3AEAD(master, saltA)
	_, nonceB, _ := v3AEAD(master, saltB)
	if bytes.Equal(nonceA, nonceB) || bytes.Equal(a[len(MagicV3)+v3SaltSize:], b[len(MagicV3)+v3SaltSize:]) {
		t.Fatal("two payloads of the same plaintext must not share nonce or ciphertext")
	}
}

func TestV3_TamperingFailsClosed(t *testing.T) {
	t.Setenv(EnvKey, v3TestSecret)
	path := "/x/.chatcli/memory/facts.json"
	sealed, _ := SealAt(path, []byte("facts"))
	for _, at := range []int{len(MagicV3), len(MagicV3) + v3SaltSize, len(sealed) - 1} {
		bad := append([]byte(nil), sealed...)
		bad[at] ^= 1
		if _, err := OpenAt(path, bad); err == nil {
			t.Fatalf("payload with byte %d flipped must not open", at)
		}
	}
	if _, err := OpenAt(path, sealed[:len(MagicV3)+v3SaltSize-1]); err == nil {
		t.Fatal("a payload cut inside the salt must not open")
	}
	if _, err := openV3(v3TestSecret, []byte("plain"), nil); err == nil {
		t.Fatal("openV3 must refuse a payload without the header")
	}
	if _, err := sealV3("", []byte("x"), nil); err == nil {
		t.Fatal("an empty secret must not seal")
	}
	// A version-2 binding does not open a version-3 payload: the label is
	// part of what is authenticated.
	if _, err := openV3(v3TestSecret, sealed, aadFor(v2Label, path)); err == nil {
		t.Fatal("the format label must be authenticated")
	}
}

// TestV3_VersionTwoStoresKeepOpeningAndMoveForward is the migration
// contract: what a release before version 3 wrote opens untouched, is not
// "current", and a reseal rewrites it in the current format with nothing
// lost.
func TestV3_VersionTwoStoresKeepOpeningAndMoveForward(t *testing.T) {
	t.Setenv(EnvKey, v3TestSecret)
	dir := filepath.Join(t.TempDir(), ".chatcli", "sessions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "s.json")
	v2 := sealV2ForTest(t, v3TestSecret, path, []byte(`{"turns":3}`))
	if err := os.WriteFile(path, v2, 0o600); err != nil {
		t.Fatal(err)
	}
	if !IsEncrypted(v2) || IsCurrentFormat(v2) {
		t.Fatal("a version-2 payload is sealed but not the current format")
	}
	if plain, err := OpenAt(path, v2); err != nil || string(plain) != `{"turns":3}` {
		t.Fatalf("version 2 must open: %q %v", plain, err)
	}
	if plain, err := ReadFile(path); err != nil || string(plain) != `{"turns":3}` {
		t.Fatalf("ReadFile on version 2: %q %v", plain, err)
	}
	if !OpensWith(v3TestSecret, path, v2) || OpensWith("another-secret-of-more-than-32-characters", path, v2) {
		t.Fatal("OpensWith must tell the sealing key apart on version 2")
	}
	if sealedWithCurrentKeyAt(path, v2) {
		t.Fatal("version 2 under the current key still needs a reseal")
	}
	changed, err := ResealFile(path)
	if err != nil || !changed {
		t.Fatalf("reseal: %v %v", changed, err)
	}
	raw, _ := os.ReadFile(path)
	if !IsCurrentFormat(raw) {
		t.Fatal("resealed file must be the current format")
	}
	if plain, err := OpenAt(path, raw); err != nil || string(plain) != `{"turns":3}` {
		t.Fatalf("resealed content: %q %v", plain, err)
	}
	if !OpensWith(v3TestSecret, path, raw) || OpensWith("another-secret-of-more-than-32-characters", path, raw) {
		t.Fatal("OpensWith must tell the sealing key apart on version 3")
	}
	if changed, _ := ResealFile(path); changed {
		t.Fatal("a current file is not rewritten again")
	}
	// An unbound version-2 payload (the prompt history) opens too.
	if plain, err := Open(sealV2ForTest(t, v3TestSecret, "", []byte("ls -la"))); err != nil || string(plain) != "ls -la" {
		t.Fatalf("unbound version 2: %q %v", plain, err)
	}
}

func TestV3_JournalLinesMoveForward(t *testing.T) {
	t.Setenv(EnvKey, v3TestSecret)
	dir := filepath.Join(t.TempDir(), ".chatcli", "transcripts")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "t.jsonl")
	const prefix = "enc:"
	old := prefix + base64.StdEncoding.EncodeToString(sealV2ForTest(t, v3TestSecret, path, []byte(`{"n":1}`)))
	if err := os.WriteFile(path, []byte(old+"\n"+`{"n":2}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	n, err := SealLines(path, prefix, true)
	if err != nil || n != 2 {
		t.Fatalf("both lines must be rewritten: %d %v", n, err)
	}
	data, _ := os.ReadFile(path)
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		raw, derr := base64.StdEncoding.DecodeString(strings.TrimPrefix(line, prefix))
		if derr != nil || !IsCurrentFormat(raw) {
			t.Fatalf("line is not the current format: %q", line)
		}
	}
	opened, err := OpenLines(path, data, prefix, true)
	if err != nil || string(opened) != `{"n":1}`+"\n"+`{"n":2}`+"\n" {
		t.Fatalf("journal content: %q %v", opened, err)
	}
	if n, _ := SealLines(path, prefix, true); n != 0 {
		t.Fatal("a current journal is not rewritten again")
	}
}

func TestV3_RetiredKeyStillOpens(t *testing.T) {
	t.Setenv(EnvKey, v3TestSecret)
	path := "/x/.chatcli/memory/facts.json"
	sealed, _ := SealAt(path, []byte("rotated"))
	t.Setenv(EnvKey, "a-new-secret-of-more-than-thirty-two-chars")
	if _, err := OpenAt(path, sealed); err == nil {
		t.Fatal("the new key alone must not open a payload of the old one")
	}
	t.Setenv(EnvPreviousKeys, v3TestSecret)
	if plain, err := OpenAt(path, sealed); err != nil || string(plain) != "rotated" {
		t.Fatalf("retired key: %q %v", plain, err)
	}
	if sealedWithCurrentKeyAt(path, sealed) {
		t.Fatal("sealed with the retired key is not current")
	}
}

func TestV3_PassphraseIsStretchedByBothFunctions(t *testing.T) {
	short, err := v3Master("hunter2")
	if err != nil || len(short) != sha512.Size {
		t.Fatalf("stretched master: %d bytes, %v", len(short), err)
	}
	direct := sha512.Sum512([]byte("hunter2"))
	if bytes.Equal(short, direct[:]) {
		t.Fatal("a passphrase must not be used as a bare hash")
	}
	again, _ := v3Master("hunter2")
	other, _ := v3Master("hunter3")
	if !bytes.Equal(short, again) || bytes.Equal(short, other) {
		t.Fatal("the stretch must be deterministic per passphrase")
	}
	long := strings.Repeat("k", ShortSecretBytes)
	sum := sha512.Sum512([]byte(long))
	if m, _ := v3Master(long); !bytes.Equal(m, sum[:]) {
		t.Fatal("a random secret of full length is hashed, not stretched")
	}
	if _, err := v3Master(""); err == nil {
		t.Fatal("an empty secret has no master")
	}
}

func TestV3_OffKeepsOpeningWhatWasSealed(t *testing.T) {
	t.Setenv(EnvKey, v3TestSecret)
	sealed, _ := Seal([]byte("kept"))
	SetKeyProvider(func() (string, string, error) { return v3TestSecret, "test", nil })
	t.Cleanup(func() { SetKeyProvider(nil) })
	t.Setenv(EnvKey, "off")
	if out, _ := Seal([]byte("new")); string(out) != "new" {
		t.Fatal("off must stop sealing new writes")
	}
	if out, _ := SealAt("/x/.chatcli/sessions/s.json", []byte("new")); string(out) != "new" {
		t.Fatal("off must stop sealing bound writes")
	}
	if plain, err := Open(sealed); err != nil || string(plain) != "kept" {
		t.Fatalf("sealed before off must keep opening: %q %v", plain, err)
	}
}
