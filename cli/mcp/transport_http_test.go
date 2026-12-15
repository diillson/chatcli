/*
 * ChatCLI - Tests for the Streamable HTTP MCP transport
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 *
 * Each test spins a small httptest.Server that impersonates one of
 * the server-side shapes allowed by the 2025-03-26 spec, then drives
 * the transport via its public Call surface. The aim is to lock the
 * happy paths (JSON one-shot, SSE upgrade, 202 notification) plus the
 * edges that bit us in the wild — session header propagation, auth
 * injection, and timeout localization.
 */
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/diillson/chatcli/auth"
	"go.uber.org/zap"
)

// newTestServerConfig builds the minimal ServerConfig the transport
// needs. Callers override URL after the test server is up.
func newTestServerConfig(url string) ServerConfig {
	return ServerConfig{
		Name:      "test",
		Transport: TransportStreamableHTTP,
		URL:       url,
		Enabled:   true,
	}
}

func newTestTransport(t *testing.T, srv *httptest.Server, mutate func(*ServerConfig)) *httpTransport {
	t.Helper()
	cfg := newTestServerConfig(srv.URL)
	if mutate != nil {
		mutate(&cfg)
	}
	tr, err := newHTTPTransport(context.Background(), cfg, zap.NewNop(), nil, "test")
	if err != nil {
		t.Fatalf("newHTTPTransport: %v", err)
	}
	t.Cleanup(func() { _ = tr.Close(context.Background()) })
	return tr
}

func TestHTTPTransport_RequiresURL(t *testing.T) {
	cfg := ServerConfig{Name: "x", Transport: TransportStreamableHTTP}
	if _, err := newHTTPTransport(context.Background(), cfg, zap.NewNop(), nil, "x"); err == nil {
		t.Fatalf("expected error when URL is empty")
	}
}

// TestHTTPTransport_PreservesTrailingSlashInURL locks in the fact
// that a trailing slash in the configured URL survives unchanged
// to the wire. FastMCP and other Starlette/FastAPI-mounted servers
// only answer on the slashed path and 307-redirect the other, which
// some corporate proxies break across — the only safe behavior is
// to never normalize the path here.
func TestHTTPTransport_PreservesTrailingSlashInURL(t *testing.T) {
	cases := []struct {
		name, configured, wantPath string
	}{
		{"slashed", "/mcp/", "/mcp/"},
		{"bare", "/mcp", "/mcp"},
		{"root-slash", "/", "/"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var seenPath string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				seenPath = r.URL.Path
				w.Header().Set("Content-Type", "application/json")
				var req jsonRPCRequest
				_ = json.NewDecoder(r.Body).Decode(&req)
				_ = json.NewEncoder(w).Encode(jsonRPCResponse{
					JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(`{}`),
				})
			}))
			defer srv.Close()

			cfg := newTestServerConfig(srv.URL + tc.configured)
			tr, err := newHTTPTransport(context.Background(), cfg, zap.NewNop(), nil, "test")
			if err != nil {
				t.Fatalf("newHTTPTransport: %v", err)
			}
			t.Cleanup(func() { _ = tr.Close(context.Background()) })

			if _, err := tr.Call("ping", nil); err != nil {
				t.Fatalf("Call: %v", err)
			}
			if seenPath != tc.wantPath {
				t.Errorf("server saw path %q, want %q (URL must be preserved verbatim)", seenPath, tc.wantPath)
			}
		})
	}
}

func TestHTTPTransport_JSONOneShotResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		accept := r.Header.Get("Accept")
		if !strings.Contains(accept, "application/json") {
			t.Errorf("Accept missing application/json: %q", accept)
		}
		if !strings.Contains(accept, "text/event-stream") {
			t.Errorf("Accept missing text/event-stream: %q", accept)
		}
		// Strict-first servers (FastMCP, some Workers MCP gateways)
		// return HTTP 406 / JSON-RPC -32600 when text/event-stream is
		// not the first listed type. Lock the order in so a future
		// "simplification" of the header cannot silently reintroduce
		// the bug.
		if idxSSE, idxJSON := strings.Index(accept, "text/event-stream"), strings.Index(accept, "application/json"); idxSSE > idxJSON {
			t.Errorf("Accept must list text/event-stream before application/json; got %q", accept)
		}
		var req jsonRPCRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode req: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  json.RawMessage(`{"hello":"world"}`),
		})
	}))
	defer srv.Close()

	tr := newTestTransport(t, srv, nil)
	got, err := tr.Call("ping", nil)
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if string(got) != `{"hello":"world"}` {
		t.Errorf("Result = %s, want {\"hello\":\"world\"}", string(got))
	}
}

