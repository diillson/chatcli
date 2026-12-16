/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 *
 * The live views inside the web UI. Each of them has a command of its own
 * (/dash, /mind, /taskgraph dash, /graph view) and a page of its own, and a
 * person who never typed the command never learns the page exists. Here the
 * same pages are served under the web UI's address, and each view says
 * whether it has something to show, what turns it on when it does not, and
 * turns it on through the code the command runs.
 */
package cli

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/diillson/chatcli/cli/plugins"
	"github.com/diillson/chatcli/cli/pulsedash"
	"github.com/diillson/chatcli/cli/taskgraph"
	"github.com/diillson/chatcli/cli/taskgraph/dash"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/pkg/pulse"
)

// The views, by the id the page and the API use.
const (
	WebViewDash         = "dash"
	WebViewMind         = "mind"
	WebViewTasks        = "tasks"
	WebViewMemory       = "memory"
	WebViewConversation = "conversation"
	WebViewOperator     = "operator"
)

// The states of a view.
const (
	// WebViewOn has a page to show now.
	WebViewOn = "on"
	// WebViewOff records nothing until it is turned on.
	WebViewOff = "off"
	// WebViewEmpty needs no switch, but nothing has fed it yet.
	WebViewEmpty = "empty"
	// WebViewUnavailable cannot work in this process.
	WebViewUnavailable = "unavailable"
	// WebViewElsewhere is served by another program; only how to reach it
	// is shown.
	WebViewElsewhere = "elsewhere"
)

// operatorConsoleCommand reaches the operator's console in a cluster; the
// names are the ones the chart gives a release called chatcli-operator.
const operatorConsoleCommand = "kubectl -n chatcli-system port-forward svc/chatcli-operator 8090:8090"

// webViewGraphPath is the page that draws both graphs, by ?source=.
const webViewGraphPath = "/graph/"

// WebViewRPC is one view as the web UI lists it.
type WebViewRPC struct {
	ID    string `json:"id"`
	State string `json:"state"`
	// Path is the page, relative to where the views are mounted.
	Path string `json:"path,omitempty"`
	// Command is what a person types to turn the view on or feed it.
	Command string `json:"command,omitempty"`
	// Switch reports whether the page can turn the view on from here, or
	// off when it is on. What another process turned on is not ours to stop.
	Switch bool `json:"switch"`
}

// WebViewMount is where the web UI serves the views and how it is guarded.
type WebViewMount struct {
	// Base is the mount path without a trailing slash; the web UI strips it.
	Base  string
	Host  string
	Token string
	// History returns a live session's messages, for the conversation graph.
	History func(session string) []models.Message
}

// errWebView answers a switch the view does not have.
var errWebView = errors.New("web view: no such switch")

// WebViewsRPC lists the views and their state right now. The open page asks
// for it while it lives, which is what keeps a recording it turned on going
// while the person is in another view.
func (cli *ChatCLI) WebViewsRPC() []WebViewRPC {
	cli.dash.mu.Lock()
	srv := cli.dash.srv
	cli.dash.mu.Unlock()
	if srv != nil {
		srv.KeepAlive()
	}
	live, mine := cli.pulseViewState()
	// Off can always be turned on; on can be turned off only by its owner.
	canSwitch := live == WebViewOff || mine
	return []WebViewRPC{
		{ID: WebViewDash, State: live, Path: "/pulse/", Command: "/dash", Switch: canSwitch},
		{ID: WebViewMind, State: live, Path: "/pulse/mind", Command: "/mind", Switch: canSwitch},
		{ID: WebViewTasks, State: cli.taskViewState(), Path: "/tasks/", Command: "/taskgraph run plan.json"},
		{ID: WebViewMemory, State: WebViewOn, Path: webViewGraphPath + "?source=" + WebViewMemory, Command: "/graph view"},
		{ID: WebViewConversation, State: WebViewOn, Path: webViewGraphPath + "?source=" + WebViewConversation},
		{ID: WebViewOperator, State: WebViewElsewhere, Command: operatorConsoleCommand},
	}
}

// ownsPulseView reports whether this process turned the recording on.
func (cli *ChatCLI) ownsPulseView() bool {
	cli.dash.mu.Lock()
	defer cli.dash.mu.Unlock()
	return cli.dash.srv != nil
}

// pulseViewState is the state both telemetry views share: on while this
// process or any other keeps the recording on.
func (cli *ChatCLI) pulseViewState() (state string, mine bool) {
	if cli.pulse == nil {
		return WebViewUnavailable, false
	}
	mine = cli.ownsPulseView()
	if mine || pulseForced() || pulse.LeaseActive(cli.pulse.Root(), time.Now()) {
		return WebViewOn, mine
	}
	return WebViewOff, false
}

