/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package webui

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/diillson/chatcli/pkg/pulse"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/diillson/chatcli/cli"
	"github.com/diillson/chatcli/cli/agent/proc"
	"github.com/diillson/chatcli/cli/agentevents"
	"github.com/diillson/chatcli/config"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/llm/imagegen"
	"github.com/diillson/chatcli/llm/transcription"
	"github.com/diillson/chatcli/llm/tts"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/ui/theme"
)

// apiError is the JSON body of every failed API call.
type apiError struct {
	Error string `json:"error"`
	Code  string `json:"code,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, apiError{Error: msg, Code: code})
}

func readJSON(w http.ResponseWriter, r *http.Request, v interface{}) bool {
	return readJSONLimit(w, r, v, maxJSONBody)
}

// readJSONLimit decodes a JSON body of at most limit bytes. A body over
// the limit is answered with 413 and the limit, not with a decoder error.
func readJSONLimit(w http.ResponseWriter, r *http.Request, v interface{}, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeErr(w, http.StatusRequestEntityTooLarge, "too_large", i18n.T("web.body_too_large", limit>>20))
			return false
		}
		writeErr(w, http.StatusBadRequest, "bad_json", i18n.T("web.bad_request", err))
		return false
	}
	return true
}

// apiRoute is one entry of the route table: method, resource and how many
// trailing path segments it takes (-1 = any).
type apiRoute struct {
	method   string
	resource string
	segments int
	handle   func(s *Server, w http.ResponseWriter, r *http.Request, rest []string)
}

// traced reports whether a route shows on the live dashboard. The poll of
// the views does not: the page asks for it while it frames that dashboard,
// which would fill with itself being watched.
func (rt apiRoute) traced() bool {
	return rt.method != http.MethodGet || rt.resource != viewsResource
}

// routes is the API surface. GET reads, POST acts; nothing on this surface
// deletes a file the engine did not already delete through its own
// commands.
var routes = []apiRoute{
	{http.MethodGet, "boot", 0, func(s *Server, w http.ResponseWriter, r *http.Request, _ []string) { s.handleBoot(w, r) }},
	{http.MethodGet, "status", 0, func(s *Server, w http.ResponseWriter, _ *http.Request, _ []string) {
		writeJSON(w, http.StatusOK, s.statusData())
	}},
	{http.MethodGet, "providers", 0, func(s *Server, w http.ResponseWriter, _ *http.Request, _ []string) { s.handleProviders(w) }},
	{http.MethodPost, "defaults", 0, func(s *Server, w http.ResponseWriter, r *http.Request, _ []string) { s.handleDefaults(w, r) }},
	{http.MethodPost, cli.WebThemeResource, 0, func(s *Server, w http.ResponseWriter, r *http.Request, _ []string) { s.handleTheme(w, r) }},
	{http.MethodPost, "turn", 0, func(s *Server, w http.ResponseWriter, r *http.Request, _ []string) { s.handleTurn(w, r) }},
	{http.MethodPost, "runs", 2, func(s *Server, w http.ResponseWriter, r *http.Request, rest []string) {
		s.handleRunAction(w, r, rest[0], rest[1])
	}},
	{http.MethodGet, "sessions", 0, func(s *Server, w http.ResponseWriter, _ *http.Request, _ []string) {
		writeJSON(w, http.StatusOK, map[string]interface{}{"sessions": s.opts.Backend.SessionCatalog()})
	}},
	{http.MethodGet, "sessions", 2, func(s *Server, w http.ResponseWriter, r *http.Request, rest []string) {
		if rest[1] != "messages" {
			writeErr(w, http.StatusNotFound, "not_found", i18n.T("web.unknown_endpoint", r.URL.Path))
			return
		}
		s.handleSessionMessages(w, r, rest[0])
	}},
	{http.MethodPost, "session", 0, func(s *Server, w http.ResponseWriter, r *http.Request, _ []string) { s.handleSessionAction(w, r) }},
	{http.MethodGet, "history", 0, func(s *Server, w http.ResponseWriter, r *http.Request, _ []string) { s.handleHistory(w, r) }},
	{http.MethodGet, "mind", 0, func(s *Server, w http.ResponseWriter, r *http.Request, _ []string) { s.handleMind(w, r) }},
	{http.MethodGet, "tools", 0, func(s *Server, w http.ResponseWriter, _ *http.Request, _ []string) {
		writeJSON(w, http.StatusOK, map[string]interface{}{"tools": s.opts.Backend.Tools()})
	}},
	{http.MethodPost, "tools", 1, func(s *Server, w http.ResponseWriter, r *http.Request, rest []string) { s.handleTool(w, r, rest[0]) }},
	{http.MethodGet, "skills", 0, func(s *Server, w http.ResponseWriter, _ *http.Request, _ []string) {
		writeJSON(w, http.StatusOK, s.skillsPayload())
	}},
	{http.MethodGet, "skills", 1, func(s *Server, w http.ResponseWriter, _ *http.Request, rest []string) { s.handleSkill(w, rest[0]) }},
	{http.MethodPost, "skills", 1, func(s *Server, w http.ResponseWriter, r *http.Request, rest []string) {
		s.handleSkillSwitch(w, r, rest[0])
	}},
	{http.MethodPost, "mcp", 1, func(s *Server, w http.ResponseWriter, r *http.Request, rest []string) {
		s.handleMCPSwitch(w, r, rest[0])
	}},
	{http.MethodGet, "complete", 0, func(s *Server, w http.ResponseWriter, r *http.Request, _ []string) { s.handleComplete(w, r) }},
	{http.MethodGet, "commands", 0, func(s *Server, w http.ResponseWriter, _ *http.Request, _ []string) {
		writeJSON(w, http.StatusOK, map[string]interface{}{"commands": s.opts.Backend.Commands()})
	}},
	{http.MethodPost, "command", 0, func(s *Server, w http.ResponseWriter, r *http.Request, _ []string) { s.handleCommand(w, r) }},
	{http.MethodGet, "resources", 0, func(s *Server, w http.ResponseWriter, _ *http.Request, _ []string) {
		writeJSON(w, http.StatusOK, map[string]interface{}{"resources": s.opts.Backend.Resources()})
	}},
	{http.MethodGet, "resource", 0, func(s *Server, w http.ResponseWriter, r *http.Request, _ []string) { s.handleResource(w, r) }},
	{http.MethodPost, "tts", 0, func(s *Server, w http.ResponseWriter, r *http.Request, _ []string) { s.handleTTS(w, r) }},
	{http.MethodPost, "stt", 0, func(s *Server, w http.ResponseWriter, r *http.Request, _ []string) { s.handleSTT(w, r) }},
	// The team room: the snapshot of the squad, a message from the user to
	// an agent, and the cancel of a run.
	{http.MethodGet, teamResource, 0, func(s *Server, w http.ResponseWriter, _ *http.Request, _ []string) { s.handleTeam(w) }},
	{http.MethodPost, teamResource, 1, func(s *Server, w http.ResponseWriter, r *http.Request, rest []string) {
		s.handleTeamPost(w, r, rest[0])
	}},
	// Changing the squad: one agent definition or one board card.
	{http.MethodGet, teamResource, 2, func(s *Server, w http.ResponseWriter, r *http.Request, rest []string) {
		s.handleTeamItem(w, r, rest[0], rest[1])
	}},
	{http.MethodPost, teamResource, 2, func(s *Server, w http.ResponseWriter, r *http.Request, rest []string) {
		s.handleTeamItem(w, r, rest[0], rest[1])
	}},
	{http.MethodDelete, teamResource, 2, func(s *Server, w http.ResponseWriter, r *http.Request, rest []string) {
		s.handleTeamItem(w, r, rest[0], rest[1])
	}},
	{http.MethodPost, teamResource, 3, func(s *Server, w http.ResponseWriter, r *http.Request, rest []string) {
		if rest[0] != "runs" || rest[2] != "cancel" {
			writeErr(w, http.StatusNotFound, "not_found", i18n.T("web.unknown_endpoint", r.URL.Path))
			return
		}
		s.handleTeamCancel(w, rest[1])
	}},
	// The bots page: the list, and one operation of the @bot tool.
	{http.MethodGet, botsResource, 0, func(s *Server, w http.ResponseWriter, r *http.Request, _ []string) { s.handleBots(w, r, "list") }},
	{http.MethodPost, botsResource, 1, func(s *Server, w http.ResponseWriter, r *http.Request, rest []string) {
		s.handleBots(w, r, rest[0])
	}},
	// The live views: the list with their state, and the switch of one.
	{http.MethodGet, viewsResource, 0, func(s *Server, w http.ResponseWriter, _ *http.Request, _ []string) { s.handleViews(w) }},
	{http.MethodPost, viewsResource, 1, func(s *Server, w http.ResponseWriter, r *http.Request, rest []string) {
		s.handleViewSwitch(w, r, rest[0])
	}},
	{http.MethodPost, "image", 0, func(s *Server, w http.ResponseWriter, r *http.Request, _ []string) { s.handleImage(w, r) }},
}

// routeAPI dispatches /api/<resource>[/...] through the route table.
func (s *Server) routeAPI(w http.ResponseWriter, r *http.Request) {
	segs := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/"), "/"), "/")
	rest := segs[1:]
	for _, rt := range routes {
		if rt.method == r.Method && rt.resource == segs[0] && rt.segments == len(rest) {
			if !pulse.Enabled() || !rt.traced() {
				rt.handle(s, w, r, rest)
				return
			}
			ctx, span := pulseBeginRoute(r.Context(), rt.method, pulseRouteName(rt.method, rt.resource, rt.segments))
			if span == nil {
				rt.handle(s, w, r, rest)
				return
			}
			sw := &pulseStatusWriter{ResponseWriter: w}
			rt.handle(s, sw, r.WithContext(ctx), rest)
			pulseEndRoute(span, sw.status())
			return
		}
	}
	// An unknown path is one node whatever it was: neither the path nor the
	// method (both come off the wire) is reported.
	_, span := pulseBeginRoute(r.Context(), "", "web:unmatched")
	writeErr(w, http.StatusNotFound, "not_found", i18n.T("web.unknown_endpoint", r.URL.Path))
	pulseEndRoute(span, http.StatusNotFound)
}

func (s *Server) handleBoot(w http.ResponseWriter, r *http.Request) {
	b := s.opts.Backend
	providers := json.RawMessage("null")
	if raw, err := b.ProvidersJSON(); err == nil {
		providers = json.RawMessage(raw)
	}
	_, hasViews := s.views()
	out := map[string]interface{}{
		"boot":      s.bootData(),
		"status":    b.Status(),
		"providers": providers,
		"tools":     b.Tools(),
		"commands":  b.Commands(),
		"resources": b.Resources(),
		"sessions":  b.SessionCatalog(),
		"bound":     s.boundOf(r.URL.Query().Get("session")),
		"history":   s.historyItems(r.Context(), r.URL.Query().Get("session")),
		"team":      s.hasTeamRoom(),
		"bots":      s.hasBotDesk(),
		"views":     hasViews,
		// Whether the room may change the squad, and the tools a form offers.
		"team_manage": s.hasTeamManager(),
		"agent_tools": cli.TeamAgentTools,
	}
	// skills, plus pinned, manual_only and controls when the backend has
	// the switches.
	for k, v := range s.skillsPayload() {
		out[k] = v
	}
	writeJSON(w, http.StatusOK, out)
}

// boundOf names the saved session the live session is bound to, or "" when
// the backend does not bind or the session is loose.
func (s *Server) boundOf(session string) string {
	if binder, ok := s.opts.Backend.(SessionBinder); ok {
		return binder.BoundSession(s.sessionOf(session))
	}
	return ""
}

func (s *Server) handleProviders(w http.ResponseWriter) {
	raw, err := s.opts.Backend.ProvidersJSON()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "providers", err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = io.WriteString(w, raw)
}

func (s *Server) handleDefaults(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Provider string `json:"provider"`
		Model    string `json:"model"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	s.opts.Backend.SetDefaults(strings.TrimSpace(req.Provider), strings.TrimSpace(req.Model))
	p, m := s.opts.Backend.Defaults()
	writeJSON(w, http.StatusOK, map[string]string{"provider": p, "model": m})
}

