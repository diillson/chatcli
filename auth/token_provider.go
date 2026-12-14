/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package auth

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/pkg/flock"
	"go.uber.org/zap"
)

// TokenProvider supplies credentials for HTTP authorization. Implementations
// are responsible for refreshing OAuth tokens transparently, coalescing
// concurrent refresh attempts, and persisting renewed credentials to the
// auth store.
//
// All methods are safe for concurrent use.
type TokenProvider interface {
	// Token returns the current access token. It blocks only when a refresh
	// is required; concurrent callers share the in-flight refresh.
	Token(ctx context.Context) (string, error)

	// Mode reports how the credential is presented (oauth, api-key, token).
	Mode() AuthMode

	// Provider returns the auth provider id this token belongs to.
	Provider() ProviderID

	// ProfileID returns the auth-store profile id, or "" for env/inline sources.
	ProfileID() string

	// Source returns a short label for diagnostics ("auth-store", "env:NAME", "inline").
	Source() string

	// Email returns the account email if known.
	Email() string

	// Invalidate marks the current token as unusable so the next Token call
	// forces a refresh. Called by HTTP clients after a 401/403 to recover
	// mid-session. No-op for non-refreshable providers.
	Invalidate()

	// Close stops any background refresh goroutine. Safe to call multiple times.
	Close()
}

// ResponseObserver, when set, is invoked with the provider id and response
// headers after every HTTP response routed through DoWithRefresh. It is the
// single, provider-agnostic seam used to record rate-limit headers
// (x-ratelimit-*) for ALL HTTP providers without each client wiring it
// individually. Kept as a plain hook so the low-level auth package never
// depends on higher-level packages (no import cycle). nil = disabled.
var ResponseObserver func(provider string, header http.Header)

func observeResponse(p TokenProvider, resp *http.Response) {
	if ResponseObserver == nil || resp == nil || p == nil {
		return
	}
	ResponseObserver(string(p.Provider()), resp.Header)
}

// DoWithRefresh executes buildAndSend, automatically refreshing the token and
// retrying once when the response is 401 or 403 and the provider runs in OAuth
// mode. The callback receives the current access token and must construct a
// fresh *http.Request on each invocation (the previous body is consumed).
//
// The caller owns the returned response and is responsible for closing the body.
func DoWithRefresh(ctx context.Context, p TokenProvider, buildAndSend func(token string) (*http.Response, error)) (*http.Response, error) {
	token, err := p.Token(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := buildAndSend(token)
	if err != nil {
		return resp, err
	}
	observeResponse(p, resp)
	if p.Mode() != AuthModeOAuth {
		return resp, nil
	}
	if resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusForbidden {
		return resp, nil
	}
	// Drain and close so the underlying connection can be reused.
	if resp.Body != nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}
	p.Invalidate()
	token, err = p.Token(ctx)
	if err != nil {
		return nil, err
	}
	resp, err = buildAndSend(token)
	if err == nil {
		observeResponse(p, resp)
	}
	return resp, err
}

// staticTokenProvider wraps a non-refreshable credential (API key, env var,
// or inline-forwarded token from a remote client).
type staticTokenProvider struct {
	token     string
	mode      AuthMode
	provider  ProviderID
	profileID string
	source    string
	email     string
}

// NewStaticTokenProvider returns a TokenProvider that always serves the same token.
func NewStaticTokenProvider(token string, mode AuthMode, provider ProviderID) TokenProvider {
	return &staticTokenProvider{
		token:    strings.TrimSpace(token),
		mode:     mode,
		provider: provider,
		source:   "inline",
	}
}

