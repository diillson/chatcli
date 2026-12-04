/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package update

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diillson/chatcli/pkg/pqsign"
)

// stageTarget writes a fake current binary and returns its path.
func stageTarget(t *testing.T) string {
	t.Helper()
	target := filepath.Join(t.TempDir(), "chatcli")
	if err := os.WriteFile(target, []byte("old binary"), 0o755); err != nil { // #nosec G306 -- test binary
		t.Fatal(err)
	}
	return target
}

func assertUntouched(t *testing.T, target string) {
	t.Helper()
	got, err := os.ReadFile(target) // #nosec G304 -- test temp path
	if err != nil || string(got) != "old binary" {
		t.Fatalf("current binary must stay untouched, got %q, %v", got, err)
	}
	leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(target), ".chatcli-update-*"))
	if len(leftovers) != 0 {
		t.Fatalf("staging files left behind: %v", leftovers)
	}
}

// releaseFixture returns a checksums manifest for a binary on this platform.
func releaseFixture(t *testing.T, binary string) (asset, checksums string) {
	t.Helper()
	asset, err := AssetName()
	if err != nil {
		t.Skipf("no release asset for this platform: %v", err)
	}
	return asset, fmt.Sprintf("%s  %s\n", sha512Hex(binary), asset)
}

func TestSelfReplaceRefusesWithoutEmbeddedKeys(t *testing.T) {
	const bin = "attacker binary"
	asset, checksums := releaseFixture(t, bin)
	installReleaseKeys(t)
	hits := serveRelease(t, "v2.0.0", checksums, nil, map[string]string{asset: bin})

	target := stageTarget(t)
	if err := SelfReplace(context.Background(), target, "v2.0.0"); !errors.Is(err, ErrNoReleaseKeys) {
		t.Fatalf("want ErrNoReleaseKeys, got %v", err)
	}
	if *hits != 0 {
		t.Fatal("nothing may be downloaded without an embedded key")
	}
	assertUntouched(t, target)
}

// The shipped placeholder list is empty, so a build without the real key
// fails closed rather than trusting the checksums alone.
func TestShippedReleaseKeysFailClosedWhenEmpty(t *testing.T) {
	if len(releaseSigningKeys) == 0 {
		if _, err := trustedReleaseKeys(); !errors.Is(err, ErrNoReleaseKeys) {
			t.Fatalf("empty key list must yield ErrNoReleaseKeys, got %v", err)
		}
		return
	}
	keys, err := trustedReleaseKeys()
	if err != nil {
		t.Fatalf("embedded release keys must all decode: %v", err)
	}
	for i, k := range keys {
		if !k.Hybrid() {
			t.Fatalf("embedded release key %d must have both halves", i)
		}
	}
}

func TestSelfReplaceRefusesMissingSignature(t *testing.T) {
	const bin = "attacker binary"
	asset, checksums := releaseFixture(t, bin)
	installTestReleaseKey(t)
	hits := serveRelease(t, "v2.0.0", checksums, nil, map[string]string{asset: bin})

	target := stageTarget(t)
	err := SelfReplace(context.Background(), target, "v2.0.0")
	var unavailable *SignatureUnavailableError
	if !errors.As(err, &unavailable) {
		t.Fatalf("want SignatureUnavailableError, got %v", err)
	}
	if *hits != 0 {
		t.Fatal("the binary must not be downloaded before the checksums verify")
	}
	assertUntouched(t, target)
}

// TestSelfReplaceRefusesForgedChecksums is the core regression: a
// checksums manifest rewritten next to a swapped binary (the --clobber attack)
// carries a hash that matches the swapped binary, so only the signature
// stands between it and the user.
func TestSelfReplaceRefusesForgedChecksums(t *testing.T) {
	const genuine = "genuine binary"
	const forged = "attacker binary"
	asset, genuineSums := releaseFixture(t, genuine)
	_, forgedSums := releaseFixture(t, forged)
	pub, priv := installTestReleaseKey(t)
	sigOfGenuine := signManifest(t, priv, genuineSums)

	otherPriv, err := pqsign.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	sigByOtherKey := signManifest(t, otherPriv, forgedSums)

	// Each half alone, valid under the trusted key's own half, is what an
	// attacker who broke one algorithm could produce: the other half then
	// comes from a key of their own.
	edOnly := pqsign.PrivateKey{Ed25519: priv.Ed25519, MLDSA: otherPriv.MLDSA}
	mlOnly := pqsign.PrivateKey{Ed25519: otherPriv.Ed25519, MLDSA: priv.MLDSA}
	forgedWith := func(k pqsign.PrivateKey) string {
		// Sign as the mixed key, then present the result as the trusted
		// key's signature: the statement names another key, so neither
		// half verifies under the trusted pair.
		return signManifest(t, k, forgedSums)
	}
	// The legacy format: a bare base64 Ed25519 signature over the file, as
	// checksums.txt.sig carries. Valid for older binaries, never here.
	legacy := legacyEd25519Signature(priv, forgedSums)
	lines := strings.Split(strings.TrimSpace(signManifest(t, priv, forgedSums)), "\n")

	cases := map[string]string{
		"signature of the genuine file":     sigOfGenuine,
		"signature by an untrusted key":     sigByOtherKey,
		"only the Ed25519 key is genuine":   forgedWith(edOnly),
		"only the ML-DSA-87 key is genuine": forgedWith(mlOnly),
		"legacy Ed25519-only signature":     legacy,
		"ML-DSA half stripped":              lines[0] + "\n" + lines[1] + "\n",
		"Ed25519 half stripped":             lines[0] + "\n" + lines[2] + "\n",
		"malformed signature":               "not base64 at all",
		"empty signature":                   "",
		"truncated signature":               sigOfGenuine[:40],
	}
	if !pub.Hybrid() {
		t.Fatal("the test release key must be hybrid")
	}
	for name, sig := range cases {
		t.Run(name, func(t *testing.T) {
			sig := sig
			hits := serveRelease(t, "v2.0.0", forgedSums, &sig, map[string]string{asset: forged})
			target := stageTarget(t)
			err := SelfReplace(context.Background(), target, "v2.0.0")
			var invalid *SignatureInvalidError
			if !errors.As(err, &invalid) {
				t.Fatalf("want SignatureInvalidError, got %v", err)
			}
			if *hits != 0 {
				t.Fatal("the binary must not be downloaded before the checksums verify")
			}
			assertUntouched(t, target)
		})
	}
}

