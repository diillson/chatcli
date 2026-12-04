/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package pqsign

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha512"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"strings"
	"testing"
)

func newKey(t *testing.T) PrivateKey {
	t.Helper()
	k, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestSignVerify_RoundTripAndBothHalvesRequired(t *testing.T) {
	key := newKey(t)
	content := []byte("checksums of a release\n")
	sig, err := Sign(key, "release", content)
	if err != nil {
		t.Fatal(err)
	}
	pub := key.Public()
	if err := Verify(pub, "release", content, sig); err != nil {
		t.Fatalf("a fresh signature must verify: %v", err)
	}

	other := newKey(t)
	otherSig, _ := Sign(other, "release", content)
	cases := map[string]struct {
		key     PublicKey
		purpose string
		content []byte
		sig     Signature
	}{
		"changed content":       {pub, "release", []byte("tampered"), sig},
		"another purpose":       {pub, "plugin", content, sig},
		"another key":           {other.Public(), "release", content, sig},
		"Ed25519 half replaced": {pub, "release", content, Signature{Ed25519: otherSig.Ed25519, MLDSA: sig.MLDSA}},
		"ML-DSA half replaced":  {pub, "release", content, Signature{Ed25519: sig.Ed25519, MLDSA: otherSig.MLDSA}},
		"Ed25519 half flipped":  {pub, "release", content, Signature{Ed25519: flip(sig.Ed25519), MLDSA: sig.MLDSA}},
		"ML-DSA half flipped":   {pub, "release", content, Signature{Ed25519: sig.Ed25519, MLDSA: flip(sig.MLDSA)}},
	}
	for name, c := range cases {
		if err := Verify(c.key, c.purpose, c.content, c.sig); !errors.Is(err, ErrVerification) {
			t.Errorf("%s: want ErrVerification, got %v", name, err)
		}
	}
	for name, s := range map[string]Signature{
		"missing ML-DSA half":  {Ed25519: sig.Ed25519},
		"missing Ed25519 half": {MLDSA: sig.MLDSA},
		"truncated ML-DSA":     {Ed25519: sig.Ed25519, MLDSA: sig.MLDSA[:100]},
	} {
		if err := Verify(pub, "release", content, s); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: want ErrMalformed, got %v", name, err)
		}
	}
}

func flip(b []byte) []byte {
	out := append([]byte(nil), b...)
	out[len(out)/2] ^= 1
	return out
}

// TestStatement_IsWhatBothHalvesSign checks each half on its own with the
// standard library alone, from the statement the package documents. A
// change to the statement or to the ML-DSA context breaks every signature
// already published, and this is the test that says so.
func TestStatement_IsWhatBothHalvesSign(t *testing.T) {
	key := newKey(t)
	content := []byte("payload")
	sig, err := Sign(key, "plugin", content)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha512.Sum512(content)
	msg := []byte("chatcli-signature-v2\nplugin\n" + key.Public().Fingerprint() + "\n" + hex.EncodeToString(sum[:]) + "\n")
	if !ed25519.Verify(key.Public().Ed25519, msg, sig.Ed25519) {
		t.Fatal("the Ed25519 half does not sign the documented statement")
	}
	if err := mldsa.Verify(key.Public().MLDSA, msg, sig.MLDSA, &mldsa.Options{Context: "chatcli/plugin"}); err != nil {
		t.Fatalf("the ML-DSA half does not sign the documented statement: %v", err)
	}
	if err := mldsa.Verify(key.Public().MLDSA, msg, sig.MLDSA, nil); err == nil {
		t.Fatal("the ML-DSA half must be bound to its context")
	}
	if len(sig.MLDSA) != mldsa.MLDSA87SignatureSize || key.Public().MLDSA.Parameters() != mldsa.MLDSA87() {
		t.Fatal("the post-quantum half must be ML-DSA-87")
	}
}

func TestSign_RefusesClassicalKeysAndBadPurposes(t *testing.T) {
	key := newKey(t)
	classical := PrivateKey{Ed25519: key.Ed25519}
	if _, err := Sign(classical, "release", []byte("x")); !errors.Is(err, ErrNotHybrid) {
		t.Fatalf("a classical key must not produce a hybrid signature: %v", err)
	}
	sig, _ := Sign(key, "release", []byte("x"))
	if err := Verify(key.Public().Classical(), "release", []byte("x"), sig); !errors.Is(err, ErrNotHybrid) {
		t.Fatalf("a classical key must not verify a hybrid signature: %v", err)
	}
	for _, purpose := range []string{"", "Release", "a b", "x\ny", strings.Repeat("a", 65)} {
		if _, err := Sign(key, purpose, []byte("x")); err == nil {
			t.Errorf("purpose %q must be refused when signing", purpose)
		}
		if err := Verify(key.Public(), purpose, []byte("x"), sig); err == nil {
			t.Errorf("purpose %q must be refused when verifying", purpose)
		}
	}
}