// handleTheme takes the theme the terminal switched to. This process is a
// child of the terminal and inherited its theme only at spawn; the terminal
// posts every later change here, and the next status poll carries it to the
// page. An unknown name changes nothing.
//
// The name also goes into the environment variable the theme is initialized
// from, as /config ui theme does in the terminal: a /reload run from the
// page re-reads the theme from there, and without this it would bring back
// the theme this process was spawned under.
func (s *Server) handleTheme(w http.ResponseWriter, r *http.Request) {
	var req cli.WebThemeRequest
	if !readJSON(w, r, &req) {
		return
	}
	if err := theme.SetActive(req.Theme); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_theme", err.Error())
		return
	}
	if err := os.Setenv(config.ThemeEnv, theme.Active().Name); err != nil {
		s.log.Warn("web: the pushed theme will not survive a reload", zap.Error(err))
	}
	writeJSON(w, http.StatusOK, map[string]string{"theme": theme.Active().Name})
}

// turnRequest is what the page sends to start a turn.
type turnRequest struct {
	Session  string `json:"session"`
	Mode     string `json:"mode"` // chat | coder | agent
	Text     string `json:"text"`
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Images   []struct {
		Name      string `json:"name"`
		MediaType string `json:"media_type"`
		Data      string `json:"data"` // base64
	} `json:"images"`
}

