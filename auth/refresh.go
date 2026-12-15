package auth

import (
	"context"
	"fmt"
	"strings"

	"github.com/diillson/chatcli/i18n"
	"go.uber.org/zap"
)

// RefreshOAuth refreshes an OAuth credential in-place and returns it.
// Supported: anthropic, openai-codex.
func RefreshOAuth(ctx context.Context, cred *AuthProfileCredential, logger *zap.Logger) (*AuthProfileCredential, error) {
	if cred == nil {
		return nil, fmt.Errorf("%s", i18n.T("auth.refresh.nil_cred"))
	}
	if cred.CredType != CredentialOAuth {
		return nil, fmt.Errorf("%s", i18n.T("auth.refresh.not_oauth"))
	}
	refresh := strings.TrimSpace(cred.Refresh)
	if refresh == "" {
		return nil, fmt.Errorf("%s", i18n.T("auth.refresh.missing_refresh"))
	}

	var tokenURL string
	var clientID string
	switch cred.Provider {
	case ProviderAnthropic:
		tokenURL = AnthropicTokenURL
		clientID = cred.ClientID
		if clientID == "" {
			clientID = AnthropicOAuthClientID
		}
	case ProviderOpenAICodex:
		tokenURL = OpenAITokenURL
		clientID = cred.ClientID
		if clientID == "" {
			clientID = OpenAICodexClientID()
		}
	default:
		return nil, fmt.Errorf("%s", i18n.T("auth.refresh.unsupported_provider", cred.Provider))
	}

	var tr *OAuthTokenResponse
	var err error

	if cred.Provider == ProviderAnthropic {
		// Use plain HTTP client for Anthropic to avoid Cloudflare issues.
		payload := map[string]any{
			"grant_type":    "refresh_token",
			"client_id":     clientID,
			"refresh_token": refresh,
		}
		// One endpoint only. The console.anthropic.com token endpoint this
		// used to fall back to was retired (it answers 404 to everything),
		// and retrying there replaced the real answer of the live endpoint,
		// notably a terminal invalid_grant, with that 404: the dead refresh
		// token then looked like a passing failure and was retried forever.
		tr, err = exchangeAnthropicToken(ctx, tokenURL, payload)
	} else {
		tr, err = exchangeOAuthToken(ctx, logger, tokenURL, map[string]any{
			"grant_type":    "refresh_token",
			"client_id":     clientID,
			"refresh_token": refresh,
		})
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("auth.refresh.failed"), err)
	}

	if tr.AccessToken != "" {
		cred.Access = tr.AccessToken
	}
	if tr.RefreshToken != "" {
		cred.Refresh = tr.RefreshToken
	}
	if tr.ExpiresIn > 0 {
		// M6: Use calcExpiresAtMilli for consistent 5-minute safety margin
		cred.Expires = calcExpiresAtMilli(tr.ExpiresIn)
	}
	return cred, nil
}