func TestHTTPTransport_SSEUpgradeResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req jsonRPCRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode req: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)

		// A leading server-initiated notification (no ID) — should
		// be routed to channelMgr but ignored by the caller.
		_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", `{"jsonrpc":"2.0","method":"notify","params":{"x":1}}`)
		if flusher != nil {
			flusher.Flush()
		}
		// Then the actual response to our request.
		_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":{"ok":true}}`, req.ID))
		if flusher != nil {
			flusher.Flush()
		}
	}))
	defer srv.Close()

	tr := newTestTransport(t, srv, nil)
	got, err := tr.Call("tools/list", nil)
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if string(got) != `{"ok":true}` {
		t.Errorf("Result = %s, want {\"ok\":true}", string(got))
	}
}

func TestHTTPTransport_202NotificationReturnsNilResult(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	tr := newTestTransport(t, srv, nil)
	got, err := tr.Call("notifications/initialized", nil)
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if got != nil {
		t.Errorf("Result = %s, want nil for 202 notification", string(got))
	}
}

func TestHTTPTransport_HTTPErrorStatusIsLocalized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, `boom`)
	}))
	defer srv.Close()

	tr := newTestTransport(t, srv, nil)
	_, err := tr.Call("tools/list", nil)
	if err == nil {
		t.Fatalf("expected error on 500")
	}
	if !strings.Contains(err.Error(), "500") {
		t.Errorf("error %q should mention status 500", err.Error())
	}
}

// A 401 is not a generic error: it must surface as an *OAuthRequiredError so
// the agent can trigger authorization, carrying the parsed WWW-Authenticate
// challenge for discovery.
func TestHTTPTransport_UnauthorizedReturnsOAuthRequired(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="https://as.example.com/.well-known/oauth-protected-resource", scope="mcp"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	tr := newTestTransport(t, srv, nil)
	_, err := tr.Call("tools/list", nil)
	oe, ok := IsOAuthRequired(err)
	if !ok {
		t.Fatalf("expected *OAuthRequiredError on 401, got %T: %v", err, err)
	}
	if oe.Challenge.ResourceMetadata != "https://as.example.com/.well-known/oauth-protected-resource" {
		t.Errorf("resource_metadata = %q, want the advertised URL", oe.Challenge.ResourceMetadata)
	}
	if oe.Challenge.Scope != "mcp" {
		t.Errorf("scope = %q, want mcp", oe.Challenge.Scope)
	}
}

// TestHTTPTransport_RefreshesOn401AndRetries proves the full mid-session
// recovery path: a stale token gets a 401, DoWithRefresh transparently
// refreshes it against the discovered token endpoint, and the retried call
// succeeds — all through the real transport with a real OAuth TokenProvider.
func TestHTTPTransport_RefreshesOn401AndRetries(t *testing.T) {
	// Token endpoint: hands out a fresh access token on refresh_token grant.
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.PostForm.Get("grant_type") != "refresh_token" {
			t.Errorf("grant_type = %v", r.PostForm.Get("grant_type"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "new-token", "refresh_token": "r2", "expires_in": 3600, "token_type": "Bearer",
		})
	}))
	defer tokenSrv.Close()

	// MCP server: 401 for the stale token, valid JSON-RPC for the fresh one.
	mcpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer new-token" {
			w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="https://as/x"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req jsonRPCRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jsonRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(`{"ok":true}`)})
	}))
	defer mcpSrv.Close()

	cred := &auth.AuthProfileCredential{
		CredType: auth.CredentialOAuth,
		Provider: auth.ProviderMCP,
		Access:   "stale-token",
		Refresh:  "r1",
		// Future expiry so Token() serves the stale token first; the 401 then
		// drives the invalidate+refresh cycle.
		Expires: auth.TokenExpiryMilli(3600),
	}
	provider := auth.NewOAuthTokenProviderWithRefresh(
		cred, "", "test",
		newMCPRefreshFunc(tokenSrv.URL, tokenClient{id: "client-1"}, "https://srv/mcp", "mcp"),
		zap.NewNop(),
	)
	defer provider.Close()

	tr := newTestTransport(t, mcpSrv, nil)
	tr.tokenProvider = provider

	res, err := tr.Call("tools/list", nil)
	if err != nil {
		t.Fatalf("Call after refresh should succeed, got: %v", err)
	}
	if !strings.Contains(string(res), `"ok":true`) {
		t.Fatalf("unexpected result: %s", string(res))
	}
}

func TestHTTPTransport_RPCErrorPropagates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req jsonRPCRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &jsonRPCError{Code: -32601, Message: "Method not found"},
		})
	}))
	defer srv.Close()

	tr := newTestTransport(t, srv, nil)
	_, err := tr.Call("bogus", nil)
	if err == nil {
		t.Fatalf("expected JSON-RPC error")
	}
	if !strings.Contains(err.Error(), "Method not found") {
		t.Errorf("error %q should carry server message", err.Error())
	}
}

