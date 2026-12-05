/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * Team room — one view of the squad for surfaces that draw it.
 *
 * The squad already records everything it does in three places: the run
 * registry (who is working, on what, started by whom), the squad mail (what
 * agents and the user tell each other) and the board (what the work is and
 * where it stands). The terminal shows each through its own command. The
 * team room joins them into one snapshot: the agents and what each is doing,
 * the runs as a tree, the cards, and a single timeline of messages,
 * delegations, results and card changes.
 *
 * The snapshot is read-only over those three sources. Runs and mail of other
 * processes (a terminal session, the gateway, the scheduler) arrive through
 * the conversation hub when it is on; without it the room shows this
 * process alone and says so.
 */
package cli

import (
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/diillson/chatcli/cli/agent/mail"
	"github.com/diillson/chatcli/cli/agent/runs"
	"github.com/diillson/chatcli/cli/agent/workers"
	"github.com/diillson/chatcli/cli/board"
	"go.uber.org/zap"
)

// Kinds of entry in the team room timeline.
const (
	TeamEventMail     = "mail"      // a message between the user and agents
	TeamEventRunStart = "run_start" // an agent started working on a task
	TeamEventRunEnd   = "run_end"   // an agent finished, failed or was cancelled
	TeamEventCardNew  = "card_new"  // a card was created
	TeamEventCardMove = "card_move" // a card changed column
	TeamEventCardNote = "card_note" // a note was added to a card
)

// Agent states in the team room.
const (
	TeamAgentWorking = "working"
	TeamAgentIdle    = "idle"
)

const (
	// teamRoomEventCap bounds the timeline of one snapshot.
	teamRoomEventCap = 400
	// teamRoomRecentRuns is how many finished runs a snapshot carries.
	teamRoomRecentRuns = 60
	// teamRoomRosterTTL is how long the agent catalog is reused before the
	// agent definitions on disk are read again.
	teamRoomRosterTTL = 10 * time.Second
	// teamRoomUser is the name the user has in the squad mail.
	teamRoomUser = "user"
)

// TeamAgentRPC is one agent of the squad and what it is doing now.
type TeamAgentRPC struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Custom      bool   `json:"custom,omitempty"`
	ReadOnly    bool   `json:"read_only,omitempty"`
	Model       string `json:"model,omitempty"`
	State       string `json:"state"`
	RunID       string `json:"run_id,omitempty"`
	Task        string `json:"task,omitempty"`
	Action      string `json:"action,omitempty"`
	Turn        int    `json:"turn,omitempty"`
	MaxTurns    int    `json:"max_turns,omitempty"`
	ActiveRuns  int    `json:"active_runs,omitempty"`
	PendingMail int    `json:"pending_mail,omitempty"`
	OpenCards   int    `json:"open_cards,omitempty"`
}

// TeamRunRPC is one agent run, of this process or mirrored from another.
type TeamRunRPC struct {
	ID        string    `json:"id"`
	ParentID  string    `json:"parent_id,omitempty"`
	Kind      string    `json:"kind"`
	Agent     string    `json:"agent"`
	Task      string    `json:"task,omitempty"`
	Origin    string    `json:"origin,omitempty"`
	Status    string    `json:"status"`
	Turn      int       `json:"turn,omitempty"`
	MaxTurns  int       `json:"max_turns,omitempty"`
	Action    string    `json:"action,omitempty"`
	ToolCalls int       `json:"tool_calls,omitempty"`
	StartedAt time.Time `json:"started_at"`
	EndedAt   time.Time `json:"ended_at,omitempty"`
	Error     string    `json:"error,omitempty"`
	Remote    bool      `json:"remote,omitempty"`
	Stale     bool      `json:"stale,omitempty"`
}

// TeamCardRPC is one board card.
type TeamCardRPC struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Column    string    `json:"column"`
	Assignee  string    `json:"assignee,omitempty"`
	Notes     int       `json:"notes,omitempty"`
	Runs      string    `json:"runs,omitempty"` // linked run IDs, comma-separated
	UpdatedAt time.Time `json:"updated_at"`
}

// TeamEventRPC is one entry of the timeline.
type TeamEventRPC struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	At        time.Time `json:"at"`
	From      string    `json:"from,omitempty"`
	To        string    `json:"to,omitempty"`
	Text      string    `json:"text,omitempty"`
	CardID    string    `json:"card_id,omitempty"`
	CardTitle string    `json:"card_title,omitempty"`
	RunID     string    `json:"run_id,omitempty"`
	Status    string    `json:"status,omitempty"`
	Column    string    `json:"column,omitempty"`
	Delivered bool      `json:"delivered,omitempty"`
	Remote    bool      `json:"remote,omitempty"`
	// Of a consultation between two agents: what the message is (question,
	// review or answer), the question an answer replies to, and the verdict
	// of a review answer (pass or fail).
	MailKind string `json:"mail_kind,omitempty"`
	ReplyTo  string `json:"reply_to,omitempty"`
	Verdict  string `json:"verdict,omitempty"`
}

