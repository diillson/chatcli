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
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/diillson/chatcli/cli"
)

// teamBackend is a backend with a team room over an in-memory squad.
type teamBackend struct {
	*fakeBackend
	tmu       sync.Mutex
	sent      []cli.TeamEventRPC
	cancelled []string
	sendErr   error
}

func (b *teamBackend) TeamRoom() cli.TeamRoomRPC {
	b.tmu.Lock()
	defer b.tmu.Unlock()
	return cli.TeamRoomRPC{
		Agents:  []cli.TeamAgentRPC{{Name: "coder", Title: "Coder", State: cli.TeamAgentWorking, RunID: "run-a-1"}},
		Runs:    []cli.TeamRunRPC{{ID: "run-a-1", Kind: "worker", Agent: "coder", Status: "running"}},
		Cards:   []cli.TeamCardRPC{},
		Events:  append([]cli.TeamEventRPC{}, b.sent...),
		Columns: []string{"backlog", "doing"},
	}
}

func (b *teamBackend) TeamSend(to, cardID, text string) (cli.TeamEventRPC, error) {
	b.tmu.Lock()
	defer b.tmu.Unlock()
	if b.sendErr != nil {
		return cli.TeamEventRPC{}, b.sendErr
	}
	ev := cli.TeamEventRPC{ID: "msg-1", Kind: cli.TeamEventMail, From: "user", To: to, CardID: cardID, Text: text}
	b.sent = append(b.sent, ev)
	return ev, nil
}

func (b *teamBackend) TeamCancelRun(runID string) bool {
	b.tmu.Lock()
	defer b.tmu.Unlock()
	if runID != "run-a-1" {
		return false
	}
	b.cancelled = append(b.cancelled, runID)
	return true
}

func startTeamTest(t *testing.T) (*Server, *teamBackend) {
	t.Helper()
	tb := &teamBackend{fakeBackend: newFakeBackend()}
	srv, err := Start(Options{Backend: tb, PermissionTimeout: 2 * time.Second, Version: "t"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })
	return srv, tb
}

func TestTeamRoomSnapshotMailAndCancel(t *testing.T) {
	srv, tb := startTeamTest(t)

	code, body := call(t, srv, http.MethodGet, "/api/boot", nil, true)
	var boot struct {
		Team bool `json:"team"`
	}
	if err := json.Unmarshal(body, &boot); err != nil || code != http.StatusOK || !boot.Team {
		t.Fatalf("boot offers the team room: %d %s", code, body)
	}

	code, body = call(t, srv, http.MethodPost, "/api/team/mail", map[string]string{"to": "coder", "card": "card-1", "text": "ship it"}, true)
	if code != http.StatusOK || !strings.Contains(string(body), `"to":"coder"`) {
		t.Fatalf("send: %d %s", code, body)
	}

	code, body = call(t, srv, http.MethodGet, "/api/team", nil, true)
	var room cli.TeamRoomRPC
	if err := json.Unmarshal(body, &room); err != nil || code != http.StatusOK {
		t.Fatalf("snapshot: %d %s", code, body)
	}
	if len(room.Agents) != 1 || room.Agents[0].State != cli.TeamAgentWorking || len(room.Events) != 1 || room.Events[0].Text != "ship it" || room.Events[0].CardID != "card-1" {
		t.Fatalf("the snapshot carries the agents and the message: %+v", room)
	}

	if code, body = call(t, srv, http.MethodPost, "/api/team/runs/run-a-1/cancel", nil, true); code != http.StatusOK {
		t.Fatalf("cancel: %d %s", code, body)
	}
	if code, _ = call(t, srv, http.MethodPost, "/api/team/runs/run-zz/cancel", nil, true); code != http.StatusNotFound {
		t.Fatalf("an unknown run is not found: %d", code)
	}
	tb.tmu.Lock()
	defer tb.tmu.Unlock()
	if len(tb.cancelled) != 1 || tb.cancelled[0] != "run-a-1" {
		t.Fatalf("cancelled %v", tb.cancelled)
	}
}

func TestTeamRoomRefusals(t *testing.T) {
	srv, tb := startTeamTest(t)

	if code, _ := call(t, srv, http.MethodGet, "/api/team", nil, false); code != http.StatusUnauthorized && code != http.StatusForbidden {
		t.Fatalf("the team room needs the page token: %d", code)
	}
	if code, _ := call(t, srv, http.MethodPost, "/api/team/other", map[string]string{}, true); code != http.StatusNotFound {
		t.Fatalf("an unknown action is not found: %d", code)
	}
	if code, _ := call(t, srv, http.MethodPost, "/api/team/runs/run-a-1/pause", nil, true); code != http.StatusNotFound {
		t.Fatalf("an unknown run action is not found: %d", code)
	}
	if code, _ := call(t, srv, http.MethodPost, "/api/team/mail", map[string]string{"to": "coder", "text": strings.Repeat("x", maxTeamMessage+1)}, true); code != http.StatusRequestEntityTooLarge {
		t.Fatalf("a message over the limit is refused: %d", code)
	}

	for err, want := range map[error]int{
		cli.ErrTeamRecipient:    http.StatusBadRequest,
		cli.ErrTeamText:         http.StatusBadRequest,
		cli.ErrTeamCard:         http.StatusNotFound,
		errors.New("disk full"): http.StatusInternalServerError,
	} {
		tb.tmu.Lock()
		tb.sendErr = err
		tb.tmu.Unlock()
		if code, body := call(t, srv, http.MethodPost, "/api/team/mail", map[string]string{"to": "coder", "text": "hi"}, true); code != want {
			t.Fatalf("%v: got %d %s, want %d", err, code, body, want)
		}
	}
}

// A backend that knows no squad has no team room, and says so.
func TestTeamRoomAbsentWithoutBackendSupport(t *testing.T) {
	srv, _ := startTest(t)
	code, body := call(t, srv, http.MethodGet, "/api/boot", nil, true)
	var boot struct {
		Team bool `json:"team"`
	}
	if err := json.Unmarshal(body, &boot); err != nil || code != http.StatusOK || boot.Team {
		t.Fatalf("boot does not offer a team room: %d %s", code, body)
	}
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/api/team"},
		{http.MethodPost, "/api/team/mail"},
		{http.MethodPost, "/api/team/runs/run-a-1/cancel"},
	} {
		if code, _ := call(t, srv, c.method, c.path, map[string]string{"to": "coder", "text": "hi"}, true); code != http.StatusNotFound {
			t.Fatalf("%s %s: %d", c.method, c.path, code)
		}
	}
}
