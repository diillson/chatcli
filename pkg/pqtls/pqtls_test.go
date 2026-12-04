/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package pqtls

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

func TestParseMode(t *testing.T) {
	for value, want := range map[string]Mode{
		"": Prefer, "prefer": Prefer, " Prefer ": Prefer,
		"require": Require, "REQUIRE": Require, "require-all": RequireAll,
		"cnsa": CNSA, "CNSA-all": CNSAAll,
	} {
		got, err := ParseMode(value)
		if err != nil || got != want {
			t.Errorf("ParseMode(%q) = %v, %v; want %v", value, got, err, want)
		}
		if round, _ := ParseMode(got.String()); round != got {
			t.Errorf("%v does not round-trip through String", got)
		}
	}
	if Mode(99).String() != "prefer" {
		t.Error("an unknown mode value must not print as a strict one")
	}
	// A typo must not relax the policy.
	for _, value := range []string{"required", "true", "strict", "require_all", "cnsa2"} {
		got, err := ParseMode(value)
		if err == nil || got != CNSAAll || !strings.Contains(err.Error(), EnvMode) {
			t.Errorf("ParseMode(%q) = %v, %v; want the strictest mode and an error naming %s", value, got, err, EnvMode)
		}
	}
}

func TestModeFromEnv(t *testing.T) {
	t.Setenv(EnvMode, "")
	if CurrentMode() != Prefer || Validate() != nil {
		t.Fatal("unset must be prefer")
	}
	t.Setenv(EnvMode, "require")
	if CurrentMode() != Require || Validate() != nil {
		t.Fatal("require not read from the environment")
	}
	t.Setenv(EnvMode, "requre")
	if CurrentMode() != CNSAAll || Validate() == nil {
		t.Fatal("a typo must be reported and fail strict")
	}
}

func TestGroups(t *testing.T) {
	hybrids := len(hybridGroups)
	cases := []struct {
		mode  Mode
		scope Scope
		want  int // number of allowed groups; 0 = stack defaults
	}{
		{Prefer, Internal, 0}, {Prefer, External, 0},
		{Require, Internal, hybrids}, {Require, External, 0},
		{RequireAll, Internal, hybrids}, {RequireAll, External, hybrids},
		{CNSA, Internal, 1}, {CNSA, External, 0},
		{CNSAAll, Internal, 1}, {CNSAAll, External, hybrids},
	}
	for _, c := range cases {
		groups := Groups(c.mode, c.scope)
		if len(groups) != c.want || Enforced(c.mode, c.scope) != (c.want > 0) {
			t.Errorf("Groups(%v,%v) = %v, want %d group(s)", c.mode, c.scope, groups, c.want)
		}
		for _, g := range groups {
			if !IsPostQuantum(g) {
				t.Errorf("Groups(%v,%v) allows the classical group %v", c.mode, c.scope, g)
			}
		}
		if c.want == 1 && groups[0] != tls.SecP384r1MLKEM1024 {
			t.Errorf("Groups(%v,%v) = %v, want ML-KEM-1024 alone", c.mode, c.scope, groups)
		}
	}
	// The returned slice is the caller's: changing it must not change the policy.
	g := Groups(CNSA, Internal)
	g[0] = tls.X25519
	if Groups(CNSA, Internal)[0] != tls.SecP384r1MLKEM1024 {
		t.Fatal("Groups returned shared state")
	}
}

func TestApplyMode(t *testing.T) {
	if ApplyMode(nil, Prefer, External) != nil || ApplyMode(nil, Prefer, Internal) != nil || ApplyMode(nil, CNSA, External) != nil {
		t.Fatal("a nil config must stay nil when the policy sets nothing")
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: "x"}
	for _, scope := range []Scope{Internal, External} {
		if got := ApplyMode(cfg, Prefer, scope); got != cfg || cfg.CurvePreferences != nil || cfg.MinVersion != tls.VersionTLS12 {
			t.Fatalf("prefer changed the config: %+v", cfg.CurvePreferences)
		}
	}
	created := ApplyMode(nil, RequireAll, External)
	if created == nil || created.MinVersion != tls.VersionTLS13 || len(created.CurvePreferences) != len(hybridGroups) {
		t.Fatalf("require-all on a nil config = %+v", created)
	}
	ApplyMode(cfg, CNSA, Internal)
	if cfg.MinVersion != tls.VersionTLS13 || len(cfg.CurvePreferences) != 1 || cfg.ServerName != "x" {
		t.Fatalf("cnsa/internal = %+v", cfg)
	}
	t.Setenv(EnvMode, "require")
	if got := Apply(&tls.Config{}, Internal); got.MinVersion != tls.VersionTLS13 || len(got.CurvePreferences) != len(hybridGroups) {
		t.Fatal("Apply did not read the mode from the environment")
	}
}

