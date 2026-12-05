/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package webui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/diillson/chatcli/cli"
	"github.com/diillson/chatcli/cli/board"
	"github.com/diillson/chatcli/pkg/persona"
)

// manageBackend is a team room that can also change the squad, in memory.
type manageBackend struct {
	*teamBackend
	agents  map[string]cli.TeamAgentDefRPC
	cards   map[string]cli.TeamCardRPC
	failure error
}

func (b *manageBackend) TeamAgent(name string) (cli.TeamAgentDefRPC, error) {
	b.tmu.Lock()
	defer b.tmu.Unlock()
	if def, ok := b.agents[name]; ok {
		return def, nil
	}
	return cli.TeamAgentDefRPC{}, persona.ErrAgentNotFound
}

func (b *manageBackend) TeamAgentSave(def cli.TeamAgentDefRPC, create bool) (cli.TeamAgentDefRPC, error) {
	b.tmu.Lock()
	defer b.tmu.Unlock()
	if b.failure != nil {
		return cli.TeamAgentDefRPC{}, b.failure
	}
	if _, ok := b.agents[def.Name]; ok == create {
		if create {
			return cli.TeamAgentDefRPC{}, persona.ErrAgentExists
		}
		return cli.TeamAgentDefRPC{}, persona.ErrAgentNotFound
	}
	def.Custom, def.Editable = true, true
	b.agents[def.Name] = def
	return def, nil
}

func (b *manageBackend) TeamAgentDelete(name string) error {
	b.tmu.Lock()
	defer b.tmu.Unlock()
	if _, ok := b.agents[name]; !ok {
		return persona.ErrAgentNotFound
	}
	delete(b.agents, name)
	return nil
}

func (b *manageBackend) TeamAgentDraft(_ context.Context, idea string) (cli.TeamAgentDefRPC, error) {
	b.tmu.Lock()
	defer b.tmu.Unlock()
	if b.failure != nil {
		return cli.TeamAgentDefRPC{}, b.failure
	}
	return cli.TeamAgentDefRPC{Name: "drafted", Description: idea, Prompt: "p", Tools: []string{"Read"}}, nil
}

func (b *manageBackend) TeamCardCreate(title, _, assignee string) (cli.TeamCardRPC, error) {
	b.tmu.Lock()
	defer b.tmu.Unlock()
	if title == "" {
		return cli.TeamCardRPC{}, errors.New("board: card title must not be empty")
	}
	card := cli.TeamCardRPC{ID: "card-1", Title: title, Assignee: assignee, Column: "backlog"}
	b.cards[card.ID] = card
	return card, nil
}

func (b *manageBackend) TeamCardUpdate(id string, change cli.TeamCardChangeRPC) (cli.TeamCardRPC, error) {
	b.tmu.Lock()
	defer b.tmu.Unlock()
	card, ok := b.cards[id]
	if !ok {
		return cli.TeamCardRPC{}, fmt.Errorf("board: %w: %s", board.ErrNotFound, id)
	}
	if change.Column == "nowhere" {
		return cli.TeamCardRPC{}, cli.ErrTeamColumn
	}
	if change.Column != "" {
		card.Column = change.Column
	}
	if change.Assignee != nil {
		card.Assignee = *change.Assignee
	}
	b.cards[id] = card
	return card, nil
}

func startManageTest(t *testing.T) (*Server, *manageBackend) {
	t.Helper()
	mb := &manageBackend{teamBackend: &teamBackend{fakeBackend: newFakeBackend()}, agents: map[string]cli.TeamAgentDefRPC{}, cards: map[string]cli.TeamCardRPC{}}
	srv, err := Start(Options{Backend: mb, PermissionTimeout: 2 * time.Second, Version: "t"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })
	return srv, mb
}

func TestTeamManageAgentsOverTheAPI(t *testing.T) {
	srv, mb := startManageTest(t)
	code, body := call(t, srv, http.MethodGet, "/api/boot", nil, true)
	var boot struct {
		Manage bool     `json:"team_manage"`
		Tools  []string `json:"agent_tools"`
	}
	if err := json.Unmarshal(body, &boot); err != nil || code != http.StatusOK || !boot.Manage || len(boot.Tools) == 0 {
		t.Fatalf("boot offers team management and the tool names: %d %s", code, body)
	}

	def := map[string]interface{}{"name": "doc-writer", "description": "Writes docs.", "tools": []string{"Read"}, "prompt": "You write docs."}
	if code, body = call(t, srv, http.MethodPost, "/api/team/agents", def, true); code != http.StatusOK {
		t.Fatalf("create: %d %s", code, body)
	}
	if code, _ = call(t, srv, http.MethodPost, "/api/team/agents", def, true); code != http.StatusConflict {
		t.Fatalf("creating twice: %d", code)
	}
	// The name of an update comes from the address, never from the body.
	def["name"] = "other"
	def["description"] = "Writes and fixes docs."
	if code, body = call(t, srv, http.MethodPost, "/api/team/agents/doc-writer", def, true); code != http.StatusOK {
		t.Fatalf("update: %d %s", code, body)
	}
	code, body = call(t, srv, http.MethodGet, "/api/team/agents/doc-writer", nil, true)
	var got cli.TeamAgentDefRPC
	if err := json.Unmarshal(body, &got); err != nil || code != http.StatusOK || got.Name != "doc-writer" || got.Description != "Writes and fixes docs." || !got.Editable {
		t.Fatalf("read: %d %s", code, body)
	}
	if code, _ = call(t, srv, http.MethodPost, "/api/team/agents/missing", def, true); code != http.StatusNotFound {
		t.Fatalf("updating a missing agent: %d", code)
	}
	if code, _ = call(t, srv, http.MethodDelete, "/api/team/agents/doc-writer", nil, true); code != http.StatusOK {
		t.Fatalf("delete: %d", code)
	}
	if code, _ = call(t, srv, http.MethodGet, "/api/team/agents/doc-writer", nil, true); code != http.StatusNotFound {
		t.Fatalf("after delete: %d", code)
	}

	for failure, want := range map[error]int{
		persona.ErrAgentName:                              http.StatusBadRequest,
		persona.ErrAgentReadOnly:                          http.StatusForbidden,
		cli.ErrTeamAgentBuiltin:                           http.StatusForbidden,
		fmt.Errorf("%w: effort", persona.ErrAgentInvalid): http.StatusBadRequest,
		fmt.Errorf("%w: Teleport", cli.ErrTeamAgentTools): http.StatusBadRequest,
		cli.ErrTeamNoAgents:                               http.StatusNotFound,
		errors.New("disk full"):                           http.StatusBadRequest,
	} {
		mb.tmu.Lock()
		mb.failure = failure
		mb.tmu.Unlock()
		if code, body := call(t, srv, http.MethodPost, "/api/team/agents", def, true); code != want {
			t.Fatalf("%v: got %d %s, want %d", failure, code, body, want)
		}
	}
}

