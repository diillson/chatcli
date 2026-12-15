/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package auth

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// stubDefaultTransport answers every request of the default transport, which
// is the one the Anthropic token exchange uses.
func stubDefaultTransport(t *testing.T, fn roundTripFunc) {
	t.Helper()
	prev := http.DefaultTransport
	http.DefaultTransport = fn
	t.Cleanup(func() { http.DefaultTransport = prev })
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

// An expired refresh token is the answer, not a reason to try the retired
// console endpoint: its 404 used to replace the invalid_grant, and the dead
// token was then retried forever instead of asking for a new login.
func TestRefreshOAuth_AnthropicInvalidGrantIsTerminalAndNotRetriedElsewhere(t *testing.T) {
	var mu sync.Mutex
	var hosts []string
	stubDefaultTransport(t, func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		hosts = append(hosts, r.URL.Host)
		mu.Unlock()
		if r.URL.Host != "platform.claude.com" {
			return jsonResponse(http.StatusNotFound, `{"type":"error","error":{"type":"not_found_error","message":"Not found"}}`), nil
		}
		return jsonResponse(http.StatusBadRequest, `{"error": "invalid_grant", "error_description": "Refresh token expired"}`), nil
	})

	_, err := RefreshOAuth(context.Background(), &AuthProfileCredential{
		CredType: CredentialOAuth, Provider: ProviderAnthropic, Refresh: "dead",
	}, zap.NewNop())
	if !IsTerminalTokenError(err) {
		t.Fatalf("err = %v, want a terminal token error", err)
	}
	if len(hosts) != 1 || hosts[0] != "platform.claude.com" {
		t.Fatalf("token requests went to %v, want one to platform.claude.com", hosts)
	}
}

// A passing failure of the token endpoint stays retryable.
func TestRefreshOAuth_AnthropicServerErrorIsNotTerminal(t *testing.T) {
	stubDefaultTransport(t, func(*http.Request) (*http.Response, error) {
		return jsonResponse(http.StatusBadGateway, `upstream`), nil
	})
	_, err := RefreshOAuth(context.Background(), &AuthProfileCredential{
		CredType: CredentialOAuth, Provider: ProviderAnthropic, Refresh: "rt",
	}, zap.NewNop())
	if err == nil || IsTerminalTokenError(err) {
		t.Fatalf("err = %v, want a non-terminal error", err)
	}
}

// Another process renewed long ago: the access token it stored has expired
// too, but its refresh token is the live one. Renewing with the token this
// process still holds would be refused (the server retired it on rotation).
func TestOAuthRefresh_UsesTheStoredRefreshTokenWhenItRotatedElsewhere(t *testing.T) {
	useAuthDir(t)
	if err := UpsertProfile("anthropic:default", &AuthProfileCredential{
		Provider: ProviderAnthropic, Access: "other-process-access", Refresh: "live-refresh",
		Expires: time.Now().Add(-time.Minute).UnixMilli(),
	}, nil); err != nil {
		t.Fatal(err)
	}

	var sent atomic.Value
	p := &oauthTokenProvider{
		cred: AuthProfileCredential{
			Provider: ProviderAnthropic, Access: "stale-access", Refresh: "stale-refresh",
			Expires: time.Now().Add(-time.Hour).UnixMilli(),
		},
		profileID: "anthropic:default",
		logger:    zap.NewNop(),
		refreshFn: func(_ context.Context, c *AuthProfileCredential, _ *zap.Logger) (*AuthProfileCredential, error) {
			sent.Store(c.Refresh)
			if c.Refresh != "live-refresh" {
				return nil, &TokenExchangeError{StatusCode: 400, Status: "400 Bad Request", Code: "invalid_grant"}
			}
			out := *c
			out.Access, out.Refresh = "renewed", "rotated"
			out.Expires = time.Now().Add(time.Hour).UnixMilli()
			return &out, nil
		},
	}
	tok, err := p.Token(context.Background())
	if err != nil {
		t.Fatalf("Token: %v (refresh token sent: %v)", err, sent.Load())
	}
	if tok != "renewed" {
		t.Fatalf("token = %q, want renewed", tok)
	}
	InvalidateCache()
	if got := LoadStore(nil).Profiles["anthropic:default"].Refresh; got != "rotated" {
		t.Errorf("stored refresh token = %q, want rotated", got)
	}
}

// After the refresh token dies, a login from another process puts a new one
// in the store. A long-lived holder picks it up on its next call and renews
// in the background again, with no restart.
func TestOAuthTokenProvider_RecoversAfterLoginElsewhere(t *testing.T) {
	useAuthDir(t)
	if err := UpsertProfile("anthropic:default", &AuthProfileCredential{
		Provider: ProviderAnthropic, Access: "old", Refresh: "dead",
		Expires: time.Now().Add(40 * time.Millisecond).UnixMilli(),
	}, nil); err != nil {
		t.Fatal(err)
	}

	var renewals int32
	p := &oauthTokenProvider{
		cred: AuthProfileCredential{
			Provider: ProviderAnthropic, Access: "old", Refresh: "dead",
			Expires: time.Now().Add(40 * time.Millisecond).UnixMilli(),
		},
		profileID:           "anthropic:default",
		logger:              zap.NewNop(),
		refreshLead:         10 * time.Millisecond,
		refreshMinWait:      10 * time.Millisecond,
		refreshErrorBackoff: 10 * time.Millisecond,
		refreshFn: func(_ context.Context, c *AuthProfileCredential, _ *zap.Logger) (*AuthProfileCredential, error) {
			if c.Refresh == "dead" {
				return nil, terminalRefreshErr()
			}
			n := atomic.AddInt32(&renewals, 1)
			out := *c
			out.Access = "renewed"
			out.Refresh = "after-login"
			if n > 1 {
				out.Expires = time.Now().Add(time.Hour).UnixMilli()
			} else {
				out.Expires = time.Now().Add(40 * time.Millisecond).UnixMilli()
			}
			return &out, nil
		},
	}
	p.bgCtx, p.bgCancel = context.WithCancel(context.Background())
	p.bgDone = make(chan struct{})
	first := p.bgDone
	go p.backgroundLoop(first)
	defer p.Close()

	select {
	case <-first:
	case <-time.After(5 * time.Second):
		t.Fatal("background loop did not stop on the dead refresh token")
	}
	if _, err := p.Token(context.Background()); !IsTerminalTokenError(err) {
		t.Fatalf("Token before the new login = %v, want terminal", err)
	}

	// The user logs in again in another process. The token has to outlive the
	// sealed write to disk, which is slow on some machines: one that expires
	// first is renewed by the Token call below, as it should be.
	InvalidateCache()
	if err := UpsertProfile("anthropic:default", &AuthProfileCredential{
		Provider: ProviderAnthropic, Access: "fresh", Refresh: "after-login",
		Expires: time.Now().Add(2 * time.Second).UnixMilli(),
	}, nil); err != nil {
		t.Fatal(err)
	}

	tok, err := p.Token(context.Background())
	if err != nil {
		t.Fatalf("Token after the new login: %v", err)
	}
	if tok != "fresh" {
		t.Fatalf("token = %q, want the one from the new login", tok)
	}
	// The proactive loop is running again: it renews the short-lived token.
	deadline := time.Now().Add(15 * time.Second)
	for atomic.LoadInt32(&renewals) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("background renewal did not resume after recovery")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