// taskViewState is on once any task graph ran on this machine: finished
// runs are drawn from disk as well as live ones.
func (cli *ChatCLI) taskViewState() string {
	if cli.taskGraphAdapter == nil {
		return WebViewUnavailable
	}
	base, err := cli.taskGraphAdapter.baseDir()
	if err != nil {
		return WebViewUnavailable
	}
	if runs, err := taskgraph.ListRuns(base); err != nil || len(runs) == 0 {
		return WebViewEmpty
	}
	return WebViewOn
}

// SwitchWebViewRPC turns a view on or off with the code its command runs:
// /dash and /mind share one recording, so either switches both.
func (cli *ChatCLI) SwitchWebViewRPC(ctx context.Context, id string, on bool) error {
	if id != WebViewDash && id != WebViewMind {
		return errWebView
	}
	if !on {
		// Stopping must complete even when the browser went away.
		if cli.shutdownDash(context.WithoutCancel(ctx)) {
			cli.pulse.Wake()
		}
		return nil
	}
	if _, err := cli.dashEnsureServer(); err != nil {
		if errors.Is(err, errDashUnavailable) {
			return errors.New(i18n.T("dash.unavailable"))
		}
		return errors.New(i18n.T("dash.start_failed", err))
	}
	return nil
}

// WebViewHandler serves the pages of the views. A view this process cannot
// serve is left out and answers not found.
func (cli *ChatCLI) WebViewHandler(m WebViewMount) http.Handler {
	mux := http.NewServeMux()
	if cli.pulse != nil {
		opts := dashOptions(cli.pulse.Root(), "chatcli-web-"+strconv.Itoa(os.Getpid()))
		h, err := pulsedash.Handler(opts, pulsedash.Mount{
			Base: m.Base + "/pulse", Host: m.Host, Token: m.Token,
			// The page watches what another process turned on without
			// keeping it on: there, off must mean off.
			Renew:    cli.ownsPulseView,
			Localize: dashStringsIn,
		})
		cli.mountWebView(mux, "/pulse", h, err)
	}
	if cli.taskGraphAdapter != nil {
		base, err := cli.taskGraphAdapter.baseDir()
		var h http.Handler
		if err == nil {
			h, err = dash.Handler(base, dash.Mount{Base: m.Base + "/tasks", Host: m.Host, Token: m.Token})
		}
		cli.mountWebView(mux, "/tasks", h, err)
	}
	mux.HandleFunc(webViewGraphPath, func(w http.ResponseWriter, r *http.Request) { cli.serveGraphView(w, r, m) })
	return mux
}

func (cli *ChatCLI) mountWebView(mux *http.ServeMux, path string, h http.Handler, err error) {
	if err != nil {
		if cli.logger != nil {
			cli.logger.Warn("web view unavailable", zap.String("view", path), zap.Error(err))
		}
		return
	}
	mux.Handle(path+"/", http.StripPrefix(path, h))
}

// dashStringsIn is the strings of the dashboard and decisions pages in one
// language.
func dashStringsIn(lang string) (dashPage, mindPage map[string]string) {
	return i18n.WithPrefixIn(lang, "dash.ui."), i18n.WithPrefixIn(lang, "mind.ui.")
}

// serveGraphView draws the memory graph or the graph of the conversation in
// the browser. The page carries the data itself, so unlike the dashboards
// the page request, not only an API behind it, must present the token.
func (cli *ChatCLI) serveGraphView(w http.ResponseWriter, r *http.Request, m WebViewMount) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'self'")
	if r.URL.Path != webViewGraphPath || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query()
	if r.Host != m.Host || m.Token == "" || subtle.ConstantTimeCompare([]byte(q.Get("t")), []byte(m.Token)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	lang := i18n.Shipped(q.Get("lang"))
	source := &graphViewPluginAdapter{cli: cli}
	var data plugins.GraphData
	switch q.Get("source") {
	case WebViewMemory:
		var err error
		if data, err = source.KnowledgeGraph(); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	case WebViewConversation:
		session := q.Get("session")
		var history []models.Message
		if m.History != nil {
			history = m.History(session)
		}
		// A context attached with /context before the first turn sits under
		// the process's own session name.
		data = source.sessionGraph(session, history, session, "default")
	default:
		http.NotFound(w, r)
		return
	}
	view := strings.ToLower(q.Get("source"))
	data.Title = webViewText(lang, "web.ui.views."+view)
	page, err := plugins.RenderGraphPage(data, lang, webViewText(lang, "web.ui.views."+view+".empty"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	h.Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(page)
}

// webViewText is a string in the page's language, or the process's.
func webViewText(lang, key string) string {
	if lang != "" {
		if text, ok := i18n.LookupIn(lang, key); ok {
			return text
		}
	}
	return i18n.T(key)
}
