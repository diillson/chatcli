/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package webui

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
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/diillson/chatcli/cli"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/llm/imagegen"
	"github.com/diillson/chatcli/llm/transcription"
	"github.com/diillson/chatcli/llm/tts"
	"github.com/diillson/chatcli/ui/theme"
)

const (
	tokenHeader       = "X-Web-Token" // #nosec G101 -- the header name that carries the token, not a credential
	readHeaderTimeout = 10 * time.Second
	// maxJSONBody bounds ordinary requests; maxMediaBody bounds audio and
	// image uploads.
	maxJSONBody  = 8 << 20
	maxMediaBody = 32 << 20
	// heartbeat keeps a quiet stream alive through proxies and lets the page
	// tell a slow model from a dead server.
	heartbeat = 15 * time.Second
	// defaultPermissionTimeout is how long a permission dialog waits for the
	// browser before the action is denied once.
	defaultPermissionTimeout = 10 * time.Minute
	bootPlaceholder          = "__CHATCLI_WEB_BOOT__"
)

// assets holds the application page. A single file, no build step, no
// external resources: the strict CSP forbids them and the UI must work
// offline next to the terminal.
//
//go:embed assets/app.html
var assets embed.FS

// Page returns the bundled application HTML.
func Page() []byte {
	raw, err := assets.ReadFile("assets/app.html")
	if err != nil {
		return nil
	}
	return raw
}

// Options configure a web server.
type Options struct {
	Backend Backend
	// Page is the application HTML; the boot placeholder in it is replaced
	// with the boot JSON. Nil serves the bundled page.
	Page []byte
	// Addr is the listen address; empty binds 127.0.0.1 on a free port.
	Addr string
	// Lang and Strings are the UI language and its translated strings.
	Lang    string
	Strings map[string]string
	// ThemeName and ThemeVars describe the process theme for the page.
	ThemeName string
	ThemeVars map[string]string
	Version   string
	// Voice, STT and Images are optional media providers; a null provider
	// disables the matching feature on the page.
	Voice  tts.Provider
	STT    transcription.Provider
	Images imagegen.Provider
	// STTChoice and VoiceChoice, when set, carry the page's engine choice
	// per direction (transcription.SelectPreferEmbedded,
	// tts.SelectPreferEmbedded): their Active providers replace STT and
	// Voice, and the page offers the one-time embedded install they
	// describe instead of downloading silently on a first click.
	STTChoice   *transcription.Selection
	VoiceChoice *tts.Selection
	// STTLanguage is the default spoken-language hint for transcription;
	// empty lets the engine detect it.
	STTLanguage string
	// PermissionTimeout bounds each permission dialog; 0 uses the default.
	PermissionTimeout time.Duration
	Logger            *zap.Logger
}

// Server is a running web UI.
type Server struct {
	opts  Options
	token string
	host  string
	url   string
	srv   *http.Server
	log   *zap.Logger
	voice *voiceState
	// themeAtStart is the process theme the Options described. Once the
	// process runs another one, the page is told about that one instead.
	themeAtStart string

	mu     sync.Mutex
	active *run
	closed bool
	// plans holds the last plan each session's runs showed, for /plan.
	plans map[string][]planEntry
}

type run struct {
	id     string
	sink   *runSink
	cancel context.CancelFunc
	done   chan struct{}
}

// Start binds the server and begins serving. Only loopback addresses are
// accepted: the token guards the API, the address guards the network.
func Start(opts Options) (*Server, error) {
	if opts.Backend == nil {
		return nil, fmt.Errorf("webui: backend is required")
	}
	if opts.Logger == nil {
		opts.Logger = zap.NewNop()
	}
	if opts.PermissionTimeout <= 0 {
		opts.PermissionTimeout = defaultPermissionTimeout
	}
	if len(opts.Page) == 0 {
		opts.Page = Page()
	}
	if opts.Strings == nil {
		opts.Strings = UIStrings()
	}
	addr := opts.Addr
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	if host, _, err := net.SplitHostPort(addr); err != nil {
		return nil, fmt.Errorf("webui: invalid address %q: %w", addr, err)
	} else if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return nil, fmt.Errorf("webui: %s", i18n.T("web.loopback_only", addr))
	}

	var tok [16]byte
	if _, err := rand.Read(tok[:]); err != nil {
		return nil, fmt.Errorf("webui: minting token: %w", err)
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("webui: listening: %w", err)
	}

	s := &Server{opts: opts, token: hex.EncodeToString(tok[:]), host: ln.Addr().String(), log: opts.Logger, voice: newVoiceState(opts), themeAtStart: theme.Active().Name}
	s.url = "http://" + s.host + "/?t=" + s.token

	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/", s.guard(s.routeAPI))
	s.mountViews(mux)
	s.srv = &http.Server{Handler: mux, ReadHeaderTimeout: readHeaderTimeout}
	go func() { _ = s.srv.Serve(ln) }()
	return s, nil
}

