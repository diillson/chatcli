/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cmd

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diillson/chatcli/cli/plugins"
	"github.com/diillson/chatcli/i18n"
)

// classicalKeyDir writes an Ed25519-only key pair in the encoding used
// before hybrid signatures.
func classicalKeyDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	privDER, _ := x509.MarshalPKCS8PrivateKey(priv)
	pubDER, _ := x509.MarshalPKIXPublicKey(pub)
	if err := os.WriteFile(filepath.Join(dir, plugins.SigningKeyFileName), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, plugins.SigningPubFileName), pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestRunPluginCLI_KeyUpgradeFromClassicalToHybrid(t *testing.T) {
	i18n.Init()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CHATCLI_ALLOW_UNSIGNED_PLUGINS", "")

	keys := classicalKeyDir(t)
	keyPath := filepath.Join(keys, plugins.SigningKeyFileName)
	pubPath := filepath.Join(keys, plugins.SigningPubFileName)
	bin := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	// A key from before hybrid signatures still signs and verifies.
	if err := RunPluginCLI([]string{"sign", "--binary", bin, "--key", keyPath}); err != nil {
		t.Fatal(err)
	}
	if err := RunPluginCLI([]string{"trust", "--key", pubPath, "--name", "acme"}); err != nil {
		t.Fatal(err)
	}
	if err := RunPluginCLI([]string{"verify", "--binary", bin}); err != nil {
		t.Fatalf("classical signature: %v", err)
	}
	if _, scheme, _ := plugins.NewPluginVerifier().InspectScheme(bin); scheme != plugins.SchemeClassical {
		t.Fatalf("scheme before upgrade = %q", scheme)
	}
	before, _ := plugins.PublicKeyFingerprint(pubPath)

	if err := RunPluginCLI([]string{"keygen", "--upgrade", "--output", keys}); err != nil {
		t.Fatalf("keygen --upgrade: %v", err)
	}
	after, err := plugins.PublicKeyFingerprint(pubPath)
	if err != nil || !strings.HasPrefix(before, "SHA256:") || !strings.HasPrefix(after, "SHA512:") {
		t.Fatalf("fingerprints: before=%q after=%q err=%v", before, after, err)
	}
	// Running it again is a no-op, not an error and not a new key.
	if err := RunPluginCLI([]string{"keygen", "--upgrade", "--output", keys}); err != nil {
		t.Fatalf("second keygen --upgrade: %v", err)
	}
	if again, _ := plugins.PublicKeyFingerprint(pubPath); again != after {
		t.Fatal("second upgrade changed the key")
	}

	// What the key had signed still verifies under the trusted classical
	// copy; signing again and trusting the new .pub makes it hybrid.
	if err := RunPluginCLI([]string{"verify", "--binary", bin}); err != nil {
		t.Fatalf("earlier signature after the key upgrade: %v", err)
	}
	if err := RunPluginCLI([]string{"sign", "--binary", bin, "--key", keyPath}); err != nil {
		t.Fatal(err)
	}
	if err := RunPluginCLI([]string{"trust", "--key", pubPath, "--name", "acme"}); err != nil {
		t.Fatal(err)
	}
	if err := RunPluginCLI([]string{"verify", "--binary", bin}); err != nil {
		t.Fatalf("hybrid signature: %v", err)
	}
	if _, scheme, _ := plugins.NewPluginVerifier().InspectScheme(bin); scheme != plugins.SchemeHybrid {
		t.Fatalf("scheme after upgrade = %q", scheme)
	}
	if err := RunPluginCLI([]string{"trust", "list"}); err != nil {
		t.Fatal(err)
	}

	// Nothing to upgrade: the directory is named in the error.
	empty := t.TempDir()
	if err := RunPluginCLI([]string{"keygen", "--upgrade", "--output", empty}); err == nil || !strings.Contains(err.Error(), empty) {
		t.Fatalf("upgrade of an empty directory = %v", err)
	}
}
