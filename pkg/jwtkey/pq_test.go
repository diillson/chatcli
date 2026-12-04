/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package jwtkey

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testClaims() Claims {
	return Claims{Subject: "alice", Role: "user", ExpiresAt: time.Now().Add(time.Hour).Unix()}
}

func splitToken(t *testing.T, token string) (header map[string]string, signingInput string, sig []byte) {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token has %d parts", len(parts))
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		t.Fatal(err)
	}
	sig, err = base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatal(err)
	}
	return header, parts[0] + "." + parts[1], sig
}

func TestMLDSA87KeyGenerationSigningAndLoading(t *testing.T) {
	privPEM, pubPEM, err := GenerateMLDSA87Key()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "k.key")
	pubPath := filepath.Join(dir, "k.pub")
	if err := os.WriteFile(keyPath, privPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pubPath, pubPEM, 0o644); err != nil {
		t.Fatal(err)
	}
	// From a path and inline, for both halves.
	key, err := LoadMLDSA87PrivateKey(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LoadMLDSA87PrivateKey(string(privPEM)); err != nil {
		t.Fatal(err)
	}
	keys, err := LoadPublicKeys(pubPath)
	if err != nil || len(keys.MLDSA) != 1 || len(keys.RSA) != 0 || keys.Len() != 1 {
		t.Fatalf("LoadPublicKeys(path) = %+v, %v", keys, err)
	}
	if inline, err := LoadPublicKeys(string(pubPEM)); err != nil || !inline.MLDSA[0].Equal(keys.MLDSA[0]) {
		t.Fatalf("LoadPublicKeys(inline): %v", err)
	}
	if got := keys.Algorithms(); len(got) != 1 || got[0] != AlgMLDSA87 {
		t.Fatalf("Algorithms = %v", got)
	}

	token, err := SignMLDSA87(testClaims(), key)
	if err != nil {
		t.Fatal(err)
	}
	header, input, sig := splitToken(t, token)
	if header["alg"] != "ML-DSA-87" || header["typ"] != "JWT" {
		t.Fatalf("header = %v", header)
	}
	// The wire format, checked with the standard library alone: pure
	// ML-DSA-87 over the signing input, empty context.
	if err := mldsa.Verify(keys.MLDSA[0], []byte(input), sig, &mldsa.Options{}); err != nil {
		t.Fatalf("signature does not verify as plain ML-DSA-87: %v", err)
	}
	if err := mldsa.Verify(keys.MLDSA[0], []byte(input), sig, &mldsa.Options{Context: "other"}); err == nil {
		t.Fatal("signature verified under a non-empty context")
	}
	if !VerifyMLDSA87(input, sig, []*mldsa.PublicKey{nil, keys.MLDSA[0]}) {
		t.Fatal("VerifyMLDSA87 rejected a valid signature")
	}
	if VerifyMLDSA87(input+"x", sig, keys.MLDSA) || VerifyMLDSA87(input, sig, nil) {
		t.Fatal("VerifyMLDSA87 accepted a wrong message or no keys")
	}

	if _, err := SignMLDSA87(testClaims(), nil); err == nil {
		t.Fatal("nil key signed")
	}
	if _, err := SignMLDSA87(Claims{Subject: "x"}, key); !errors.Is(err, ErrNoExpiry) {
		t.Fatalf("token without expiry: %v", err)
	}
}

func TestMLDSAOtherParameterSetsAreRefused(t *testing.T) {
	for _, params := range []mldsa.Parameters{mldsa.MLDSA44(), mldsa.MLDSA65()} {
		key, err := mldsa.GenerateKey(params)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := SignMLDSA87(testClaims(), key); err == nil {
			t.Fatalf("%s key signed an ML-DSA-87 token", params)
		}
		privDER, _ := x509.MarshalPKCS8PrivateKey(key)
		if _, err := LoadMLDSA87PrivateKey(string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER}))); err == nil {
			t.Fatalf("%s private key loaded", params)
		}
		pubDER, _ := x509.MarshalPKIXPublicKey(key.PublicKey())
		_, err = LoadPublicKeys(string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})))
		if err == nil || !strings.Contains(err.Error(), "ML-DSA-87") {
			t.Fatalf("%s public key: %v", params, err)
		}
	}
}

