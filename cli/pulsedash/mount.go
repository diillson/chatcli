/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package pulsedash

import (
	"fmt"
	"net/http"

	"github.com/diillson/chatcli/i18n"
)

// Mount places the two pages inside another local server, the web UI, so a
// person finds them without knowing the command that serves them. The
// mounted pages are the same files over the same spool, behind the same
// Host and token checks; only who listens and who keeps the recording on
// change.
type Mount struct {
	// Base is the path the host server mounts the handler under, without a
	// trailing slash. The host strips it before calling the handler.
	Base string
	// Host is the exact authority the host server is bound to.
	Host string
	// Token is the host server's token; the API expects it in the same
	// header as the standalone dashboard's.
	Token string
	// Renew reports whether the page's polling may keep the recording on.
	// It is asked on every poll: a mounted page also shows what another
	// dashboard turned on, and watching must not outlive that one's off.
	// Nil never renews.
	Renew func() bool
	// Localize returns the strings of both pages in the language the page
	// was asked in (?lang=). Nil keeps the Options' strings.
	Localize func(lang string) (dash, mind map[string]string)
}

// Handler serves both pages and their API for a host server. Unlike Start
// it binds nothing and takes no lease.
func Handler(opts Options, m Mount) (http.Handler, error) {
	if opts.Root == "" {
		return nil, fmt.Errorf("pulsedash: spool root is required")
	}
	if m.Token == "" || m.Host == "" {
		return nil, fmt.Errorf("pulsedash: a mounted dashboard needs the host and token of its server")
	}
	s, err := newServer(opts, m.Host, m.Token)
	if err != nil {
		return nil, err
	}
	s.mount = &m
	return s.routes(), nil
}

// mayRenew reports whether polling keeps the recording on: always for a
// dashboard of its own, and only while its owner says so for a mounted one.
func (s *Server) mayRenew() bool {
	return s.mount == nil || (s.mount.Renew != nil && s.mount.Renew())
}

// KeepAlive counts as a browser watching: a host page that is open keeps the
// recording on while it shows something else, so what happens meanwhile is
// there when the person comes back to the dashboard. When the page closes
// the calls stop and the recording lapses, as it does for a closed tab.
func (s *Server) KeepAlive() { s.renewLease() }

// base is the prefix the page puts in front of its API paths.
func (s *Server) base() string {
	if s.mount == nil {
		return ""
	}
	return s.mount.Base
}

// localized returns the language and strings one page request is rendered
// in. Only a mounted page is asked for in a language: the standalone one
// speaks the language of the process that serves it.
func (s *Server) localized(r *http.Request, own map[string]string, mind bool) (string, map[string]string) {
	lang := i18n.Shipped(r.URL.Query().Get("lang"))
	if s.mount == nil || s.mount.Localize == nil || lang == "" {
		return s.opts.Lang, own
	}
	dash, decisions := s.mount.Localize(lang)
	if mind {
		return lang, decisions
	}
	return lang, dash
}
