/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package pqtls

import (
	"strings"
	"testing"
)

func TestRefusePlaintext(t *testing.T) {
	for _, mode := range []Mode{Prefer} {
		if err := RefusePlaintext(mode, Internal); err != nil {
			t.Errorf("%s allows plaintext between components: %v", mode, err)
		}
	}
	for _, mode := range []Mode{Require, CNSA, RequireAll, CNSAAll} {
		err := RefusePlaintext(mode, Internal)
		if err == nil || !strings.Contains(err.Error(), EnvMode+"="+mode.String()) {
			t.Errorf("%s must refuse plaintext between components, naming the setting: %v", mode, err)
		}
	}
	// The internal-only modes leave connections to other services alone.
	for _, mode := range []Mode{Prefer, Require, CNSA} {
		if err := RefusePlaintext(mode, External); err != nil {
			t.Errorf("%s, external: %v", mode, err)
		}
	}
	for _, mode := range []Mode{RequireAll, CNSAAll} {
		if err := RefusePlaintext(mode, External); err == nil {
			t.Errorf("%s must refuse plaintext to other services", mode)
		}
	}
}
