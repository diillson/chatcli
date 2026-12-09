/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package providerhost

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/diillson/chatcli/pkg/providerproto"
	"github.com/google/uuid"
)

// wireProfile is a plugin's Dialect.Wire merged with one model's, compiled
// for the requests of one built-in client. It is immutable after
// compileWire and shared by every request of that client.
type wireProfile struct {
	base *url.URL
	// routes maps the path the built-in client requests (lower case, as
	// url.URL.Path) to the URL the backend serves it at.
	routes map[string]*url.URL
	// streamRoutes is the same for a request whose body asks for a stream,
	// when the backend serves streaming at an endpoint of its own.
	streamRoutes map[string]*url.URL
	// query and headers are added to every request to base, sorted by
	// name. A header value may still hold UUIDPlaceholder.
	query   []param
	headers []param
	body    *bodyRules
}

type param struct{ name, value string }

// compileWire validates the merged Wire and resolves it against the
// dialect. A nil profile means the requests go out unchanged.
func compileWire(d *providerproto.Dialect, api providerproto.DialectAPI, model providerproto.Model, modelID string) (*wireProfile, error) {
	w := providerproto.MergeWire(d.Wire, model.Wire)
	if w.IsZero() {
		return nil, nil
	}
	if err := w.Validate(); err != nil {
		return nil, err
	}
	base, err := url.Parse(strings.TrimRight(d.BaseURL, "/"))
	if err != nil {
		return nil, fmt.Errorf("wire: baseURL: %w", err)
	}
	p := &wireProfile{base: base, routes: map[string]*url.URL{}, streamRoutes: map[string]*url.URL{}}
	for _, ep := range []providerproto.Endpoint{providerproto.EndpointChat, providerproto.EndpointChatStream, providerproto.EndpointCountTokens} {
		def, ok := providerproto.DefaultEndpointPath(api, ep)
		if !ok || w.Endpoints[ep] == "" {
			continue
		}
		// The override alone, without the query: that is added to every
		// request below, overridden or not.
		target, _, err := providerproto.ResolveEndpoint(d.BaseURL, api, &providerproto.Wire{Endpoints: w.Endpoints}, ep, modelID)
		if err != nil {
			return nil, err
		}
		u, err := url.Parse(target)
		if err != nil {
			return nil, fmt.Errorf("wire: endpoint %s: %w", ep, err)
		}
		// The built-in clients put the model id in the path unescaped.
		from := strings.ToLower(base.Path + strings.ReplaceAll(def, providerproto.ModelPlaceholder, modelID))
		if ep == providerproto.EndpointChatStream {
			p.streamRoutes[from] = u
		} else {
			p.routes[from] = u
		}
	}
	p.query = expandParams(w.Query, modelID)
	p.headers = expandParams(w.Headers, modelID)
	if p.body, err = compileBody(w.Body); err != nil {
		return nil, err
	}
	return p, nil
}

