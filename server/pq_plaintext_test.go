/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package server

import (
	"testing"

	"github.com/diillson/chatcli/pkg/pqtls"
)

// A strict post-quantum mode has no plaintext listener; the default mode
// and a listener with a certificate are untouched.
func TestPlaintextListenerError(t *testing.T) {
	plain := Config{}
	withTLS := Config{TLSCertFile: "server.crt", TLSKeyFile: "server.key"}
	half := Config{TLSCertFile: "server.crt"}
	if err := plaintextListenerError(plain, pqtls.Prefer); err != nil {
		t.Fatalf("default mode, plaintext: %v", err)
	}
	for _, mode := range []pqtls.Mode{pqtls.Require, pqtls.CNSA, pqtls.RequireAll, pqtls.CNSAAll} {
		if err := plaintextListenerError(withTLS, mode); err != nil {
			t.Errorf("%s with a certificate: %v", mode, err)
		}
		if plaintextListenerError(plain, mode) == nil || plaintextListenerError(half, mode) == nil {
			t.Errorf("%s must refuse a listener without a certificate and key", mode)
		}
	}
}
