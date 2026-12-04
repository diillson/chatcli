/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"strings"
	"testing"

	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/pkg/pqtls"
)

func TestTLSPostQuantumLabel(t *testing.T) {
	i18n.Init()
	for _, mode := range []pqtls.Mode{pqtls.Prefer, pqtls.Require, pqtls.RequireAll, pqtls.CNSA, pqtls.CNSAAll} {
		t.Setenv(pqtls.EnvMode, mode.String())
		got := tlsPostQuantumLabel()
		// Every mode has its own wording, starting with the value to set.
		if !strings.HasPrefix(got, mode.String()+" (") {
			t.Errorf("%v: label = %q", mode, got)
		}
	}
	t.Setenv(pqtls.EnvMode, "")
	if got := tlsPostQuantumLabel(); !strings.HasPrefix(got, "prefer (") {
		t.Errorf("unset: label = %q", got)
	}
	t.Setenv(pqtls.EnvMode, "requre")
	if got := tlsPostQuantumLabel(); !strings.Contains(got, "requre") || !strings.Contains(got, "cnsa-all") {
		t.Errorf("invalid value: label = %q", got)
	}
}
