/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cmd

import (
	"context"
	"net/http"

	"github.com/diillson/chatcli/cli"
	"github.com/diillson/chatcli/cli/agentevents"
	"github.com/diillson/chatcli/cli/rpcserve"
	"github.com/diillson/chatcli/cli/webui"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/version"
)

// The methods below complete webui.Backend on the shared RPC backend, so
// the browser drives the same engine, sessions and continuity MCP and ACP
// do. Everything else webui.Backend needs already exists for those surfaces.

var _ webui.Backend = (*rpcBackend)(nil)
var _ webui.SessionBinder = (*rpcBackend)(nil)
var _ webui.TeamRoom = (*rpcBackend)(nil)
var _ webui.TeamManager = (*rpcBackend)(nil)
var _ webui.Views = (*rpcBackend)(nil)

// Defaults are the provider and model a turn uses when it names none.
func (b *rpcBackend) Defaults() (string, string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.provider, b.model
}

// SetDefaults changes the route for the turns that follow. Empty values
// keep the current ones.
func (b *rpcBackend) SetDefaults(provider, model string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if provider != "" {
		b.provider = provider
	}
	if model != "" {
		b.model = model
	}
}

func attachmentsOf(o webui.TurnOptions) *cli.TurnAttachments {
	if len(o.Images) == 0 && len(o.Documents) == 0 {
		return nil
	}
	att := &cli.TurnAttachments{}
	for _, img := range o.Images {
		att.Images = append(att.Images, models.ImageContent{MediaType: img.MediaType, Data: img.Data, FileName: img.Name})
	}
	for _, d := range o.Documents {
		att.Documents = append(att.Documents, models.DocumentContent{MediaType: models.PDFMediaType, Data: d.Data, FileName: d.Name})
	}
	return att
}

func (b *rpcBackend) routeOf(o webui.TurnOptions) (string, string) {
	provider, model := o.Provider, o.Model
	dp, dm := b.Defaults()
	if provider == "" {
		provider = dp
	}
	if model == "" && provider == dp {
		model = dm
	}
	return provider, model
}

// Chat runs a chat turn through the full pipeline with the reply streamed
// to the sink; history and continuity are handled like PromptWith.
func (b *rpcBackend) Chat(ctx context.Context, session, text string, o webui.TurnOptions, sink cli.ChunkSink) (string, error) {
	if !b.HasLLM() {
		return "", errNoLLM
	}
	if b.cli == nil {
		return "", errCLIUnavailable
	}
	b.refreshBound(session)
	b.mu.Lock()
	hist := append([]models.Message(nil), b.sessions[session]...)
	b.mu.Unlock()

	provider, model := b.routeOf(o)
	turn, err := b.cli.RunChatTurnRPC(ctx, session, text, hist, cli.RPCChatOpts{Provider: provider, Model: model, Attachments: attachmentsOf(o), Stream: sink, Handoff: o.HandoffOut != nil})
	if err != nil {
		return "", err
	}
	if o.HandoffOut != nil {
		*o.HandoffOut = turn.HandoffTask
	}
	newHist := capHistory(turn.History, historyCap(true))
	b.mu.Lock()
	b.sessions[session] = newHist
	b.mu.Unlock()
	b.autosaveSession(session, newHist)
	b.writeThrough(session, newHist)
	b.recordTurn(session, hist, newHist, webui.TurnRecord{Mode: "chat", Text: text, Options: o})
	return turn.Reply, nil
}

// RunAgent drives the agent loop with structured events on the sink.
func (b *rpcBackend) RunAgent(ctx context.Context, session, task string, o webui.TurnOptions, events agentevents.Sink) (string, error) {
	if b.cli == nil {
		return "", errCLIUnavailable
	}
	provider, model := b.routeOf(o)
	att := attachmentsOf(o)
	b.refreshBound(session)
	before := b.liveHistory(session)
	reply, err := b.runLoopSession(session, func(ro cli.RPCRunOpts) (string, error) {
		ro.Attachments = att
		return b.cli.RunAgentRPC(ctx, task, ro)
	}, rpcserve.RunOpts{Provider: provider, Model: model, Events: events})
	b.recordTurn(session, before, b.liveHistory(session), webui.TurnRecord{Mode: "agent", Text: task, Options: o})
	return reply, err
}

