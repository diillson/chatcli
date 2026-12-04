/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package pqtls

import (
	"net/http"
	"testing"
)

func TestConfigureDefaultTransport(t *testing.T) {
	dt, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		t.Skip("http.DefaultTransport is not *http.Transport")
	}
	prev := dt.TLSClientConfig
	t.Cleanup(func() { dt.TLSClientConfig = prev })

	// Modes that do not constrain outbound connections leave it untouched.
	for _, mode := range []Mode{Prefer, Require, CNSA} {
		ConfigureDefaultTransport(mode)
		if dt.TLSClientConfig != prev {
			t.Fatalf("%v changed the default transport", mode)
		}
	}
	ConfigureDefaultTransport(RequireAll)
	cfg := dt.TLSClientConfig
	if cfg == nil || len(cfg.CurvePreferences) != len(hybridGroups) {
		t.Fatalf("require-all: default transport config = %+v", cfg)
	}
	for _, g := range cfg.CurvePreferences {
		if !IsPostQuantum(g) {
			t.Fatalf("require-all allows the classical group %v", g)
		}
	}
}