// NewStaticTokenProviderFromResolved wraps a previously resolved key into a
// non-refreshable TokenProvider. Used when callers already hold a prefixed
// string ("oauth:...", "token:...", "apikey:...") and only need passthrough —
// e.g. server-side request handling that received the token from a remote
// client and must not attempt local refresh.
func NewStaticTokenProviderFromResolved(prefixedKey string, provider ProviderID) TokenProvider {
	mode := AuthModeAPIKey
	raw := strings.TrimSpace(prefixedKey)
	switch {
	case strings.HasPrefix(raw, "oauth:"):
		mode = AuthModeOAuth
		raw = strings.TrimPrefix(raw, "oauth:")
	case strings.HasPrefix(raw, "token:"):
		mode = AuthModeToken
		raw = strings.TrimPrefix(raw, "token:")
	case strings.HasPrefix(raw, "apikey:"):
		mode = AuthModeAPIKey
		raw = strings.TrimPrefix(raw, "apikey:")
	}
	return &staticTokenProvider{
		token:    raw,
		mode:     mode,
		provider: provider,
		source:   "inline",
	}
}

func (s *staticTokenProvider) Token(_ context.Context) (string, error) {
	if s.token == "" {
		return "", fmt.Errorf("%s", i18n.T("auth.token_provider.empty_token"))
	}
	return s.token, nil
}

func (s *staticTokenProvider) Mode() AuthMode       { return s.mode }
func (s *staticTokenProvider) Provider() ProviderID { return s.provider }
func (s *staticTokenProvider) ProfileID() string    { return s.profileID }
func (s *staticTokenProvider) Source() string       { return s.source }
func (s *staticTokenProvider) Email() string        { return s.email }
func (s *staticTokenProvider) Invalidate()          {}
func (s *staticTokenProvider) Close()               {}

// Background refresh tunables. The provider captures these into its struct
// at construction time so the background goroutine never races with test
// substitutions of the defaults.
//
// refreshLead is how long before the stored expiry the proactive loop fires.
// The stored expiry already carries a 5-minute safety margin
// (calcExpiresAtMilli), so 1 minute lead leaves ~4 minutes of real-world
// headroom before the upstream token actually dies.
//
// refreshMinWait caps loop frequency when expiry is in the past.
//
// refreshErrorBackoff delays the next attempt after a failure.
const (
	defaultRefreshLead         = 1 * time.Minute
	defaultRefreshMinWait      = 30 * time.Second
	defaultRefreshErrorBackoff = 60 * time.Second
)

// oauthRefreshFn performs the actual OAuth refresh round-trip. Pluggable so
// tests can substitute a fake.
type oauthRefreshFn func(ctx context.Context, cred *AuthProfileCredential, logger *zap.Logger) (*AuthProfileCredential, error)

// oauthTokenProvider wraps a refreshable OAuth credential. It coalesces
// concurrent refresh attempts via a single-flight channel and runs a
// background goroutine to renew the token proactively before expiry.
type oauthTokenProvider struct {
	mu          sync.Mutex
	cred        AuthProfileCredential
	profileID   string
	source      string
	logger      *zap.Logger
	refreshFn   oauthRefreshFn
	refreshing  chan struct{}
	lastErr     error
	invalidated bool

	// terminalErr latches the first refresh failure that retrying cannot fix
	// (expired/revoked refresh token). Once set, Token fails fast without
	// another network round-trip and the background loop stops — recovery
	// requires a new interactive login, which builds a fresh provider.
	terminalErr error

	refreshLead         time.Duration
	refreshMinWait      time.Duration
	refreshErrorBackoff time.Duration

	bgCtx    context.Context
	bgCancel context.CancelFunc
	bgDone   chan struct{}
	closed   bool
	// bgStopped is set when the proactive loop ended on a terminal error,
	// so recovery can start it again.
	bgStopped bool
}

// newOAuthTokenProvider builds a refreshable provider from a credential snapshot.
// Starts a background goroutine when the credential has a refresh token and
// a positive expiry. The returned provider must be Close()'d to release the
// goroutine.
func newOAuthTokenProvider(cred *AuthProfileCredential, profileID, source string, logger *zap.Logger) *oauthTokenProvider {
	return newOAuthTokenProviderWithFn(cred, profileID, source, RefreshOAuth, logger)
}

