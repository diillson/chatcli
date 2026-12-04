/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package atrest

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestRecoveryFile_RoundTripAndWrongPassphrase(t *testing.T) {
	key := "0f0e0d0c0b0a09080706050403020100f0e0d0c0b0a090807060504030201000"
	data, err := SealRecoveryKey(key, "correct horse battery", "abcd1234")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), key) {
		t.Fatal("the recovery file holds the key in clear")
	}
	got, err := OpenRecoveryKey(data, "correct horse battery")
	if err != nil || got != key {
		t.Fatalf("OpenRecoveryKey = %q, %v", got, err)
	}
	if _, err := OpenRecoveryKey(data, "wrong horse battery"); !errors.Is(err, ErrRecoveryPassphrase) {
		t.Fatalf("a wrong passphrase opened the file: %v", err)
	}
	other, _ := SealRecoveryKey(key, "correct horse battery", "abcd1234")
	if string(other) == string(data) {
		t.Fatal("two recovery files are identical: salt or nonce reused")
	}
}

func TestRecoveryFile_RejectsShortPassphraseAndTampering(t *testing.T) {
	if _, err := SealRecoveryKey("k", "short", ""); err == nil {
		t.Fatal("a short passphrase was accepted")
	}
	data, err := SealRecoveryKey("some-recovery-key-value", "a long enough passphrase", "fp01")
	if err != nil {
		t.Fatal(err)
	}
	var f map[string]any
	_ = json.Unmarshal(data, &f)
	f["fingerprint"] = "fp02"
	tampered, _ := json.Marshal(f)
	if _, err := OpenRecoveryKey(tampered, "a long enough passphrase"); !errors.Is(err, ErrRecoveryPassphrase) {
		t.Fatalf("a modified file opened: %v", err)
	}
	f["fingerprint"] = "fp01"
	f["memory_kib"] = 64 * 1024 * 1024
	huge, _ := json.Marshal(f)
	if _, err := OpenRecoveryKey(huge, "a long enough passphrase"); err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Fatalf("an oversized KDF parameter was not refused: %v", err)
	}
	if _, err := OpenRecoveryKey([]byte("not json"), "x"); err == nil {
		t.Fatal("garbage parsed as a recovery file")
	}
}

func TestRecoveryFile_RefusesMalformedFiles(t *testing.T) {
	if _, err := SealRecoveryKey("", "a long enough passphrase", ""); err == nil {
		t.Fatal("an empty key was sealed")
	}
	data, err := SealRecoveryKey("recovery-key-value", "a long enough passphrase", "")
	if err != nil {
		t.Fatal(err)
	}
	mutate := func(field string, value any) []byte {
		var f map[string]any
		_ = json.Unmarshal(data, &f)
		f[field] = value
		out, _ := json.Marshal(f)
		return out
	}
	cases := map[string][]byte{
		"format":  mutate("format", "something-else"),
		"kdf":     mutate("kdf", "scrypt"),
		"time":    mutate("time", 0),
		"threads": mutate("threads", 0),
		"salt":    mutate("salt", []byte("short")),
		"nonce":   mutate("nonce", []byte("bad")),
	}
	for name, file := range cases {
		if _, err := OpenRecoveryKey(file, "a long enough passphrase"); err == nil {
			t.Errorf("%s: a malformed recovery file opened", name)
		}
	}
}

// sealRecoveryV1ForTest writes a recovery file the way releases before
// version 2 did: Argon2id alone, 16-byte salt.
func sealRecoveryV1ForTest(t *testing.T, key, passphrase, fingerprint string) []byte {
	t.Helper()
	f := recoveryFile{
		Format: RecoveryFileFormat, KDF: recoveryKDFV1,
		Time: recoveryTime, Memory: recoveryMemory, Threads: recoveryThreads,
		Salt: []byte("0123456789abcdef"), Fingerprint: fingerprint,
	}
	gcm, err := recoveryAEAD(passphrase, f)
	if err != nil {
		t.Fatal(err)
	}
	f.Nonce = make([]byte, gcm.NonceSize())
	f.Ciphertext = gcm.Seal(nil, f.Nonce, []byte(key), recoveryAAD(f))
	out, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRecoveryFile_VersionOneKeepsOpening(t *testing.T) {
	v1 := sealRecoveryV1ForTest(t, "the-recovery-key", "a long enough passphrase", "fp01")
	got, err := OpenRecoveryKey(v1, "a long enough passphrase")
	if err != nil || got != "the-recovery-key" {
		t.Fatalf("version 1 recovery file: %q %v", got, err)
	}
	if _, err := OpenRecoveryKey(v1, "another long passphrase"); !errors.Is(err, ErrRecoveryPassphrase) {
		t.Fatalf("version 1 with a wrong passphrase: %v", err)
	}
}

func TestRecoveryFile_WritesVersionTwoBoundToItsParameters(t *testing.T) {
	data, err := SealRecoveryKey("recovery-key-value", "a long enough passphrase", "fp01")
	if err != nil {
		t.Fatal(err)
	}
	var f recoveryFile
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	if f.Format != RecoveryFileFormatV2 || f.KDF != "argon2id+pbkdf2-hmac-sha512" || f.Iterations != recoveryIterations || len(f.Salt) != 32 {
		t.Fatalf("unexpected version 2 header: %+v", f)
	}
	mutate := func(field string, value any) []byte {
		var m map[string]any
		_ = json.Unmarshal(data, &m)
		m[field] = value
		out, _ := json.Marshal(m)
		return out
	}
	cases := map[string][]byte{
		"fewer iterations (authenticated)": mutate("pbkdf2_iterations", 200_000),
		"iterations below the floor":       mutate("pbkdf2_iterations", 1),
		"iterations above the ceiling":     mutate("pbkdf2_iterations", recoveryMaxIterations+1),
		"version 1 label on a v2 file":     mutate("format", RecoveryFileFormat),
		"version 1 kdf on a v2 file":       mutate("kdf", "argon2id"),
		"oversized salt":                   mutate("salt", make([]byte, 65)),
	}
	for name, file := range cases {
		if _, err := OpenRecoveryKey(file, "a long enough passphrase"); err == nil {
			t.Errorf("%s: the file opened", name)
		}
	}
	// A version 1 file may not carry a PBKDF2 parameter.
	var v1 map[string]any
	_ = json.Unmarshal(sealRecoveryV1ForTest(t, "k", "a long enough passphrase", ""), &v1)
	v1["pbkdf2_iterations"] = 600_000
	bad, _ := json.Marshal(v1)
	if _, err := OpenRecoveryKey(bad, "a long enough passphrase"); err == nil {
		t.Error("a version 1 file with iterations opened")
	}
}