func (s *Server) sessionOf(v string) string {
	if v = strings.TrimSpace(v); v != "" {
		return v
	}
	return "web"
}

func newRunID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// handleTurn runs one turn and streams it as server-sent events. One turn
// at a time: the engine serializes runs, so a second request is refused
// with 409 instead of queueing silently behind the first.
func (s *Server) handleTurn(w http.ResponseWriter, r *http.Request) {
	var req turnRequest
	// A turn carries its image attachments inline: the media limit, since
	// a single screenshot routinely passes the ordinary one once encoded.
	if !readJSONLimit(w, r, &req, maxMediaBody) {
		return
	}
	if strings.TrimSpace(req.Text) == "" {
		if len(req.Images) == 0 {
			writeErr(w, http.StatusBadRequest, "empty", i18n.T("web.empty_turn"))
			return
		}
		// An image sent without a caption is a request to look at it,
		// as it is from the messaging channels.
		req.Text = i18n.T("web.image.default_prompt")
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "no_stream", "streaming unsupported")
		return
	}
	opts, err := turnOptionsFrom(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_image", err.Error())
		return
	}

	// The run outlives the request only long enough to be cancelled and
	// drained: it inherits the request's values, not its cancellation, so
	// a page that disconnects is handled below rather than by a stray cancel.
	runCtx, cancel := context.WithCancel(context.WithoutCancel(r.Context()))
	rn := &run{id: newRunID(), cancel: cancel, done: make(chan struct{})}
	rn.sink = newRunSink(runCtx, rn.id, s.opts.PermissionTimeout)
	s.mu.Lock()
	if s.closed || s.active != nil {
		s.mu.Unlock()
		cancel()
		writeErr(w, http.StatusConflict, "busy", i18n.T("web.busy"))
		return
	}
	s.active = rn
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if s.active == rn {
			s.active = nil
		}
		s.mu.Unlock()
		cancel()
	}()

	session := s.sessionOf(req.Session)
	rn.sink.onPlan = func(p []planEntry) { s.rememberPlan(session, p) }
	go s.execute(runCtx, rn, session, req.Mode, req.Text, opts)

	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	s.writeEvent(w, flusher, event{Type: "run", Run: rn.id})

	tick := time.NewTicker(heartbeat)
	defer tick.Stop()
	for {
		select {
		case ev, ok := <-rn.sink.events:
			if !ok {
				return
			}
			s.writeEvent(w, flusher, ev)
		case <-tick.C:
			_, _ = io.WriteString(w, ": ping\n\n")
			flusher.Flush()
		case <-r.Context().Done():
			// The page went away: the run is cancelled, not left running
			// blind with nobody to answer its permission dialogs.
			cancel()
			<-rn.done
			return
		}
	}
}