func TestCheckAndDescribe(t *testing.T) {
	if err := Check(Prefer, Internal, tls.VersionTLS12, tls.X25519); err != nil {
		t.Fatalf("prefer never refuses: %v", err)
	}
	if err := Check(Require, External, tls.VersionTLS13, tls.X25519); err != nil {
		t.Fatalf("require does not cover external connections: %v", err)
	}
	if err := Check(RequireAll, External, tls.VersionTLS13, tls.X25519MLKEM768); err != nil {
		t.Fatalf("a hybrid group passes: %v", err)
	}
	var classical *ClassicalExchangeError
	err := Check(RequireAll, External, tls.VersionTLS13, tls.X25519)
	if !errors.As(err, &classical) || classical.Group != tls.X25519 || !strings.Contains(err.Error(), "X25519") {
		t.Fatalf("classical exchange under require-all = %v", err)
	}
	if err := Check(Require, Internal, tls.VersionTLS12, 0); err == nil {
		t.Fatal("TLS 1.2 passed an enforced check")
	}
	if err := Check(CNSA, Internal, tls.VersionTLS13, tls.X25519MLKEM768); err == nil {
		t.Fatal("ML-KEM-768 passed the CNSA check")
	}
	if err := Check(CNSA, Internal, tls.VersionTLS13, tls.SecP384r1MLKEM1024); err != nil {
		t.Fatalf("ML-KEM-1024 under CNSA: %v", err)
	}
	if got := Describe(tls.ConnectionState{CurveID: tls.SecP384r1MLKEM1024}); !strings.Contains(got, "SecP384r1MLKEM1024") || !strings.Contains(got, "post-quantum") {
		t.Fatalf("Describe hybrid = %q", got)
	}
	if got := Describe(tls.ConnectionState{CurveID: tls.X25519}); !strings.Contains(got, "classical") {
		t.Fatalf("Describe classical = %q", got)
	}
	if got := Describe(tls.ConnectionState{}); !strings.Contains(got, "classical") {
		t.Fatalf("Describe unknown = %q", got)
	}
}

// testCertificate is a throwaway self-signed server certificate.
func testCertificate(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "pqtls.test"},
		DNSNames:     []string{"pqtls.test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, pool
}

// handshake runs a real TLS handshake between the two configs over a
// loopback socket and returns the client's view of it.
func handshake(t *testing.T, server, client *tls.Config) (tls.ConnectionState, error) {
	t.Helper()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", server)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_ = conn.(*tls.Conn).Handshake()
		_, _ = conn.Read(make([]byte, 1))
	}()
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	conn, err := tls.DialWithDialer(dialer, "tcp", ln.Addr().String(), client)
	if err != nil {
		return tls.ConnectionState{}, err
	}
	defer func() { _ = conn.Close() }()
	return conn.ConnectionState(), nil
}

