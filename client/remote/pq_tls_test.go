/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package remote

import (
	"context"
	"crypto/tls"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/diillson/chatcli/pkg/pqtls"
	pb "github.com/diillson/chatcli/proto/chatcli/v1"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// startGroupLimitedServer serves gRPC over TLS with the key exchange
// groups shaped by configure, and records the group of the last handshake.
func startGroupLimitedServer(t *testing.T, configure func(*tls.Config)) (addr, caFile string, group *atomic.Uint32) {
	t.Helper()
	certSrc := httptest.NewUnstartedServer(http.NotFoundHandler())
	certSrc.StartTLS()
	cert := certSrc.TLS.Certificates[0]
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certSrc.Certificate().Raw})
	certSrc.Close()
	caFile = filepath.Join(t.TempDir(), "ca.crt")
	if err := os.WriteFile(caFile, caPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	group = &atomic.Uint32{}
	cfg := &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS13,
		VerifyConnection: func(cs tls.ConnectionState) error {
			group.Store(uint32(cs.CurveID))
			return nil
		},
	}
	configure(cfg)
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer(grpc.Creds(credentials.NewTLS(cfg)))
	pb.RegisterChatCLIServiceServer(srv, healthOnlyServer{})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	return lis.Addr().String(), caFile, group
}

func healthThrough(t *testing.T, addr, caFile string) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	c, err := NewClient(ctx, Config{Address: addr, CertFile: caFile}, zap.NewNop())
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	_, _, err = c.Health(ctx)
	return err
}

// The client's side of CHATCLI_TLS_PQ, against real gRPC servers.
func TestNewClient_PostQuantumPolicy(t *testing.T) {
	t.Setenv("CHATCLI_TLS_CLIENT_CERT", "")
	stock := func(*tls.Config) {}
	classicalOnly := func(c *tls.Config) { c.CurvePreferences = []tls.CurveID{tls.X25519, tls.CurveP256} }
	asServer := func(mode pqtls.Mode) func(*tls.Config) {
		return func(c *tls.Config) { pqtls.ApplyMode(c, mode, pqtls.Internal) }
	}

	// Default mode: a hybrid group with a server that has one, and still a
	// connection with a server that has none.
	t.Setenv(pqtls.EnvMode, "")
	addr, ca, group := startGroupLimitedServer(t, stock)
	if err := healthThrough(t, addr, ca); err != nil || !pqtls.IsPostQuantum(tls.CurveID(group.Load())) {
		t.Fatalf("default mode, stock server: group=%v err=%v", tls.CurveID(group.Load()), err)
	}
	addr, ca, group = startGroupLimitedServer(t, classicalOnly)
	if err := healthThrough(t, addr, ca); err != nil || pqtls.IsPostQuantum(tls.CurveID(group.Load())) {
		t.Fatalf("default mode, classical-only server: group=%v err=%v", tls.CurveID(group.Load()), err)
	}

	// cnsa on the client alone is enough for ML-KEM-1024 with a server on
	// its defaults; so is cnsa on the server alone.
	t.Setenv(pqtls.EnvMode, "cnsa")
	addr, ca, group = startGroupLimitedServer(t, stock)
	if err := healthThrough(t, addr, ca); err != nil || tls.CurveID(group.Load()) != tls.SecP384r1MLKEM1024 {
		t.Fatalf("cnsa client, stock server: group=%v err=%v", tls.CurveID(group.Load()), err)
	}
	t.Setenv(pqtls.EnvMode, "")
	addr, ca, group = startGroupLimitedServer(t, asServer(pqtls.CNSA))
	if err := healthThrough(t, addr, ca); err != nil || tls.CurveID(group.Load()) != tls.SecP384r1MLKEM1024 {
		t.Fatalf("default client, cnsa server: group=%v err=%v", tls.CurveID(group.Load()), err)
	}

	// The strict modes refuse a server without post-quantum groups.
	for _, mode := range []string{"require", "require-all", "cnsa", "cnsa-all"} {
		t.Setenv(pqtls.EnvMode, mode)
		addr, ca, _ = startGroupLimitedServer(t, classicalOnly)
		if err := healthThrough(t, addr, ca); err == nil {
			t.Fatalf("%s completed a classical key exchange", mode)
		}
	}
}

// CHATCLI_ALLOW_INSECURE opts into plaintext; a strict post-quantum mode
// forbids it. The stricter setting wins.
func TestNewClient_StrictModeRefusesPlaintext(t *testing.T) {
	t.Setenv("CHATCLI_ALLOW_INSECURE", "true")
	for _, mode := range []string{"require", "cnsa", "require-all", "cnsa-all"} {
		t.Setenv(pqtls.EnvMode, mode)
		c, err := NewClient(context.Background(), Config{Address: "127.0.0.1:1"}, zap.NewNop())
		if err == nil {
			_ = c.Close()
			t.Fatalf("%s: a plaintext client was built", mode)
		}
		if !strings.Contains(err.Error(), pqtls.EnvMode) || !strings.Contains(err.Error(), "CHATCLI_ALLOW_INSECURE") {
			t.Fatalf("%s: the error must name both settings: %v", mode, err)
		}
	}
	t.Setenv(pqtls.EnvMode, "prefer")
	c, err := NewClient(context.Background(), Config{Address: "127.0.0.1:1"}, zap.NewNop())
	if err != nil {
		t.Fatalf("prefer keeps the plaintext opt-in: %v", err)
	}
	_ = c.Close()
}
