/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

// Package pqtls is the post-quantum key exchange policy of every TLS
// connection ChatCLI makes or accepts.
//
// TLS 1.3 key exchange is where "harvest now, decrypt later" applies: a
// recorded session whose key was agreed with a classical curve can be
// decrypted once that curve falls to a quantum computer. The answer is a
// hybrid group, a classical curve combined with ML-KEM (FIPS 203), whose
// shared secret holds while either part does.
//
// The policy has two questions per connection: who is on the other end,
// and how strict the operator asked to be.
//
//   - Scope. An Internal connection is between ChatCLI components (client,
//     server, operator, health probe). An External connection is to
//     someone else's service (an LLM provider, a webhook, an SMTP relay),
//     whose support cannot be assumed.
//   - Mode, from CHATCLI_TLS_PQ:
//     prefer (the default) leaves the TLS stack's own choice, which
//     negotiates a hybrid group (ML-KEM-768) with every peer that has one
//     and a classical curve with the rest;
//     require refuses a classical exchange on Internal connections;
//     cnsa accepts only SecP384r1MLKEM1024 on Internal connections, which
//     is ML-KEM-1024, the parameter set CNSA 2.0 names, paired with P-384;
//     require-all and cnsa-all add to each of those that External
//     connections refuse a classical exchange too.
//
// The TLS stack picks among the groups both ends allow in an order of its
// own, with the ML-KEM-768 hybrids first, and ignores the order a
// configuration lists them in. A policy can therefore only choose which
// groups are allowed: ML-KEM-1024 is negotiated when nothing weaker is on
// the list, which is what cnsa does, and cannot be merely preferred.
//
// The record cipher is not part of the policy: the Go TLS stack does not
// let TLS 1.3 cipher suites be chosen, and every suite it offers
// (AES-128-GCM, AES-256-GCM, ChaCha20-Poly1305) is used with a key derived
// from the exchange this package governs.
package pqtls

import (
	"crypto/tls"
	"fmt"
	"os"
	"slices"
	"strings"
)

// EnvMode names the environment variable that selects the mode.
const EnvMode = "CHATCLI_TLS_PQ"

// Mode is how strictly a post-quantum key exchange is demanded.
type Mode int

const (
	// Prefer leaves the TLS stack's choice: hybrid when the peer has it.
	Prefer Mode = iota
	// Require refuses a classical key exchange between ChatCLI components.
	Require
	// RequireAll refuses a classical key exchange on every connection.
	RequireAll
	// CNSA accepts only ML-KEM-1024 (SecP384r1MLKEM1024) between ChatCLI
	// components.
	CNSA
	// CNSAAll is CNSA, and refuses a classical key exchange on External
	// connections as well.
	CNSAAll
)

// modeNames are the CHATCLI_TLS_PQ values, by mode.
var modeNames = map[Mode]string{
	Prefer:     "prefer",
	Require:    "require",
	RequireAll: "require-all",
	CNSA:       "cnsa",
	CNSAAll:    "cnsa-all",
}

// String is the value of CHATCLI_TLS_PQ that selects the mode.
func (m Mode) String() string {
	if name, ok := modeNames[m]; ok {
		return name
	}
	return modeNames[Prefer]
}

// Scope says who is on the other end of a connection.
type Scope int

const (
	// Internal is a connection between ChatCLI components.
	Internal Scope = iota
	// External is a connection to a service ChatCLI does not ship.
	External
)

// ParseMode reads a CHATCLI_TLS_PQ value. Empty means Prefer. A value that
// does not parse is an error and comes with CNSAAll, the strictest mode.
func ParseMode(value string) (Mode, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return Prefer, nil
	}
	for mode, name := range modeNames {
		if name == value {
			return mode, nil
		}
	}
	return CNSAAll, fmt.Errorf("%s=%q is not one of prefer, require, require-all, cnsa, cnsa-all", EnvMode, value)
}

// ModeFromEnv reads the mode from the environment. A value that does not
// parse is an error and comes with the strictest mode: someone who set the
// variable meant to tighten the policy, and a typo must not relax it.
func ModeFromEnv() (Mode, error) {
	return ParseMode(os.Getenv(EnvMode))
}

// CurrentMode is ModeFromEnv for callers that have nowhere to report the
// error; they get the strict mode the error comes with. Processes report
// the error once at startup (see Validate).
func CurrentMode() Mode {
	mode, _ := ModeFromEnv()
	return mode
}

// Validate reports a CHATCLI_TLS_PQ value that does not parse.
func Validate() error {
	_, err := ModeFromEnv()
	return err
}

