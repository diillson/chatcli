/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package providerhost

import (
	"context"
	"strings"
	"testing"
)

// A plugin that reads its credential from the variables it declares in
// authEnv serves without a login, the way a server or a pod deploys it.
func TestEnvCredentialMakesPluginAvailable(t *testing.T) {
	dir := t.TempDir()
	installFixture(t, dir, "ph-envauth")
	t.Setenv("PH_ENV_KEY", "from-env")

	store := newMemStore()
	p, ok := loadSet(t, dir, store).Get("PH_ENVAUTH")
	if !ok {
		t.Fatal("PH_ENVAUTH did not load")
	}
	if !p.Available() || !p.UsesEnvCredential() {
		t.Fatalf("Available = %v, UsesEnvCredential = %v; want both true with the key in the environment", p.Available(), p.UsesEnvCredential())
	}
	// No model is set and nothing is cached yet: the client serves the
	// first model the plugin lists.
	client, err := p.NewClient("")
	if err != nil {
		t.Fatal(err)
	}
	if got := client.GetModelName(); got != "env-first" {
		t.Fatalf("model of a client created without one = %q, want the first listed", got)
	}
	got, err := client.SendPrompt(context.Background(), "hi", nil, 0)
	if err != nil || !strings.Contains(got, "from-env") {
		t.Fatalf("chat on the environment credential = %q, %v", got, err)
	}

	// A stored credential takes over; deleting it falls back to the
	// environment instead of taking the provider away.
	if _, err := p.Login(context.Background(), nil, map[string]string{"token": "stored"}); err != nil {
		t.Fatal(err)
	}
	if !p.Available() || p.UsesEnvCredential() {
		t.Fatalf("after login: Available = %v, UsesEnvCredential = %v; want true, false", p.Available(), p.UsesEnvCredential())
	}
	if err := p.Logout(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !p.Available() || !p.UsesEnvCredential() {
		t.Fatalf("after logout: Available = %v, UsesEnvCredential = %v; want both true", p.Available(), p.UsesEnvCredential())
	}
}

// Only the plugin decides what its environment is worth: with no declared
// variable set, or with only one that is not a credential, it stays
// unavailable until a login.
func TestEnvWithoutCredentialKeepsPluginUnavailable(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"nothing set":   {},
		"endpoint only": {"PH_ENV_ENDPOINT": "https://llm.example"},
		"blank key":     {"PH_ENV_KEY": "  "},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			installFixture(t, dir, "ph-envauth")
			t.Setenv("PH_ENV_KEY", "")
			for k, v := range env {
				t.Setenv(k, v)
			}
			p, ok := loadSet(t, dir, newMemStore()).Get("PH_ENVAUTH")
			if !ok {
				t.Fatal("PH_ENVAUTH did not load")
			}
			if p.Available() || p.UsesEnvCredential() {
				t.Fatalf("Available = %v, UsesEnvCredential = %v; want both false", p.Available(), p.UsesEnvCredential())
			}
		})
	}
}
