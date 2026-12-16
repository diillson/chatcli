/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

// Package pulsedash serves the live telemetry dashboard: a single embedded
// page that draws, as a graph that lights up while things happen, what every
// chatcli process on the machine is doing.
//
// The server is a read-only observer of the pulse spool. It holds no
// per-client state: the page polls with a sequence cursor, so a reload or a
// second tab replays from disk for free, and killing the dashboard never
// affects a running session.
//
// It is local but not open. It binds to 127.0.0.1 on an ephemeral port, and
// on top of that every API call needs the random token minted at start (it
// travels in the URL the user is handed), and every request must carry the
// exact Host it was bound to, which closes DNS rebinding from a web page.
//
// The recording lease is renewed only while a browser is actually polling.
// Close the tab and, one lease TTL later, every process stops recording on
// its own.
package pulsedash

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/diillson/chatcli/pkg/pulse"
	"github.com/diillson/chatcli/ui/theme"
)

//go:embed assets/dash.html assets/mind.html
var assets embed.FS

const (
	readHeaderTimeout = 10 * time.Second
	bootPlaceholder   = "__PULSE_BOOT__"
	tokenHeader       = "X-Pulse-Token" // #nosec G101 -- the NAME of the request header, not a credential; the token itself is random per server
	maxEventsPerPoll  = 2000
)

// Options configures the dashboard.
type Options struct {
	Root   string            // pulse spool root; required
	Holder string            // who renews the lease (shown in lease.json)
	Lang   string            // html lang attribute, e.g. "pt-BR"
	Theme  map[string]string // CSS custom property name -> color, e.g. "--bg": "#1e1e2e"
	// ThemeFunc, when set, replaces Theme and is asked on every page load
	// and instances poll, so the default look's chrome follows a terminal
	// theme change the way the theme switch does.
	ThemeFunc func() map[string]string
	Strings   map[string]string // translated UI strings by key
	Self      string            // instance token of the serving process, highlighted in the page
	// MindStrings are the translated strings of the decisions page.
	MindStrings map[string]string
	// Open returns the plain text of content a recording process sealed
	// before writing it to the spool. Nil means content was never sealed
	// (encryption at rest is off) and is served as stored.
	Open func(stored string) (string, error)
}

// Server is a running dashboard.
type Server struct {
	opts  Options
	token string
	host  string
	url   string
	page  []byte
	raw   []byte
	mind  []byte
	srv   *http.Server
	// content is whether the user asked this server for the model's
	// reasoning text. Only the process that owns the server sets it: the
	// API is read-only, so a page can never turn it on.
	content atomic.Bool
	// mount is set when another local server hosts the pages (see Handler).
	mount *Mount

	mu        sync.Mutex
	closed    bool
	lastRenew time.Time
}

// Start binds the dashboard to 127.0.0.1 on an ephemeral port and takes the
// recording lease so the processes start reporting right away.
func Start(opts Options) (*Server, error) {
	if opts.Root == "" {
		return nil, fmt.Errorf("pulsedash: spool root is required")
	}
	var tok [16]byte
	if _, err := rand.Read(tok[:]); err != nil {
		return nil, fmt.Errorf("pulsedash: minting token: %w", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("pulsedash: listening: %w", err)
	}

	s, err := newServer(opts, ln.Addr().String(), hex.EncodeToString(tok[:]))
	if err != nil {
		_ = ln.Close()
		return nil, err
	}
	s.url = "http://" + s.host + "/?t=" + s.token
	s.srv = &http.Server{Handler: s.routes(), ReadHeaderTimeout: readHeaderTimeout}

	s.renewLease()
	go func() { _ = s.srv.Serve(ln) }()
	return s, nil
}

// newServer loads the pages of a dashboard that answers as host and accepts
// token, without listening.
func newServer(opts Options, host, token string) (*Server, error) {
	raw, err := assets.ReadFile("assets/dash.html")
	if err != nil {
		return nil, fmt.Errorf("pulsedash: reading page: %w", err)
	}
	mind, err := assets.ReadFile("assets/mind.html")
	if err != nil {
		return nil, fmt.Errorf("pulsedash: reading page: %w", err)
	}
	s := &Server{opts: opts, token: token, host: host, raw: raw, mind: mind}
	if s.page, err = renderPage(raw, opts); err != nil {
		return nil, err
	}
	return s, nil
}

// routes is the dashboard's whole surface: two pages and a read-only API.
func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/instances", s.guard(s.handleInstances))
	mux.HandleFunc("/api/events", s.guard(s.handleEvents))
	mux.HandleFunc(mindPath, s.handleMind)
	mux.HandleFunc("/api/mind/events", s.guard(s.handleMindEvents))
	return mux
}

// chrome is the default look's theme map as of now.
func (o Options) chrome() map[string]string {
	if o.ThemeFunc != nil {
		return o.ThemeFunc()
	}
	return o.Theme
}