// hybridGroups are the post-quantum groups. SecP384r1MLKEM1024 pairs
// P-384 with ML-KEM-1024; the other two pair a classical curve with
// ML-KEM-768 and are what most of the Internet deploys today.
var hybridGroups = []tls.CurveID{
	tls.SecP384r1MLKEM1024,
	tls.X25519MLKEM768,
	tls.SecP256r1MLKEM768,
}

// cnsaGroups is the one group of the CNSA modes.
var cnsaGroups = []tls.CurveID{tls.SecP384r1MLKEM1024}

// IsPostQuantum reports whether a negotiated group is a hybrid
// post-quantum one.
func IsPostQuantum(group tls.CurveID) bool {
	return slices.Contains(hybridGroups, group)
}

// Groups returns the only key exchange groups a connection may use, or
// nil when the mode does not constrain it and the TLS stack's defaults
// stay. Their order means nothing (see the package comment).
func Groups(mode Mode, scope Scope) []tls.CurveID {
	if scope == Internal {
		switch mode {
		case CNSA, CNSAAll:
			return slices.Clone(cnsaGroups)
		case Require, RequireAll:
			return slices.Clone(hybridGroups)
		}
		return nil
	}
	if mode == RequireAll || mode == CNSAAll {
		return slices.Clone(hybridGroups)
	}
	return nil
}

// Enforced reports whether mode refuses a classical key exchange on a
// connection of the given scope.
func Enforced(mode Mode, scope Scope) bool {
	return Groups(mode, scope) != nil
}

// Apply sets the policy of the mode in the environment on cfg and returns
// it. A nil cfg stays nil unless the policy needs to set something.
func Apply(cfg *tls.Config, scope Scope) *tls.Config {
	return ApplyMode(cfg, CurrentMode(), scope)
}

// ApplyMode is Apply with an explicit mode.
//
// A constrained connection also gets TLS 1.3 as its minimum version, the
// only version with these groups, so a peer cannot answer in TLS 1.2 with
// a classical exchange.
func ApplyMode(cfg *tls.Config, mode Mode, scope Scope) *tls.Config {
	groups := Groups(mode, scope)
	if groups == nil {
		return cfg
	}
	if cfg == nil {
		cfg = &tls.Config{}
	}
	cfg.CurvePreferences = groups
	if cfg.MinVersion < tls.VersionTLS13 {
		cfg.MinVersion = tls.VersionTLS13
	}
	return cfg
}

// ClassicalExchangeError is returned by Check for a connection whose key
// exchange the mode does not allow: a classical one, or under the CNSA
// modes anything but ML-KEM-1024 between ChatCLI components.
type ClassicalExchangeError struct {
	// Group is what the connection negotiated.
	Group tls.CurveID
	// Version is the negotiated TLS version.
	Version uint16
}

func (e *ClassicalExchangeError) Error() string {
	return fmt.Sprintf("TLS key exchange %s (%s) is not allowed by %s=%s",
		e.Group, tls.VersionName(e.Version), EnvMode, CurrentMode())
}

// Check verifies a finished handshake against the policy. Connections
// configured by Apply cannot fail it; it exists for TLS stacks that take
// their own configuration (the browser-fingerprint transport), where the
// negotiated group is the only thing that can be checked.
func Check(mode Mode, scope Scope, version uint16, group tls.CurveID) error {
	allowed := Groups(mode, scope)
	if allowed == nil {
		return nil
	}
	if version >= tls.VersionTLS13 && slices.Contains(allowed, group) {
		return nil
	}
	return &ClassicalExchangeError{Group: group, Version: version}
}

// Describe names the key exchange of a finished connection for a status
// line or a log field, such as "SecP384r1MLKEM1024 (post-quantum hybrid)".
// RefusePlaintext returns an error when mode forbids a connection without
// TLS in scope, and nil otherwise. A strict mode demands a post-quantum
// key exchange, and a plaintext connection has no key exchange at all, so
// every place that would open or accept one asks here first.
func RefusePlaintext(mode Mode, scope Scope) error {
	if !Enforced(mode, scope) {
		return nil
	}
	return fmt.Errorf("%s=%s requires TLS: a plaintext connection has no key exchange to protect", EnvMode, mode)
}

func Describe(state tls.ConnectionState) string {
	if IsPostQuantum(state.CurveID) {
		return state.CurveID.String() + " (post-quantum hybrid)"
	}
	if state.CurveID == 0 {
		return "unknown (classical)"
	}
	return state.CurveID.String() + " (classical)"
}
