/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * Package dash serves the live task-graph dashboard: a single-file canvas
 * UI (embedded, zero CDN) over three read-only endpoints that read the
 * persisted run state from disk on every request. The engine keeps writing
 * state.json/events.ndjson; this server only ever reads — killing the
 * dashboard never affects a run, and finished runs render just as well.
 *
 * Bound to 127.0.0.1 on an ephemeral port (no configuration, no new envs);
 * the caller receives the URL to print/open.
 *
 * Local is not open: the run state carries task prompts and agent output.
 * Every request must carry the exact Host the server is bound to (closing
 * DNS rebinding from a web page) and the random token minted at start: in
 * ?t= for the page, which the user receives in the URL, and in the
 * X-Dash-Token header for the API, so the API never reads it from a query.
 * Responses carry the same security headers and CSP as the other local
 * dashboards.
 */
package dash

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/diillson/chatcli/cli/taskgraph"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/ui/theme"
)

//go:embed assets/dash.html
var dashHTML []byte

// readHeaderTimeout bounds header reads on the local listener.
const readHeaderTimeout = 10 * time.Second

// bootPlaceholder is where the page receives its boot JSON.
const bootPlaceholder = "__TASKGRAPH_BOOT__"

// boot is what the page receives at load. After that the active theme's
// name travels as a header on every API answer (see guard), so an open page
// follows a terminal theme change.
type boot struct {
	WebTheme theme.WebPayload  `json:"web_theme"`
	Lang     string            `json:"lang"`
	Strings  map[string]string `json:"strings"`
	// Base prefixes the page's API paths when another server hosts it.
	Base string `json:"base,omitempty"`
}

// stringsPrefix is where the page's strings live in the catalogs.
const stringsPrefix = "taskgraph.ui."

// bootFor is the boot data of one page request. lang is the language a
// hosting page asked for; empty is the process language.
func bootFor(lang, base string) boot {
	b := boot{WebTheme: theme.ActiveWebPayload(), Lang: lang, Base: base}
	if lang == "" {
		b.Lang, b.Strings = i18n.ActiveTag().String(), i18n.WithPrefix(stringsPrefix)
		return b
	}
	b.Strings = i18n.WithPrefixIn(lang, stringsPrefix)
	return b
}

// renderPage injects the boot JSON. json.Marshal escapes <, > and &, so the
// payload cannot close the script element it lands in.
func renderPage(raw []byte, data boot) []byte {
	payload, err := json.Marshal(data)
	if err != nil {
		payload = []byte("{}")
	}
	return bytes.Replace(raw, []byte(bootPlaceholder), payload, 1)
}

// themeHeader names the terminal's active theme on every authenticated API
// answer. A header and not a body field because it must also ride the
// answers that carry no body the page reads: the 404 while no run exists and
// a failing state read. Those are exactly the moments the page would
// otherwise stop following the terminal.
const themeHeader = "X-Dash-Theme"

const (
	tokenHeader = "X-Dash-Token" // #nosec G101 -- the NAME of the request header, not a credential; the token is random per server
	tokenParam  = "t"
)

// Server is one running dashboard over a taskgraph base directory.
type Server struct {
	baseDir string
	srv     *http.Server
	url     string
	host    string
	token   string
	// mount is set when another local server hosts the page (see Handler).
	mount *Mount

	mu     sync.Mutex
	closed bool
}

// Start binds 127.0.0.1:0 and serves the dashboard for baseDir. The caller
// owns Shutdown.
func Start(baseDir string) (*Server, error) {
	var tok [16]byte
	if _, err := rand.Read(tok[:]); err != nil {
		return nil, fmt.Errorf("dashboard token: %w", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("dashboard listen: %w", err)
	}
	s := &Server{baseDir: baseDir, host: ln.Addr().String(), token: hex.EncodeToString(tok[:])}
	s.srv = &http.Server{Handler: s.routes(), ReadHeaderTimeout: readHeaderTimeout}
	s.url = "http://" + s.host + "/?" + tokenParam + "=" + s.token
	go func() { _ = s.srv.Serve(ln) }()
	return s, nil
}

// routes is the dashboard's whole surface: the page and a read-only API.
func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/runs", s.guard(s.handleRuns))
	mux.HandleFunc("/api/state", s.guard(s.handleState))
	mux.HandleFunc("/api/events", s.guard(s.handleEvents))
	return mux
}

// URL returns the dashboard's address, token included. Callers add more
// query parameters with net/url, never by string concatenation.
func (s *Server) URL() string { return s.url }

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

// hostOK accepts only the exact authority the server is bound to.
func (s *Server) hostOK(r *http.Request) bool { return r.Host == s.host }

func (s *Server) tokenOK(got string) bool {
	return subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) == 1
}

// guard enforces method, Host and the header token on the API.
func (s *Server) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.secureHeaders(w)
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !s.hostOK(r) || !s.tokenOK(r.Header.Get(tokenHeader)) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set(themeHeader, theme.Active().Name)
		next(w, r)
	}
}

// Shutdown stops the server. Idempotent.
func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()
	return s.srv.Shutdown(ctx)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	s.secureHeaders(w)
	if r.URL.Path != "/" || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	if !s.hostOK(r) || !s.tokenOK(r.URL.Query().Get(tokenParam)) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(s.page(r))
}

// page renders the document; a hosting page also says in which language.
func (s *Server) page(r *http.Request) []byte {
	if s.mount == nil {
		return renderPage(dashHTML, bootFor("", ""))
	}
	return renderPage(dashHTML, bootFor(i18n.Shipped(r.URL.Query().Get("lang")), s.mount.Base))
}

// handleRuns lists persisted runs, newest first.
func (s *Server) handleRuns(w http.ResponseWriter, _ *http.Request) {
	rows, err := taskgraph.ListRuns(s.baseDir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	type runRow struct {
		RunID  string `json:"run_id"`
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	out := make([]runRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, runRow{RunID: r.RunID, Name: r.Name, Status: string(r.Status)})
	}
	writeJSON(w, out)
}

// resolveRun maps the run parameter to a store (default: latest run). The
// requested id is only ever COMPARED against ids enumerated from disk —
// no path is built from request input, so a hostile "run" value can at
// most fail to match.
func (s *Server) resolveRun(r *http.Request) (*taskgraph.RunStore, error) {
	want := r.URL.Query().Get("run")
	rows, err := taskgraph.ListRuns(s.baseDir)
	if err != nil || len(rows) == 0 {
		return nil, fmt.Errorf("no task graph runs")
	}
	for _, row := range rows {
		if want == "" || row.RunID == want {
			return taskgraph.OpenRun(s.baseDir, row.RunID)
		}
	}
	return nil, fmt.Errorf("no task graph run %q", want)
}

// handleState returns the run's persisted graph verbatim.
func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	store, err := s.resolveRun(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	g, err := store.LoadState()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, g)
}

// handleEvents returns event lines after the "since" line index, plus the
// next index — the incremental feed the page polls.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	store, err := s.resolveRun(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	since, _ := strconv.Atoi(r.URL.Query().Get("since"))
	if since < 0 {
		since = 0
	}
	data, err := os.ReadFile(store.EventsPath()) // path derives from disk-enumerated run ids, never from the request
	if err != nil && !os.IsNotExist(err) {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	events := make([]json.RawMessage, 0)
	next := since
	for i, line := range lines {
		if i < since || len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		if json.Valid(line) {
			events = append(events, json.RawMessage(line))
		}
		next = i + 1
	}
	writeJSON(w, map[string]interface{}{"events": events, "next": next})
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