func TestFingerprint_ClassicalKeepsItsFormAndHybridCoversBothKeys(t *testing.T) {
	a, b := newKey(t), newKey(t)
	classical := a.Public().Classical().Fingerprint()
	if !strings.HasPrefix(classical, "SHA256:") || len(classical) != len("SHA256:")+43 {
		t.Fatalf("classical fingerprint: %q", classical)
	}
	hybrid := a.Public().Fingerprint()
	if !strings.HasPrefix(hybrid, "SHA512:") || len(hybrid) != len("SHA512:")+86 {
		t.Fatalf("hybrid fingerprint: %q", hybrid)
	}
	mixed := PublicKey{Ed25519: a.Public().Ed25519, MLDSA: b.Public().MLDSA}
	if mixed.Fingerprint() == hybrid || mixed.Equal(a.Public()) {
		t.Fatal("replacing the ML-DSA half must change the identity of the key")
	}
	if !a.Public().Equal(a.Public()) || a.Public().Equal(a.Public().Classical()) || a.Public().Classical().Hybrid() {
		t.Fatal("Equal and Hybrid must tell a hybrid key from its classical half")
	}
}

func TestSeedsRebuildTheSameKey(t *testing.T) {
	edSeed, mlSeed := make([]byte, ed25519.SeedSize), make([]byte, MLDSASeedSize)
	_, _ = rand.Read(edSeed)
	_, _ = rand.Read(mlSeed)
	a, err := NewPrivateKey(edSeed, mlSeed)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NewPrivateKey(edSeed, mlSeed)
	if !a.Public().Equal(b.Public()) {
		t.Fatal("the same seeds must give the same key")
	}
	pub, err := NewPublicKey(a.Public().Ed25519, a.Public().MLDSA.Bytes())
	if err != nil || !pub.Equal(a.Public()) {
		t.Fatalf("raw public encodings must rebuild the key: %v", err)
	}
	sig, _ := Sign(a, "release", []byte("x"))
	if err := Verify(pub, "release", []byte("x"), sig); err != nil {
		t.Fatal(err)
	}
	if _, err := NewPrivateKey(edSeed[:5], mlSeed); err == nil {
		t.Fatal("a short Ed25519 seed must be refused")
	}
	if _, err := NewPrivateKey(edSeed, mlSeed[:5]); err == nil {
		t.Fatal("a short ML-DSA seed must be refused")
	}
	if _, err := NewPublicKey(edSeed[:5], a.Public().MLDSA.Bytes()); err == nil {
		t.Fatal("a short Ed25519 public key must be refused")
	}
	if _, err := NewPublicKey(a.Public().Ed25519, []byte("short")); err == nil {
		t.Fatal("a malformed ML-DSA public key must be refused")
	}
}

