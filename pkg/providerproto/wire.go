/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package providerproto

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// Endpoint names a request the host's built-in client makes in ModeDialect.
// The names are the same for every dialect API; DefaultEndpointPath gives
// the path each API uses for them.
type Endpoint string

const (
	// EndpointChat is the completion request (streaming or not, with or
	// without tools).
	EndpointChat Endpoint = "chat"
	// EndpointChatStream is the completion request when the client asked
	// for a stream ("stream": true in the body), for a backend that serves
	// streaming somewhere else. Unset, it is EndpointChat. The gemini
	// client never streams.
	EndpointChatStream Endpoint = "chatStream"
	// EndpointCountTokens is the token-count request. Only the
	// anthropic-messages and gemini clients make it.
	EndpointCountTokens Endpoint = "countTokens"
)

// ModelPlaceholder is replaced by the model id in endpoint paths and query
// values.
const ModelPlaceholder = "{model}"

// UUIDPlaceholder is replaced in header values by a random UUID, a new one
// for every request: a correlation id the backend requires per call.
const UUIDPlaceholder = "{uuid}"

// WireBodyReserved is the one request field a plugin may not touch: the
// built-in client decides whether the answer is a stream and parses it
// accordingly.
const WireBodyReserved = "stream"

// Limits of a Wire. They bound what a plugin can make the host do on every
// request; a real gateway needs a handful of rules.
const (
	MaxWireBodyRules    = 64
	MaxWireBodyDepth    = 16
	MaxWireQueryParams  = 32
	MaxWireHeaders      = 32
	MaxWireSetValueSize = 64 << 10
)

// Wire adapts the requests of the host's built-in client to a backend that
// speaks a dialect with small deviations: another path for an endpoint, a
// fixed query string, request fields named or shaped differently. Without
// it such a backend would need ModeFull and lose what the built-in client
// provides. Everything is optional; the zero value changes nothing.
//
// A host announces that it applies Wire with HostCapabilities.DialectWire.
type Wire struct {
	// Endpoints replaces the path of an endpoint. A value starting with
	// "/" is appended to Dialect.BaseURL; an absolute http(s) URL is used
	// as is. ModelPlaceholder is replaced by the path-escaped model id.
	// An empty value means the API's default path, which lets a model
	// undo a plugin-level override.
	Endpoints map[Endpoint]string `json:"endpoints,omitempty"`
	// Query is added to every request sent to Dialect.BaseURL, replacing
	// a parameter of the same name. ModelPlaceholder is replaced in values.
	Query map[string]string `json:"query,omitempty"`
	// Headers is added to every request sent to Dialect.BaseURL.
	// ModelPlaceholder and UUIDPlaceholder are replaced in values. A header
	// of the same name from auth/token or Model.Headers wins. Credentials
	// do not belong here (auth/token carries them, out of the HTTP log),
	// and the headers a built-in client authenticates with are refused.
	Headers map[string]string `json:"headers,omitempty"`
	// Body edits every JSON request body.
	Body *WireBody `json:"body,omitempty"`
}

// WireBody edits a JSON request body before it is sent. The rules run in a
// fixed order: Drop, then Rename, then Set.
//
// A path is dot-separated object keys ("generationConfig.maxOutputTokens").
// In Drop and Rename a "*" segment matches every element of an array or
// every value of an object ("messages.*.content.*.cache_control"). A path
// that matches nothing is not an error. WireBodyReserved cannot be dropped,
// renamed or set.
type WireBody struct {
	// Drop removes the fields at these paths.
	Drop []string `json:"drop,omitempty"`
	// Rename gives the field at a path another key in the same object:
	// {"max_tokens": "max_completion_tokens"}.
	Rename map[string]string `json:"rename,omitempty"`
	// Set writes a JSON value at a path, creating the objects on the way
	// and replacing what is there: {"model": "deployment-7"}.
	Set map[string]json.RawMessage `json:"set,omitempty"`
}

// DefaultEndpointPath is the path the built-in client for api requests for
// ep, relative to Dialect.BaseURL. ok is false when that client never makes
// the request.
func DefaultEndpointPath(api DialectAPI, ep Endpoint) (path string, ok bool) {
	switch api {
	case DialectOpenAIChat:
		if ep == EndpointChat || ep == EndpointChatStream {
			return "/chat/completions", true
		}
	case DialectOpenAIResponses:
		if ep == EndpointChat || ep == EndpointChatStream {
			return "/responses", true
		}
	case DialectAnthropicMessages:
		switch ep {
		case EndpointChat, EndpointChatStream:
			return "/messages", true
		case EndpointCountTokens:
			return "/messages/count_tokens", true
		}
	case DialectGemini:
		switch ep {
		case EndpointChat:
			return "/models/" + ModelPlaceholder + ":generateContent", true
		case EndpointCountTokens:
			return "/models/" + ModelPlaceholder + ":countTokens", true
		}
	}
	return "", false
}

// IsZero reports whether w changes nothing.
func (w *Wire) IsZero() bool {
	return w == nil || (len(w.Endpoints) == 0 && len(w.Query) == 0 && len(w.Headers) == 0 && w.Body.isZero())
}