// The policy is only worth what the TLS stack does with it, so these run
// real handshakes.
func TestHandshakes(t *testing.T) {
	cert, roots := testCertificate(t)
	serverWith := func(mode Mode, scope Scope) *tls.Config {
		return ApplyMode(&tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}, mode, scope)
	}
	clientWith := func(mode Mode, scope Scope) *tls.Config {
		return ApplyMode(&tls.Config{RootCAs: roots, ServerName: "pqtls.test", MinVersion: tls.VersionTLS12}, mode, scope)
	}
	classicalOnly := func(cfg *tls.Config) *tls.Config {
		cfg.CurvePreferences = []tls.CurveID{tls.X25519, tls.CurveP256}
		return cfg
	}
	plainServer := func() *tls.Config {
		return &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	}
	plainClient := func() *tls.Config {
		return &tls.Config{RootCAs: roots, ServerName: "pqtls.test", MinVersion: tls.VersionTLS12}
	}

	// Two ChatCLI components on the default mode: a hybrid group, chosen by
	// the stack (ML-KEM-768).
	state, err := handshake(t, serverWith(Prefer, Internal), clientWith(Prefer, Internal))
	if err != nil || !IsPostQuantum(state.CurveID) || state.Version != tls.VersionTLS13 {
		t.Fatalf("default mode: group=%v version=%x err=%v", state.CurveID, state.Version, err)
	}
	// Under the CNSA modes: ML-KEM-1024, and it takes only one end to ask.
	// Turning the mode on does not need a coordinated rollout, since the
	// other end, on its defaults, already offers the group.
	for _, pair := range [][2]Mode{{CNSA, CNSA}, {CNSAAll, Prefer}, {Prefer, CNSA}, {CNSA, Require}, {Require, CNSAAll}} {
		state, err := handshake(t, serverWith(pair[0], Internal), clientWith(pair[1], Internal))
		if err != nil || state.CurveID != tls.SecP384r1MLKEM1024 {
			t.Fatalf("server %v, client %v: group=%v err=%v", pair[0], pair[1], state.CurveID, err)
		}
	}
	// A stock TLS 1.3 peer (an older ChatCLI) meets a CNSA end as well.
	if state, err := handshake(t, serverWith(CNSA, Internal), plainClient()); err != nil || state.CurveID != tls.SecP384r1MLKEM1024 {
		t.Fatalf("cnsa server, stock client: %v %v", state.CurveID, err)
	}
	// Require: a hybrid group, in every combination of the two ends.
	for _, pair := range [][2]Mode{{Require, Require}, {Require, Prefer}, {Prefer, RequireAll}} {
		state, err := handshake(t, serverWith(pair[0], Internal), clientWith(pair[1], Internal))
		if err != nil || !IsPostQuantum(state.CurveID) {
			t.Fatalf("server %v, client %v: group=%v err=%v", pair[0], pair[1], state.CurveID, err)
		}
	}
	if state, err := handshake(t, plainServer(), clientWith(RequireAll, External)); err != nil || !IsPostQuantum(state.CurveID) {
		t.Fatalf("stock server, strict external client: %v %v", state.CurveID, err)
	}

	// Prefer still completes with a peer that has only classical curves.
	state, err = handshake(t, classicalOnly(plainServer()), clientWith(Prefer, Internal))
	if err != nil || IsPostQuantum(state.CurveID) {
		t.Fatalf("prefer with a classical-only server: group=%v err=%v", state.CurveID, err)
	}

	// Require refuses that, from either side.
	if _, err := handshake(t, classicalOnly(plainServer()), clientWith(Require, Internal)); err == nil {
		t.Fatal("a strict client completed a classical handshake")
	}
	if _, err := handshake(t, serverWith(Require, Internal), classicalOnly(plainClient())); err == nil {
		t.Fatal("a strict server completed a classical handshake")
	}
	// And a TLS 1.2 peer, which has no hybrid groups at all.
	old := plainClient()
	old.MaxVersion = tls.VersionTLS12
	if _, err := handshake(t, serverWith(Require, Internal), old); err == nil {
		t.Fatal("a strict server completed a TLS 1.2 handshake")
	}
	// CNSA refuses a peer whose strongest group is ML-KEM-768.
	mlkem768 := plainClient()
	mlkem768.CurvePreferences = []tls.CurveID{tls.X25519MLKEM768, tls.X25519}
	if _, err := handshake(t, serverWith(CNSA, Internal), mlkem768); err == nil {
		t.Fatal("a CNSA server completed an ML-KEM-768 handshake")
	}
	if state, err := handshake(t, serverWith(Require, Internal), mlkem768); err != nil || state.CurveID != tls.X25519MLKEM768 {
		t.Fatalf("require with an ML-KEM-768 peer: %v %v", state.CurveID, err)
	}
	// Require and CNSA leave external connections alone; the -all modes do not.
	for _, mode := range []Mode{Require, CNSA} {
		if _, err := handshake(t, classicalOnly(plainServer()), clientWith(mode, External)); err != nil {
			t.Fatalf("%v must not constrain external connections: %v", mode, err)
		}
	}
	for _, mode := range []Mode{RequireAll, CNSAAll} {
		if _, err := handshake(t, classicalOnly(plainServer()), clientWith(mode, External)); err == nil {
			t.Fatalf("%v completed a classical handshake with an external server", mode)
		}
	}
}