// RunCoder drives the coder loop with structured events on the sink.
func (b *rpcBackend) RunCoder(ctx context.Context, session, task string, o webui.TurnOptions, events agentevents.Sink) (string, error) {
	if b.cli == nil {
		return "", errCLIUnavailable
	}
	provider, model := b.routeOf(o)
	att := attachmentsOf(o)
	b.refreshBound(session)
	before := b.liveHistory(session)
	reply, err := b.runLoopSession(session, func(ro cli.RPCRunOpts) (string, error) {
		ro.Attachments = att
		return b.cli.RunCoderRPC(ctx, task, ro)
	}, rpcserve.RunOpts{Provider: provider, Model: model, Events: events})
	b.recordTurn(session, before, b.liveHistory(session), webui.TurnRecord{Mode: "coder", Text: task, Options: o})
	return reply, err
}

// BoundSession implements webui.SessionBinder: the saved session the live
// session is bound to, "" when loose.
func (b *rpcBackend) BoundSession(session string) string { return b.boundName(session) }

// Commands lists the slash commands the browser may run: the ACP surface
// plus the page's own (see cli/web_support.go for why they stay apart).
func (b *rpcBackend) Commands() []rpcserve.CommandInfo {
	if b.cli == nil {
		return nil
	}
	infos := b.cli.ListWebCommands()
	out := make([]rpcserve.CommandInfo, 0, len(infos))
	for _, c := range infos {
		out = append(out, rpcserve.CommandInfo{Name: c.Name, Description: c.Description, InputHint: c.InputHint})
	}
	return out
}

// SessionCatalog lists the saved sessions, newest first.
func (b *rpcBackend) SessionCatalog() []cli.SessionSummaryRPC {
	if b.cli == nil {
		return nil
	}
	return b.cli.SessionCatalogRPC()
}

// SessionMessages pages through one saved session.
func (b *rpcBackend) SessionMessages(name string, offset, limit int) ([]models.Message, int, error) {
	if b.cli == nil {
		return nil, 0, errCLIUnavailable
	}
	return b.cli.SessionMessagesRPC(name, offset, limit)
}

// Status is the header and settings data of the page.
func (b *rpcBackend) Status() webui.Status {
	provider, model := b.Defaults()
	st := webui.Status{Version: version.GetCurrentVersion().Version, Provider: provider, Model: model}
	if b.cli == nil {
		return st
	}
	st.PolicyMode = b.cli.PolicyModeLabel()
	st.MaxTokens = b.cli.MaxTokensRPC()
	if snap, ok := b.cli.CostSnapshotRPC(); ok {
		st.Cost = &snap
		st.DailySpentUSD, st.DailyLimitUSD = b.cli.DailyBudgetRPC()
		st.BudgetBlocked = b.cli.BudgetBlockedRPC()
	}
	st.MCP = b.cli.MCPStatusRPC()
	return st
}

var _ webui.Controls = (*rpcBackend)(nil)

// SetMCPServer starts or stops one MCP server, as /mcp start|stop does.
func (b *rpcBackend) SetMCPServer(name string, on bool) error {
	if b.cli == nil {
		return errCLIUnavailable
	}
	return b.cli.SetMCPServerRunningRPC(name, on)
}

// SkillState lists the pinned and the manual-only skills.
func (b *rpcBackend) SkillState() (pinned, manualOnly []string) {
	if b.cli == nil {
		return nil, nil
	}
	return b.cli.WebSkillStateRPC()
}

// SetSkillPinned pins or unpins a skill, as /skill pin|unpin does.
func (b *rpcBackend) SetSkillPinned(name string, on bool) error {
	if b.cli == nil {
		return errCLIUnavailable
	}
	return b.cli.SetSkillPinnedRPC(name, on)
}

// Complete completes a slash command line with the REPL's completer.
func (b *rpcBackend) Complete(line string) []webui.Completion {
	if b.cli == nil {
		return nil
	}
	items := b.cli.WebCompleteRPC(line)
	out := make([]webui.Completion, 0, len(items))
	for _, c := range items {
		out = append(out, webui.Completion{Text: c.Text, Description: c.Description})
	}
	return out
}

// TeamRoom is the snapshot of the squad: agents, runs, cards and the
// timeline of what they tell each other. Without an engine there is no
// squad, and the room is empty.
func (b *rpcBackend) TeamRoom() cli.TeamRoomRPC {
	if b.cli == nil {
		return cli.TeamRoomRPC{Agents: []cli.TeamAgentRPC{}, Runs: []cli.TeamRunRPC{}, Cards: []cli.TeamCardRPC{}, Events: []cli.TeamEventRPC{}}
	}
	return b.cli.TeamRoomRPC()
}