func (b *WireBody) isZero() bool {
	return b == nil || (len(b.Drop) == 0 && len(b.Rename) == 0 && len(b.Set) == 0)
}

// Validate reports the first rule a host would refuse. A nil Wire is valid.
func (w *Wire) Validate() error {
	if w == nil {
		return nil
	}
	for _, ep := range sortedKeys(w.Endpoints) {
		if ep != EndpointChat && ep != EndpointChatStream && ep != EndpointCountTokens {
			return fmt.Errorf("wire: unknown endpoint %q (want %q, %q or %q)", ep, EndpointChat, EndpointChatStream, EndpointCountTokens)
		}
		if err := validateEndpointValue(w.Endpoints[ep]); err != nil {
			return fmt.Errorf("wire: endpoint %s: %w", ep, err)
		}
	}
	if len(w.Query) > MaxWireQueryParams {
		return fmt.Errorf("wire: %d query parameters, at most %d", len(w.Query), MaxWireQueryParams)
	}
	for _, k := range sortedKeys(w.Query) {
		if k == "" || hasControlOrSpace(k) {
			return fmt.Errorf("wire: query parameter name %q is empty or has spaces", k)
		}
		if err := validatePlaceholders(w.Query[k]); err != nil {
			return fmt.Errorf("wire: query %s: %w", k, err)
		}
	}
	if len(w.Headers) > MaxWireHeaders {
		return fmt.Errorf("wire: %d headers, at most %d", len(w.Headers), MaxWireHeaders)
	}
	for _, k := range sortedKeys(w.Headers) {
		if err := validateHeader(k, w.Headers[k]); err != nil {
			return fmt.Errorf("wire: header %w", err)
		}
	}
	return w.Body.validate()
}

func validateEndpointValue(v string) error {
	if v == "" {
		return nil
	}
	if hasControlOrSpace(v) {
		return fmt.Errorf("%q has spaces or control characters", v)
	}
	if strings.ContainsAny(v, "?#") {
		return fmt.Errorf("%q carries a query or fragment; use wire.query for parameters", v)
	}
	if err := validatePlaceholders(v); err != nil {
		return err
	}
	if strings.HasPrefix(v, "/") {
		return nil
	}
	u, err := url.Parse(strings.ReplaceAll(v, ModelPlaceholder, "model"))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("%q is neither a path starting with \"/\" nor an http(s) URL", v)
	}
	return nil
}

// validatePlaceholders rejects any brace that is not part of
// ModelPlaceholder (or of one of also), so a typo ("{deployment}") fails at
// load time instead of reaching the backend literally.
func validatePlaceholders(v string, also ...string) error {
	rest := strings.ReplaceAll(v, ModelPlaceholder, "")
	for _, p := range also {
		rest = strings.ReplaceAll(rest, p, "")
	}
	if strings.ContainsAny(rest, "{}") {
		return fmt.Errorf("%q has a placeholder other than %s", v, strings.Join(append([]string{ModelPlaceholder}, also...), " and "))
	}
	return nil
}

// reservedWireHeaders cannot come from Wire.Headers: the first four are how
// a built-in client authenticates (the host replaces them with what
// auth/token returns), the others belong to the HTTP transport.
var reservedWireHeaders = map[string]bool{
	"authorization": true, "x-api-key": true, "x-goog-api-key": true, "api-key": true,
	"host": true, "content-length": true, "content-type": true, "transfer-encoding": true, "connection": true,
}