// TeamRoomRPC is the snapshot a team room renders.
type TeamRoomRPC struct {
	Agents  []TeamAgentRPC `json:"agents"`
	Runs    []TeamRunRPC   `json:"runs"`
	Cards   []TeamCardRPC  `json:"cards"`
	Events  []TeamEventRPC `json:"events"`
	Columns []string       `json:"columns"`
	// Shared reports whether the room sees other processes through the hub.
	Shared bool `json:"shared"`
	// BoardError carries the reason the board could not be read, so a
	// damaged board file is shown and never taken for an empty one.
	BoardError string `json:"board_error,omitempty"`
}

// Errors of the team room actions.
var (
	ErrTeamRecipient = errors.New("team room: recipient must not be empty")
	ErrTeamText      = errors.New("team room: message must not be empty")
	ErrTeamCard      = errors.New("team room: card not found")
)

// teamRoomSources are the three stores a snapshot reads. Tests replace them.
type teamRoomSources struct {
	runs    *runs.Registry
	mail    *mail.Registry
	board   *board.Store
	remote  func() []remoteAgentRun
	journal func() []squadMailEntry
	shared  func() bool
}

func defaultTeamRoomSources() teamRoomSources {
	return teamRoomSources{
		runs:    runs.Default(),
		mail:    squadMailBus(),
		board:   board.Default(),
		remote:  listRemoteAgentRuns,
		journal: squadMailJournal.snapshot,
		shared:  mailBridgeActive.Load,
	}
}

// teamRoster caches the agent catalog between snapshots.
type teamRoster struct {
	mu     sync.Mutex
	agents []TeamAgentRPC
	at     time.Time
}

// TeamRoomRPC returns the current snapshot of the squad.
func (cli *ChatCLI) TeamRoomRPC() TeamRoomRPC {
	return buildTeamRoom(defaultTeamRoomSources(), cli.teamRoomRoster())
}

// TeamRoomSendRPC sends a message from the user to an agent, optionally
// about a card. The recipient reads it at its next turn.
func (cli *ChatCLI) TeamRoomSendRPC(to, cardID, text string) (TeamEventRPC, error) {
	return teamRoomSend(defaultTeamRoomSources(), to, cardID, text)
}

// TeamRoomCancelRunRPC asks a run to stop: at once when this process owns
// it, through the hub when another one does. It reports whether the request
// reached a running run.
func (cli *ChatCLI) TeamRoomCancelRunRPC(runID string) bool {
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return false
	}
	if runs.Default().Cancel(runID) {
		return true
	}
	return requestRemoteAgentRunCancel(runID)
}

func teamRoomSend(src teamRoomSources, to, cardID, text string) (TeamEventRPC, error) {
	to = strings.TrimSpace(to)
	text = strings.TrimSpace(text)
	cardID = strings.TrimSpace(cardID)
	if to == "" {
		return TeamEventRPC{}, ErrTeamRecipient
	}
	if text == "" {
		return TeamEventRPC{}, ErrTeamText
	}
	if cardID != "" {
		if _, err := src.board.Get(cardID); err != nil {
			return TeamEventRPC{}, ErrTeamCard
		}
	}
	msg, err := src.mail.Send(teamRoomUser, to, cardID, text)
	if err != nil {
		return TeamEventRPC{}, err
	}
	return mailEvent(msg, false, false), nil
}

// teamRoomRoster lists the agents the squad can dispatch: the built-in
// specialists and the ones the user defined. The list is rebuilt from the
// agent definitions at most once per teamRoomRosterTTL.
func (cli *ChatCLI) teamRoomRoster() []TeamAgentRPC {
	cli.teamRoster.mu.Lock()
	defer cli.teamRoster.mu.Unlock()
	if cli.teamRoster.agents != nil && time.Since(cli.teamRoster.at) < teamRoomRosterTTL {
		return cli.teamRoster.agents
	}
	reg := workers.SetupDefaultRegistry()
	if cli.personaHandler != nil {
		logger := cli.logger
		if logger == nil {
			logger = zap.NewNop()
		}
		workers.LoadCustomAgents(reg, cli.personaHandler.GetManager(), logger)
	}
	cli.teamRoster.agents = rosterOf(reg)
	cli.teamRoster.at = time.Now()
	return cli.teamRoster.agents
}