// TeamSend sends a message from the user to an agent.
func (b *rpcBackend) TeamSend(to, cardID, text string) (cli.TeamEventRPC, error) {
	if b.cli == nil {
		return cli.TeamEventRPC{}, errNoLLM
	}
	return b.cli.TeamRoomSendRPC(to, cardID, text)
}

// TeamCancelRun asks a run to stop, in this process or another.
func (b *rpcBackend) TeamCancelRun(runID string) bool {
	return b.cli != nil && b.cli.TeamRoomCancelRunRPC(runID)
}

// HasBotDesk reports whether the page can manage bots: there is an engine
// and its scheduler is on.
func (b *rpcBackend) HasBotDesk() bool {
	return b.cli != nil && b.cli.HasBotDesk()
}

// BotDesk runs one operation of the bots page.
func (b *rpcBackend) BotDesk(ctx context.Context, verb, argsJSON string) (string, error) {
	if b.cli == nil {
		return "", errNoLLM
	}
	return b.cli.BotDeskRPC(ctx, verb, argsJSON)
}

// Views lists the live views the page can frame. Without an engine there is
// nothing behind any of them.
func (b *rpcBackend) Views() []cli.WebViewRPC {
	if b.cli == nil {
		return []cli.WebViewRPC{}
	}
	return b.cli.WebViewsRPC()
}

// SwitchView turns a view on or off, as its command does.
func (b *rpcBackend) SwitchView(ctx context.Context, id string, on bool) error {
	if b.cli == nil {
		return errCLIUnavailable
	}
	return b.cli.SwitchWebViewRPC(ctx, id, on)
}

// ViewHandler serves the views' pages for the web server.
func (b *rpcBackend) ViewHandler(base, host, token string) http.Handler {
	if b.cli == nil {
		return nil
	}
	return b.cli.WebViewHandler(cli.WebViewMount{Base: base, Host: host, Token: token, History: b.liveHistory})
}

// The methods below change the squad from the team room. Without an engine
// there is no agent store and no board to change.

func (b *rpcBackend) TeamAgent(name string) (cli.TeamAgentDefRPC, error) {
	if b.cli == nil {
		return cli.TeamAgentDefRPC{}, cli.ErrTeamNoAgents
	}
	return b.cli.TeamAgentRPC(name)
}

func (b *rpcBackend) TeamAgentSave(def cli.TeamAgentDefRPC, create bool) (cli.TeamAgentDefRPC, error) {
	if b.cli == nil {
		return cli.TeamAgentDefRPC{}, cli.ErrTeamNoAgents
	}
	return b.cli.TeamAgentSaveRPC(def, create)
}

func (b *rpcBackend) TeamAgentDelete(name string) error {
	if b.cli == nil {
		return cli.ErrTeamNoAgents
	}
	return b.cli.TeamAgentDeleteRPC(name)
}

// TeamAgentDraft asks the default model for an agent definition. The call
// is on its own: it reads and writes no session.
func (b *rpcBackend) TeamAgentDraft(ctx context.Context, idea string) (cli.TeamAgentDefRPC, error) {
	if b.cli == nil || !b.HasLLM() {
		return cli.TeamAgentDefRPC{}, errNoLLM
	}
	provider, model := b.Defaults()
	llm, err := b.manager().GetClient(provider, model)
	if err != nil {
		return cli.TeamAgentDefRPC{}, err
	}
	prompt := cli.TeamAgentDraftPrompt(idea)
	reply, err := llm.SendPrompt(ctx, prompt, []models.Message{{Role: "user", Content: prompt}}, 0)
	if err != nil {
		return cli.TeamAgentDefRPC{}, err
	}
	return cli.ParseTeamAgentDraft(reply)
}

func (b *rpcBackend) TeamCardCreate(title, description, assignee string) (cli.TeamCardRPC, error) {
	if b.cli == nil {
		return cli.TeamCardRPC{}, cli.ErrTeamNoAgents
	}
	return b.cli.TeamCardCreateRPC(title, description, assignee)
}

func (b *rpcBackend) TeamCardUpdate(id string, change cli.TeamCardChangeRPC) (cli.TeamCardRPC, error) {
	if b.cli == nil {
		return cli.TeamCardRPC{}, cli.ErrTeamNoAgents
	}
	return b.cli.TeamCardUpdateRPC(id, change)
}
