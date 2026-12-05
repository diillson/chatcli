/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package webui

import (
	"context"
	"errors"
	"net/http"

	"github.com/diillson/chatcli/cli"
	"github.com/diillson/chatcli/cli/board"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/pkg/persona"
)

// TeamManager is the optional seam for changing the squad from the team
// room: the user's own agents and the board. A backend without it has a
// room that only shows, and the page hides the forms.
type TeamManager interface {
	TeamAgent(name string) (cli.TeamAgentDefRPC, error)
	TeamAgentSave(def cli.TeamAgentDefRPC, create bool) (cli.TeamAgentDefRPC, error)
	TeamAgentDelete(name string) error
	// TeamAgentDraft asks the model for a definition from one line of
	// intent. Nothing is saved: the page shows it for the user to review.
	TeamAgentDraft(ctx context.Context, idea string) (cli.TeamAgentDefRPC, error)
	TeamCardCreate(title, description, assignee string) (cli.TeamCardRPC, error)
	TeamCardUpdate(id string, change cli.TeamCardChangeRPC) (cli.TeamCardRPC, error)
}

// maxTeamIdea bounds the line an agent is drafted from.
const maxTeamIdea = 2000

// teamManager returns the backend's team management, answering 404 when it
// has none.
func (s *Server) teamManager(w http.ResponseWriter) (TeamManager, bool) {
	m, ok := s.opts.Backend.(TeamManager)
	if !ok {
		writeErr(w, http.StatusNotFound, "no_team", i18n.T("web.team.unavailable"))
	}
	return m, ok
}

func (s *Server) hasTeamManager() bool {
	_, ok := s.opts.Backend.(TeamManager)
	return ok
}

// writeTeamErr maps an error of a team management action to a response.
func writeTeamErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, persona.ErrAgentName):
		writeErr(w, http.StatusBadRequest, "agent_name", i18n.T("web.team.agent.name"))
	case errors.Is(err, persona.ErrAgentExists):
		writeErr(w, http.StatusConflict, "agent_exists", i18n.T("web.team.agent.exists"))
	case errors.Is(err, persona.ErrAgentNotFound):
		writeErr(w, http.StatusNotFound, "no_agent", i18n.T("web.team.agent.not_found"))
	case errors.Is(err, persona.ErrAgentReadOnly):
		writeErr(w, http.StatusForbidden, "agent_read_only", i18n.T("web.team.agent.read_only"))
	case errors.Is(err, cli.ErrTeamAgentBuiltin):
		writeErr(w, http.StatusForbidden, "agent_builtin", i18n.T("web.team.agent.builtin"))
	case errors.Is(err, persona.ErrAgentInvalid), errors.Is(err, cli.ErrTeamAgentTools):
		writeErr(w, http.StatusBadRequest, "agent_invalid", i18n.T("web.team.agent.invalid", err))
	case errors.Is(err, cli.ErrTeamNoAgents):
		writeErr(w, http.StatusNotFound, "no_team", i18n.T("web.team.unavailable"))
	case errors.Is(err, cli.ErrTeamDraft):
		writeErr(w, http.StatusBadGateway, "draft", i18n.T("web.team.agent.draft_failed"))
	case errors.Is(err, board.ErrNotFound):
		writeErr(w, http.StatusNotFound, "no_card", i18n.T("web.team.card.not_found"))
	case errors.Is(err, cli.ErrTeamColumn):
		writeErr(w, http.StatusBadRequest, "column", i18n.T("web.team.card.column"))
	default:
		writeErr(w, http.StatusBadRequest, "team", i18n.T("web.team.failed", err))
	}
}

// handleTeamPost serves the one-segment POST actions of the team room.
func (s *Server) handleTeamPost(w http.ResponseWriter, r *http.Request, action string) {
	switch action {
	case "mail":
		s.handleTeamMail(w, r)
	case "agents":
		s.handleTeamAgentSave(w, r, "")
	case "draft":
		s.handleTeamAgentDraft(w, r)
	case "cards":
		s.handleTeamCardCreate(w, r)
	default:
		writeErr(w, http.StatusNotFound, "not_found", i18n.T("web.unknown_endpoint", r.URL.Path))
	}
}

