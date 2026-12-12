/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package providerhost

import (
	"fmt"
	"net/url"
	"regexp"

	"github.com/diillson/chatcli/llm/catalog"
	"github.com/diillson/chatcli/pkg/providerproto"
)

var providerName = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,31}$`)

// validateInfo enforces the handshake contract the host relies on. A plugin
// that fails it never registers, so a malformed or impersonating plugin
// cannot reach /switch.
func validateInfo(info providerproto.InitializeResult) error {
	if info.ProtocolVersion != providerproto.ProtocolVersion {
		return fmt.Errorf("protocol version %q, want %q", info.ProtocolVersion, providerproto.ProtocolVersion)
	}
	name := info.Provider.Name
	if !providerName.MatchString(name) {
		return fmt.Errorf("provider name %q must match %s", name, providerName)
	}
	if d, ok := catalog.LookupProvider(name); ok && d.Builtin() {
		return fmt.Errorf("provider name %q belongs to a built-in provider", name)
	}
	if info.Provider.DisplayName["en"] == "" {
		return fmt.Errorf(`provider %s has no displayName["en"]`, name)
	}
	switch info.Mode {
	case providerproto.ModeFull:
	case providerproto.ModeDialect:
		if info.Dialect == nil {
			return fmt.Errorf("provider %s: dialect mode without a dialect", name)
		}
		if !supportedDialect(info.Dialect.API) {
			return fmt.Errorf("provider %s: dialect %q is not supported by this chatcli", name, info.Dialect.API)
		}
		u, err := url.Parse(info.Dialect.BaseURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return fmt.Errorf("provider %s: dialect baseURL %q is not an http(s) URL", name, info.Dialect.BaseURL)
		}
		if err := info.Dialect.Wire.Validate(); err != nil {
			return fmt.Errorf("provider %s: dialect %w", name, err)
		}
	default:
		return fmt.Errorf("provider %s: unknown mode %q", name, info.Mode)
	}
	return nil
}

// validateModels refuses a model list the host could not serve as listed: a
// model whose wire rules are malformed would fail on its first request, and
// an alias that names two models would pick one of them silently.
func validateModels(models []providerproto.Model) error {
	for _, m := range models {
		if err := m.Wire.Validate(); err != nil {
			return fmt.Errorf("model %s: %w", m.ID, err)
		}
	}
	if conflicts := providerproto.AliasConflicts(models); len(conflicts) > 0 {
		return aliasError(conflicts[0])
	}
	return nil
}

// aliasError names the alias that would not say which model was meant.
func aliasError(c providerproto.AliasConflict) error {
	switch c.Reason {
	case providerproto.AliasEmpty:
		return fmt.Errorf("model %s: empty alias", c.Model)
	case providerproto.AliasShadowsID:
		return fmt.Errorf("model %s: alias %q is the id of another model", c.Model, c.Alias)
	default:
		return fmt.Errorf("model %s: alias %q is already an alias of model %s", c.Model, c.Alias, c.Other)
	}
}

// supportedDialect lists the wire formats this host can drive with a
// built-in client.
func supportedDialect(api providerproto.DialectAPI) bool {
	switch api {
	case providerproto.DialectOpenAIChat, providerproto.DialectOpenAIResponses,
		providerproto.DialectAnthropicMessages, providerproto.DialectGemini:
		return true
	}
	return false
}
