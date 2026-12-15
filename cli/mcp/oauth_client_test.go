/*
 * ChatCLI - Tests for pre-registered MCP OAuth clients
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package mcp

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/diillson/chatcli/auth"
	"go.uber.org/zap"
)

// corporateAS stands for an MCP gateway behind an authorization server of the
// Entra ID kind: no dynamic registration, a redirect URI compared as text,
// the resource parameter refused, and resource metadata that names the
// resource by its application URI.
type corporateAS struct {
	srv         *httptest.Server
	redirect    string
	secret      string
	authMethods []string
	authorize   url.Values
	grants      []url.Values
	basicUser   string
	discoveries int
}

func newCorporateAS(t *testing.T, redirect string) *corporateAS {
	t.Helper()
	c := &corporateAS{redirect: redirect}
	reply := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/oauth-protected-resource", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{"resource": "api://client-1", "authorization_servers": []string{c.srv.URL}})
	})
	mux.HandleFunc("/.well-known/oauth-authorization-server", func(w http.ResponseWriter, _ *http.Request) {
		c.discoveries++
		reply(w, map[string]any{"issuer": c.srv.URL, "authorization_endpoint": c.srv.URL + "/authorize",
			"token_endpoint": c.srv.URL + "/token", "scopes_supported": []string{"openid", "offline_access"},
			"token_endpoint_auth_methods_supported": c.authMethods})
	})
	mux.HandleFunc("/authorize", func(w http.ResponseWriter, r *http.Request) {
		c.authorize = r.URL.Query()
		if c.authorize.Has("resource") || c.authorize.Get("client_id") != "client-1" || c.authorize.Get("redirect_uri") != c.redirect {
			http.Error(w, "invalid_request", http.StatusBadRequest)
			return
		}
		http.Redirect(w, r, c.redirect+"?code=c&state="+url.QueryEscape(c.authorize.Get("state")), http.StatusFound)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		user, pass, _ := r.BasicAuth()
		c.grants, c.basicUser = append(c.grants, r.PostForm), user
		if r.PostForm.Has("resource") || (c.secret != "" && pass != c.secret && r.PostForm.Get("client_secret") != c.secret) {
			http.Error(w, `{"error":"invalid_client"}`, http.StatusUnauthorized)
			return
		}
		reply(w, map[string]any{"access_token": "at", "refresh_token": "rt", "expires_in": 3600})
	})
	c.srv = httptest.NewServer(mux)
	t.Cleanup(c.srv.Close)
	return c
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// TestLoginWithPreRegisteredClient covers a client the user registered by
// hand: its id, scopes and an empty resource come from the config.
func TestLoginWithPreRegisteredClient(t *testing.T) {
	isolateOAuth(t)
	port := strconv.Itoa(freePort(t))
	t.Setenv("CHATCLI_MCP_OAUTH_PORT", port)
	as := newCorporateAS(t, "http://localhost:"+port+"/callback")
	none := ""
	cfg := ServerConfig{Name: "corp", URL: as.srv.URL + "/v1/mcp", OAuth: &OAuthConfig{
		ClientID: "client-1", Resource: &none, Scopes: []string{"api://client-1/mcp.read"}}}

	if err := loginConfiguredServer(t.Context(), cfg, oauthChallenge{}, zap.NewNop()); err != nil {
		t.Fatalf("login: %v", err)
	}
	if got := as.authorize.Get("scope"); got != "api://client-1/mcp.read offline_access" {
		t.Errorf("scope = %q", got)
	}
	if !hasStoredMCPOAuth("corp", cfg.URL, cfg.OAuth, zap.NewNop()) {
		t.Fatal("login not recorded")
	}

	cred := auth.GetProfile(mcpOAuthProfileID("corp"), zap.NewNop())
	cred.Expires = 1
	if err := auth.UpsertProfile(mcpOAuthProfileID("corp"), cred, zap.NewNop()); err != nil {
		t.Fatal(err)
	}
	provider, err := mcpTokenProvider("corp", cfg.URL, cfg.OAuth, zap.NewNop())
	if err != nil || provider == nil {
		t.Fatalf("provider = %v, %v", provider, err)
	}
	defer provider.Close()
	if _, err := provider.Token(t.Context()); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if len(as.grants) != 2 || as.grants[1].Get("grant_type") != "refresh_token" || as.grants[1].Get("client_id") != "client-1" {
		t.Errorf("grants = %v", as.grants)
	}

	// Changing the client or the resource asks for a new login.
	other := *cfg.OAuth
	other.ClientID = "client-2"
	noResource := *cfg.OAuth
	noResource.Resource = nil
	for _, changed := range []*OAuthConfig{&other, &noResource, nil} {
		if hasStoredMCPOAuth("corp", cfg.URL, changed, zap.NewNop()) {
			t.Errorf("the old login still counts for %+v", changed)
		}
		if p, _ := mcpTokenProvider("corp", cfg.URL, changed, zap.NewNop()); p != nil {
			t.Errorf("the old token is still sent for %+v", changed)
			p.Close()
		}
	}
}

func TestLoginWithClientSecret(t *testing.T) {
	for name, methods := range map[string][]string{"basic by default": nil, "post when listed": {"client_secret_basic", "client_secret_post"}} {
		t.Run(name, func(t *testing.T) {
			isolateOAuth(t)
			t.Setenv("MCP_T_SECRET", "s3cr$t")
			port := freePort(t)
			as := newCorporateAS(t, "http://localhost:"+strconv.Itoa(port)+"/callback")
			as.secret, as.authMethods = "s3cr$t", methods
			if methods == nil {
				as.secret = url.QueryEscape(as.secret)
			}
			none := ""
			cfg := ServerConfig{Name: "corp", URL: as.srv.URL + "/mcp", OAuth: &OAuthConfig{
				ClientID: "client-1", ClientSecret: "${env:MCP_T_SECRET}", Resource: &none, CallbackPort: port}}
			if err := loginConfiguredServer(t.Context(), cfg, oauthChallenge{}, zap.NewNop()); err != nil {
				t.Fatalf("login: %v", err)
			}
			if basic := as.basicUser == "client-1"; basic != (methods == nil) || as.grants[0].Has("client_secret") == basic {
				t.Errorf("basic user = %q, grant = %v", as.basicUser, as.grants[0])
			}
			path, _ := oauthMetaPath("corp")
			if data, err := os.ReadFile(path); err != nil || strings.Contains(string(data), "s3cr") {
				t.Errorf("metadata on disk: %s, %v", data, err)
			}
			p, err := mcpTokenProvider("corp", cfg.URL, cfg.OAuth, zap.NewNop())
			if err != nil || p == nil {
				t.Fatalf("provider = %v, %v", p, err)
			}
			p.Close()
			_ = os.Unsetenv("MCP_T_SECRET")
			if p, _ := mcpTokenProvider("corp", cfg.URL, cfg.OAuth, zap.NewNop()); p != nil {
				p.Close()
				t.Error("provider built without the secret it needs")
			}
		})
	}
}

func TestLoginWithNamedAuthorizationServer(t *testing.T) {
	for name, set := range map[string]func(*OAuthConfig, string){
		"metadata url": func(c *OAuthConfig, base string) {
			c.AuthServerMetadataURL = base + "/.well-known/oauth-authorization-server"
		},
		"issuer": func(c *OAuthConfig, base string) { c.Issuer = base },
		"endpoints": func(c *OAuthConfig, base string) {
			c.AuthorizationURL, c.TokenURL = base+"/authorize?tenant=x", base+"/token"
		},
	} {
		t.Run(name, func(t *testing.T) {
			isolateOAuth(t)
			redirect := "http://127.0.0.1:" + strconv.Itoa(freePort(t)) + "/oauth/cb"
			as := newCorporateAS(t, redirect)
			none := ""
			// The MCP server itself publishes no metadata at all.
			cfg := ServerConfig{Name: "corp", URL: "https://mcp.invalid/mcp", OAuth: &OAuthConfig{
				ClientID: "client-1", Resource: &none, RedirectURI: redirect}}
			set(cfg.OAuth, as.srv.URL)
			if err := loginConfiguredServer(t.Context(), cfg, oauthChallenge{}, zap.NewNop()); err != nil {
				t.Fatalf("login: %v", err)
			}
			if name == "endpoints" && (as.discoveries != 0 || as.authorize.Get("tenant") != "x") {
				t.Errorf("discoveries = %d, authorize = %v", as.discoveries, as.authorize)
			}
		})
	}
}

func TestOAuthSettingsAreChecked(t *testing.T) {
	isolateOAuth(t)
	for name, cfg := range map[string]OAuthConfig{
		"unset variable":      {ClientID: "${MCP_T_UNSET}"},
		"unset bare variable": {ClientID: "id", ClientSecret: "$MCP_T_UNSET"},
		"secret without id":   {ClientSecret: "x"},
		"port out of range":   {ClientID: "id", CallbackPort: 70000},
		"plain http endpoint": {ClientID: "id", AuthorizationURL: "http://as.example/a", TokenURL: "https://as.example/t"},
		"plain http metadata": {ClientID: "id", AuthServerMetadataURL: "http://as.example/m"},
	} {
		err := loginConfiguredServer(context.Background(), ServerConfig{Name: "s", URL: "https://mcp.invalid/mcp", OAuth: &cfg}, oauthChallenge{}, zap.NewNop())
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	_, err := (&OAuthConfig{ClientID: "id", ClientSecret: "hidden${MCP_T_UNSET}"}).resolve("r")
	if err == nil || strings.Contains(err.Error(), "hidden") {
		t.Errorf("error = %v", err)
	}
}

func TestBindCallback(t *testing.T) {
	for _, uri := range []string{"cursor://oauth/callback", "https://localhost:1/callback", "http://evil.example:8765/callback"} {
		if ln, _, err := (oauthClient{id: "x", redirectURI: uri}).bindCallback(); err == nil {
			_ = ln.Close()
			t.Errorf("redirect %s accepted", uri)
		}
	}
	// A URI without a port gets the configured one.
	port := freePort(t)
	ln, uri, err := (oauthClient{id: "x", port: port, redirectURI: "http://localhost/cb"}).bindCallback()
	if err != nil || uri != "http://localhost:"+strconv.Itoa(port)+"/cb" {
		t.Fatalf("uri = %q, %v", uri, err)
	}
	defer ln.Close()
	// The registered port is never traded for a free one.
	if second, _, err := (oauthClient{id: "x", port: port}).bindCallback(); err == nil {
		_ = second.Close()
		t.Error("bound another port for a pre-registered client")
	}
}