func TestSignatureBlock_MarshalParse(t *testing.T) {
	key := newKey(t)
	sig, _ := Sign(key, "plugin", []byte("x"))
	block := sig.Marshal()
	if !bytes.HasPrefix(block, []byte("chatcli-signature-v2 ed25519+ml-dsa-87\n")) {
		t.Fatalf("block header: %q", block[:40])
	}
	for name, data := range map[string][]byte{
		"plain block":                     block,
		"after a legacy line and comment": append([]byte("bGVnYWN5\n# comment\n"), block...),
		"CRLF line endings":               bytes.ReplaceAll(block, []byte("\n"), []byte("\r\n")),
		"comment inside":                  bytes.Replace(block, []byte("ed25519:"), []byte("# note\ned25519:"), 1),
	} {
		got, err := ParseSignature(data)
		if err != nil || !bytes.Equal(got.Ed25519, sig.Ed25519) || !bytes.Equal(got.MLDSA, sig.MLDSA) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := ParseSignature([]byte("bGVnYWN5\n# only the earlier format\n")); !errors.Is(err, ErrNoSignature) {
		t.Fatalf("a file without a block: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(block)), "\n")
	bad := map[string]string{
		"another scheme":   "chatcli-signature-v2 rsa\n" + lines[1] + "\n" + lines[2] + "\n",
		"no scheme":        "chatcli-signature-v2\n" + lines[1] + "\n" + lines[2] + "\n",
		"missing ML-DSA":   lines[0] + "\n" + lines[1] + "\n",
		"missing Ed25519":  lines[0] + "\n" + lines[2] + "\n",
		"duplicate field":  lines[0] + "\n" + lines[1] + "\n" + lines[1] + "\n" + lines[2] + "\n",
		"duplicate ML-DSA": lines[0] + "\n" + lines[1] + "\n" + lines[2] + "\n" + lines[2] + "\n",
		"unknown field":    string(block) + "rsa: AAAA\n",
		"not base64":       lines[0] + "\ned25519: ***\n" + lines[2] + "\n",
		"stray line":       string(block) + "garbage\n",
		"short Ed25519":    lines[0] + "\ned25519: AAAA\n" + lines[2] + "\n",
	}
	for name, data := range bad {
		if _, err := ParseSignature([]byte(data)); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: want ErrMalformed, got %v", name, err)
		}
	}
}

func TestDigestReader_MatchesDigest(t *testing.T) {
	content := bytes.Repeat([]byte("plugin binary "), 4096)
	got, err := DigestReader(bytes.NewReader(content))
	if err != nil || got != Digest(content) {
		t.Fatalf("streamed digest differs: %v", err)
	}
	key := newKey(t)
	sig, err := SignDigest(key, "plugin", got)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(key.Public(), "plugin", content, sig); err != nil {
		t.Fatal(err)
	}
	if _, err := DigestReader(failingReader{}); err == nil {
		t.Fatal("a read error must surface")
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

func TestPEM_HybridAndClassicalRoundTrip(t *testing.T) {
	key := newKey(t)
	pubPEM, err := MarshalPublicKeyPEM(key.Public())
	if err != nil {
		t.Fatal(err)
	}
	pub, err := ParsePublicKeyPEM(pubPEM)
	if err != nil || !pub.Equal(key.Public()) {
		t.Fatalf("hybrid public key round trip: %v", err)
	}
	// A reader of the Ed25519-only format decodes the first block.
	first, _ := pem.Decode(pubPEM)
	if parsed, perr := x509.ParsePKIXPublicKey(first.Bytes); perr != nil || !bytes.Equal(parsed.(ed25519.PublicKey), key.Public().Ed25519) {
		t.Fatal("the first block of a hybrid key file must be the Ed25519 key")
	}
	privPEM, err := MarshalPrivateKeyPEM(key)
	if err != nil {
		t.Fatal(err)
	}
	priv, err := ParsePrivateKeyPEM(privPEM)
	if err != nil || !priv.Hybrid() || !priv.Public().Equal(key.Public()) {
		t.Fatalf("hybrid private key round trip: %v", err)
	}

	classicalPub, _ := MarshalPublicKeyPEM(key.Public().Classical())
	if got, err := ParsePublicKeyPEM(classicalPub); err != nil || got.Hybrid() || !got.Equal(key.Public().Classical()) {
		t.Fatalf("classical public key round trip: %v", err)
	}
	classicalPriv, _ := MarshalPrivateKeyPEM(PrivateKey{Ed25519: key.Ed25519})
	if got, err := ParsePrivateKeyPEM(classicalPriv); err != nil || got.Hybrid() {
		t.Fatalf("classical private key round trip: %v", err)
	}
	if _, err := MarshalPublicKeyPEM(PublicKey{}); !errors.Is(err, ErrNoKey) {
		t.Fatal("an empty public key has no encoding")
	}
	if _, err := MarshalPrivateKeyPEM(PrivateKey{}); !errors.Is(err, ErrNoKey) {
		t.Fatal("an empty private key has no encoding")
	}
}

func TestPEM_RefusesAmbiguousOrForeignKeys(t *testing.T) {
	key := newKey(t)
	pubPEM, _ := MarshalPublicKeyPEM(key.Public())
	privPEM, _ := MarshalPrivateKeyPEM(key)
	classicalPub, _ := MarshalPublicKeyPEM(key.Public().Classical())
	classicalPriv, _ := MarshalPrivateKeyPEM(PrivateKey{Ed25519: key.Ed25519})

	weak, _ := mldsa.GenerateKey(mldsa.MLDSA44())
	weakPubDER, _ := x509.MarshalPKIXPublicKey(weak.PublicKey())
	weakPrivDER, _ := x509.MarshalPKCS8PrivateKey(weak)
	weakPub := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: weakPubDER})
	weakPriv := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: weakPrivDER})
	mlOnlyPub := pubPEM[len(classicalPub):]
	mlOnlyPriv := privPEM[len(classicalPriv):]

	publicCases := map[string][]byte{
		"empty":                   nil,
		"not PEM":                 []byte("hello"),
		"two Ed25519 keys":        append(append([]byte(nil), classicalPub...), classicalPub...),
		"two ML-DSA keys":         append(append([]byte(nil), pubPEM...), mlOnlyPub...),
		"ML-DSA-44":               append(append([]byte(nil), classicalPub...), weakPub...),
		"ML-DSA without Ed25519":  mlOnlyPub,
		"private block":           privPEM,
		"garbage inside a block":  pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: []byte("junk")}),
		"certificate request key": pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("junk")}),
	}
	for name, data := range publicCases {
		if _, err := ParsePublicKeyPEM(data); err == nil {
			t.Errorf("public %s: must be refused", name)
		}
	}
	privateCases := map[string][]byte{
		"empty":                  nil,
		"two Ed25519 keys":       append(append([]byte(nil), classicalPriv...), classicalPriv...),
		"two ML-DSA keys":        append(append([]byte(nil), privPEM...), mlOnlyPriv...),
		"ML-DSA-44":              append(append([]byte(nil), classicalPriv...), weakPriv...),
		"ML-DSA without Ed25519": mlOnlyPriv,
		"public block":           pubPEM,
		"garbage inside a block": pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("junk")}),
	}
	for name, data := range privateCases {
		if _, err := ParsePrivateKeyPEM(data); err == nil {
			t.Errorf("private %s: must be refused", name)
		}
	}
}