func TestHTTPTransport_SessionIDIsCapturedAndEchoed(t *testing.T) {
	var (
		mu          sync.Mutex
		seenSession []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seenSession = append(seenSession, r.Header.Get("Mcp-Session-Id"))
		mu.Unlock()

		var req jsonRPCRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		// First call (initialize) sets the session ID; subsequent
		// calls must echo it back.
		w.Header().Set("Mcp-Session-Id", "sess-42")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  json.RawMessage(`{}`),
		})
	}))
	defer srv.Close()

	tr := newTestTransport(t, srv, nil)
	if _, err := tr.Call("initialize", nil); err != nil {
		t.Fatalf("initialize: %v", err)
	}
	if _, err := tr.Call("tools/list", nil); err != nil {
		t.Fatalf("tools/list: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(seenSession) != 2 {
		t.Fatalf("seenSession len = %d, want 2", len(seenSession))
	}
	if seenSession[0] != "" {
		t.Errorf("initialize should NOT echo a session header (none known yet); got %q", seenSession[0])
	}
	if seenSession[1] != "sess-42" {
		t.Errorf("second call session header = %q, want sess-42", seenSession[1])
	}
}

func TestHTTPTransport_BearerAuthIsApplied(t *testing.T) {
	t.Setenv("MCP_TOKEN", "super-secret")
	var seenAuth atomic.Value
	seenAuth.Store("")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth.Store(r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		var req jsonRPCRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		_ = json.NewEncoder(w).Encode(jsonRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(`{}`)})
	}))
	defer srv.Close()

	tr := newTestTransport(t, srv, func(c *ServerConfig) {
		c.Auth = &AuthConfig{Type: "bearer", Token: "${MCP_TOKEN}"}
	})
	if _, err := tr.Call("ping", nil); err != nil {
		t.Fatalf("Call: %v", err)
	}
	if got := seenAuth.Load().(string); got != "Bearer super-secret" {
		t.Errorf("Authorization = %q, want Bearer super-secret", got)
	}
}

func TestHTTPTransport_CallTimeoutIsLocalized(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-block // hold the request open until the test closes it
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	defer close(block)

	tr := newTestTransport(t, srv, func(c *ServerConfig) {
		c.Timeout = 1 // 1 second; the handler never responds
	})
	start := time.Now()
	_, err := tr.Call("slow", nil)
	if err == nil {
		t.Fatalf("expected timeout error")
	}
	if time.Since(start) > 5*time.Second {
		t.Fatalf("Call ran much longer than timeout (%s)", time.Since(start))
	}
	if !strings.Contains(err.Error(), "slow") {
		t.Errorf("timeout error %q should mention the method name", err.Error())
	}
}

func TestHTTPTransport_BadContentTypeRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<html>oops</html>")
	}))
	defer srv.Close()

	tr := newTestTransport(t, srv, nil)
	_, err := tr.Call("ping", nil)
	if err == nil {
		t.Fatalf("expected error on text/html response")
	}
	if !strings.Contains(err.Error(), "text/html") {
		t.Errorf("error %q should surface the offending Content-Type", err.Error())
	}
}

func TestHTTPTransport_CloseIsIdempotent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	tr := newTestTransport(t, srv, nil)
	ctx := context.Background()
	if err := tr.Close(ctx); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := tr.Close(ctx); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if _, err := tr.Call("ping", nil); err == nil {
		t.Fatalf("expected Call after Close to error")
	}
}

func TestTransportStreamableHTTPConstant(t *testing.T) {
	if TransportStreamableHTTP != "http" {
		t.Errorf("TransportStreamableHTTP = %q, want \"http\"", TransportStreamableHTTP)
	}
}

// TestHTTPTransport_TerminalRefreshFailureReturnsOAuthRequired guards the
// dead-refresh-token path: when the token endpoint rejects the refresh token
// terminally (401 TOKEN_EXPIRED), the call must surface the actionable
// *OAuthRequiredError — not a generic network failure — and must not retry
// against the MCP server.
func TestHTTPTransport_TerminalRefreshFailureReturnsOAuthRequired(t *testing.T) {
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"TOKEN_EXPIRED","message":"The refresh token has expired."}`))
	}))
	defer tokenSrv.Close()

	// The MCP server must never be reached — the token refresh fails first.
	mcpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("MCP server must not be called when the refresh token is dead")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer mcpSrv.Close()

	cred := &auth.AuthProfileCredential{
		CredType: auth.CredentialOAuth,
		Provider: auth.ProviderMCP,
		Access:   "stale-token",
		Refresh:  "r1",
		Expires:  1, // long expired → Token() must refresh before the call
	}
	provider := auth.NewOAuthTokenProviderWithRefresh(
		cred, "", "test",
		newMCPRefreshFunc(tokenSrv.URL, tokenClient{id: "client-1"}, "https://srv/mcp", "mcp"),
		zap.NewNop(),
	)
	defer provider.Close()

	tr := newTestTransport(t, mcpSrv, nil)
	tr.tokenProvider = provider

	_, err := tr.Call("tools/list", nil)
	if _, ok := IsOAuthRequired(err); !ok {
		t.Fatalf("Call error = %v, want *OAuthRequiredError", err)
	}
}