func (s *Server) writeEvent(w http.ResponseWriter, f http.Flusher, ev event) {
	data, err := json.Marshal(ev)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
	f.Flush()
}

// execute drives the backend for one run and closes the sink with a final
// done or error event.
func (s *Server) execute(ctx context.Context, rn *run, session, mode, text string, o TurnOptions) {
	defer close(rn.done)
	defer rn.sink.close()
	if s.routeInline(ctx, rn, session, &mode, &text, len(o.Images) > 0 || len(o.Documents) > 0) {
		return
	}
	reply, err := s.dispatchTurn(ctx, rn, session, mode, text, o)
	s.finishTurn(ctx, rn, mode, reply, err)
}

func turnOptionsFrom(req turnRequest) (TurnOptions, error) {
	o := TurnOptions{Provider: strings.TrimSpace(req.Provider), Model: strings.TrimSpace(req.Model)}
	for _, img := range req.Images {
		data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(img.Data))
		if err != nil {
			return o, fmt.Errorf("%s", i18n.T("web.bad_image", img.Name))
		}
		mime := img.MediaType
		if strings.EqualFold(mime, models.PDFMediaType) || models.IsPDF(data) {
			// The page sends PDFs through the same attachment list.
			if !models.IsPDF(data) {
				return o, fmt.Errorf("%s", i18n.T("web.bad_document", img.Name))
			}
			o.Documents = append(o.Documents, DocumentInput{Name: img.Name, Data: data})
			continue
		}
		if _, ok := models.NormalizeImageMediaType(mime); !ok {
			if sniffed, ok2 := models.DetectImageMediaType(data); ok2 {
				mime = sniffed
			} else {
				return o, fmt.Errorf("%s", i18n.T("web.bad_image", img.Name))
			}
		}
		o.Images = append(o.Images, ImageInput{Name: img.Name, MediaType: mime, Data: data})
	}
	return o, nil
}