// Rotation: any embedded key verifying is enough.
func TestSelfReplaceAcceptsAnyEmbeddedKey(t *testing.T) {
	const bin = "new binary"
	asset, checksums := releaseFixture(t, bin)
	oldPriv, err := pqsign.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	newPriv, err := pqsign.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	installReleaseKeys(t, oldPriv.Public(), newPriv.Public())
	sig := signManifest(t, newPriv, checksums)
	serveRelease(t, "v2.0.0", checksums, &sig, map[string]string{asset: bin})

	target := stageTarget(t)
	if err := SelfReplace(context.Background(), target, "v2.0.0"); err != nil {
		t.Fatalf("SelfReplace: %v", err)
	}
	if got, _ := os.ReadFile(target); string(got) != bin { // #nosec G304 -- test temp path
		t.Fatalf("binary not replaced: %q", got)
	}
}

func TestTrustedReleaseKeysRejectsMalformedEntry(t *testing.T) {
	good, err := pqsign.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	enc := encodeReleaseKey(good.Public())
	cases := map[string]releaseKey{
		"Ed25519 half of the wrong size": {Ed25519: "c2hvcnQ=", MLDSA87: enc.MLDSA87},
		"Ed25519 half not base64":        {Ed25519: "***", MLDSA87: enc.MLDSA87},
		"ML-DSA half missing":            {Ed25519: enc.Ed25519},
		"ML-DSA half of the wrong size":  {Ed25519: enc.Ed25519, MLDSA87: "c2hvcnQ="},
		"ML-DSA half not base64":         {Ed25519: enc.Ed25519, MLDSA87: "***"},
	}
	for name, bad := range cases {
		orig := releaseSigningKeys
		releaseSigningKeys = []releaseKey{enc, bad}
		_, kerr := trustedReleaseKeys()
		verr := VerifyReleaseChecksums([]byte("x"), []byte("y"))
		releaseSigningKeys = orig
		if kerr == nil || verr == nil {
			t.Errorf("%s: a malformed embedded key must be a hard error", name)
		}
	}
}

func TestSelfReplaceRejectsMalformedTag(t *testing.T) {
	installTestReleaseKey(t)
	hits := serveRelease(t, "v2.0.0", "x", nil, nil)
	target := stageTarget(t)
	for _, tag := range []string{"v999.0.0/../../..", "2.0.0/../../x", "2.0", "", "v2.0.0?x=1"} {
		err := SelfReplace(context.Background(), target, tag)
		var invalid *InvalidTagError
		if !errors.As(err, &invalid) {
			t.Fatalf("tag %q: want InvalidTagError, got %v", tag, err)
		}
		if _, err := ManualDownloadURL(tag); !errors.As(err, &invalid) {
			t.Fatalf("ManualDownloadURL(%q): want InvalidTagError, got %v", tag, err)
		}
	}
	if *hits != 0 {
		t.Fatal("no request may be made for a malformed tag")
	}
	assertUntouched(t, target)
}

// legacyEd25519Signature is the earlier signature format: the standard
// base64 of a bare Ed25519 signature over the file.
func legacyEd25519Signature(priv pqsign.PrivateKey, content string) string {
	return base64.StdEncoding.EncodeToString(ed25519.Sign(priv.Ed25519, []byte(content)))
}

// TestVerifyReleaseChecksums_IsTheUpdatersCheck covers the entry point the
// release workflow calls before publishing.
func TestVerifyReleaseChecksums_IsTheUpdatersCheck(t *testing.T) {
	_, priv := installTestReleaseKey(t)
	const manifest = "digest  chatcli-linux-amd64\n"
	sig := signManifest(t, priv, manifest)
	if err := VerifyReleaseChecksums([]byte(manifest), []byte(sig)); err != nil {
		t.Fatalf("a manifest signed by the embedded key must verify: %v", err)
	}
	if err := VerifyReleaseChecksums([]byte(manifest+"x"), []byte(sig)); !errors.Is(err, errUntrustedSignature) {
		t.Fatalf("a changed manifest: %v", err)
	}
	if err := VerifyReleaseChecksums([]byte(manifest), []byte(legacyEd25519Signature(priv, manifest))); !errors.Is(err, errMalformedSignature) {
		t.Fatalf("the legacy signature format: %v", err)
	}
	installReleaseKeys(t)
	if err := VerifyReleaseChecksums([]byte(manifest), []byte(sig)); !errors.Is(err, ErrNoReleaseKeys) {
		t.Fatalf("no embedded key: %v", err)
	}
}