func rosterOf(reg *workers.Registry) []TeamAgentRPC {
	all := reg.All()
	out := make([]TeamAgentRPC, 0, len(all))
	for _, a := range all {
		_, custom := a.(*workers.CustomAgent)
		out = append(out, TeamAgentRPC{
			Name:        string(a.Type()),
			Title:       a.Name(),
			Description: a.Description(),
			Custom:      custom,
			ReadOnly:    a.IsReadOnly(),
			Model:       a.Model(),
			State:       TeamAgentIdle,
		})
	}
	return out
}

// buildTeamRoom joins the sources into one snapshot.
func buildTeamRoom(src teamRoomSources, roster []TeamAgentRPC) TeamRoomRPC {
	room := TeamRoomRPC{Shared: src.shared != nil && src.shared()}
	for _, c := range board.Columns {
		room.Columns = append(room.Columns, string(c))
	}

	room.Runs = teamRuns(src)
	cards, err := src.board.List("")
	if err != nil {
		room.BoardError = err.Error()
	}
	room.Cards = teamCards(cards)
	room.Agents = teamAgents(roster, room.Runs, src.mail.Pending(), cards)

	events := mailEvents(src)
	events = append(events, runEvents(room.Runs)...)
	events = append(events, cardEvents(cards)...)
	sort.SliceStable(events, func(i, j int) bool {
		if events[i].At.Equal(events[j].At) {
			return events[i].ID < events[j].ID
		}
		return events[i].At.Before(events[j].At)
	})
	if len(events) > teamRoomEventCap {
		events = events[len(events)-teamRoomEventCap:]
	}
	room.Events = events

	// A snapshot always carries lists, never null: the page iterates them.
	if room.Agents == nil {
		room.Agents = []TeamAgentRPC{}
	}
	if room.Runs == nil {
		room.Runs = []TeamRunRPC{}
	}
	if room.Cards == nil {
		room.Cards = []TeamCardRPC{}
	}
	if room.Events == nil {
		room.Events = []TeamEventRPC{}
	}
	return room
}

// teamRuns lists the running runs and the latest finished ones, of this
// process and of the others, oldest first.
func teamRuns(src teamRoomSources) []TeamRunRPC {
	local := src.runs.All(teamRoomRecentRuns)
	out := make([]TeamRunRPC, 0, len(local))
	seen := make(map[string]bool, len(local))
	for _, info := range local {
		seen[info.ID] = true
		out = append(out, teamRun(info, false, false))
	}
	if src.remote != nil {
		for _, r := range src.remote() {
			if seen[r.Info.ID] {
				continue
			}
			seen[r.Info.ID] = true
			out = append(out, teamRun(r.Info, true, r.Stale))
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].StartedAt.Before(out[j].StartedAt) })
	return out
}

func teamRun(info runs.Info, remote, stale bool) TeamRunRPC {
	return TeamRunRPC{
		ID:        info.ID,
		ParentID:  info.ParentID,
		Kind:      string(info.Kind),
		Agent:     info.Agent,
		Task:      info.Task,
		Origin:    info.Origin,
		Status:    string(info.Status),
		Turn:      info.Turn,
		MaxTurns:  info.MaxTurns,
		Action:    info.Action,
		ToolCalls: info.ToolCalls,
		StartedAt: info.StartedAt,
		EndedAt:   info.EndedAt,
		Error:     info.Err,
		Remote:    remote,
		Stale:     stale,
	}
}

func teamCards(cards []board.Card) []TeamCardRPC {
	out := make([]TeamCardRPC, 0, len(cards))
	for _, c := range cards {
		out = append(out, TeamCardRPC{
			ID:        c.ID,
			Title:     c.Title,
			Column:    string(c.Column),
			Assignee:  c.Assignee,
			Notes:     len(c.Notes),
			Runs:      strings.Join(c.RunIDs, ","),
			UpdatedAt: c.UpdatedAt,
		})
	}
	return out
}

// teamAgents fills the roster with what each agent is doing. An agent that
// runs without being in the catalog (a definition removed while it works, or
// one only another process knows) is added, so nothing that works is hidden.
func teamAgents(roster []TeamAgentRPC, runList []TeamRunRPC, pending map[string]int, cards []board.Card) []TeamAgentRPC {
	out := make([]TeamAgentRPC, len(roster))
	copy(out, roster)
	index := make(map[string]int, len(out))
	for i, a := range out {
		index[strings.ToLower(a.Name)] = i
	}
	slot := func(name string) *TeamAgentRPC {
		key := strings.ToLower(strings.TrimSpace(name))
		if key == "" {
			return nil
		}
		i, ok := index[key]
		if !ok {
			out = append(out, TeamAgentRPC{Name: key, Title: name, State: TeamAgentIdle})
			i = len(out) - 1
			index[key] = i
		}
		return &out[i]
	}

	for _, r := range runList {
		if r.Status != string(runs.StatusRunning) || r.Stale {
			continue
		}
		a := slot(r.Agent)
		if a == nil {
			continue
		}
		a.ActiveRuns++
		// The newest running run is the one the agent shows.
		a.State = TeamAgentWorking
		a.RunID, a.Task, a.Action, a.Turn, a.MaxTurns = r.ID, r.Task, r.Action, r.Turn, r.MaxTurns
	}
	for name, n := range pending {
		if a := slot(name); a != nil {
			a.PendingMail = n
		}
	}
	for _, c := range cards {
		if c.Column == board.ColDone || c.Assignee == "" {
			continue
		}
		if a := slot(c.Assignee); a != nil {
			a.OpenCards++
		}
	}
	return out
}