func validateHeader(name, value string) error {
	if name == "" || strings.ContainsFunc(name, func(r rune) bool {
		return r <= ' ' || r >= 0x7f || strings.ContainsRune(`()<>@,;:\"/[]?={}`, r)
	}) {
		return fmt.Errorf("name %q is not an HTTP header name", name)
	}
	if reservedWireHeaders[strings.ToLower(name)] {
		return fmt.Errorf("%s is set by the host; credentials come from auth/token", name)
	}
	if strings.ContainsFunc(value, func(r rune) bool { return (r < ' ' && r != '\t') || r == 0x7f }) {
		return fmt.Errorf("%s: the value has control characters", name)
	}
	if err := validatePlaceholders(value, UUIDPlaceholder); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func hasControlOrSpace(s string) bool {
	for _, r := range s {
		if r <= ' ' || r == 0x7f {
			return true
		}
	}
	return false
}

func (b *WireBody) validate() error {
	if b == nil {
		return nil
	}
	if n := len(b.Drop) + len(b.Rename) + len(b.Set); n > MaxWireBodyRules {
		return fmt.Errorf("wire: %d body rules, at most %d", n, MaxWireBodyRules)
	}
	for _, p := range b.Drop {
		if _, err := ParseWirePath(p, true); err != nil {
			return fmt.Errorf("wire: body.drop: %w", err)
		}
	}
	for _, from := range sortedKeys(b.Rename) {
		segs, err := ParseWirePath(from, true)
		if err != nil {
			return fmt.Errorf("wire: body.rename: %w", err)
		}
		to := b.Rename[from]
		if !validWireKey(to) {
			return fmt.Errorf("wire: body.rename %s: new key %q must be a single field name", from, to)
		}
		if to == segs[len(segs)-1] {
			return fmt.Errorf("wire: body.rename %s: the new key is the same", from)
		}
		if len(segs) == 1 && to == WireBodyReserved {
			return fmt.Errorf("wire: body.rename %s: %q belongs to the built-in client", from, WireBodyReserved)
		}
	}
	for _, p := range sortedKeys(b.Set) {
		if _, err := ParseWirePath(p, false); err != nil {
			return fmt.Errorf("wire: body.set: %w", err)
		}
		v := b.Set[p]
		if len(v) > MaxWireSetValueSize {
			return fmt.Errorf("wire: body.set %s: value has %d bytes, at most %d", p, len(v), MaxWireSetValueSize)
		}
		if len(bytes.TrimSpace(v)) == 0 || !json.Valid(v) {
			return fmt.Errorf("wire: body.set %s: value is not JSON", p)
		}
	}
	return nil
}

// ParseWirePath splits a body path into its segments and checks it: one to
// MaxWireBodyDepth segments of letters, digits, "_", "-" and "$", a "*"
// segment only where wildcard allows it and never last, and never the
// top-level WireBodyReserved field.
func ParseWirePath(path string, wildcard bool) ([]string, error) {
	segs := strings.Split(path, ".")
	if len(segs) > MaxWireBodyDepth {
		return nil, fmt.Errorf("path %q is deeper than %d segments", path, MaxWireBodyDepth)
	}
	for i, s := range segs {
		switch {
		case s == "*":
			if !wildcard {
				return nil, fmt.Errorf("path %q: \"*\" is not allowed here", path)
			}
			if i == len(segs)-1 {
				return nil, fmt.Errorf("path %q must end in a field name", path)
			}
		case !validWireKey(s):
			return nil, fmt.Errorf("path %q: segment %q is not a field name", path, s)
		}
	}
	if len(segs) == 1 && segs[0] == WireBodyReserved {
		return nil, fmt.Errorf("path %q belongs to the built-in client", path)
	}
	return segs, nil
}

func validWireKey(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '$':
		default:
			return false
		}
	}
	return true
}

// MergeWire layers a model's Wire over the plugin's: the model's endpoints,
// query parameters, headers, renames and sets win key by key, and its drops are
// added to the plugin's. Neither argument is modified; nil means no Wire.
func MergeWire(base, over *Wire) *Wire {
	if base.IsZero() && over.IsZero() {
		return nil
	}
	out := &Wire{}
	for _, w := range []*Wire{base, over} {
		if w == nil {
			continue
		}
		for k, v := range w.Endpoints {
			if out.Endpoints == nil {
				out.Endpoints = map[Endpoint]string{}
			}
			out.Endpoints[k] = v
		}
		for k, v := range w.Query {
			if out.Query == nil {
				out.Query = map[string]string{}
			}
			out.Query[k] = v
		}
		for k, v := range w.Headers {
			if out.Headers == nil {
				out.Headers = map[string]string{}
			}
			out.Headers[k] = v
		}
		if w.Body.isZero() {
			continue
		}
		if out.Body == nil {
			out.Body = &WireBody{}
		}
		for _, p := range w.Body.Drop {
			if !containsString(out.Body.Drop, p) {
				out.Body.Drop = append(out.Body.Drop, p)
			}
		}
		for k, v := range w.Body.Rename {
			if out.Body.Rename == nil {
				out.Body.Rename = map[string]string{}
			}
			out.Body.Rename[k] = v
		}
		for k, v := range w.Body.Set {
			if out.Body.Set == nil {
				out.Body.Set = map[string]json.RawMessage{}
			}
			out.Body.Set[k] = v
		}
	}
	return out
}

// ResolveEndpoint is the URL a host requests for ep on model: the endpoint
// override when w has one, the API's default path otherwise, plus w's query
// parameters. ok is false when the built-in client for api never requests
// ep. w must be valid and already merged with the model's (MergeWire).
func ResolveEndpoint(baseURL string, api DialectAPI, w *Wire, ep Endpoint, model string) (resolved string, ok bool, err error) {
	path, ok := DefaultEndpointPath(api, ep)
	if !ok {
		return "", false, nil
	}
	if w != nil {
		override := w.Endpoints[ep]
		if override == "" && ep == EndpointChatStream {
			override = w.Endpoints[EndpointChat]
		}
		if override != "" {
			path = override
		}
	}
	raw := strings.ReplaceAll(path, ModelPlaceholder, url.PathEscape(model))
	if strings.HasPrefix(raw, "/") {
		raw = strings.TrimRight(baseURL, "/") + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", true, fmt.Errorf("wire: endpoint %s: %w", ep, err)
	}
	if w != nil && len(w.Query) > 0 {
		q := u.Query()
		for k, v := range w.Query {
			q.Set(k, strings.ReplaceAll(v, ModelPlaceholder, model))
		}
		u.RawQuery = q.Encode()
	}
	return u.String(), true, nil
}

func sortedKeys[K ~string, V any](m map[K]V) []K {
	keys := make([]K, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	return keys
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
