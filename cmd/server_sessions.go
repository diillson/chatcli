/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cmd

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/diillson/chatcli/cli"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/pkg/stateroot"
	"github.com/diillson/chatcli/server"
	"github.com/diillson/chatcli/utils"
	"go.uber.org/zap"
)

// errInvalidPrincipalKey refuses a key that is not the server's digest.
var errInvalidPrincipalKey = errors.New("invalid principal key")

// serverSessionStores opens the session stores the gRPC server serves.
//
// shared is the store sessions lived in before they had an owner
// (~/.chatcli/sessions); the server only lets RoleAdmin reach it. Every
// other principal gets its own store under
// ~/.chatcli/server/principals/<key>/sessions, where key is a digest the
// server derives from the authenticated identity. Either result is nil
// when it cannot be opened, and the server then answers Unavailable for
// the callers that need it.
func serverSessionStores(logger *zap.Logger) (shared server.SessionStore, perPrincipal server.PrincipalSessionStoreFactory) {
	if sm, err := cli.NewSessionManager(logger); err != nil {
		logger.Warn(i18n.T("cmd.server.session_init_failed"), zap.Error(err))
	} else {
		shared = sm
	}

	root, err := serverPrincipalsRoot()
	if err != nil {
		logger.Warn(i18n.T("cmd.server.session_init_failed"), zap.Error(err))
		return shared, nil
	}
	return shared, principalSessionFactory(root, logger)
}

// serverPrincipalsRoot is the directory that holds one store per principal.
func serverPrincipalsRoot() (string, error) {
	home, err := utils.GetHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(stateroot.Under(home), "server", "principals"), nil
}

// serverPrincipalStoreProbe reports whether a principal's store exists
// under a key, so the server can keep using a store an earlier version
// created under its SHA-256 name. nil when the root cannot be resolved,
// in which case the factory is nil too.
func serverPrincipalStoreProbe() server.PrincipalSessionStoreProbe {
	root, err := serverPrincipalsRoot()
	if err != nil {
		return nil
	}
	return principalStoreProbe(root)
}

// principalStoreProbe reports whether root holds a store under key.
func principalStoreProbe(root string) server.PrincipalSessionStoreProbe {
	return func(key string) bool {
		if !isPrincipalKey(key) {
			return false
		}
		info, err := os.Stat(filepath.Join(root, key))
		return err == nil && info.IsDir()
	}
}

// principalSessionFactory opens a principal's store under root.
func principalSessionFactory(root string, logger *zap.Logger) server.PrincipalSessionStoreFactory {
	return func(key string) (server.SessionStore, error) {
		if !isPrincipalKey(key) {
			return nil, errInvalidPrincipalKey
		}
		return cli.NewSessionManagerAt(filepath.Join(root, key, "sessions"), logger)
	}
}

// isPrincipalKey accepts only a hex digest the server derives (SHA-512,
// or the SHA-256 of a store an earlier version created), so the key can
// never name a path outside root.
func isPrincipalKey(key string) bool {
	if len(key) != 128 && len(key) != 64 {
		return false
	}
	for _, c := range key {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