// mailEvents lists the squad mail: what the hub recorded, joined with what
// this process sent or received and the hub has not echoed back yet.
func mailEvents(src teamRoomSources) []TeamEventRPC {
	var out []TeamEventRPC
	seen := make(map[string]bool)
	if src.journal != nil {
		for _, e := range src.journal() {
			seen[e.Message.ID] = true
			out = append(out, mailEvent(e.Message, e.Delivered, false))
		}
	}
	waiting := make(map[string]bool)
	for name := range src.mail.Pending() {
		for _, m := range src.mail.Peek(name) {
			waiting[m.ID] = true
		}
	}
	for _, m := range src.mail.Recent(0) {
		if seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		out = append(out, mailEvent(m, !waiting[m.ID], false))
	}
	return out
}

func mailEvent(m mail.Message, delivered, remote bool) TeamEventRPC {
	return TeamEventRPC{
		ID:        m.ID,
		Kind:      TeamEventMail,
		At:        m.At,
		From:      m.From,
		To:        m.To,
		Text:      m.Text,
		CardID:    m.CardID,
		Delivered: delivered,
		Remote:    remote,
		MailKind:  m.Kind,
		ReplyTo:   m.ReplyTo,
		Verdict:   m.Verdict,
	}
}

// runEvents turns each run into its start and, once over, its end. The start
// names who asked for the work: the agent of the parent run, or where the
// run came from when it has no parent.
func runEvents(runList []TeamRunRPC) []TeamEventRPC {
	agentOf := make(map[string]string, len(runList))
	for _, r := range runList {
		agentOf[r.ID] = r.Agent
	}
	out := make([]TeamEventRPC, 0, 2*len(runList))
	for _, r := range runList {
		// An agent answering a question is on the timeline as the question
		// and its answer; the run itself shows in the work tree.
		if r.Kind == string(runs.KindConsult) {
			continue
		}
		from := agentOf[r.ParentID]
		if from == "" {
			from = r.Origin
		}
		out = append(out, TeamEventRPC{
			ID:     r.ID + ":start",
			Kind:   TeamEventRunStart,
			At:     r.StartedAt,
			From:   from,
			To:     r.Agent,
			Text:   r.Task,
			RunID:  r.ID,
			Status: string(runs.StatusRunning),
			Remote: r.Remote,
		})
		if r.EndedAt.IsZero() {
			continue
		}
		out = append(out, TeamEventRPC{
			ID:     r.ID + ":end",
			Kind:   TeamEventRunEnd,
			At:     r.EndedAt,
			From:   r.Agent,
			Text:   r.Error,
			RunID:  r.ID,
			Status: r.Status,
			Remote: r.Remote,
		})
	}
	return out
}

// cardEvents turns the history of each card into timeline entries.
func cardEvents(cards []board.Card) []TeamEventRPC {
	var out []TeamEventRPC
	for _, c := range cards {
		// The column a card was created in is where its first move left from.
		first := c.Column
		if len(c.History) > 0 {
			first = c.History[0].From
		}
		out = append(out, TeamEventRPC{
			ID:        c.ID + ":new",
			Kind:      TeamEventCardNew,
			At:        c.CreatedAt,
			To:        c.Assignee,
			CardID:    c.ID,
			CardTitle: c.Title,
			Column:    string(first),
		})
		for i, t := range c.History {
			out = append(out, TeamEventRPC{
				ID:        c.ID + ":move:" + strconv.Itoa(i),
				Kind:      TeamEventCardMove,
				At:        t.At,
				From:      t.By,
				CardID:    c.ID,
				CardTitle: c.Title,
				Status:    string(t.From),
				Column:    string(t.To),
			})
		}
		for i, n := range c.Notes {
			out = append(out, TeamEventRPC{
				ID:        c.ID + ":note:" + strconv.Itoa(i),
				Kind:      TeamEventCardNote,
				At:        n.At,
				From:      n.Author,
				Text:      n.Text,
				CardID:    c.ID,
				CardTitle: c.Title,
			})
		}
	}
	return out
}