func TestTeamManageDraftAndCards(t *testing.T) {
	srv, mb := startManageTest(t)
	code, body := call(t, srv, http.MethodPost, "/api/team/draft", map[string]string{"idea": "reviews SQL migrations"}, true)
	var def cli.TeamAgentDefRPC
	if err := json.Unmarshal(body, &def); err != nil || code != http.StatusOK || def.Name != "drafted" {
		t.Fatalf("draft: %d %s", code, body)
	}
	if len(mb.agents) != 0 {
		t.Fatal("a draft saves nothing")
	}
	if code, _ = call(t, srv, http.MethodPost, "/api/team/draft", map[string]string{"idea": ""}, true); code != http.StatusBadRequest {
		t.Fatalf("an empty idea: %d", code)
	}
	for failure, want := range map[error]int{cli.ErrTeamDraft: http.StatusBadGateway, errors.New("provider down"): http.StatusBadGateway} {
		mb.tmu.Lock()
		mb.failure = failure
		mb.tmu.Unlock()
		if code, _ = call(t, srv, http.MethodPost, "/api/team/draft", map[string]string{"idea": "x"}, true); code != want {
			t.Fatalf("%v: %d", failure, code)
		}
	}

	if code, body = call(t, srv, http.MethodPost, "/api/team/cards", map[string]string{"title": "Fix login", "assignee": "coder"}, true); code != http.StatusOK {
		t.Fatalf("create card: %d %s", code, body)
	}
	if code, _ = call(t, srv, http.MethodPost, "/api/team/cards", map[string]string{"title": ""}, true); code != http.StatusBadRequest {
		t.Fatalf("a card without a title: %d", code)
	}
	code, body = call(t, srv, http.MethodPost, "/api/team/cards/card-1", map[string]interface{}{"column": "doing", "assignee": ""}, true)
	var card cli.TeamCardRPC
	if err := json.Unmarshal(body, &card); err != nil || code != http.StatusOK || card.Column != "doing" || card.Assignee != "" {
		t.Fatalf("update card: %d %s", code, body)
	}
	if code, _ = call(t, srv, http.MethodPost, "/api/team/cards/card-1", map[string]string{"column": "nowhere"}, true); code != http.StatusBadRequest {
		t.Fatalf("a bad column: %d", code)
	}
	if code, _ = call(t, srv, http.MethodPost, "/api/team/cards/card-9", map[string]string{"note": "x"}, true); code != http.StatusNotFound {
		t.Fatalf("a missing card: %d", code)
	}
	for _, c := range []struct{ method, path string }{
		{http.MethodDelete, "/api/team/cards/card-1"},
		{http.MethodGet, "/api/team/cards/card-1"},
		{http.MethodPost, "/api/team/other/x"},
		{http.MethodPost, "/api/team/other"},
	} {
		if code, _ = call(t, srv, c.method, c.path, map[string]string{}, true); code != http.StatusNotFound {
			t.Fatalf("%s %s: %d", c.method, c.path, code)
		}
	}
	if code, _ = call(t, srv, http.MethodPost, "/api/team/agents", map[string]string{"name": "x"}, false); code != http.StatusUnauthorized && code != http.StatusForbidden {
		t.Fatalf("team management needs the page token: %d", code)
	}
}

// A room that only shows answers 404 for every change, and boot says so.
func TestTeamManageAbsentWithoutBackendSupport(t *testing.T) {
	srv, _ := startTeamTest(t)
	code, body := call(t, srv, http.MethodGet, "/api/boot", nil, true)
	var boot struct {
		Manage bool `json:"team_manage"`
	}
	if err := json.Unmarshal(body, &boot); err != nil || code != http.StatusOK || boot.Manage {
		t.Fatalf("boot: %d %s", code, body)
	}
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/api/team/agents/coder"},
		{http.MethodPost, "/api/team/agents"},
		{http.MethodPost, "/api/team/agents/mine"},
		{http.MethodDelete, "/api/team/agents/mine"},
		{http.MethodPost, "/api/team/draft"},
		{http.MethodPost, "/api/team/cards"},
		{http.MethodPost, "/api/team/cards/card-1"},
	} {
		if code, _ := call(t, srv, c.method, c.path, map[string]string{"idea": "x"}, true); code != http.StatusNotFound {
			t.Fatalf("%s %s: %d", c.method, c.path, code)
		}
	}
}
