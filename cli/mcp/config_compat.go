/*
 * ChatCLI - MCP config compatibility with other clients
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 *
 * Every MCP client spells the same server differently. This file rewrites
 * the keys of one server entry into ChatCLI's own before the typed decode,
 * so an entry copied from Claude Code, Devin, Cursor, VS Code, Gemini CLI,
 * Cline, Windsurf or opencode works as pasted. ChatCLI's own key always wins
 * over an alias present in the same entry.
 */
package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"

	"github.com/diillson/chatcli/i18n"
)

// entryForm says which container an entry was written in. The two have
// different defaults: ChatCLI's original list keeps an entry off until
// "enabled" is true and counts timeouts in seconds; the name-keyed object
// every other client uses has entries on by default, and some of those
// clients count timeouts in milliseconds.
type entryForm int

const (
	listForm entryForm = iota
	mapForm
)

// millisecondsFrom is the smallest timeout read as milliseconds in a
// name-keyed object. Nobody waits 1000 seconds for a tool call by accident,
// and no client that counts in milliseconds uses less than one second.
const millisecondsFrom = 1000

type rawEntry map[string]json.RawMessage

// decodeServerEntry decodes one server entry. name is the key of a
// name-keyed object and overrides a name inside the entry; it is empty for
// the list form.
func decodeServerEntry(name string, data []byte, form entryForm, out *ServerConfig) error {
	var raw rawEntry
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw == nil {
		return fmt.Errorf("%s", i18n.T("mcp.config.entry_not_object"))
	}
	if err := raw.normalize(form); err != nil {
		return err
	}
	if name != "" {
		raw.set("name", name)
	}
	normalized, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	// The alias type has no UnmarshalJSON, which would recurse.
	type alias ServerConfig
	if err := json.Unmarshal(normalized, (*alias)(out)); err != nil {
		var wrong *json.UnmarshalTypeError
		if errors.As(err, &wrong) && wrong.Field != "" {
			return fmt.Errorf("%s", i18n.T("mcp.config.wrong_type", wrong.Field, wrong.Value))
		}
		return err
	}
	out.Extensions = nil
	for k, v := range raw {
		if _, known := knownConfigKeys[k]; known {
			continue
		}
		if out.Extensions == nil {
			out.Extensions = make(map[string]json.RawMessage)
		}
		out.Extensions[k] = v
	}
	return nil
}

func (r rawEntry) normalize(form entryForm) error {
	if err := r.normalizeCommand(); err != nil {
		return err
	}
	r.normalizeTransport()
	r.rename("env", "environment")
	r.stringValues("env")
	r.stringValues("headers")
	r.normalizeToolFilters()
	r.normalizeEnabled(form)
	r.normalizeTimeouts(form)
	return r.normalizeOAuth()
}

// set stores a value that always marshals.
func (r rawEntry) set(key string, v any) {
	if data, err := json.Marshal(v); err == nil {
		r[key] = data
	}
}

// rename moves the first alias present to key, unless key is already there,
// and drops the aliases.
func (r rawEntry) rename(key string, aliases ...string) {
	for _, a := range aliases {
		v, ok := r[a]
		if !ok {
			continue
		}
		if _, taken := r[key]; !taken {
			r[key] = v
		}
		delete(r, a)
	}
}

