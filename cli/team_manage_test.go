/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cli

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diillson/chatcli/cli/agent/workers"
	"github.com/diillson/chatcli/cli/board"
	"github.com/diillson/chatcli/pkg/persona"
	"go.uber.org/zap"
)

func teamManageCLI(t *testing.T) *ChatCLI {
	t.Helper()
	c := &ChatCLI{logger: zap.NewNop(), personaHandler: NewPersonaHandler(zap.NewNop())}
	if err := c.personaHandler.GetManager().Initialize(); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestTeamAgentLifecycle(t *testing.T) {
	c := teamManageCLI(t)
	reg := workers.SetupDefaultRegistry()
	workers.RegisterAgentRegistry(reg)
	defer workers.RegisterAgentRegistry(nil)
	const name = "team-test-doc-writer"
	defer func() { _ = c.TeamAgentDeleteRPC(name) }()

	def := TeamAgentDefRPC{Name: name, Description: "Writes reference docs.", Tools: []string{"Read", "Grep"}, Effort: "low", Prompt: "You write docs."}
	saved, err := c.TeamAgentSaveRPC(def, true)
	if err != nil {
		t.Fatal(err)
	}
	if !saved.Custom || !saved.Editable || saved.Name != name || strings.Join(saved.Tools, ",") != "Read,Grep" {
		t.Fatalf("saved: %+v", saved)
	}
	// Dispatchable at once, and on the roster of the next snapshot.
	if a, ok := reg.Get(workers.AgentType(name)); !ok || !a.IsReadOnly() {
		t.Fatalf("the new agent joins the running squad, read-only by its tools: %v %v", a, ok)
	}
	var listed bool
	for _, a := range c.TeamRoomRPC().Agents {
		listed = listed || (a.Name == name && a.Custom)
	}
	if !listed {
		t.Fatal("the new agent is on the roster")
	}

	def.Tools = []string{"Read", "Edit"}
	def.Prompt = "You write and fix docs."
	if _, err := c.TeamAgentSaveRPC(def, false); err != nil {
		t.Fatal(err)
	}
	got, err := c.TeamAgentRPC(strings.ToUpper(name))
	if err != nil || got.Prompt != "You write and fix docs." || strings.Join(got.Tools, ",") != "Read,Edit" {
		t.Fatalf("read back: %+v, %v", got, err)
	}
	if a, _ := reg.Get(workers.AgentType(name)); a == nil || a.IsReadOnly() {
		t.Fatal("the running squad sees the update")
	}

	if err := c.TeamAgentDeleteRPC(name); err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Get(workers.AgentType(name)); ok {
		t.Fatal("a deleted agent leaves the running squad")
	}
	if _, err := c.TeamAgentRPC(name); !errors.Is(err, persona.ErrAgentNotFound) {
		t.Fatalf("after delete: %v", err)
	}
}

func TestTeamAgentRefusals(t *testing.T) {
	c := teamManageCLI(t)
	ok := TeamAgentDefRPC{Description: "d", Prompt: "p"}
	for _, name := range []string{"coder", "Reviewer", "orchestrator", "user"} {
		ok.Name = name
		if _, err := c.TeamAgentSaveRPC(ok, true); !errors.Is(err, ErrTeamAgentBuiltin) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if err := c.TeamAgentDeleteRPC("coder"); !errors.Is(err, ErrTeamAgentBuiltin) {
		t.Fatalf("deleting a built-in: %v", err)
	}
	ok.Name = "team-test-bad-tools"
	ok.Tools = []string{"Read", "Teleport"}
	if _, err := c.TeamAgentSaveRPC(ok, true); !errors.Is(err, ErrTeamAgentTools) || !strings.Contains(err.Error(), "Teleport") {
		t.Fatalf("unknown tool: %v", err)
	}
	if err := c.TeamAgentDeleteRPC("team-test-missing"); !errors.Is(err, persona.ErrAgentNotFound) {
		t.Fatalf("deleting a missing agent: %v", err)
	}

	builtin, err := c.TeamAgentRPC("coder")
	if err != nil || builtin.Custom || builtin.Editable || builtin.Prompt == "" || len(builtin.Tools) == 0 {
		t.Fatalf("a built-in is shown and not editable: %+v, %v", builtin, err)
	}
	none := &ChatCLI{}
	if _, err := none.TeamAgentRPC("mine"); !errors.Is(err, ErrTeamNoAgents) {
		t.Fatalf("no store: %v", err)
	}
	if _, err := none.TeamAgentSaveRPC(TeamAgentDefRPC{Name: "mine", Description: "d", Prompt: "p"}, true); !errors.Is(err, ErrTeamNoAgents) {
		t.Fatalf("no store: %v", err)
	}
	if err := none.TeamAgentDeleteRPC("mine"); !errors.Is(err, ErrTeamNoAgents) {
		t.Fatalf("no store: %v", err)
	}
}

func TestTeamCardCreateAndUpdate(t *testing.T) {
	store := board.NewStore(filepath.Join(t.TempDir(), "board.json"))
	card, err := teamCardCreate(store, " Fix login ", " details ", " Coder ")
	if err != nil || card.Title != "Fix login" || card.Assignee != "coder" || card.Column != string(board.ColBacklog) {
		t.Fatalf("created: %+v, %v", card, err)
	}
	if _, err := teamCardCreate(store, " ", "", ""); err == nil {
		t.Fatal("a card needs a title")
	}

	nobody := ""
	got, err := teamCardUpdate(store, card.ID, TeamCardChangeRPC{Column: "doing", Assignee: &nobody, Note: " start with the test "})
	if err != nil || got.Column != "doing" || got.Assignee != "" || got.Notes != 1 {
		t.Fatalf("updated: %+v, %v", got, err)
	}
	full, _ := store.Get(card.ID)
	if len(full.History) != 1 || full.History[0].By != teamRoomUser || full.Notes[0].Author != teamRoomUser || full.Notes[0].Text != "start with the test" {
		t.Fatalf("the change is the user's: %+v", full)
	}

	// A bad column changes nothing, not even the fields that came with it.
	tester := "tester"
	if _, err := teamCardUpdate(store, card.ID, TeamCardChangeRPC{Column: "nowhere", Assignee: &tester, Note: "x"}); !errors.Is(err, ErrTeamColumn) {
		t.Fatalf("bad column: %v", err)
	}
	if after, _ := store.Get(card.ID); after.Assignee != "" || len(after.Notes) != 1 {
		t.Fatalf("a refused change wrote something: %+v", after)
	}
	if _, err := teamCardUpdate(store, "card-404", TeamCardChangeRPC{Note: "x"}); !errors.Is(err, board.ErrNotFound) {
		t.Fatalf("missing card: %v", err)
	}
	// An empty change is a read.
	if same, err := teamCardUpdate(store, card.ID, TeamCardChangeRPC{}); err != nil || same.Column != "doing" {
		t.Fatalf("empty change: %+v, %v", same, err)
	}
}

func TestTeamAgentDraft(t *testing.T) {
	if p := TeamAgentDraftPrompt("  reviews SQL migrations "); !strings.Contains(p, "Request: reviews SQL migrations") || !strings.Contains(p, "MultiEdit") {
		t.Fatalf("prompt: %s", p)
	}
	def, err := ParseTeamAgentDraft("Here it is:\n```json\n{\"name\":\"SQL Migration Reviewer!\",\"description\":\"Reviews  SQL\\nmigrations.\",\"tools\":[\"read\",\"GREP\",\"Teleport\"],\"instructions\":\" # Role\\nYou review. \"}\n```")
	if err != nil {
		t.Fatal(err)
	}
	if def.Name != "sql-migration-reviewer" || def.Description != "Reviews SQL migrations." || strings.Join(def.Tools, ",") != "Read,Grep" || def.Prompt != "# Role\nYou review." || !def.Editable {
		t.Fatalf("draft: %+v", def)
	}
	if !persona.ValidAgentName(def.Name) {
		t.Fatal("a drafted name is always a valid one")
	}
	long, err := ParseTeamAgentDraft(`{"name":"` + strings.Repeat("ab-", 40) + `","description":"d","instructions":"i"}`)
	if err != nil || len(long.Name) > 64 || !persona.ValidAgentName(long.Name) || long.Tools == nil {
		t.Fatalf("long name: %+v, %v", long, err)
	}
	for _, bad := range []string{"", "no json here", "{broken", `{"name":"!!!","description":"d","instructions":"i"}`, `{"name":"x","description":"","instructions":"i"}`, `{"name":"x","description":"d"}`} {
		if _, err := ParseTeamAgentDraft(bad); !errors.Is(err, ErrTeamDraft) {
			t.Fatalf("%q: %v", bad, err)
		}
	}
}
