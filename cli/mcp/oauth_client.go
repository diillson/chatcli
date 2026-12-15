/*
 * ChatCLI - MCP OAuth pre-registered client
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 *
 * Client settings a user supplies in mcp_servers.json when the
 * authorization server has no Dynamic Client Registration (Microsoft Entra
 * ID, GitHub, most corporate gateways), and how they steer the login flow of
 * oauth.go.
 */
package mcp

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/diillson/chatcli/i18n"
)

// OAuthConfig holds the OAuth client settings of a remote MCP server. All
// are optional; whatever is missing is discovered. Text values accept the
// placeholders of placeholders.go, so a secret can stay out of the file.
//
// The spellings of other clients (flat oauthClientId keys, snake_case,
// Cursor's "auth") are read too: see config_compat.go.
type OAuthConfig struct {
	// ClientID of a pre-registered client. Setting it skips Dynamic Client
	// Registration.
	ClientID string `json:"clientId,omitempty"`
	// ClientSecret of a confidential client. Public clients have none.
	ClientSecret string `json:"clientSecret,omitempty"`
	// Scopes to request, instead of those the server advertises.
	Scopes []string `json:"scopes,omitempty"`
	// Resource replaces the RFC 8707 resource parameter, which defaults to
	// the server URL. An empty string sends no resource at all, which
	// servers that derive the audience from the scopes require.
	Resource *string `json:"resource,omitempty"`
	// CallbackPort fixes the port of http://localhost:PORT/callback.
	CallbackPort int `json:"callbackPort,omitempty"`
	// RedirectURI replaces the whole redirect URI. It must be a loopback
	// http URL.
	RedirectURI string `json:"redirectUri,omitempty"`
	// AuthServerMetadataURL is the discovery document to use instead of the
	// one the MCP server points to.
	AuthServerMetadataURL string `json:"authServerMetadataUrl,omitempty"`
	// Issuer is the authorization server to discover, instead of the one
	// the MCP server points to.
	Issuer string `json:"issuer,omitempty"`
	// AuthorizationURL and TokenURL replace the discovered endpoints. With
	// both set there is no discovery.
	AuthorizationURL string `json:"authorizationUrl,omitempty"`
	TokenURL         string `json:"tokenUrl,omitempty"`
}

func (c *OAuthConfig) isZero() bool {
	return c.ClientID == "" && c.ClientSecret == "" && len(c.Scopes) == 0 && c.Resource == nil &&
		c.CallbackPort == 0 && c.RedirectURI == "" && c.AuthServerMetadataURL == "" &&
		c.Issuer == "" && c.AuthorizationURL == "" && c.TokenURL == ""
}

// tokenClient identifies the client at the token endpoint.
type tokenClient struct {
	id     string
	secret string
	basic  bool // HTTP Basic instead of the request body
}

// oauthClient is an OAuthConfig with its placeholders resolved and its
// defaults applied. The zero OAuthConfig yields the discovery-only flow.
type oauthClient struct {
	configured  bool
	id, secret  string
	scopes      []string
	resource    string // the RFC 8707 parameter; empty sends none
	resourceSet bool   // the user chose it
	port        int
	redirectURI string
	metadataURL string
	issuer      string
	authURL     string
	tokenURL    string
}

// bareVariable matches a value that is nothing but $NAME.
var bareVariable = regexp.MustCompile(`^\$(\w+)$`)

// resolve applies the config to the server whose canonical URI is resource.
// A nil config is valid. A placeholder that resolves to nothing is an error:
// sending an empty client id or secret would only fail later, in the
// browser, with a message that does not name the cause.
func (c *OAuthConfig) resolve(resource string) (oauthClient, error) {
	out := oauthClient{resource: resource}
	if c == nil || c.isZero() {
		return out, nil
	}
	out.configured = true
	var failed error
	text := func(key, value string) string {
		if value == "" {
			return ""
		}
		value = canonicalPlaceholders(bareVariable.ReplaceAllString(value, "$${$1}"))
		v := strings.TrimSpace(expandBraced(value))
		if (v == "" || bracedPlaceholder.MatchString(v)) && failed == nil {
			// Only the placeholder is named: the rest may be a secret.
			failed = fmt.Errorf("%s", i18n.T("mcp.oauth.setting_unresolved", key, bracedPlaceholder.FindString(value)))
		}
		return v
	}
	out.id = text("clientId", c.ClientID)
	out.secret = text("clientSecret", c.ClientSecret)
	out.redirectURI = text("redirectUri", c.RedirectURI)
	out.metadataURL = text("authServerMetadataUrl", c.AuthServerMetadataURL)
	out.issuer = text("issuer", c.Issuer)
	out.authURL = text("authorizationUrl", c.AuthorizationURL)
	out.tokenURL = text("tokenUrl", c.TokenURL)
	out.port = c.CallbackPort
	for _, s := range c.Scopes {
		if s = text("scopes", strings.TrimSpace(s)); s != "" {
			out.scopes = append(out.scopes, s)
		}
	}
	if c.Resource != nil {
		out.resource, out.resourceSet = text("resource", *c.Resource), true
	}
	if failed == nil && (c.CallbackPort < 0 || c.CallbackPort > 65535) {
		failed = fmt.Errorf("%s", i18n.T("mcp.oauth.bad_callback_port", c.CallbackPort))
	}
	if failed == nil && out.secret != "" && out.id == "" {
		failed = fmt.Errorf("%s", i18n.T("mcp.oauth.secret_without_id"))
	}
	return out, failed
}