// boot is what the page receives at load, injected into the HTML so the
// first paint already has the theme and the language.
type boot struct {
	Lang    string            `json:"lang"`
	Theme   map[string]string `json:"theme"`
	Strings map[string]string `json:"strings"`
	Self    string            `json:"self"`
	// WebTheme is the terminal theme for the page's theme switch. It also
	// travels on every instances poll, so an open page follows a change.
	WebTheme theme.WebPayload `json:"web_theme"`
	// Base prefixes the page's API paths when another server hosts it.
	Base string `json:"base,omitempty"`
}

func renderPage(raw []byte, opts Options) ([]byte, error) {
	return renderWith(raw, opts, opts.Strings, "")
}

// renderWith injects the boot data, with the given page's strings.
func renderWith(raw []byte, opts Options, pageStrings map[string]string, base string) ([]byte, error) {
	lang := opts.Lang
	if lang == "" {
		lang = "en"
	}
	// json.Marshal escapes <, > and & as < etc., so the payload cannot
	// close the script element it is injected into.
	payload, err := json.Marshal(boot{Lang: lang, Theme: opts.chrome(), Strings: pageStrings, Self: opts.Self, WebTheme: theme.ActiveWebPayload(), Base: base})
	if err != nil {
		return nil, fmt.Errorf("pulsedash: encoding boot data: %w", err)
	}
	return []byte(strings.Replace(string(raw), bootPlaceholder, string(payload), 1)), nil
}

// URL is the address to open, token included.
func (s *Server) URL() string { return s.url }

// Shutdown stops the server and releases the lease. Safe to call twice.
func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()
	pulse.ReleaseLease(s.opts.Root)
	return s.srv.Shutdown(ctx)
}

// renewLease extends recording, at most once every few seconds however fast
// the page polls.
func (s *Server) renewLease() {
	if !s.mayRenew() {
		return
	}
	s.mu.Lock()
	due := !s.closed && time.Since(s.lastRenew) > pulse.DefaultLeaseTTL/6
	if due {
		s.lastRenew = time.Now()
	}
	s.mu.Unlock()
	if !due {
		return
	}
	if s.content.Load() {
		_ = pulse.RenewLeaseWithContent(s.opts.Root, s.opts.Holder, pulse.DefaultLeaseTTL)
		return
	}
	_ = pulse.RenewLease(s.opts.Root, s.opts.Holder, pulse.DefaultLeaseTTL)
}

// secureHeaders locks the answer down. No page may frame the dashboard,
// except the pages of the server that hosts it.
func (s *Server) secureHeaders(w http.ResponseWriter) {
	frame, ancestors := "DENY", "'none'"
	if s.mount != nil {
		frame, ancestors = "SAMEORIGIN", "'self'"
	}
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", frame)
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors "+ancestors)
}

// hostOK accepts only the exact authority the server is bound to. A page on
// another origin that rebinds its DNS name to 127.0.0.1 still sends its own
// name in Host, and is refused here.
func (s *Server) hostOK(r *http.Request) bool { return r.Host == s.host }

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	s.servePage(w, r, "/", s.raw, s.opts.Strings, s.page)
}

// servePage writes one of the two pages. Rendered per request: a reload
// after a theme change must paint the new theme at once, not the one the
// server started under; fallback is what to send if that rendering fails.
func (s *Server) servePage(w http.ResponseWriter, r *http.Request, path string, raw []byte, pageStrings map[string]string, fallback []byte) {
	s.secureHeaders(w)
	if r.URL.Path != path || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	if !s.hostOK(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	opts := s.opts
	opts.Lang, pageStrings = s.localized(r, pageStrings, path == mindPath)
	page, err := renderWith(raw, opts, pageStrings, s.base())
	if err != nil {
		page = fallback
	}
	_, _ = w.Write(page)
}

// guard enforces method, Host and token on the API, and counts a valid call
// as "a browser is watching", which is what keeps the lease alive.
func (s *Server) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.secureHeaders(w)
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		got := r.Header.Get(tokenHeader)
		if !s.hostOK(r) || subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		s.renewLease()
		next(w, r)
	}
}

type instanceRow struct {
	pulse.Meta
	Alive bool `json:"alive"`
}

func (s *Server) handleInstances(w http.ResponseWriter, _ *http.Request) {
	now := time.Now()
	metas := pulse.ListInstances(s.opts.Root)
	rows := make([]instanceRow, 0, len(metas))
	for _, m := range metas {
		rows = append(rows, instanceRow{Meta: m, Alive: m.Alive(now)})
	}
	writeJSON(w, map[string]interface{}{"instances": rows, "now": now, "theme": theme.ActiveWebPayload(), "chrome": s.opts.chrome()})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	since, _ := strconv.ParseUint(q.Get("since"), 10, 64)
	// The instance value is only compared against enumerated spool
	// directories inside ReadSince; no path is ever built from it.
	events, next, err := pulse.ReadSince(s.opts.Root, q.Get("instance"), since, maxEventsPerPoll)
	if err != nil {
		http.Error(w, "unknown instance", http.StatusNotFound)
		return
	}
	// The dashboard is the metadata view: content another viewer asked for
	// is not shown here.
	writeJSON(w, map[string]interface{}{"events": pulse.MetadataOnly(events), "next": next})
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}