// newOAuthTokenProviderWithFn is the shared constructor. The refresh function
// is captured before the background goroutine launches so it can never race
// with a proactive refresh firing against the default RefreshOAuth.
func newOAuthTokenProviderWithFn(cred *AuthProfileCredential, profileID, source string, refresh oauthRefreshFn, logger *zap.Logger) *oauthTokenProvider {
	if refresh == nil {
		refresh = RefreshOAuth
	}
	p := &oauthTokenProvider{
		cred:                *cred,
		profileID:           profileID,
		source:              source,
		logger:              logger,
		refreshFn:           refresh,
		refreshLead:         defaultRefreshLead,
		refreshMinWait:      defaultRefreshMinWait,
		refreshErrorBackoff: defaultRefreshErrorBackoff,
	}
	if cred.Refresh != "" && cred.Expires > 0 {
		p.bgCtx, p.bgCancel = context.WithCancel(context.Background())
		p.bgDone = make(chan struct{})
		go p.backgroundLoop(p.bgDone)
	}
	return p
}

// NewOAuthTokenProviderWithRefresh builds a refreshable OAuth TokenProvider
// whose refresh round-trip is supplied by the caller instead of the built-in
// per-provider switch in RefreshOAuth. It exists for subsystems whose token
// endpoint and client_id are discovered at runtime — notably MCP OAuth, where
// each server advertises its own authorization server via RFC 9728/8414
// discovery and registers a client via RFC 7591. All of the base provider's
// hardening (single-flight refresh coalescing, proactive background renewal,
// and persistence back to the encrypted auth store) is retained.
//
// The returned provider must be Close()'d to release its background goroutine.
func NewOAuthTokenProviderWithRefresh(cred *AuthProfileCredential, profileID, source string, refresh func(ctx context.Context, cred *AuthProfileCredential, logger *zap.Logger) (*AuthProfileCredential, error), logger *zap.Logger) TokenProvider {
	return newOAuthTokenProviderWithFn(cred, profileID, source, refresh, logger)
}

func (p *oauthTokenProvider) Token(ctx context.Context) (string, error) {
	p.mu.Lock()
	if !p.invalidated && !p.cred.IsExpired() {
		token := p.cred.Access
		p.mu.Unlock()
		return token, nil
	}

	if p.terminalErr != nil && !p.recoverFromStore() {
		err := p.terminalErr
		p.mu.Unlock()
		return "", err
	}
	if !p.invalidated && !p.cred.IsExpired() {
		token := p.cred.Access
		p.mu.Unlock()
		return token, nil
	}

	if p.refreshing != nil {
		done := p.refreshing
		p.mu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
			return "", ctx.Err()
		}
		p.mu.Lock()
		token := p.cred.Access
		err := p.lastErr
		p.mu.Unlock()
		if err != nil {
			return "", err
		}
		return token, nil
	}

	done := make(chan struct{})
	p.refreshing = done
	credSnapshot := p.cred
	p.mu.Unlock()

	err := p.runRefresh(ctx, &credSnapshot)

	p.mu.Lock()
	p.refreshing = nil
	p.lastErr = err
	if err == nil {
		p.invalidated = false
	} else if IsTerminalTokenError(err) {
		p.terminalErr = err
	}
	close(done)
	token := p.cred.Access
	p.mu.Unlock()

	if err != nil {
		return "", err
	}
	return token, nil
}

