/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package webui

import (
	"context"
	"net/http"

	"github.com/diillson/chatcli/cli"
	"github.com/diillson/chatcli/i18n"
)

// Views is the optional seam of the live views: the dashboards and graphs
// that have pages of their own, listed and framed inside the web UI. A
// backend without it has no such view, and the page hides the button.
type Views interface {
	// Views lists the views and whether each has something to show.
	Views() []cli.WebViewRPC
	// SwitchView turns one on or off, as its command does.
	SwitchView(ctx context.Context, id string, on bool) error
	// ViewHandler serves the pages under base, which the server strips.
	// The handler checks host and token itself, on every request.
	ViewHandler(base, host, token string) http.Handler
}

const (
	viewsResource = "views"
	// viewBase is where the framed pages live. It is apart from /api/: a
	// frame navigates to it, so it cannot send the API's header.
	viewBase = "/view"
)

func (s *Server) views() (Views, bool) {
	v, ok := s.opts.Backend.(Views)
	return v, ok
}

// mountViews adds the framed pages to the server's routes.
func (s *Server) mountViews(mux *http.ServeMux) {
	v, ok := s.views()
	if !ok {
		return
	}
	if h := v.ViewHandler(viewBase, s.host, s.token); h != nil {
		mux.Handle(viewBase+"/", http.StripPrefix(viewBase, h))
	}
}

func (s *Server) handleViews(w http.ResponseWriter) {
	v, ok := s.views()
	if !ok {
		writeErr(w, http.StatusNotFound, "no_views", i18n.T("web.views.unavailable"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"views": v.Views()})
}

// handleViewSwitch turns one view on or off and answers with the new list.
func (s *Server) handleViewSwitch(w http.ResponseWriter, r *http.Request, id string) {
	v, ok := s.views()
	if !ok {
		writeErr(w, http.StatusNotFound, "no_views", i18n.T("web.views.unavailable"))
		return
	}
	var req struct {
		On *bool `json:"on"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.On == nil {
		writeErr(w, http.StatusBadRequest, "bad_request", i18n.T("web.controls.on_required"))
		return
	}
	known := false
	for _, view := range v.Views() {
		known = known || (view.ID == id && view.Switch)
	}
	if !known {
		writeErr(w, http.StatusConflict, "view", i18n.T("web.views.no_switch"))
		return
	}
	if err := v.SwitchView(r.Context(), id, *req.On); err != nil {
		writeErr(w, http.StatusConflict, "view", err.Error())
		return
	}
	s.handleViews(w)
}
