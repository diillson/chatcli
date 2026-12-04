/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package rest

import (
	"strings"
	"testing"

	"github.com/diillson/chatcli/pkg/pqtls"
)

func TestPlaintextListenerError(t *testing.T) {
	t.Setenv("CHATCLI_AIOPS_TLS_CERT", "")
	t.Setenv("CHATCLI_AIOPS_TLS_KEY", "")
	if err := PlaintextListenerError(pqtls.Prefer); err != nil {
		t.Fatalf("default mode keeps the plaintext REST API: %v", err)
	}
	for _, mode := range []pqtls.Mode{pqtls.Require, pqtls.CNSA, pqtls.RequireAll, pqtls.CNSAAll} {
		err := PlaintextListenerError(mode)
		if err == nil || !strings.Contains(err.Error(), "CHATCLI_AIOPS_TLS_CERT") {
			t.Errorf("%s must refuse a plaintext REST API and say how to fix it: %v", mode, err)
		}
	}
	// A certificate without its key is not TLS.
	t.Setenv("CHATCLI_AIOPS_TLS_CERT", "/tls/tls.crt")
	if PlaintextListenerError(pqtls.CNSA) == nil {
		t.Fatal("a certificate without a key passed")
	}
	t.Setenv("CHATCLI_AIOPS_TLS_KEY", "/tls/tls.key")
	if err := PlaintextListenerError(pqtls.CNSA); err != nil {
		t.Fatalf("with TLS configured: %v", err)
	}
}