// expandParams resolves ModelPlaceholder and sorts by name, so the outcome
// never depends on map order.
func expandParams(m map[string]string, modelID string) []param {
	out := make([]param, 0, len(m))
	for name, value := range m {
		out = append(out, param{name, strings.ReplaceAll(value, providerproto.ModelPlaceholder, modelID)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

// owns reports whether u is a request to the dialect's backend. A redirect
// to another origin, which the HTTP client follows through the same
// transport, is not: it keeps its URL and body.
func (p *wireProfile) owns(u *url.URL) bool {
	if !strings.EqualFold(u.Scheme, p.base.Scheme) || !strings.EqualFold(u.Host, p.base.Host) {
		return false
	}
	return u.Path == p.base.Path || strings.HasPrefix(u.Path, p.base.Path+"/")
}

// rewrite returns the request the backend expects. req itself is never
// modified, as http.RoundTripper requires.
func (p *wireProfile) rewrite(req *http.Request) (*http.Request, error) {
	if !p.owns(req.URL) {
		return req, nil
	}
	out := req.Clone(req.Context())
	key := strings.ToLower(req.URL.Path)
	target := p.routes[key]
	streamTarget := p.streamRoutes[key]

	// The body is read when there are rules to run on it or when it decides
	// the endpoint; otherwise it goes through untouched.
	if hasBody := req.Body != nil && req.Body != http.NoBody; hasBody && (p.body != nil || streamTarget != nil) {
		raw, err := io.ReadAll(req.Body)
		_ = req.Body.Close()
		if err != nil {
			return nil, err
		}
		if streamTarget != nil && asksForStream(raw) {
			target = streamTarget
		}
		if p.body != nil {
			raw = p.body.apply(raw)
		}
		out.Body = io.NopCloser(bytes.NewReader(raw))
		out.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(raw)), nil }
		out.ContentLength = int64(len(raw))
	}
	if target != nil {
		u := *target
		u.RawQuery = req.URL.RawQuery
		out.URL = &u
		out.Host = ""
	}
	if len(p.query) > 0 {
		q := out.URL.Query()
		for _, param := range p.query {
			q.Set(param.name, param.value)
		}
		out.URL.RawQuery = q.Encode()
	}
	for _, h := range p.headers {
		value := h.value
		if strings.Contains(value, providerproto.UUIDPlaceholder) {
			value = strings.ReplaceAll(value, providerproto.UUIDPlaceholder, uuid.NewString())
		}
		out.Header.Set(h.name, value)
	}
	return out, nil
}

// asksForStream reports whether a request body carries "stream": true, the
// field the built-in clients set when they will read the answer as a
// stream. The body rules cannot touch it (providerproto.WireBodyReserved).
func asksForStream(raw []byte) bool {
	var probe struct {
		Stream bool `json:"stream"`
	}
	return json.Unmarshal(raw, &probe) == nil && probe.Stream
}

// wireTransport applies a wireProfile above the request logger, so the HTTP
// log and the live dashboard show the URL and body that reach the backend.
type wireTransport struct {
	profile *wireProfile
	next    http.RoundTripper
}

func (t *wireTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	out, err := t.profile.rewrite(req)
	if err != nil {
		return nil, err
	}
	return t.next.RoundTrip(out)
}

// bodyRules is a compiled providerproto.WireBody.
type bodyRules struct {
	drop   [][]string
	rename []renameRule
	set    []setRule
}

type renameRule struct {
	path []string
	to   string
}

type setRule struct {
	path  []string
	value json.RawMessage
}

func compileBody(b *providerproto.WireBody) (*bodyRules, error) {
	if b == nil || (len(b.Drop) == 0 && len(b.Rename) == 0 && len(b.Set) == 0) {
		return nil, nil
	}
	r := &bodyRules{}
	for _, path := range b.Drop {
		segs, err := providerproto.ParseWirePath(path, true)
		if err != nil {
			return nil, err
		}
		r.drop = append(r.drop, segs)
	}
	// Sorted, so the outcome never depends on map order; a parent path
	// sorts before its children, so "a" is set before "a.b".
	for _, from := range sortedStrings(b.Rename) {
		segs, err := providerproto.ParseWirePath(from, true)
		if err != nil {
			return nil, err
		}
		r.rename = append(r.rename, renameRule{path: segs, to: b.Rename[from]})
	}
	for _, path := range sortedStrings(b.Set) {
		segs, err := providerproto.ParseWirePath(path, false)
		if err != nil {
			return nil, err
		}
		r.set = append(r.set, setRule{path: segs, value: b.Set[path]})
	}
	return r, nil
}

func sortedStrings[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// apply edits a JSON object body. Anything else (not JSON, or not an
// object) is returned as it came: the rules describe request fields, and a
// body without fields has none to edit.
func (r *bodyRules) apply(raw []byte) []byte {
	root, ok := decodeJSON(raw).(map[string]any)
	if !ok {
		return raw
	}
	for _, path := range r.drop {
		walk(root, path, func(obj map[string]any, key string) { delete(obj, key) })
	}
	for _, rule := range r.rename {
		walk(root, rule.path, func(obj map[string]any, key string) {
			if v, ok := obj[key]; ok {
				delete(obj, key)
				obj[rule.to] = v
			}
		})
	}
	for _, rule := range r.set {
		obj := root
		for _, key := range rule.path[:len(rule.path)-1] {
			child, ok := obj[key].(map[string]any)
			if !ok {
				child = map[string]any{}
				obj[key] = child
			}
			obj = child
		}
		// Decoded per request: a later rule may write inside this value.
		obj[rule.path[len(rule.path)-1]] = decodeJSON(rule.value)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(root); err != nil {
		return raw
	}
	return bytes.TrimRight(buf.Bytes(), "\n")
}

// decodeJSON decodes one JSON document keeping numbers as written, so an
// integer the client sent never comes back as a float. It returns nil for
// anything that is not exactly one document.
func decodeJSON(raw []byte) any {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil
	}
	return v
}

// walk calls visit with every object that path's last segment names a key
// of. A "*" segment fans out over the elements of an array or the values of
// an object; a key segment only descends into objects.
func walk(node any, path []string, visit func(obj map[string]any, key string)) {
	seg := path[0]
	if seg == "*" {
		switch n := node.(type) {
		case []any:
			for _, child := range n {
				walk(child, path[1:], visit)
			}
		case map[string]any:
			for _, child := range n {
				walk(child, path[1:], visit)
			}
		}
		return
	}
	obj, ok := node.(map[string]any)
	if !ok {
		return
	}
	if len(path) == 1 {
		visit(obj, seg)
		return
	}
	if child, ok := obj[seg]; ok {
		walk(child, path[1:], visit)
	}
}