// handleTeamItem serves the actions on one agent or one card.
func (s *Server) handleTeamItem(w http.ResponseWriter, r *http.Request, kind, id string) {
	switch {
	case kind == "agents" && r.Method == http.MethodGet:
		s.handleTeamAgentGet(w, id)
	case kind == "agents" && r.Method == http.MethodPost:
		s.handleTeamAgentSave(w, r, id)
	case kind == "agents" && r.Method == http.MethodDelete:
		s.handleTeamAgentDelete(w, id)
	case kind == "cards" && r.Method == http.MethodPost:
		s.handleTeamCardUpdate(w, r, id)
	default:
		writeErr(w, http.StatusNotFound, "not_found", i18n.T("web.unknown_endpoint", r.URL.Path))
	}
}

func (s *Server) handleTeamAgentGet(w http.ResponseWriter, name string) {
	m, ok := s.teamManager(w)
	if !ok {
		return
	}
	def, err := m.TeamAgent(name)
	if err != nil {
		writeTeamErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, def)
}

// handleTeamAgentSave creates an agent (name == "") or updates the named one.
func (s *Server) handleTeamAgentSave(w http.ResponseWriter, r *http.Request, name string) {
	m, ok := s.teamManager(w)
	if !ok {
		return
	}
	var def cli.TeamAgentDefRPC
	if !readJSON(w, r, &def) {
		return
	}
	create := name == ""
	if !create {
		def.Name = name
	}
	saved, err := m.TeamAgentSave(def, create)
	if err != nil {
		writeTeamErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleTeamAgentDelete(w http.ResponseWriter, name string) {
	m, ok := s.teamManager(w)
	if !ok {
		return
	}
	if err := m.TeamAgentDelete(name); err != nil {
		writeTeamErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"deleted": name})
}

func (s *Server) handleTeamAgentDraft(w http.ResponseWriter, r *http.Request) {
	m, ok := s.teamManager(w)
	if !ok {
		return
	}
	var req struct {
		Idea string `json:"idea"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.Idea == "" || len(req.Idea) > maxTeamIdea {
		writeErr(w, http.StatusBadRequest, "idea", i18n.T("web.team.agent.idea", maxTeamIdea))
		return
	}
	def, err := m.TeamAgentDraft(r.Context(), req.Idea)
	if err != nil {
		if errors.Is(err, cli.ErrTeamDraft) {
			writeTeamErr(w, err)
			return
		}
		writeErr(w, http.StatusBadGateway, "draft", i18n.T("web.team.agent.draft_error", err))
		return
	}
	writeJSON(w, http.StatusOK, def)
}

func (s *Server) handleTeamCardCreate(w http.ResponseWriter, r *http.Request) {
	m, ok := s.teamManager(w)
	if !ok {
		return
	}
	var req struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Assignee    string `json:"assignee"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if len(req.Title)+len(req.Description) > maxTeamMessage {
		writeErr(w, http.StatusRequestEntityTooLarge, "too_large", i18n.T("web.team.too_long", maxTeamMessage))
		return
	}
	card, err := m.TeamCardCreate(req.Title, req.Description, req.Assignee)
	if err != nil {
		writeTeamErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, card)
}

func (s *Server) handleTeamCardUpdate(w http.ResponseWriter, r *http.Request, id string) {
	m, ok := s.teamManager(w)
	if !ok {
		return
	}
	var change cli.TeamCardChangeRPC
	if !readJSON(w, r, &change) {
		return
	}
	if len(change.Note) > maxTeamMessage {
		writeErr(w, http.StatusRequestEntityTooLarge, "too_large", i18n.T("web.team.too_long", maxTeamMessage))
		return
	}
	card, err := m.TeamCardUpdate(id, change)
	if err != nil {
		writeTeamErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, card)
}
