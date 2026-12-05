/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package webui

import (
	"errors"
	"net/http"

	"github.com/diillson/chatcli/cli"
	"github.com/diillson/chatcli/i18n"
)

// TeamRoom is the optional seam of the team room: a backend that knows the
// squad returns its snapshot, takes a message from the user to an agent and
// stops a run. A backend without it has no team room, and the page hides it.
type TeamRoom interface {
	TeamRoom() cli.TeamRoomRPC
	TeamSend(to, cardID, text string) (cli.TeamEventRPC, error)
	TeamCancelRun(runID string) bool
}

// teamResource is the API resource of the team room.
const teamResource = "team"

// maxTeamMessage bounds a message typed in the team room.
const maxTeamMessage = 8000

// teamRoom returns the backend's team room, answering 404 when it has none.
func (s *Server) teamRoom(w http.ResponseWriter) (TeamRoom, bool) {
	room, ok := s.opts.Backend.(TeamRoom)
	if !ok {
		writeErr(w, http.StatusNotFound, "no_team", i18n.T("web.team.unavailable"))
	}
	return room, ok
}

// hasTeamRoom reports whether the page should offer the team room.
func (s *Server) hasTeamRoom() bool {
	_, ok := s.opts.Backend.(TeamRoom)
	return ok
}

func (s *Server) handleTeam(w http.ResponseWriter) {
	room, ok := s.teamRoom(w)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, room.TeamRoom())
}

func (s *Server) handleTeamMail(w http.ResponseWriter, r *http.Request) {
	room, ok := s.teamRoom(w)
	if !ok {
		return
	}
	var req struct {
		To   string `json:"to"`
		Card string `json:"card"`
		Text string `json:"text"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if len(req.Text) > maxTeamMessage {
		writeErr(w, http.StatusRequestEntityTooLarge, "too_large", i18n.T("web.team.too_long", maxTeamMessage))
		return
	}
	ev, err := room.TeamSend(req.To, req.Card, req.Text)
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, map[string]interface{}{"event": ev})
	case errors.Is(err, cli.ErrTeamRecipient):
		writeErr(w, http.StatusBadRequest, "no_recipient", i18n.T("web.team.no_recipient"))
	case errors.Is(err, cli.ErrTeamText):
		writeErr(w, http.StatusBadRequest, "no_text", i18n.T("web.team.no_text"))
	case errors.Is(err, cli.ErrTeamCard):
		writeErr(w, http.StatusNotFound, "no_card", i18n.T("web.team.no_card", req.Card))
	default:
		writeErr(w, http.StatusInternalServerError, "team_send", i18n.T("web.team.send_failed", err))
	}
}

func (s *Server) handleTeamCancel(w http.ResponseWriter, runID string) {
	room, ok := s.teamRoom(w)
	if !ok {
		return
	}
	if !room.TeamCancelRun(runID) {
		writeErr(w, http.StatusNotFound, "no_run", i18n.T("web.team.no_run", runID))
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"cancelled": runID})
}