func (p *oauthTokenProvider) runRefresh(ctx context.Context, snapshot *AuthProfileCredential) error {
	if p.profileID != "" {
		// Refresh tokens rotate: two processes renewing the same profile at
		// once leave one of them holding a refresh token the server already
		// replaced, and the user logged out. The lock beside the store makes
		// the renewal one at a time across processes; whoever comes second
		// finds the token the first one stored and adopts it instead.
		unlock := flock.Lock(DefaultStorePath() + refreshLockSuffix)
		defer unlock()
		if stored := storedProfileFromDisk(p.profileID, p.logger); stored != nil {
			if stored.Access != "" && stored.Access != snapshot.Access && !stored.IsExpired() {
				p.adoptStored(stored)
				return nil
			}
			// The stored access token is no use, but its refresh token is
			// the live one when it differs from ours: another process
			// renewed (or the user logged in again) since this one read the
			// profile, and the server has already retired the token we hold.
			if stored.Refresh != "" && stored.Refresh != snapshot.Refresh {
				snapshot.Refresh = stored.Refresh
			}
		}
	}
	refreshed, err := p.refreshFn(ctx, snapshot, p.logger)
	if err != nil {
		return err
	}

	p.mu.Lock()
	p.cred.Access = refreshed.Access
	if refreshed.Refresh != "" {
		p.cred.Refresh = refreshed.Refresh
	}
	p.cred.Expires = refreshed.Expires
	p.mu.Unlock()

	p.persistToStore(refreshed)
	return nil
}

// adoptStored takes over the credential another process left in the store.
func (p *oauthTokenProvider) adoptStored(stored *AuthProfileCredential) {
	p.mu.Lock()
	p.cred.Access = stored.Access
	if stored.Refresh != "" {
		p.cred.Refresh = stored.Refresh
	}
	p.cred.Expires = stored.Expires
	p.mu.Unlock()
}

// recoverFromStore lifts the terminal latch when the store holds a refresh
// token other than the one the server rejected: the user logged in again
// from another process, so a long-lived holder (daemon, server, an open
// session) resumes on its own instead of failing until it is restarted.
// It reports whether the latch was lifted. Called with p.mu held.
func (p *oauthTokenProvider) recoverFromStore() bool {
	if p.profileID == "" {
		return false
	}
	dead := p.cred.Refresh
	p.mu.Unlock()
	stored := storedProfileFromDisk(p.profileID, p.logger)
	p.mu.Lock()
	if p.terminalErr == nil {
		return true
	}
	if stored == nil || stored.Refresh == "" || stored.Refresh == dead {
		return false
	}
	p.cred.Access = stored.Access
	p.cred.Refresh = stored.Refresh
	p.cred.Expires = stored.Expires
	p.terminalErr = nil
	p.lastErr = nil
	p.invalidated = false
	p.restartBackgroundLocked()
	return true
}

// restartBackgroundLocked starts the proactive loop again after it ended on
// a terminal error. Called with p.mu held.
func (p *oauthTokenProvider) restartBackgroundLocked() {
	if p.closed || !p.bgStopped {
		return
	}
	p.bgStopped = false
	p.bgDone = make(chan struct{})
	go p.backgroundLoop(p.bgDone)
}

// refreshLockSuffix names the lock that serializes OAuth renewals of the
// credential store across processes.
const refreshLockSuffix = ".refresh"

// storedProfileFromDisk rereads the credential store, dropping this
// process's cached copy, which another process may have made stale, and
// returns a copy of the profile (nil when absent or unreadable). The
// persist that follows a renewal then writes over the current file, not
// over the stale copy.
func storedProfileFromDisk(profileID string, logger *zap.Logger) *AuthProfileCredential {
	storeMu.Lock()
	defer storeMu.Unlock()
	cachedStore = nil
	storeLoadErr = nil
	store := loadStoreUnlocked(logger)
	if store == nil {
		return nil
	}
	existing := store.Profiles[profileID]
	if existing == nil {
		return nil
	}
	copied := *existing
	return &copied
}

