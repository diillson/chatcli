/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package server

import (
	"crypto/mldsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/diillson/chatcli/pkg/jwtkey"
	"go.uber.org/zap"
)

func pqClaims() jwtkey.Claims {
	return jwtkey.Claims{Subject: "alice", Role: "admin", ExpiresAt: time.Now().Add(time.Hour).Unix()}
}

// mldsaKeyPair returns a fresh ML-DSA-87 key and its public half as PEM.
func mldsaKeyPair(t *testing.T) (*mldsa.PrivateKey, []byte) {
	t.Helper()
	privPEM, pubPEM, err := jwtkey.GenerateMLDSA87Key()
	if err != nil {
		t.Fatal(err)
	}
	key, err := jwtkey.LoadMLDSA87PrivateKey(string(privPEM))
	if err != nil {
		t.Fatal(err)
	}
	return key, pubPEM
}

func writeKeyFile(t *testing.T, blocks ...[]byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "jwt.pub")
	if err := os.WriteFile(path, []byte(strings.Join(func() []string {
		out := make([]string, len(blocks))
		for i, b := range blocks {
			out[i] = string(b)
		}
		return out
	}(), "")), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func rsaPublicPEM(t *testing.T, pub *rsa.PublicKey) []byte {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

func jwtEnv(t *testing.T, publicKey, secret string) *TokenAuthInterceptor {
	t.Helper()
	t.Setenv("CHATCLI_JWT_PUBLIC_KEY", publicKey)
	t.Setenv("CHATCLI_JWT_SECRET", secret)
	return NewTokenAuthInterceptor("", zap.NewNop())
}

func TestJWT_MLDSA87_AcceptsTokenSignedByTrustedKey(t *testing.T) {
	key, pubPEM := mldsaKeyPair(t)
	ai := jwtEnv(t, writeKeyFile(t, pubPEM), "")
	if ai.jwtAlg != jwtAlgMLDSA87 || len(ai.jwtAlgs) != 1 {
		t.Fatalf("configured algorithms = %q %v", ai.jwtAlg, ai.jwtAlgs)
	}
	token, err := jwtkey.SignMLDSA87(pqClaims(), key)
	if err != nil {
		t.Fatal(err)
	}
	user, err := ai.validateJWT(token)
	if err != nil || user.Subject != "alice" || user.Role != "admin" {
		t.Fatalf("valid ML-DSA-87 token: user=%+v err=%v", user, err)
	}

	// Signed by another ML-DSA-87 key.
	other, _ := mldsaKeyPair(t)
	forged, _ := jwtkey.SignMLDSA87(pqClaims(), other)
	if _, err := ai.validateJWT(forged); err == nil {
		t.Fatal("token signed by an untrusted ML-DSA-87 key accepted")
	}
	// Payload changed after signing.
	parts := strings.Split(token, ".")
	tampered := parts[0] + "." + b64url([]byte(`{"sub":"mallory","role":"admin","exp":9999999999}`)) + "." + parts[2]
	if _, err := ai.validateJWT(tampered); err == nil {
		t.Fatal("tampered payload accepted")
	}
	// Expiry is enforced for this algorithm like any other.
	expired := pqClaims()
	expired.ExpiresAt = time.Now().Add(-time.Hour).Unix()
	old, _ := jwtkey.SignMLDSA87(expired, key)
	if _, err := ai.validateJWT(old); err == nil {
		t.Fatal("expired ML-DSA-87 token accepted")
	}
}

// A server that trusts only ML-DSA-87 keys accepts nothing else: not an
// RS256 token, and not an HMAC token keyed with the public key file, which
// is the algorithm-confusion forgery.
func TestJWT_MLDSA87_RefusesOtherAlgorithms(t *testing.T) {
	_, pubPEM := mldsaKeyPair(t)
	path := writeKeyFile(t, pubPEM)
	ai := jwtEnv(t, path, "")

	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ai.validateJWT(mintRS256(t, rsaKey, validClaims())); err == nil {
		t.Fatal("RS256 token accepted by an ML-DSA-87-only server")
	}
	for _, secret := range [][]byte{pubPEM, []byte(path)} {
		if _, err := ai.validateJWT(mintHS256(t, secret, validClaims())); err == nil {
			t.Fatal("HS256 token keyed with the public key accepted")
		}
		hs512, _ := jwtkey.SignHS512(pqClaims(), secret)
		if _, err := ai.validateJWT(hs512); err == nil {
			t.Fatal("HS512 token keyed with the public key accepted")
		}
	}
	if _, err := ai.validateJWT(mintUnsigned(t, "none", validClaims()) + "."); err == nil {
		t.Fatal("alg none accepted")
	}
	// The ML-DSA-87 label on a token signed with RSA.
	in := mintUnsigned(t, "ML-DSA-87", validClaims())
	if _, err := ai.validateJWT(in + "." + strings.Split(mintRS256(t, rsaKey, validClaims()), ".")[2]); err == nil {
		t.Fatal("RSA signature accepted under the ML-DSA-87 label")
	}
}

// One key file with both kinds: the window in which a deployment moves
// from RS256 to ML-DSA-87. Each token is checked against the keys of its
// own algorithm only.
func TestJWT_MixedKeyFileAcceptsBothDuringMigration(t *testing.T) {
	mlKey, mlPEM := mldsaKeyPair(t)
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ai := jwtEnv(t, writeKeyFile(t, rsaPublicPEM(t, &rsaKey.PublicKey), mlPEM), "")
	if ai.jwtAlg != jwtAlgMLDSA87 || strings.Join(ai.jwtAlgs, ",") != "ML-DSA-87,RS256" {
		t.Fatalf("configured algorithms = %q %v", ai.jwtAlg, ai.jwtAlgs)
	}
	if _, err := ai.validateJWT(mintRS256(t, rsaKey, validClaims())); err != nil {
		t.Fatalf("RS256 token during migration: %v", err)
	}
	token, _ := jwtkey.SignMLDSA87(pqClaims(), mlKey)
	if _, err := ai.validateJWT(token); err != nil {
		t.Fatalf("ML-DSA-87 token during migration: %v", err)
	}
	if _, err := ai.validateJWT(mintHS256(t, mlPEM, validClaims())); err == nil {
		t.Fatal("HMAC token accepted by a public-key server")
	}

	// The same material through CHATCLI_JWT_SECRET, for deployments that
	// keep a key path there.
	viaSecret := jwtEnv(t, "", writeKeyFile(t, mlPEM))
	if viaSecret.jwtAlg != jwtAlgMLDSA87 || len(viaSecret.jwtSecret) != 0 {
		t.Fatalf("key material in CHATCLI_JWT_SECRET: alg=%q", viaSecret.jwtAlg)
	}
	if _, err := viaSecret.validateJWT(token); err != nil {
		t.Fatalf("ML-DSA-87 via CHATCLI_JWT_SECRET: %v", err)
	}
}

// A shared secret verifies HS512 and HS256, and tokens issued before
// HS512 existed keep working.
func TestJWT_SharedSecretAcceptsHS512AndHS256(t *testing.T) {
	secret := []byte("a-shared-secret-of-reasonable-length")
	ai := jwtEnv(t, "", string(secret))
	if ai.jwtAlg != jwtAlgHS256 || strings.Join(ai.jwtAlgs, ",") != "HS512,HS256" {
		t.Fatalf("configured algorithms = %q %v", ai.jwtAlg, ai.jwtAlgs)
	}
	if _, err := ai.validateJWT(mintHS256(t, secret, validClaims())); err != nil {
		t.Fatalf("HS256 token: %v", err)
	}
	hs512, err := jwtkey.SignHS512(pqClaims(), secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ai.validateJWT(hs512); err != nil {
		t.Fatalf("HS512 token: %v", err)
	}
	wrong, _ := jwtkey.SignHS512(pqClaims(), []byte("another-secret"))
	if _, err := ai.validateJWT(wrong); err == nil {
		t.Fatal("HS512 token under another secret accepted")
	}
	// An HS256 MAC presented under the HS512 label, and the reverse.
	parts := strings.Split(mintHS256(t, secret, validClaims()), ".")
	if _, err := ai.validateJWT(mintUnsigned(t, "HS512", validClaims()) + "." + parts[2]); err == nil {
		t.Fatal("HS256 MAC accepted under the HS512 label")
	}
	// A shared-secret server verifies no signatures.
	key, _ := mldsaKeyPair(t)
	token, _ := jwtkey.SignMLDSA87(pqClaims(), key)
	if _, err := ai.validateJWT(token); err == nil {
		t.Fatal("ML-DSA-87 token accepted by a shared-secret server")
	}
}

// Key material that does not load stops the server, for ML-DSA as for RSA.
func TestJWT_UnusableMLDSAMaterialFailsClosed(t *testing.T) {
	weaker, err := mldsa.GenerateKey(mldsa.MLDSA44())
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(weaker.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	ai := jwtEnv(t, writeKeyFile(t, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})), "")
	if ai.jwtLoadErr == nil || !strings.Contains(ai.jwtLoadErr.Error(), "ML-DSA-87") || ai.jwtConfigured() {
		t.Fatalf("an ML-DSA-44 key must be refused, naming what is accepted: %v", ai.jwtLoadErr)
	}
}
