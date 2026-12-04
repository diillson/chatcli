/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package utils

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/pkg/pqtls"
	"go.uber.org/zap"
)

// isolateGlobalTLS restores the process-wide TLS state a test changes.
func isolateGlobalTLS(t *testing.T) *http.Transport {
	t.Helper()
	dt, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		t.Skip("http.DefaultTransport is not *http.Transport")
	}
	prevDefault := dt.TLSClientConfig
	prevGlobal := globalTLSConfig.Load()
	t.Cleanup(func() {
		dt.TLSClientConfig = prevDefault
		globalTLSConfig.Store(prevGlobal)
	})
	t.Setenv(envCABundle, "")
	t.Setenv(envInsecureSkipVerify, "")
	return dt
}

func allHybrid(groups []tls.CurveID) bool {
	if len(groups) == 0 {
		return false
	}
	for _, g := range groups {
		if !pqtls.IsPostQuantum(g) {
			return false
		}
	}
	return true
}

func TestApplyGlobalTLSTrustCarriesPostQuantumPolicy(t *testing.T) {
	dt := isolateGlobalTLS(t)

	// Modes that constrain outbound connections need no trust override to
	// take effect, and reach bare http clients through the default transport.
	for _, mode := range []string{"require-all", "cnsa-all"} {
		t.Setenv(pqtls.EnvMode, mode)
		ApplyGlobalTLSTrust(zap.NewNop())
		cfg := GlobalTLSConfig()
		if cfg == nil || !allHybrid(cfg.CurvePreferences) || cfg.MinVersion != tls.VersionTLS13 {
			t.Fatalf("%s: global config = %+v", mode, cfg)
		}
		if dt.TLSClientConfig == nil || !allHybrid(dt.TLSClientConfig.CurvePreferences) {
			t.Fatalf("%s: http.DefaultTransport did not get the policy", mode)
		}
		h1 := NewHTTPClientH1(zap.NewNop(), time.Second)
		inner := h1.Transport.(*LoggingTransport).Transport.(*http.Transport)
		if !allHybrid(inner.TLSClientConfig.CurvePreferences) || inner.TLSClientConfig.NextProtos[0] != "http/1.1" {
			t.Fatalf("%s: HTTP/1.1 client config = %+v", mode, inner.TLSClientConfig)
		}
	}

	// With a trust override the two compose.
	t.Setenv(envCABundle, writeTestCABundle(t))
	ApplyGlobalTLSTrust(zap.NewNop())
	if cfg := GlobalTLSConfig(); cfg == nil || cfg.RootCAs == nil || !allHybrid(cfg.CurvePreferences) {
		t.Fatalf("trust override + policy = %+v", cfg)
	}
}

func TestApplyGlobalTLSTrustLeavesOutboundAloneByDefault(t *testing.T) {
	dt := isolateGlobalTLS(t)
	prev := dt.TLSClientConfig
	// prefer, and the modes that only cover ChatCLI's own links.
	for _, mode := range []string{"", "prefer", "require", "cnsa"} {
		t.Setenv(pqtls.EnvMode, mode)
		ApplyGlobalTLSTrust(zap.NewNop())
		if GlobalTLSConfig() != nil || dt.TLSClientConfig != prev {
			t.Fatalf("mode %q changed outbound TLS", mode)
		}
	}
	// A trust override under those modes keeps the stack's own groups.
	t.Setenv(pqtls.EnvMode, "require")
	t.Setenv(envCABundle, writeTestCABundle(t))
	ApplyGlobalTLSTrust(zap.NewNop())
	if cfg := GlobalTLSConfig(); cfg == nil || cfg.CurvePreferences != nil || cfg.MinVersion != tls.VersionTLS12 {
		t.Fatalf("trust override under require = %+v", cfg)
	}
}

func TestInvalidPostQuantumModeIsVisibleAndStrict(t *testing.T) {
	i18n.Init()
	isolateGlobalTLS(t)
	var out bytes.Buffer
	prevW := insecureTLSWarnings
	insecureTLSWarnings = &out
	insecureTLSWarned.Delete(pqtls.EnvMode)
	t.Cleanup(func() {
		insecureTLSWarnings = prevW
		insecureTLSWarned.Delete(pqtls.EnvMode)
	})

	t.Setenv(pqtls.EnvMode, "requre-all")
	ApplyGlobalTLSTrust(zap.NewNop())
	ApplyGlobalTLSTrust(zap.NewNop())
	if cfg := GlobalTLSConfig(); cfg == nil || !allHybrid(cfg.CurvePreferences) {
		t.Fatalf("a typo relaxed the policy: %+v", cfg)
	}
	if got := out.String(); strings.Count(got, "requre-all") != 1 || !strings.Contains(got, "cnsa-all") {
		t.Fatalf("warning (expected once, naming the value and the mode in effect) = %q", got)
	}
}

// pqTestServer is a local HTTPS server limited to the given key exchange
// groups (nil = the stack's defaults), trusted through the global config.
func pqTestServer(t *testing.T, groups []tls.CurveID) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	srv.EnableHTTP2 = true
	srv.TLS = &tls.Config{CurvePreferences: groups, MinVersion: tls.VersionTLS12}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	prev := globalTLSConfig.Load()
	globalTLSConfig.Store(&tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12})
	t.Cleanup(func() { globalTLSConfig.Store(prev) })
	return srv
}

// The browser-fingerprint transport cannot be told which groups to offer,
// so the policy is checked on the finished handshake.
func TestChromeTLSTransportFollowsPostQuantumPolicy(t *testing.T) {
	get := func(srv *httptest.Server) error {
		client := &http.Client{Transport: NewChromeTLSTransport(), Timeout: 10 * time.Second}
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		_ = resp.Body.Close()
		return nil
	}
	classical := pqTestServer(t, []tls.CurveID{tls.X25519, tls.CurveP256})
	hybrid := pqTestServer(t, nil)

	t.Setenv(pqtls.EnvMode, "prefer")
	if err := get(classical); err != nil {
		t.Fatalf("prefer with a classical-only server: %v", err)
	}
	t.Setenv(pqtls.EnvMode, "cnsa") // covers ChatCLI's own links only
	if err := get(classical); err != nil {
		t.Fatalf("cnsa must not constrain an external server: %v", err)
	}
	t.Setenv(pqtls.EnvMode, "require-all")
	err := get(classical)
	if err == nil || !strings.Contains(err.Error(), pqtls.EnvMode) {
		t.Fatalf("require-all with a classical-only server: %v", err)
	}
	// Control: the same mode against a server with hybrid groups connects,
	// so the refusal above is the policy and not a broken transport.
	pool := x509.NewCertPool()
	pool.AddCert(hybrid.Certificate())
	globalTLSConfig.Store(&tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12})
	if err := get(hybrid); err != nil {
		t.Fatalf("require-all with a hybrid-capable server: %v", err)
	}
}
