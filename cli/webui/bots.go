/*
 * ChatCLI - Web UI: the bots page
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package webui

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/diillson/chatcli/i18n"
)

// BotDesk is the optional seam of the bots page: a backend that runs a
// scheduler lists the bots, reads their trail and numbers, and creates,
// edits, pauses, runs and deletes them. A backend without it has no bots
// page, and the page hides it.
//
// The operations are the verbs of the @bot tool and answer with the same
// JSON, so the page shows nothing a model cannot read and does nothing a
// model cannot do.
type BotDesk interface {
	HasBotDesk() bool
	BotDesk(ctx context.Context, verb, argsJSON string) (string, error)
}

// botsResource is the API resource of the bots page.
const botsResource = "bots"

// maxBotBody bounds one operation: a bot's instructions are text a person
// wrote, not a file.
const maxBotBody = 256 << 10

// botDesk returns the backend's bot desk, answering 404 when it has none.
func (s *Server) botDesk(w http.ResponseWriter) (BotDesk, bool) {
	desk, ok := s.opts.Backend.(BotDesk)
	if !ok || !desk.HasBotDesk() {
		writeErr(w, http.StatusNotFound, "no_bots", i18n.T("web.bots.unavailable"))
		return nil, false
	}
	return desk, true
}

// hasBotDesk reports whether the page should offer the bots view.
func (s *Server) hasBotDesk() bool {
	desk, ok := s.opts.Backend.(BotDesk)
	return ok && desk.HasBotDesk()
}

// handleBots runs one operation. GET /api/bots lists; POST /api/bots/<verb>
// takes the verb's arguments as its JSON body.
func (s *Server) handleBots(w http.ResponseWriter, r *http.Request, verb string) {
	desk, ok := s.botDesk(w)
	if !ok {
		return
	}
	args := json.RawMessage("{}")
	if r.Method == http.MethodPost && !readJSONLimit(w, r, &args, maxBotBody) {
		return
	}
	out, err := desk.BotDesk(r.Context(), verb, string(args))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bot", err.Error())
		return
	}
	if !json.Valid([]byte(out)) {
		writeErr(w, http.StatusInternalServerError, "bot", i18n.T("web.bots.bad_reply"))
		return
	}
	writeJSON(w, http.StatusOK, json.RawMessage(out))
}