func (p *oauthTokenProvider) persistToStore(refreshed *AuthProfileCredential) {
	if p.profileID == "" {
		return
	}
	storeMu.Lock()
	defer storeMu.Unlock()
	store := loadStoreUnlocked(p.logger)
	if store == nil {
		return
	}
	existing := store.Profiles[p.profileID]
	if existing == nil {
		return
	}
	updated := *existing
	updated.Access = refreshed.Access
	if refreshed.Refresh != "" {
		updated.Refresh = refreshed.Refresh
	}
	updated.Expires = refreshed.Expires
	store.Profiles[p.profileID] = &updated
	if err := saveStoreUnlocked(store, p.logger); err != nil && p.logger != nil {
		p.logger.Warn(i18n.T("auth.token_provider.persist_failed"),
			zap.String("provider", string(p.cred.Provider)),
			zap.Error(err))
	}
}

func (p *oauthTokenProvider) backgroundLoop(done chan struct{}) {
	defer close(done)
	for {
		p.mu.Lock()
		expires := p.cred.Expires
		refresh := p.cred.Refresh
		p.mu.Unlock()

		if refresh == "" || expires <= 0 {
			return
		}

		wait := time.Until(time.UnixMilli(expires)) - p.refreshLead
		if wait < p.refreshMinWait {
			wait = p.refreshMinWait
		}

		timer := time.NewTimer(wait)
		select {
		case <-p.bgCtx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}

		if _, err := p.Token(p.bgCtx); err != nil {
			p.mu.Lock()
			terminal := p.terminalErr != nil
			if terminal {
				// Set with the decision, under the lock, so a recovery
				// that lifts the latch knows this loop is gone.
				p.bgStopped = true
			}
			p.mu.Unlock()
			if terminal {
				// The refresh token is dead — retrying only hammers the
				// authorization server. Stop; a new login builds a new provider.
				if p.logger != nil {
					p.logger.Warn(i18n.T("auth.token_provider.background_refresh_terminal"),
						zap.String("provider", string(p.cred.Provider)),
						zap.Error(err))
				}
				return
			}
			if p.logger != nil {
				p.logger.Warn(i18n.T("auth.token_provider.background_refresh_failed"),
					zap.String("provider", string(p.cred.Provider)),
					zap.Error(err))
			}
			select {
			case <-p.bgCtx.Done():
				return
			case <-time.After(p.refreshErrorBackoff):
			}
		}
	}
}

func (p *oauthTokenProvider) Mode() AuthMode       { return AuthModeOAuth }
func (p *oauthTokenProvider) Provider() ProviderID { return p.cred.Provider }
func (p *oauthTokenProvider) ProfileID() string    { return p.profileID }
func (p *oauthTokenProvider) Source() string       { return p.source }

func (p *oauthTokenProvider) Email() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cred.Email
}

func (p *oauthTokenProvider) Invalidate() {
	p.mu.Lock()
	p.invalidated = true
	p.mu.Unlock()
}

func (p *oauthTokenProvider) Close() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	cancel := p.bgCancel
	done := p.bgDone
	p.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

// ClaudeCodeVersion is the Claude Code release the OAuth surface presents
// itself as, at minimum. The Messages API gates the newest models on this
// version ("Claude Code X does not support this model; version Y or newer
// is required"), so it must track a current Claude Code release; every
// OAuth request (login, refresh, messages, models) sends the same
// fingerprint. Release that first shipped each gated model: 2.1.280 for
// claude-opus-5-5 (Sep 22 2026), 2.1.284 for claude-sonnet-5-5 (Sep 28)
// 2.1.293 for claude-haiku-5-5 (Oct 7) and 2.1.321 for claude-fable-5-2
// (Nov 9; the constant is 2.1.322, the release current on Nov 10) — the
// floor tracks the newest one, so no catalog model pays the 400-and-resend round trip of the
// self-heal on its first call. The process can present a newer release
// than this floor — see EffectiveClaudeCodeVersion (env override, or
// learned from the error).
const ClaudeCodeVersion = "2.1.322"

// ClaudeCodeUserAgent is the User-Agent of the OAuth surface.
const ClaudeCodeUserAgent = "claude-cli/" + ClaudeCodeVersion + " (external, cli)"
