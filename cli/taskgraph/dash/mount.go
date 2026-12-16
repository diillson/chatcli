/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package dash

import (
	"errors"
	"net/http"
)

// Mount places the dashboard inside another local server, the web UI: the
// same page over the same runs, behind the same Host and token checks.
type Mount struct {
	// Base is the path the host server mounts the handler under, without a
	// trailing slash. The host strips it before calling the handler.
	Base string
	// Host is the exact authority the host server is bound to.
	Host string
	// Token is the host server's token.
	Token string
}

// Handler serves the dashboard over baseDir for a host server. Unlike Start
// it binds nothing.
func Handler(baseDir string, m Mount) (http.Handler, error) {
	if m.Token == "" || m.Host == "" {
		return nil, errors.New("a mounted dashboard needs the host and token of its server")
	}
	return (&Server{baseDir: baseDir, host: m.Host, token: m.Token, mount: &m}).routes(), nil
}
