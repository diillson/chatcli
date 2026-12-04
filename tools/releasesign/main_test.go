/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diillson/chatcli/pkg/pqsign"
	"github.com/diillson/chatcli/update"
)

func TestKeygenSignVerifyRoundTrip(t *testing.T) {
	var seedOut, pubOut bytes.Buffer
	if code := run([]string{"keygen"}, os.Getenv, &seedOut, &pubOut); code != 0 {
		t.Fatalf("keygen exit %d", code)
	}
	seedB64 := strings.TrimSpace(seedOut.String())
	pubB64 := strings.TrimSpace(pubOut.String())
	seed, err := base64.StdEncoding.DecodeString(seedB64)
	if err != nil || len(seed) != ed25519.SeedSize {
		t.Fatalf("stdout must carry only the base64 seed, got %q", seedB64)
	}
	if strings.Contains(pubOut.String(), seedB64) {
		t.Fatal("the seed must never reach stderr")
	}
	wantPub := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	if pubB64 != base64.StdEncoding.EncodeToString(wantPub) {
		t.Fatal("stderr must carry the public key of the printed seed")
	}

	dir := t.TempDir()
	file := filepath.Join(dir, "checksums.txt")
	content := []byte("abc  chatcli-linux-amd64\n")
	if err := os.WriteFile(file, content, 0o600); err != nil {
		t.Fatal(err)
	}
	env := func(k string) string {
		if k == seedEnv {
			return seedB64
		}
		return ""
	}
	var errOut bytes.Buffer
	if code := run([]string{"sign", file}, env, &bytes.Buffer{}, &errOut); code != 0 {
		t.Fatalf("sign exit %d: %s", code, errOut.String())
	}
	sigFile, err := os.ReadFile(file + ".sig") // #nosec G304 -- test temp path
	if err != nil {
		t.Fatal(err)
	}
	sig, err := base64.StdEncoding.DecodeString(string(sigFile))
	if err != nil || len(sig) != ed25519.SignatureSize {
		t.Fatalf(".sig must be the bare standard base64 of 64 bytes, got %q", sigFile)
	}
	if !ed25519.Verify(wantPub, content, sig) {
		t.Fatal("signature must cover the exact bytes of the file")
	}

	if code := run([]string{"verify", file, file + ".sig", pubB64}, env, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatal("verify must accept a fresh signature")
	}
	if err := os.WriteFile(file, append(content, 'x'), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"verify", file, file + ".sig", pubB64}, env, &bytes.Buffer{}, &bytes.Buffer{}); code == 0 {
		t.Fatal("verify must reject a modified file")
	}
}

func TestSignRequiresValidSeed(t *testing.T) {
	file := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, seed := range []string{"", "not-base64!", base64.StdEncoding.EncodeToString([]byte("short"))} {
		env := func(string) string { return seed }
		var errOut bytes.Buffer
		if code := run([]string{"sign", file}, env, &bytes.Buffer{}, &errOut); code == 0 {
			t.Fatalf("seed %q must be refused", seed)
		}
		if !strings.Contains(errOut.String(), seedEnv) {
			t.Fatalf("error must name %s, got %q", seedEnv, errOut.String())
		}
	}
	if _, err := os.Stat(file + ".sig"); err == nil {
		t.Fatal("no .sig may be written without a valid seed")
	}
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{nil, {"bogus"}, {"sign"}, {"verify", "a"}, {"keygen", "x"}} {
		if code := run(args, os.Getenv, &bytes.Buffer{}, &bytes.Buffer{}); code != 2 {
			t.Fatalf("args %v: want exit 2, got %d", args, code)
		}
	}
}