// handleRunAction answers a permission dialog or cancels the run.
func (s *Server) handleRunAction(w http.ResponseWriter, r *http.Request, runID, action string) {
	s.mu.Lock()
	rn := s.active
	s.mu.Unlock()
	if rn == nil || rn.id != runID {
		writeErr(w, http.StatusNotFound, "no_run", i18n.T("web.no_such_run"))
		return
	}
	switch action {
	case "cancel":
		rn.cancel()
		writeJSON(w, http.StatusOK, map[string]bool{"cancelled": true})
	case "permission":
		var req struct {
			ID       string `json:"id"`
			Decision string `json:"decision"`
		}
		if !readJSON(w, r, &req) {
			return
		}
		d := agentevents.PermissionDecision(req.Decision)
		switch d {
		case agentevents.PermissionAllowOnce, agentevents.PermissionAllowAlways, agentevents.PermissionDenyOnce, agentevents.PermissionDenyAlways:
		default:
			writeErr(w, http.StatusBadRequest, "bad_decision", i18n.T("web.bad_decision", req.Decision))
			return
		}
		if !rn.sink.resolve(req.ID, d) {
			writeErr(w, http.StatusNotFound, "no_dialog", i18n.T("web.no_such_dialog"))
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"decision": req.Decision})
	default:
		writeErr(w, http.StatusNotFound, "not_found", i18n.T("web.unknown_endpoint", r.URL.Path))
	}
}