func TestLoadPublicKeysMixedAndRejected(t *testing.T) {
	_, mlPEM, err := GenerateMLDSA87Key()
	if err != nil {
		t.Fatal(err)
	}
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	rsaDER, _ := x509.MarshalPKIXPublicKey(&rsaKey.PublicKey)
	rsaPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: rsaDER})
	pkcs1 := pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&rsaKey.PublicKey)})

	keys, err := LoadPublicKeys(string(rsaPEM) + string(mlPEM) + string(pkcs1))
	if err != nil || len(keys.RSA) != 2 || len(keys.MLDSA) != 1 {
		t.Fatalf("mixed file = %+v, %v", keys, err)
	}
	if got := strings.Join(keys.Algorithms(), ","); got != "ML-DSA-87,RS256" {
		t.Fatalf("Algorithms = %s", got)
	}
	// What the RSA-only loader returned before is what it returns now.
	legacy, err := LoadRSAPublicKeys(string(rsaPEM))
	if err != nil || len(legacy) != 1 || !legacy[0].Equal(&rsaKey.PublicKey) {
		t.Fatalf("LoadRSAPublicKeys: %v", err)
	}

	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ecDER, _ := x509.MarshalPKIXPublicKey(&ec.PublicKey)
	if _, err := LoadPublicKeys(string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: ecDER}))); err == nil {
		t.Fatal("an ECDSA key was accepted")
	}
	if _, err := LoadPublicKeys(string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: []byte("junk")}))); err == nil {
		t.Fatal("a damaged PKIX block was accepted")
	}
	if _, err := LoadPublicKeys(string(pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: []byte("junk")}))); err == nil {
		t.Fatal("a damaged PKCS#1 block was accepted")
	}
	if _, err := LoadPublicKeys(string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("junk")}))); err == nil {
		t.Fatal("a damaged certificate was accepted")
	}
	if _, err := LoadPublicKeys(string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("x")}))); !errors.Is(err, ErrNoKeys) {
		t.Fatalf("a file without public keys: %v", err)
	}
	if _, err := LoadPublicKeys(filepath.Join(t.TempDir(), "missing.pem")); err == nil {
		t.Fatal("a missing file loaded")
	}
	if _, err := LoadMLDSA87PrivateKey(""); !errors.Is(err, ErrNoPrivateKey) {
		t.Fatalf("empty private key value: %v", err)
	}
	rsaPriv := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(rsaKey)})
	if _, err := LoadMLDSA87PrivateKey(string(rsaPriv)); !errors.Is(err, ErrNoPrivateKey) {
		t.Fatalf("a PKCS#1 RSA key as ML-DSA: %v", err)
	}
	pkcs8, _ := x509.MarshalPKCS8PrivateKey(rsaKey)
	if _, err := LoadMLDSA87PrivateKey(string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8}))); err == nil {
		t.Fatal("a PKCS#8 RSA key loaded as ML-DSA-87")
	}
	if _, err := LoadMLDSA87PrivateKey(string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("junk")}))); err == nil {
		t.Fatal("a damaged PKCS#8 block loaded")
	}
}

func TestSignHS512(t *testing.T) {
	secret := []byte("shared-secret")
	token, err := SignHS512(testClaims(), secret)
	if err != nil {
		t.Fatal(err)
	}
	header, input, sig := splitToken(t, token)
	mac := hmac.New(sha512.New, secret)
	mac.Write([]byte(input))
	if header["alg"] != "HS512" || !hmac.Equal(sig, mac.Sum(nil)) {
		t.Fatalf("HS512 token is not HMAC-SHA-512 over the signing input (alg=%s)", header["alg"])
	}
	if _, err := SignHS512(testClaims(), nil); err == nil {
		t.Fatal("empty secret signed")
	}
	if _, err := SignHS512(Claims{}, secret); !errors.Is(err, ErrNoExpiry) {
		t.Fatalf("token without expiry: %v", err)
	}
}

func TestVerificationAlgorithms(t *testing.T) {
	_, mlPEM, _ := GenerateMLDSA87Key()
	rsaKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	rsaDER, _ := x509.MarshalPKIXPublicKey(&rsaKey.PublicKey)
	rsaPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: rsaDER}))

	cases := []struct {
		name, pub, secret, want string
	}{
		{"nothing", "", "", ""},
		{"shared secret", "", "s3cret", "HS512,HS256"},
		{"rsa", rsaPEM, "", "RS256"},
		{"ml-dsa", string(mlPEM), "", "ML-DSA-87"},
		{"both", rsaPEM + string(mlPEM), "", "ML-DSA-87,RS256"},
		{"public key wins over secret", string(mlPEM), "s3cret", "ML-DSA-87"},
		{"key material in the secret", "", string(mlPEM), "ML-DSA-87"},
	}
	for _, c := range cases {
		got, err := VerificationAlgorithms(c.pub, c.secret)
		if err != nil || strings.Join(got, ",") != c.want {
			t.Errorf("%s: %v, %v; want %s", c.name, got, err, c.want)
		}
	}
	if _, err := VerificationAlgorithms("-----BEGIN PUBLIC KEY-----\nbroken", ""); err == nil {
		t.Error("material that does not load must be an error")
	}
}
