/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package server

import (
	"fmt"
	"os"
	"strings"

	"github.com/diillson/chatcli/pkg/jwtkey"
	"go.uber.org/zap"
)

// configureJWT selects the single JWT algorithm this server will accept.
//
// Two variables feed it, and the precedence is deliberate:
//
//   - CHATCLI_JWT_PUBLIC_KEY names public keys (path or inline PEM): RSA
//     keys verify RS256, ML-DSA-87 keys verify ML-DSA-87, the post-quantum
//     signature. This is the variable to reach for.
//   - CHATCLI_JWT_SECRET is the shared secret of HS512 and HS256, and, for
//     the deployments that were told a key path belongs there, is read as
//     public keys when its value resolves to PEM key material.
//
// The material decides what is accepted, never the token: public keys do
// not verify HMAC tokens, a shared secret does not verify signatures, and
// each key verifies only its own algorithm. One file may hold RSA and
// ML-DSA-87 keys for the time a deployment moves from one issuer to the
// other; a shared secret is accepted under both hash functions.
func (a *TokenAuthInterceptor) configureJWT(logger *zap.Logger) {
	if pub := strings.TrimSpace(os.Getenv("CHATCLI_JWT_PUBLIC_KEY")); pub != "" {
		keys, err := jwtkey.LoadPublicKeys(pub)
		if err != nil {
			logger.Error("CHATCLI_JWT_PUBLIC_KEY is set but no public key could be loaded; "+
				"the server will not start until it is fixed", zap.Error(err))
			a.jwtLoadErr = fmt.Errorf("CHATCLI_JWT_PUBLIC_KEY is set but no RSA or ML-DSA-87 public key could be loaded: %w", err)
			return
		}
		a.usePublicKeys(keys)
		logger.Info("JWT authentication enabled ("+strings.Join(a.jwtAlgs, ", ")+")", zap.Int("trusted_keys", keys.Len()))
		return
	}

	secret := os.Getenv("CHATCLI_JWT_SECRET")
	if secret == "" {
		return
	}

	if jwtkey.LooksLikeKeyMaterial(secret) {
		keys, err := jwtkey.LoadPublicKeys(secret)
		if err != nil {
			logger.Error("CHATCLI_JWT_SECRET looks like public key material but could not be loaded; "+
				"the server will not start until it is fixed. Set CHATCLI_JWT_PUBLIC_KEY for RS256 or ML-DSA-87, "+
				"or a plain shared secret for HS512/HS256", zap.Error(err))
			a.jwtLoadErr = fmt.Errorf("CHATCLI_JWT_SECRET looks like public key material but could not be loaded "+
				"(set CHATCLI_JWT_PUBLIC_KEY for RS256 or ML-DSA-87, or a plain shared secret for HS512/HS256): %w", err)
			return
		}
		a.usePublicKeys(keys)
		logger.Info("JWT authentication enabled ("+strings.Join(a.jwtAlgs, ", ")+" via CHATCLI_JWT_SECRET key material)",
			zap.Int("trusted_keys", keys.Len()))
		return
	}

	a.jwtSecret = []byte(secret)
	a.jwtAlg = jwtAlgHS256
	a.jwtAlgs = []string{jwtAlgHS512, jwtAlgHS256}
	logger.Info("JWT authentication enabled (HS512, HS256)")
}

// usePublicKeys installs loaded public keys as the verification material.
func (a *TokenAuthInterceptor) usePublicKeys(keys jwtkey.PublicKeys) {
	a.jwtPublicKeys = keys.RSA
	a.jwtMLDSAKeys = keys.MLDSA
	a.jwtAlgs = keys.Algorithms()
	a.jwtAlg = a.jwtAlgs[0]
}

// jwtConfigured reports whether any JWT verification material is loaded.
func (a *TokenAuthInterceptor) jwtConfigured() bool {
	return len(a.jwtSecret) > 0 || len(a.jwtPublicKeys) > 0 || len(a.jwtMLDSAKeys) > 0
}

// jwtConfigError returns the load failure of configured JWT material when
// JWT was the server's only credential, or nil otherwise. With a shared
// token or client certificates still enforced, a broken key denies JWT
// callers but leaves the server closed, so it keeps serving as before.
func (a *TokenAuthInterceptor) jwtConfigError() error {
	if !a.jwtOnlyCredentialFailed() {
		return nil
	}
	return a.jwtLoadErr
}

// jwtOnlyCredentialFailed reports whether configured JWT material failed
// to load and no shared token or certificate identity remains.
func (a *TokenAuthInterceptor) jwtOnlyCredentialFailed() bool {
	return a.jwtLoadErr != nil && a.token == "" && !a.mtlsIdentity
}
