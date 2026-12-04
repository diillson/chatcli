/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package pqtls

import "net/http"

// ConfigureDefaultTransport sets the External policy of mode on
// http.DefaultTransport, so HTTP clients built without a transport of
// their own follow it. It changes nothing when the mode does not
// constrain External connections.
func ConfigureDefaultTransport(mode Mode) {
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		t.TLSClientConfig = ApplyMode(t.TLSClientConfig, mode, External)
	}
}