func (s *Server) historyItems(ctx context.Context, session string) []map[string]string {
	items, err := s.opts.Backend.RestoreSession(ctx, s.sessionOf(session))
	if err != nil {
		return []map[string]string{}
	}
	out := make([]map[string]string, 0, len(items))
	for _, it := range items {
		out = append(out, map[string]string{"role": it.Role, "content": it.Content})
	}
	return out
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{"history": s.historyItems(r.Context(), r.URL.Query().Get("session"))})
}

func (s *Server) handleSessionMessages(w http.ResponseWriter, r *http.Request, name string) {
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	msgs, total, err := s.opts.Backend.SessionMessages(name, offset, limit)
	if err != nil {
		writeErr(w, http.StatusNotFound, "session", err.Error())
		return
	}
	type msgOut struct {
		Role    string `json:"role"`
		Content string `json:"content"`
		Images  int    `json:"images,omitempty"`
		Tools   int    `json:"tool_calls,omitempty"`
	}
	out := make([]msgOut, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, msgOut{Role: m.Role, Content: m.Content, Images: len(m.Images), Tools: len(m.ToolCalls)})
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"messages": out, "total": total, "offset": offset})
}

func (s *Server) handleSessionAction(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action  string `json:"action"`
		Session string `json:"session"`
		Name    string `json:"name"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	action, session := strings.TrimSpace(req.Action), s.sessionOf(req.Session)
	var (
		out string
		err error
	)
	if action == "clear" {
		// "+ New" starts a conversation of its own, bound to a fresh
		// web-owned saved session (the file appears on the first turn).
		out, err = s.startFresh(r.Context(), session)
	} else {
		out, err = s.opts.Backend.ManageSession(r.Context(), action, session, strings.TrimSpace(req.Name))
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, "session", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"result": out, "sessions": s.opts.Backend.SessionCatalog(), "bound": s.boundOf(req.Session), "history": s.historyItems(r.Context(), req.Session)})
}

func (s *Server) handleTool(w http.ResponseWriter, r *http.Request, name string) {
	var req struct {
		Args string `json:"args"`
		// Session scopes the call to a web session's state (its process
		// table). Optional: resolved like a turn's, so a call without one
		// runs for the page's default session.
		Session string `json:"session"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	out, err := s.opts.Backend.CallTool(proc.WithSession(r.Context(), s.sessionOf(req.Session)), name, req.Args)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "tool", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"output": out})
}

func (s *Server) handleSkill(w http.ResponseWriter, name string) {
	content, err := s.opts.Backend.SkillContent(name)
	if err != nil {
		writeErr(w, http.StatusNotFound, "skill", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"name": name, "content": content})
}

func (s *Server) handleCommand(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Session string `json:"session"`
		Line    string `json:"line"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	line := strings.TrimSpace(req.Line)
	// Only what the page advertises runs here, under the page's rules; the
	// rest of the terminal's commands were never meant for this endpoint.
	if token, _ := splitLeadingToken(line); !s.commandAdvertised(token) {
		writeErr(w, http.StatusBadRequest, "command", i18n.T("web.command_unsupported", token))
		return
	}
	out, err := s.runCommand(r.Context(), s.sessionOf(req.Session), line)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "command", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"output": out, "status": s.opts.Backend.Status()})
}

func (s *Server) handleResource(w http.ResponseWriter, r *http.Request) {
	uri := r.URL.Query().Get("uri")
	rc, err := s.opts.Backend.ReadResource(r.Context(), uri)
	if err != nil {
		writeErr(w, http.StatusNotFound, "resource", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rc)
}

func (s *Server) handleTTS(w http.ResponseWriter, r *http.Request) {
	p := s.voice.ttsProvider()
	if p == nil {
		s.voiceUnavailable(w, dirTTS, "voice_off", "web.voice_off")
		return
	}
	var req struct {
		Text   string `json:"text"`
		Voice  string `json:"voice"`
		Format string `json:"format"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	// Replies are markdown: flatten them the way the gateway voice replies
	// do, so no engine reads code, asterisks and pipes out loud.
	spoken := tts.StripForSpeech(req.Text)
	if spoken == "" {
		writeErr(w, http.StatusUnprocessableEntity, "tts_empty", i18n.T("web.tts_empty"))
		return
	}
	audio, err := tts.SynthesizeTraced(r.Context(), p, spoken, req.Voice, req.Format)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "tts", i18n.T("web.tts_failed", p.Name(), err))
		return
	}
	if wav, ok := aiffToWAV(audio.Data); ok {
		audio.Data, audio.Mime = wav, "audio/wav"
	}
	w.Header().Set("Content-Type", audio.Mime)
	_, _ = w.Write(audio.Data)
}

