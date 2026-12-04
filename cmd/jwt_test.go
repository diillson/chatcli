/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cmd

import (
	"bytes"
	"crypto/mldsa"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/pkg/jwtkey"
)

func decodeJWTPart(t *testing.T, part string) map[string]any {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(part)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestRunJWTCLI_KeygenAndSignMLDSA87(t *testing.T) {
	i18n.Init()
	dir := t.TempDir()
	var out bytes.Buffer
	if err := RunJWTCLI([]string{"keygen", "--output", dir}, &out); err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(dir, JWTSigningKeyFileName)
	pubPath := filepath.Join(dir, JWTPublicKeyFileName)
	if !strings.Contains(out.String(), pubPath) || !strings.Contains(out.String(), "CHATCLI_JWT_PUBLIC_KEY") {
		t.Fatalf("keygen output does not say what to do next: %q", out.String())
	}
	if info, err := os.Stat(keyPath); err != nil || (os.PathSeparator == '/' && info.Mode().Perm() != 0o600) {
		t.Fatalf("private key: %v", err)
	}
	// A second keygen must not replace a key in use.
	before, _ := os.ReadFile(keyPath)
	if err := RunJWTCLI([]string{"keygen", "--output", dir}, &out); err == nil {
		t.Fatal("keygen overwrote an existing key")
	}
	if after, _ := os.ReadFile(keyPath); string(after) != string(before) {
		t.Fatal("the existing key changed")
	}

	out.Reset()
	args := []string{"sign", "--key", keyPath, "--subject", "ci-bot", "--role", "user", "--ttl", "2h",
		"--issuer", "my-idp", "--audience", "chatcli", "--tenant", "acme", "--email", "ci@example.com"}
	if err := RunJWTCLI(args, &out); err != nil {
		t.Fatal(err)
	}
	// Standard output is the token and nothing else, so it can be piped.
	token := strings.TrimSpace(out.String())
	parts := strings.Split(token, ".")
	if len(parts) != 3 || strings.ContainsAny(token, " \n") {
		t.Fatalf("stdout is not a bare token: %q", out.String())
	}
	if alg := decodeJWTPart(t, parts[0])["alg"]; alg != "ML-DSA-87" {
		t.Fatalf("alg = %v", alg)
	}
	claims := decodeJWTPart(t, parts[1])
	for k, want := range map[string]string{"sub": "ci-bot", "role": "user", "iss": "my-idp", "aud": "chatcli", "tenant_id": "acme", "email": "ci@example.com"} {
		if claims[k] != want {
			t.Errorf("claim %s = %v, want %s", k, claims[k], want)
		}
	}
	ttl := claims["exp"].(float64) - claims["iat"].(float64)
	if ttl != (2 * time.Hour).Seconds() {
		t.Errorf("exp - iat = %vs, want 2h", ttl)
	}
	// It verifies under the public key keygen wrote.
	keys, err := jwtkey.LoadPublicKeys(pubPath)
	if err != nil {
		t.Fatal(err)
	}
	sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
	if err := mldsa.Verify(keys.MLDSA[0], []byte(parts[0]+"."+parts[1]), sig, &mldsa.Options{}); err != nil {
		t.Fatalf("token does not verify under the generated public key: %v", err)
	}
}

func TestRunJWTCLI_SignFromSharedSecret(t *testing.T) {
	i18n.Init()
	t.Setenv("TEST_JWT_SECRET", "a-shared-secret")
	for alg, want := range map[string]string{"": "HS512", "HS512": "HS512", "hs256": "HS256"} {
		var out bytes.Buffer
		args := []string{"sign", "--secret-env", "TEST_JWT_SECRET", "--subject", "alice"}
		if alg != "" {
			args = append(args, "--alg", alg)
		}
		if err := RunJWTCLI(args, &out); err != nil {
			t.Fatalf("--alg %q: %v", alg, err)
		}
		if got := decodeJWTPart(t, strings.Split(strings.TrimSpace(out.String()), ".")[0])["alg"]; got != want {
			t.Errorf("--alg %q issued %v, want %s", alg, got, want)
		}
		if strings.Contains(out.String(), "a-shared-secret") {
			t.Fatal("the secret was printed")
		}
	}
}

func TestRunJWTCLI_Refusals(t *testing.T) {
	i18n.Init()
	dir := t.TempDir()
	var sink bytes.Buffer
	if err := RunJWTCLI([]string{"keygen", "--output", dir}, &sink); err != nil {
		t.Fatal(err)
	}
	key := filepath.Join(dir, JWTSigningKeyFileName)
	t.Setenv("TEST_JWT_SECRET", "s")
	t.Setenv("TEST_JWT_EMPTY", "")
	notAKey := filepath.Join(dir, "garbage")
	if err := os.WriteFile(notAKey, []byte("nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := map[string][]string{
		"no subject":             {"sign", "--key", key},
		"unknown role":           {"sign", "--key", key, "--subject", "a", "--role", "root"},
		"zero ttl":               {"sign", "--key", key, "--subject", "a", "--ttl", "0"},
		"ttl beyond the maximum": {"sign", "--key", key, "--subject", "a", "--ttl", "9000h"},
		"no credential":          {"sign", "--subject", "a"},
		"two credentials":        {"sign", "--key", key, "--secret-env", "TEST_JWT_SECRET", "--subject", "a"},
		"hmac alg with a key":    {"sign", "--key", key, "--alg", "HS256", "--subject", "a"},
		"signature alg, secret":  {"sign", "--secret-env", "TEST_JWT_SECRET", "--alg", "RS256", "--subject", "a"},
		"empty secret variable":  {"sign", "--secret-env", "TEST_JWT_EMPTY", "--subject", "a"},
		"not a key file":         {"sign", "--key", notAKey, "--subject", "a"},
		"keygen without output":  {"keygen"},
		"unknown verb":           {"mint"},
		"unknown flag":           {"sign", "--nope"},
	}
	for name, args := range cases {
		var out bytes.Buffer
		if err := RunJWTCLI(args, &out); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if strings.Count(strings.TrimSpace(out.String()), ".") == 2 && !strings.Contains(out.String(), " ") {
			t.Errorf("%s: a token was printed on a refusal", name)
		}
	}
	// Every role the server maps is accepted, and so is no role.
	for _, role := range []string{"viewer", "readonly", "user", "operator", "admin"} {
		var tok bytes.Buffer
		if err := RunJWTCLI([]string{"sign", "--key", key, "--subject", "a", "--role", role}, &tok); err != nil {
			t.Errorf("--role %s: %v", role, err)
		}
	}
	// --alg ML-DSA-87 spelled out with a key is fine.
	var out bytes.Buffer
	if err := RunJWTCLI([]string{"sign", "--key", key, "--alg", "ml-dsa-87", "--subject", "a"}, &out); err != nil {
		t.Fatalf("explicit ML-DSA-87: %v", err)
	}
	for _, args := range [][]string{nil, {"help"}} {
		out.Reset()
		if err := RunJWTCLI(args, &out); err != nil || !strings.Contains(out.String(), "chatcli jwt keygen") {
			t.Fatalf("usage for %v: %v %q", args, err, out.String())
		}
	}
}