// text returns the first of keys holding a non-empty string.
func (r rawEntry) text(keys ...string) string {
	for _, k := range keys {
		var s string
		if v, ok := r[k]; ok && json.Unmarshal(v, &s) == nil && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// normalizeCommand splits opencode's command array into command and args,
// and accepts numbers and booleans among the args.
func (r rawEntry) normalizeCommand() error {
	var args []string
	if v, ok := r["args"]; ok {
		list, err := scalarList(v)
		if err != nil {
			return fmt.Errorf("args: %w", err)
		}
		args = list
		r.set("args", args)
	}
	var argv []string
	if v, ok := r["command"]; ok && json.Unmarshal(v, &argv) == nil && len(argv) > 0 {
		r.set("command", argv[0])
		r.set("args", append(argv[1:], args...))
	}
	return nil
}

// normalizeTransport settles transport and url. A missing transport is
// inferred: a command means stdio, a URL ending in /sse means sse, any other
// URL means Streamable HTTP.
func (r rawEntry) normalizeTransport() {
	declared := r.text("transport", "type", "transportType")
	streamable := r.text("httpUrl") != ""
	r.rename("url", "httpUrl", "serverUrl")
	if declared != "" {
		delete(r, "type")
		delete(r, "transportType")
	}
	switch strings.ToLower(declared) {
	case "http", "streamable-http", "streamablehttp", "streamable_http", "http-stream":
		r.set("transport", TransportStreamableHTTP)
	case "sse":
		r.set("transport", TransportSSE)
	case "stdio", "local":
		r.set("transport", TransportStdio)
	case "", "remote":
		target := r.text("url")
		switch {
		case target == "" && r.text("command") != "":
			r.set("transport", TransportStdio)
		case target == "":
			// Nothing to infer from: the start reports it.
		case !streamable && endsInSSE(target):
			r.set("transport", TransportSSE)
		default:
			r.set("transport", TransportStreamableHTTP)
		}
	default:
		r.set("transport", declared)
	}
}

func endsInSSE(target string) bool {
	u, err := url.Parse(target)
	return err == nil && strings.HasSuffix(strings.TrimRight(u.Path, "/"), "/sse")
}

// stringValues turns the numbers and booleans of a string map into strings
// and drops nulls: {"PORT": 8080} is what people write.
func (r rawEntry) stringValues(key string) {
	var m map[string]json.RawMessage
	if v, ok := r[key]; !ok || json.Unmarshal(v, &m) != nil || m == nil {
		return
	}
	for k, v := range m {
		s, ok := scalarText(v)
		switch {
		case string(v) == "null":
			delete(m, k)
		case ok:
			m[k], _ = json.Marshal(s)
		}
	}
	r.set(key, m)
}

// normalizeToolFilters maps Gemini CLI's includeTools/excludeTools and VS
// Code's tools list. There an excluded tool stays hidden even when included,
// while enabledTools wins over disabledTools here, so the exclusions are
// taken out of the allowlist.
func (r rawEntry) normalizeToolFilters() {
	if list, err := scalarList(r["tools"]); err == nil && list != nil {
		r.rename("includeTools", "tools")
	}
	include, errInclude := scalarList(r["includeTools"])
	exclude, errExclude := scalarList(r["excludeTools"])
	if errInclude == nil && errExclude == nil && len(include) > 0 && len(exclude) > 0 {
		hidden := make(map[string]struct{})
		addTrimmed(hidden, exclude)
		var visible []string
		wildcard := false
		for _, tool := range include {
			wildcard = wildcard || strings.TrimSpace(tool) == Wildcard
			if _, off := hidden[strings.TrimSpace(tool)]; !off {
				visible = append(visible, tool)
			}
		}
		switch {
		case wildcard:
			delete(r, "includeTools")
		case len(visible) == 0:
			delete(r, "includeTools")
			r.set("excludeTools", []string{Wildcard})
		default:
			r.set("includeTools", visible)
		}
	}
	r.rename("enabledTools", "includeTools")
	r.rename("disabledTools", "excludeTools")
}

// normalizeEnabled folds "disabled" into "enabled". An entry is on only when
// neither key turns it off.
func (r rawEntry) normalizeEnabled(form entryForm) {
	var disabled bool
	v, hasDisabled := r["disabled"]
	if hasDisabled = hasDisabled && json.Unmarshal(v, &disabled) == nil; hasDisabled {
		delete(r, "disabled")
	}
	_, hasEnabled := r["enabled"]
	switch {
	case disabled:
		r.set("enabled", false)
	case !hasEnabled && (hasDisabled || form == mapForm):
		r.set("enabled", true)
	}
}

// normalizeTimeouts converts timeouts to whole seconds. opencode's timeout
// object is always in milliseconds.
func (r rawEntry) normalizeTimeouts(form entryForm) {
	var phases struct {
		Startup   float64 `json:"startup"`
		Execution float64 `json:"execution"`
	}
	if v, ok := r["timeout"]; ok && strings.HasPrefix(string(v), "{") && json.Unmarshal(v, &phases) == nil {
		delete(r, "timeout")
		if phases.Execution > 0 {
			r.set("timeout", wholeSeconds(phases.Execution/1000))
		}
		if _, taken := r["initTimeout"]; !taken && phases.Startup > 0 {
			r.set("initTimeout", wholeSeconds(phases.Startup/1000))
		}
		return
	}
	for _, key := range []string{"timeout", "initTimeout"} {
		var n float64
		if v, ok := r[key]; !ok || json.Unmarshal(v, &n) != nil {
			continue
		}
		if form == mapForm && n >= millisecondsFrom {
			n /= 1000
		}
		r.set(key, wholeSeconds(n))
	}
}

func wholeSeconds(n float64) int { return int(math.Ceil(n)) }

// normalizeOAuth gathers the OAuth client settings of every spelling into
// the "oauth" object: the object itself (Claude Code, Gemini CLI, VS Code,
// opencode), Cursor's "auth" object, and the flat oauth* keys (Devin).
func (r rawEntry) normalizeOAuth() error {
	var cfg OAuthConfig
	if v, ok := r["oauth"]; ok {
		delete(r, "oauth")
		var on bool
		if json.Unmarshal(v, &on) != nil { // opencode: "oauth": false
			var nested rawEntry
			if err := json.Unmarshal(v, &nested); err != nil {
				return fmt.Errorf("oauth: %w", err)
			}
			if err := cfg.fill(nested, ""); err != nil {
				return err
			}
		}
	}
	if v, ok := r["auth"]; ok {
		var scheme string
		var nested rawEntry
		switch {
		case json.Unmarshal(v, &scheme) == nil:
			if strings.EqualFold(scheme, "oauth") || scheme == "" {
				delete(r, "auth")
			}
		case json.Unmarshal(v, &nested) == nil && nested.text("type") == "" &&
			nested.text("CLIENT_ID", "clientId", "client_id") != "":
			delete(r, "auth")
			if err := cfg.fill(nested, ""); err != nil {
				return err
			}
		}
	}
	if err := cfg.fill(r, "oauth"); err != nil {
		return err
	}
	if !cfg.isZero() {
		r.set("oauth", cfg)
	}
	return nil
}

// textSettings lists the spellings of each text setting, without the
// "oauth" prefix of the flat form.
func (c *OAuthConfig) textSettings() map[*string][]string {
	return map[*string][]string{
		&c.ClientID:              {"clientId", "client_id", "CLIENT_ID"},
		&c.ClientSecret:          {"clientSecret", "client_secret", "CLIENT_SECRET"},
		&c.RedirectURI:           {"redirectUri", "redirect_uri", "redirectUrl"},
		&c.AuthServerMetadataURL: {"authServerMetadataUrl", "auth_server_metadata_url"},
		&c.Issuer:                {"issuer"},
		&c.AuthorizationURL:      {"authorizationUrl", "authorization_url"},
		&c.TokenURL:              {"tokenUrl", "token_url"},
	}
}

// fill takes from src every setting not set yet. With a prefix it reads the
// flat spelling (oauthClientId) and removes what it read.
func (c *OAuthConfig) fill(src rawEntry, prefix string) error {
	take := func(names []string) (string, json.RawMessage) {
		for _, n := range names {
			if prefix != "" {
				n = prefix + strings.ToUpper(n[:1]) + n[1:]
			}
			v, ok := src[n]
			if !ok {
				continue
			}
			if prefix != "" {
				delete(src, n)
			}
			if string(v) != "null" {
				return n, v
			}
		}
		return "", nil
	}
	for dst, names := range c.textSettings() {
		key, v := take(names)
		if v == nil {
			continue
		}
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		if *dst == "" {
			*dst = strings.TrimSpace(s)
		}
	}
	// An empty resource is a setting of its own: send no resource at all.
	if key, v := take([]string{"resource"}); v != nil {
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		if c.Resource == nil {
			s = strings.TrimSpace(s)
			c.Resource = &s
		}
	}
	if key, v := take([]string{"scopes", "scope"}); v != nil {
		scopes, err := scopeList(v)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		if len(c.Scopes) == 0 {
			c.Scopes = scopes
		}
	}
	if key, v := take([]string{"callbackPort", "callback_port"}); v != nil {
		var port int
		if err := json.Unmarshal(v, &port); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		if c.CallbackPort == 0 {
			c.CallbackPort = port
		}
	}
	return nil
}

// scopeList accepts a list of scopes or one string separated by spaces or
// commas.
func scopeList(v json.RawMessage) ([]string, error) {
	var joined string
	if json.Unmarshal(v, &joined) == nil {
		return strings.FieldsFunc(joined, func(r rune) bool { return r == ' ' || r == ',' }), nil
	}
	return scalarList(v)
}

// scalarList decodes a list whose items may be strings, numbers or booleans.
// A missing or null list is nil.
func scalarList(v json.RawMessage) ([]string, error) {
	if len(v) == 0 || string(v) == "null" {
		return nil, nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(v, &items); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		s, ok := scalarText(item)
		if !ok {
			return nil, fmt.Errorf("%s", i18n.T("mcp.config.not_text", string(item)))
		}
		out = append(out, s)
	}
	return out, nil
}

// scalarText returns a string as is, and a number or boolean as written.
func scalarText(v json.RawMessage) (string, bool) {
	var s string
	if json.Unmarshal(v, &s) == nil && string(v) != "null" {
		return s, true
	}
	if len(v) == 0 || v[0] == '{' || v[0] == '[' || string(v) == "null" {
		return "", false
	}
	return string(v), true
}