// URL is the address the browser opens, token included.
func (s *Server) URL() string { return s.url }

// Host is the bound host:port.
func (s *Server) Host() string { return s.host }

// Token authenticates API calls (the X-Web-Token header).
func (s *Server) Token() string { return s.token }

// Shutdown cancels a running turn and stops serving.
func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	r := s.active
	s.mu.Unlock()
	s.voice.shutdown()
	if r != nil {
		r.cancel()
	}
	return s.srv.Shutdown(ctx)
}

func secureHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; frame-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
}

func (s *Server) hostOK(r *http.Request) bool { return r.Host == s.host }

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	secureHeaders(w)
	if r.URL.Path != "/" || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	// The page is served only to whoever holds the URL the user was handed
	// (exact Host plus the token in ?t=). The token is not in the HTML: the
	// page reads it from its own address, as the pulse dashboard does, so a
	// local process that can reach the port but never saw the URL gets
	// nothing.
	got := r.URL.Query().Get(pageTokenParam)
	if !s.hostOK(r) || subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// Rendered per request: a reload after a theme change must paint the new
	// theme at once, not the one the server started under.
	_, _ = w.Write(s.renderPage())
}

// pageTokenParam is the query parameter that carries the token on the page
// URL. The API never reads it from the query: see guard.
const pageTokenParam = "t"

// guard authenticates every API call: exact Host (DNS rebinding) and the
// per-run token in a header. The token is never read from the query so it
// does not land in logs.
func (s *Server) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		secureHeaders(w)
		got := r.Header.Get(tokenHeader)
		if !s.hostOK(r) || subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

// boot is what the page receives at load.
type boot struct {
	Lang      string                       `json:"lang"`
	Strings   map[string]string            `json:"strings"`
	Catalogs  map[string]map[string]string `json:"catalogs"`
	ThemeName string                       `json:"theme"`
	ThemeVars map[string]string            `json:"theme_vars,omitempty"`
	Version   string                       `json:"version"`
	Features  features                     `json:"features"`
	// WebTheme feeds the page's theme switch; it also travels on every
	// status poll, so an open page follows a theme change in this process.
	WebTheme theme.WebPayload `json:"web_theme"`
}

// statusPayload is the status poll: the backend status plus the theme, in
// both shapes the page uses. ThemeVars is the default look's light chrome
// and is null under a dark theme, which is how the page tells them apart.
type statusPayload struct {
	Status
	WebTheme  theme.WebPayload  `json:"web_theme"`
	Theme     string            `json:"theme"`
	ThemeVars map[string]string `json:"theme_vars"`
}

// defaultLookTheme is the theme name and light chrome for the default look.
// The Options carry what the process ran at start; after a theme change
// (pushed by the terminal, or made here) they would describe a theme that
// is gone, so the live one is read instead.
func (s *Server) defaultLookTheme() (string, map[string]string) {
	if theme.Active().Name == s.themeAtStart {
		return s.opts.ThemeName, s.opts.ThemeVars
	}
	return cli.ActiveThemeName(), cli.ActiveThemeCSSVars()
}

func (s *Server) statusData() statusPayload {
	name, vars := s.defaultLookTheme()
	return statusPayload{Status: s.opts.Backend.Status(), WebTheme: theme.ActiveWebPayload(), Theme: name, ThemeVars: vars}
}

type features struct {
	Voice  bool `json:"voice"`
	STT    bool `json:"stt"`
	Images bool `json:"images"`
	LLM    bool `json:"llm"`
}

func (s *Server) features() features {
	o := s.opts
	sttOffer, ttsOffer := s.voice.offers()
	return features{
		Voice:  s.voice.ttsProvider() != nil || ttsOffer,
		STT:    s.voice.sttProvider() != nil || sttOffer,
		Images: o.Images != nil && !imagegen.IsNull(o.Images),
		LLM:    o.Backend.HasLLM(),
	}
}

func (s *Server) bootData() boot {
	lang := s.opts.Lang
	if lang == "" {
		lang = "en"
	}
	name, vars := s.defaultLookTheme()
	return boot{Lang: lang, Strings: s.opts.Strings, Catalogs: UICatalogs(), ThemeName: name, ThemeVars: vars, Version: s.opts.Version, Features: s.features(), WebTheme: theme.ActiveWebPayload()}
}

func (s *Server) renderPage() []byte {
	payload, _ := json.Marshal(s.bootData())
	if len(s.opts.Page) == 0 {
		return []byte("<!doctype html><meta charset=\"utf-8\"><title>ChatCLI</title><body style=\"font-family:system-ui;padding:2rem\"><h1>ChatCLI web</h1><p>" +
			i18n.T("web.page_missing") + "</p><script id=\"boot\" type=\"application/json\">" + string(payload) + "</script></body>")
	}
	return []byte(strings.Replace(string(s.opts.Page), bootPlaceholder, string(payload), 1))
}