func TestHybridKeygenSignAndVerify(t *testing.T) {
	var edSeedOut, edPubOut, mlSeedOut, mlPubOut bytes.Buffer
	if code := run([]string{"keygen"}, os.Getenv, &edSeedOut, &edPubOut); code != 0 {
		t.Fatalf("keygen exit %d", code)
	}
	if code := run([]string{"keygen-mldsa"}, os.Getenv, &mlSeedOut, &mlPubOut); code != 0 {
		t.Fatalf("keygen-mldsa exit %d", code)
	}
	mlSeedB64 := strings.TrimSpace(mlSeedOut.String())
	mlSeed, err := base64.StdEncoding.DecodeString(mlSeedB64)
	if err != nil || len(mlSeed) != pqsign.MLDSASeedSize {
		t.Fatalf("stdout must carry only the base64 ML-DSA seed, got %q", mlSeedB64)
	}
	if strings.Contains(mlPubOut.String(), mlSeedB64) {
		t.Fatal("the seed must never reach stderr")
	}
	edSeed, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(edSeedOut.String()))
	key, err := pqsign.NewPrivateKey(edSeed, mlSeed)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(mlPubOut.String()) != base64.StdEncoding.EncodeToString(key.Public().MLDSA.Bytes()) {
		t.Fatal("stderr must carry the ML-DSA-87 public key of the printed seed")
	}

	file := filepath.Join(t.TempDir(), "checksums-sha512.txt")
	content := []byte("abc  chatcli-linux-amd64\n")
	if err := os.WriteFile(file, content, 0o600); err != nil {
		t.Fatal(err)
	}
	env := func(k string) string {
		switch k {
		case seedEnv:
			return strings.TrimSpace(edSeedOut.String())
		case mldsaSeedEnv:
			return mlSeedB64
		}
		return ""
	}
	var errOut bytes.Buffer
	if code := run([]string{"sign-hybrid", file}, env, &bytes.Buffer{}, &errOut); code != 0 {
		t.Fatalf("sign-hybrid exit %d: %s", code, errOut.String())
	}
	sigFile, err := os.ReadFile(file + ".sig") // #nosec G304 -- test temp path
	if err != nil {
		t.Fatal(err)
	}
	sig, err := pqsign.ParseSignature(sigFile)
	if err != nil {
		t.Fatalf(".sig must be a hybrid signature block: %v", err)
	}
	if err := pqsign.Verify(key.Public(), update.ReleaseChecksumsPurpose, content, sig); err != nil {
		t.Fatalf("the signature must verify under the key of the two seeds: %v", err)
	}

	// The key generated here is not a release key of this source tree, so
	// the updater's own check refuses the signature.
	errOut.Reset()
	if code := run([]string{"verify-embedded", file, file + ".sig"}, env, &bytes.Buffer{}, &errOut); code != 1 {
		t.Fatalf("verify-embedded must refuse a key that is not embedded, exit %d", code)
	}
	if code := run([]string{"verify-embedded", file, filepath.Join(t.TempDir(), "missing.sig")}, env, &bytes.Buffer{}, &errOut); code != 1 {
		t.Fatal("verify-embedded must fail on a missing signature")
	}
	if code := run([]string{"verify-embedded", filepath.Join(t.TempDir(), "missing.txt"), file + ".sig"}, env, &bytes.Buffer{}, &errOut); code != 1 {
		t.Fatal("verify-embedded must fail on a missing manifest")
	}
}

func TestSignHybridRequiresBothSeeds(t *testing.T) {
	file := filepath.Join(t.TempDir(), "checksums-sha512.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	good := base64.StdEncoding.EncodeToString(make([]byte, 32))
	cases := map[string]map[string]string{
		"no seeds":            {},
		"Ed25519 seed only":   {seedEnv: good},
		"ML-DSA seed only":    {mldsaSeedEnv: good},
		"short ML-DSA seed":   {seedEnv: good, mldsaSeedEnv: "c2hvcnQ="},
		"ML-DSA not base64":   {seedEnv: good, mldsaSeedEnv: "***"},
		"short Ed25519 seed":  {seedEnv: "c2hvcnQ=", mldsaSeedEnv: good},
		"missing file (both)": {seedEnv: good, mldsaSeedEnv: good, "file": filepath.Join(t.TempDir(), "nope")},
	}
	for name, vars := range cases {
		target := file
		if f := vars["file"]; f != "" {
			target = f
		}
		var errOut bytes.Buffer
		code := run([]string{"sign-hybrid", target}, func(k string) string { return vars[k] }, &bytes.Buffer{}, &errOut)
		if code != 1 {
			t.Errorf("%s: want exit 1, got %d", name, code)
		}
		if _, err := os.Stat(target + ".sig"); err == nil {
			t.Errorf("%s: no signature may be written", name)
		}
	}
	for _, args := range [][]string{{"keygen-mldsa", "x"}, {"sign-hybrid"}, {"verify-embedded", "a"}} {
		if code := run(args, os.Getenv, &bytes.Buffer{}, &bytes.Buffer{}); code != 2 {
			t.Errorf("%v: want usage exit 2, got %d", args, code)
		}
	}
}