// voiceUnavailable answers a voice call no engine can serve: 409 when the
// embedded install is on offer (the page asks the user, then retries), 501
// when this process has no engine for that direction at all.
func (s *Server) voiceUnavailable(w http.ResponseWriter, dir, code, key string) {
	sttOffer, ttsOffer := s.voice.offers()
	if (dir == dirSTT && sttOffer) || (dir == dirTTS && ttsOffer) {
		writeErr(w, http.StatusConflict, "voice_install", i18n.T("web.voice_install_required"))
		return
	}
	writeErr(w, http.StatusNotImplemented, code, i18n.T(key))
}

func (s *Server) handleSTT(w http.ResponseWriter, r *http.Request) {
	p := s.voice.sttProvider()
	if p == nil {
		s.voiceUnavailable(w, dirSTT, "stt_off", "web.stt_off")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxMediaBody)
	audio, err := io.ReadAll(r.Body)
	if err != nil || len(audio) == 0 {
		writeErr(w, http.StatusBadRequest, "stt", i18n.T("web.empty_audio"))
		return
	}
	// The bytes name the container; the request's label may not (Safari
	// records mp4), and cloud engines pick the decoder from the extension.
	mime := r.Header.Get("Content-Type")
	filename := r.URL.Query().Get("filename")
	kind := audioKind(audio)
	if kind != "" {
		filename = "voice." + kind
	}
	lang := sttLanguage(r.URL.Query().Get("lang"))
	if lang == "" {
		lang = sttLanguage(s.opts.STTLanguage)
	}
	text, err := transcription.TranscribeTraced(r.Context(), p, audio, mime, filename, lang)
	if errors.Is(err, transcription.ErrNeedsFFmpeg) {
		if kind == "" {
			kind = mime
		}
		writeErr(w, http.StatusUnsupportedMediaType, "stt_format", i18n.T("web.stt_format", p.Name(), kind, transcription.FFmpegInstallHint()))
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadGateway, "stt", i18n.T("web.stt_failed", p.Name(), err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"text": strings.TrimSpace(text), "engine": p.Name()})
}

func (s *Server) handleImage(w http.ResponseWriter, r *http.Request) {
	if !s.features().Images {
		writeErr(w, http.StatusNotImplemented, "images_off", i18n.T("web.images_off"))
		return
	}
	var req struct {
		Prompt string `json:"prompt"`
		Size   string `json:"size"`
		N      int    `json:"n"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	imgs, err := imagegen.GenerateTraced(r.Context(), s.opts.Images, req.Prompt, imagegen.Options{Size: req.Size, N: req.N})
	if err != nil {
		writeErr(w, http.StatusBadGateway, "image", err.Error())
		return
	}
	type out struct {
		Mime string `json:"mime"`
		Data string `json:"data"`
	}
	res := make([]out, 0, len(imgs))
	for _, im := range imgs {
		res = append(res, out{Mime: im.Mime, Data: base64.StdEncoding.EncodeToString(im.Data)})
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"images": res})
}