// owns reports whether the stored login was made with these settings. A
// token issued to another client, or for another resource, is not used.
func (c oauthClient) owns(meta *oauthServerMeta) bool {
	if c.id != "" && c.id != meta.ClientID {
		return false
	}
	stored := c.resource
	switch {
	case meta.ResourceParam != nil:
		stored = *meta.ResourceParam
	case c.resourceSet:
		// Requested for the default resource, the server's own URL.
		if canonical, err := canonicalResource(meta.Resource); err == nil {
			stored = canonical
		}
	}
	return stored == c.resource
}

// scopeFor returns the scope to request. Configured scopes win over what
// the server asks for; offline_access is added when the authorization server
// offers it, since without it many issue no refresh token and the user would
// have to log in again every hour.
func (c oauthClient) scopeFor(ch oauthChallenge, asMeta *authServerMetadata) string {
	if len(c.scopes) == 0 {
		return chooseScope(ch, asMeta)
	}
	const offline = "offline_access"
	scopes := slices.Clone(c.scopes)
	if slices.Contains(asMeta.ScopesSupported, offline) && !slices.Contains(scopes, offline) {
		scopes = append(scopes, offline)
	}
	return strings.Join(scopes, " ")
}

// usesBasicAuth chooses how a confidential client authenticates at the token
// endpoint: in the body when the server lists that method, else with HTTP
// Basic, which RFC 6749 obliges every server to accept and RFC 8414 makes
// the default of a server that lists nothing.
func (c oauthClient) usesBasicAuth(asMeta *authServerMetadata) bool {
	return c.secret != "" && !slices.Contains(asMeta.TokenAuthMethodsSupported, "client_secret_post")
}

// bindCallback binds the local callback listener and returns it with the
// redirect URI to send.
//
// Without client settings it is bindLoopback, whose URI is registered on the
// spot. A pre-registered client needs the URI it was registered with, so the
// port is never traded for a free one, and the default is the one other MCP
// clients use, http://localhost:PORT/callback: authorization servers compare
// the text, and "localhost" and "127.0.0.1" are different there.
func (c oauthClient) bindCallback() (net.Listener, string, error) {
	if c.id == "" && c.port == 0 && c.redirectURI == "" {
		return bindLoopback()
	}
	redirect := &url.URL{Scheme: "http", Host: "localhost", Path: "/callback"}
	if c.redirectURI != "" {
		u, err := url.Parse(c.redirectURI)
		if err != nil || u.Scheme != "http" || !isLoopbackHost(u.Hostname()) {
			return nil, "", fmt.Errorf("%s", i18n.T("mcp.oauth.bad_redirect_uri", c.redirectURI))
		}
		redirect = u
	}
	port := redirect.Port()
	if port == "" {
		port = mcpOAuthLoopbackPort()
		if c.port != 0 {
			port = strconv.Itoa(c.port)
		}
	}
	bindHost := "127.0.0.1"
	if ip := net.ParseIP(redirect.Hostname()); ip != nil {
		bindHost = ip.String()
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(bindHost, port))
	if err != nil {
		return nil, "", fmt.Errorf("%s: %w", i18n.T("mcp.oauth.callback_port_busy", port), err)
	}
	if c.redirectURI != "" && redirect.Port() != "" {
		return ln, c.redirectURI, nil // exactly as registered
	}
	actual := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	redirect.Host = net.JoinHostPort(redirect.Hostname(), actual)
	return ln, redirect.String(), nil
}

// authServerFor resolves the authorization server of one login: from the
// client settings when they name it, from the endpoints of the last login
// when there are no settings, else by discovery.
func (d *oauthDiscoverer) authServerFor(ctx context.Context, c oauthClient, meta *oauthServerMeta, resource string, ch oauthChallenge) (*authServerMetadata, error) {
	var found *authServerMetadata
	var err error
	switch {
	case c.authURL != "" && c.tokenURL != "":
		found = &authServerMetadata{Issuer: c.issuer}
	case c.metadataURL != "":
		found, err = d.fetchMetadataDocument(ctx, c.metadataURL)
	case c.issuer != "":
		found, err = d.fetchAuthServerMetadata(ctx, c.issuer)
	case !c.configured && meta != nil && meta.AuthorizationEndpoint != "" && meta.TokenEndpoint != "":
		found = &authServerMetadata{
			Issuer:                meta.Issuer,
			AuthorizationEndpoint: meta.AuthorizationEndpoint,
			TokenEndpoint:         meta.TokenEndpoint,
			RegistrationEndpoint:  meta.RegistrationEndpoint,
		}
	default:
		found, err = d.discover(ctx, resource, ch)
	}
	if err != nil {
		return nil, err
	}
	if c.authURL != "" {
		found.AuthorizationEndpoint = c.authURL
	}
	if c.tokenURL != "" {
		found.TokenEndpoint = c.tokenURL
	}
	return found, validateAuthServer(found)
}

// fetchMetadataDocument reads the discovery document the user named. Its
// issuer is not compared with anything: the user vouches for the URL.
func (d *oauthDiscoverer) fetchMetadataDocument(ctx context.Context, docURL string) (*authServerMetadata, error) {
	if err := validateEndpointURL(docURL); err != nil {
		return nil, err
	}
	found, err := fetchJSON[authServerMetadata](ctx, d.hc, docURL)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("mcp.oauth.discovery_failed"), err)
	}
	if found.AuthorizationEndpoint == "" || found.TokenEndpoint == "" {
		return nil, fmt.Errorf("%s", i18n.T("mcp.oauth.incomplete_metadata", docURL))
	}
	return found, nil
}
