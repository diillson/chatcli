/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * Team management — changing the squad from a surface that draws it.
 *
 * The team room shows the squad; this is what it may change: the user's own
 * agents (create, edit, delete) and the board (new card, move, reassign,
 * note). Both go through the stores the terminal commands use, so a change
 * made on the screen is the change /agent and /board would have made, and
 * an agent saved here is dispatchable at once, without a restart.
 *
 * Built-in specialists and agents that belong to the project are shown and
 * never changed from here.
 */
package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/diillson/chatcli/cli/agent/workers"
	"github.com/diillson/chatcli/cli/board"
	"github.com/diillson/chatcli/pkg/persona"
	"go.uber.org/zap"
)

// TeamAgentTools are the tool names an agent definition accepts, in the
// order a form offers them.
var TeamAgentTools = []string{"Read", "Grep", "Glob", "Bash", "Write", "Edit", "MultiEdit", "Memory", "Session", "Knowledge"}

// TeamAgentDefRPC is the definition of one agent as a form shows it.
type TeamAgentDefRPC struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tools       []string `json:"tools"`
	Model       string   `json:"model,omitempty"`
	Effort      string   `json:"effort,omitempty"`
	Prompt      string   `json:"prompt"`
	// Custom is false for a built-in specialist, whose Tools are the worker
	// commands it runs instead of the names of TeamAgentTools.
	Custom bool `json:"custom"`
	// Editable is true for an agent of the user's own agents directory.
	Editable bool `json:"editable"`
}

// TeamCardChangeRPC is a change to a board card. Empty fields change
// nothing; Assignee is a pointer because "" clears the assignee.
type TeamCardChangeRPC struct {
	Column   string  `json:"column"`
	Assignee *string `json:"assignee"`
	Note     string  `json:"note"`
}

// Errors of the team management actions.
var (
	ErrTeamAgentBuiltin = errors.New("team: this name belongs to a built-in agent")
	ErrTeamAgentTools   = errors.New("team: unknown tool")
	ErrTeamNoAgents     = errors.New("team: this ChatCLI has no agent store")
	ErrTeamColumn       = errors.New("team: unknown board column")
	ErrTeamDraft        = errors.New("team: the model returned no usable agent definition")
)

func (cli *ChatCLI) teamPersona() (*persona.Manager, error) {
	if cli.personaHandler == nil || cli.personaHandler.GetManager() == nil {
		return nil, ErrTeamNoAgents
	}
	return cli.personaHandler.GetManager(), nil
}

// TeamAgentRPC returns the definition of an agent, built-in or custom.
func (cli *ChatCLI) TeamAgentRPC(name string) (TeamAgentDefRPC, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if workers.IsBuiltinAgentType(name) {
		a, ok := workers.SetupDefaultRegistry().Get(workers.AgentType(name))
		if !ok {
			return TeamAgentDefRPC{}, persona.ErrAgentNotFound
		}
		return TeamAgentDefRPC{Name: name, Description: a.Description(), Tools: a.AllowedCommands(), Model: a.Model(), Effort: a.Effort(), Prompt: a.SystemPrompt()}, nil
	}
	mgr, err := cli.teamPersona()
	if err != nil {
		return TeamAgentDefRPC{}, err
	}
	pa, err := mgr.FindAgent(name)
	if err != nil {
		return TeamAgentDefRPC{}, err
	}
	return teamAgentDef(mgr, pa), nil
}

func teamAgentDef(mgr *persona.Manager, pa *persona.Agent) TeamAgentDefRPC {
	tools := append([]string{}, pa.Tools...)
	return TeamAgentDefRPC{
		Name: pa.Name, Description: pa.Description, Tools: tools, Model: pa.Model, Effort: pa.Effort,
		Prompt: strings.TrimSpace(pa.Content), Custom: true, Editable: mgr.AgentEditable(pa),
	}
}

// TeamAgentSaveRPC creates an agent of the user, or updates one. The agent
// is registered with the running squad at once.
func (cli *ChatCLI) TeamAgentSaveRPC(def TeamAgentDefRPC, create bool) (TeamAgentDefRPC, error) {
	mgr, err := cli.teamPersona()
	if err != nil {
		return TeamAgentDefRPC{}, err
	}
	def.Name = strings.TrimSpace(def.Name)
	if workers.IsBuiltinAgentType(def.Name) || strings.EqualFold(def.Name, "orchestrator") || strings.EqualFold(def.Name, teamRoomUser) {
		return TeamAgentDefRPC{}, ErrTeamAgentBuiltin
	}
	if unknown := workers.UnknownPersonaTools(def.Tools); len(unknown) > 0 {
		return TeamAgentDefRPC{}, fmt.Errorf("%w: %s", ErrTeamAgentTools, strings.Join(unknown, ", "))
	}
	pa, err := mgr.SaveAgent(persona.AgentEdit{
		Name: def.Name, Description: def.Description, Tools: def.Tools, Model: def.Model, Effort: def.Effort, Content: def.Prompt,
	}, create)
	if err != nil {
		return TeamAgentDefRPC{}, err
	}
	cli.teamSquadChanged(func(reg *workers.Registry) {
		workers.RegisterCustomAgent(reg, mgr, pa, cli.teamLogger())
	})
	return teamAgentDef(mgr, pa), nil
}

// TeamAgentDeleteRPC removes an agent of the user from disk and from the
// running squad. A run of that agent already in progress finishes.
func (cli *ChatCLI) TeamAgentDeleteRPC(name string) error {
	mgr, err := cli.teamPersona()
	if err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if workers.IsBuiltinAgentType(name) {
		return ErrTeamAgentBuiltin
	}
	pa, err := mgr.FindAgent(name)
	if err != nil {
		return err
	}
	if err := mgr.DeleteAgent(pa.Name); err != nil {
		return err
	}
	cli.teamSquadChanged(func(reg *workers.Registry) {
		reg.Unregister(workers.AgentType(strings.ToLower(pa.Name)))
	})
	return nil
}

func (cli *ChatCLI) teamLogger() *zap.Logger {
	if cli.logger != nil {
		return cli.logger
	}
	return zap.NewNop()
}

// teamSquadChanged applies a change to the running squad, when one was set
// up, and drops the cached roster so the next snapshot shows it.
func (cli *ChatCLI) teamSquadChanged(apply func(*workers.Registry)) {
	if reg := workers.CurrentAgentRegistry(); reg != nil {
		apply(reg)
	}
	cli.teamRoster.mu.Lock()
	cli.teamRoster.agents = nil
	cli.teamRoster.mu.Unlock()
}

// TeamCardCreateRPC adds a card to the backlog.
func (cli *ChatCLI) TeamCardCreateRPC(title, description, assignee string) (TeamCardRPC, error) {
	return teamCardCreate(board.Default(), title, description, assignee)
}

// TeamCardUpdateRPC moves a card, reassigns it or adds a note, as the user.
func (cli *ChatCLI) TeamCardUpdateRPC(id string, change TeamCardChangeRPC) (TeamCardRPC, error) {
	return teamCardUpdate(board.Default(), id, change)
}

func teamCardCreate(store *board.Store, title, description, assignee string) (TeamCardRPC, error) {
	card, err := store.Create(strings.TrimSpace(title), strings.TrimSpace(description), strings.ToLower(strings.TrimSpace(assignee)), board.ColBacklog)
	if err != nil {
		return TeamCardRPC{}, err
	}
	return teamCards([]board.Card{*card})[0], nil
}

func teamCardUpdate(store *board.Store, id string, change TeamCardChangeRPC) (TeamCardRPC, error) {
	id = strings.TrimSpace(id)
	card, err := store.Get(id)
	if err != nil {
		return TeamCardRPC{}, err
	}
	// The column is checked before anything is written, so a bad request
	// changes nothing.
	var to board.Column
	if col := strings.TrimSpace(change.Column); col != "" {
		if to, err = board.ParseColumn(col); err != nil {
			return TeamCardRPC{}, ErrTeamColumn
		}
	}
	if change.Assignee != nil {
		if card, err = store.Assign(id, strings.ToLower(strings.TrimSpace(*change.Assignee))); err != nil {
			return TeamCardRPC{}, err
		}
	}
	if to != "" {
		if card, err = store.Move(id, to, teamRoomUser); err != nil {
			return TeamCardRPC{}, err
		}
	}
	if note := strings.TrimSpace(change.Note); note != "" {
		if card, err = store.AddNote(id, teamRoomUser, note); err != nil {
			return TeamCardRPC{}, err
		}
	}
	return teamCards([]board.Card{card})[0], nil
}

// TeamAgentDraftPrompt is the request sent to the model to draft an agent
// from one line of intent. The model answers with one JSON object.
func TeamAgentDraftPrompt(idea string) string {
	return "Draft a specialist agent for a coding assistant squad from the request below.\n" +
		"Answer with ONE JSON object and nothing else, with these keys:\n" +
		`- "name": a short identifier, lowercase letters, digits and hyphens only (e.g. "api-doc-writer")` + "\n" +
		`- "description": one or two sentences saying what the agent is expert in and when to use it` + "\n" +
		`- "tools": the tools it needs, chosen from ` + strings.Join(TeamAgentTools, ", ") + `. Give it only what the job needs: an agent that only analyzes gets Read, Grep and Glob` + "\n" +
		`- "instructions": the agent's system prompt in Markdown: its role, how it works step by step, what it must check, and the shape of its answer. Specific and practical, 150 to 400 words` + "\n\n" +
		"Request: " + strings.TrimSpace(idea)
}

var teamDraftSlug = regexp.MustCompile(`[^a-z0-9]+`)

// ParseTeamAgentDraft reads the model's answer into a definition a form can
// show: the name made a valid identifier, the tools reduced to known ones.
// Nothing is saved.
func ParseTeamAgentDraft(reply string) (TeamAgentDefRPC, error) {
	start, end := strings.Index(reply, "{"), strings.LastIndex(reply, "}")
	if start < 0 || end <= start {
		return TeamAgentDefRPC{}, ErrTeamDraft
	}
	var raw struct {
		Name         string   `json:"name"`
		Description  string   `json:"description"`
		Tools        []string `json:"tools"`
		Instructions string   `json:"instructions"`
	}
	if err := json.Unmarshal([]byte(reply[start:end+1]), &raw); err != nil {
		return TeamAgentDefRPC{}, ErrTeamDraft
	}
	name := strings.Trim(teamDraftSlug.ReplaceAllString(strings.ToLower(raw.Name), "-"), "-")
	if len(name) > 64 {
		name = strings.Trim(name[:64], "-")
	}
	def := TeamAgentDefRPC{
		Name: name, Description: strings.Join(strings.Fields(raw.Description), " "),
		Prompt: strings.TrimSpace(raw.Instructions), Tools: []string{}, Custom: true, Editable: true,
	}
	if def.Name == "" || def.Description == "" || def.Prompt == "" {
		return TeamAgentDefRPC{}, ErrTeamDraft
	}
	for _, known := range TeamAgentTools {
		for _, t := range raw.Tools {
			if strings.EqualFold(strings.TrimSpace(t), known) {
				def.Tools = append(def.Tools, known)
				break
			}
		}
	}
	return def, nil
}
