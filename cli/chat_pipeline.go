/*
 * ChatCLI - Chat-mode request pipeline helpers
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 *
 * processLLMRequest used to host the whole chat-mode pipeline inline, which
 * pushed its cyclomatic complexity well above the project's Quality Gate
 * budget. The helpers in this file extract each pipeline phase so the main
 * function can be read top-to-bottom as an orchestrator and so each phase
 * can be unit-tested independently.
 *
 * The split mirrors the conceptual phases the chat turn actually goes
 * through, in order:
 *
 *   1. assembleChatSystemPrompt — build the structured system prompt
 *      (workspace, contexts, manual + pinned + auto skills, MCP, K8s),
 *      and the model/effort hints derived from the active skills.
 *   2. buildChatTempHistory     — splice the new system message into the
 *      conversation history without mutating cli.history.
 *   3. resolveActiveClient      — honor any skill model hint, with a
 *      user-visible notice when the swap is cross-provider.
 *   4. applyChatEffortHint      — attach the reasoning-effort hint to
 *      ctx so the provider can opt into extended thinking.
 *   5. executeLLMTurn           — send the prompt (streaming if the client
 *      supports it, buffered otherwise).
 *   6. handleChatTurnResult     — append history, record cost, render.
 */
package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/diillson/chatcli/cli/agent"
	"github.com/diillson/chatcli/cli/agent/quality"
	"github.com/diillson/chatcli/cli/ctxmgr"
	"github.com/diillson/chatcli/cli/workspace/memory"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/llm/catalog"
	"github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/pkg/persona"
	"github.com/diillson/chatcli/pkg/pulse"
	"github.com/diillson/chatcli/pkg/textfold"
	"go.uber.org/zap"
)

// chatSystemAssembly is the result of assembling the system prompt for a
// single chat turn. Caller passes it on to history construction and to the
// model resolver. The *Hit and filePaths fields are diagnostic only —
// emitted to debug logs and consumed by tests.
type chatSystemAssembly struct {
	parts    []models.ContentBlock
	sections []promptSection // parallel labels for /context status
	// turnContext holds the per-turn volatile blocks (recall, skills,
	// channels, watcher, date). They never enter the system message: they
	// ride as a flagged user-role message right before the user's turn,
	// so the system prompt stays byte-stable and the provider prefix cache
	// keeps hitting (see models.TurnContextMessage).
	turnContext []models.ContentBlock
	modelHint   string
	effort      client.SkillEffort
	pinnedHit   int
	autoHit     int
	manualHit   bool
	filePaths   []string
}

// assembleChatSystemPrompt builds every structured system-prompt block for a
// chat-mode turn, ordered most-stable-first so the cache_control:ephemeral
// breakpoints sit on a CONTIGUOUS prefix the provider can serve as warm-cache
// reads. Every per-turn-volatile block is pushed AFTER the last cached
// breakpoint and carries NO hint, so it can never invalidate a stable prefix
// above it.
//
// Anthropic caches by prefix: a breakpoint only hits when every byte before
// it is identical to a prior request. A volatile block placed early (e.g. the
// hint-driven memory block, or the wall-clock timestamp) therefore poisons
// every cached block below it — paying cache-creation cost each turn while
// never earning a read. Hence the split:
//
//	── Stable cached prefix (warm-cache reads across turns) ──
//	Part 0  — mode-awareness banner + language directive
//	Part 1  — attached `/context` entries (per session)
//	Part 2  — pinned skills (`/skill pin`) — stable across turns
//	Part 3  — MCP tools catalog (name+description only)
//	── Volatile suffix (no cache hint; changes per turn) ──
//	Part 4  — workspace context (SOUL/USER/RULES + MEMORY digest/retrieval + graph card)
//	Part 5  — manually invoked skill (`/<skill-name>`) — consumed once
//	Part 6  — auto-activated skills (triggers + path globs)
//	Part 7  — MCP channel messages (push ring)
//	Part 8  — K8s watcher context
//	Part 8b — proactive memory auto-recall (index mode only)
//	Part 8c — proactive session recall
//	Part 9  — dynamic context (wall-clock time + cwd disambiguation)
//
// The function also captures the skill model/effort hints so the caller can
// route the turn to the right provider/model.
func (cli *ChatCLI) assembleChatSystemPrompt(
	ctx context.Context, userInput, additionalContext string,
) chatSystemAssembly {
	var out chatSystemAssembly

	// Resolve skills up front: this produces the model/effort hints AND the
	// content blocks, which are emitted in different cache regions below
	// (pinned in the stable prefix, manual + auto in the volatile suffix).
	manualSkill, manualSkillArgs := cli.consumePendingManualSkill()
	out.manualHit = manualSkill != nil
	pinned, autoActivated, filePaths := cli.resolveSkillsForTurn(userInput, additionalContext)
	out.pinnedHit = len(pinned)
	out.autoHit = len(autoActivated)
	out.filePaths = filePaths
	out.modelHint, out.effort = cli.pickSkillHints(pinned, autoActivated, filePaths)
	if manualSkill != nil {
		applyManualSkillHints(manualSkill, &out.modelHint, &out.effort)
	}
	// Slash-command hints outrank everything: the user invoked the command
	// explicitly, and its frontmatter routing is part of that contract.
	if m, e := cli.consumePendingCommandHints(); m != "" || e != "" {
		if m != "" {
			out.modelHint = m
		}
		if e != "" {
			out.effort = client.NormalizeEffort(e)
		}
	}
	// The allowed-tools overlay only means something to the agent/coder
	// security gate; on a chat turn it must be discarded here or it would
	// leak into whatever /coder run the user starts next.
	if leaked := cli.consumePendingCommandToolScope(); len(leaked) > 0 {
		cli.logger.Debug("discarding slash-command tool scope on chat turn",
			zap.Int("allowed_tools", len(leaked)))
	}

	// ── Stable cached prefix ──
	// The prefix budget (prompt_budget.go) sizes the sections that can
	// grow without bound — attachments, digests, skills — against the
	// window, degrading in the declared order: skills → digests → attach.
	budget := cli.newPrefixBudget(cli.Provider, cli.Model)
	cli.applyRetrievedBudget(budget)
	mode := cli.modeAndLanguagePart()
	out.add("mode", mode) // Part 0
	budget.spend(len(mode.Text))
	// Part 0b — the turn-independent half of the workspace context
	// (bootstrap files, memory index, knowledge-graph card). Identical on
	// every turn of a session, so it belongs in the cached prefix; it used
	// to ride in the per-turn block and was re-sent whole on every request.
	if part, ok := cli.workspaceStablePart(ctx); ok {
		out.add("workspace_stable", part)
		budget.spend(len(part.Text))
	}
	// Attachments are measured raw first so the skill budget knows what is
	// left; they fold only when even bodiless skills would not fit.
	attachedRaw := cli.attachedContextParts()
	attachedChars := 0
	for _, p := range attachedRaw {
		attachedChars += len(p.Text)
	}
	skillBudget := 0
	if attachedChars < budget.remaining() {
		skillBudget = budget.remaining() - attachedChars
		if skillBudget > skillInjectBudget() {
			skillBudget = skillInjectBudget()
		}
	}
	attached := attachedRaw
	if attachedChars > budget.remaining() {
		attached = cli.attachedContextPartsBudgeted(budget)
	}
	out.add("attached", attached...) // Part 1
	for _, p := range attached {
		budget.spend(len(p.Text))
	}
	if skillBudget < skillInjectBudget() && len(pinned)+len(autoActivated) > 0 {
		budget.noteDegraded("skills")
	}
	skillsFor := skillDelivery{Parent: pulse.ParentFrom(ctx), Turn: -1, At: skillAtChatTurn, FixedWhy: skillWhyPinned}
	if block, ok := pinnedSkillBlockObserved(pinned, skillBudget, skillsFor.observer(), cli.chatSkillFiles()); ok { // Part 2
		out.add("skills_pinned", block)
		budget.spend(len(block.Text))
	}
	if part, ok := cli.mcpToolsPart(); ok { // Part 3
		out.add("mcp_tools", part)
		budget.spend(len(part.Text))
	}

	// ── Volatile suffix (no cache hints) ──
	// Hints are shared by the workspace retrieval (Part 4) and the proactive
	// recall blocks (Parts 8b/8c) — computed once per turn, from recent
	// history PLUS the current input. History alone left the first turn of a
	// fresh session hintless — exactly when proactive recall matters most.
	hints := cli.turnHints(userInput)
	if part, ok := cli.workspaceTurnPart(ctx, userInput, hints); ok { // Part 4
		out.addTurn("workspace_memory", part)
	}
	// Part 4b: semantic /context retrieval (--rag). Query-driven, so it lives
	// here in the volatile zone — never the cached prefix it would otherwise
	// poison for every block after it.
	out.addTurn("retrieved", cli.retrievedContextParts(ctx, userInput)...)
	if manualSkill != nil { // Part 5
		decideSkillUsed(skillsFor.Parent, -1, skillAtChatTurn, skillWhyManual, manualSkill)
		if block := renderManualSkillBlock(manualSkill, manualSkillArgs); block != "" {
			out.addTurn("skill_manual", models.ContentBlock{Type: "text", Text: block})
		}
	}
	autoCuration := cli.chatSkillCuration(skillBudget)
	skillsFor.FixedWhy = skillWhyMatched
	skillsFor.Why = func(s *persona.Skill) (string, map[string]string) { return skillMatch(s, userInput, filePaths) }
	autoCuration.Observe = skillsFor.observer()
	if block, inlined := autoSkillBlockCurated(autoActivated, autoCuration); block.Text != "" { // Part 6
		out.addTurn("skills_auto", block)
		cli.rememberInjectedSkillBodies(inlined)
	}
	if part, ok := cli.mcpChannelPart(); ok { // Part 7
		out.addTurn("mcp_channels", part)
	}
	if part, ok := cli.watcherContextPart(); ok { // Part 8
		out.addTurn("watcher", part)
	}
	// Part 8b: proactive memory auto-recall — top hint-matching facts, only
	// meaningful in index mode (full mode already pushes the whole
	// retrieval). Mirrors the agent/coder wiring; own env gate inside.
	memMode := cli.chatEffectiveMemoryMode()
	decideMemoryMode(ctx, loadMemoryMode(), memMode)
	if memMode == memModeIndex {
		if ar := cli.memoryAutoRecallBlockCtx(ctx, hints, userInput); ar != "" {
			out.addTurn("memory_recall", models.ContentBlock{Type: "text", Text: ar})
		}
	}
	// Part 8c: proactive SESSION recall (own gate, orthogonal to the memory
	// mode — saved sessions are a layer neither "index" nor "full" injects).
	// The current turn's input is the reference text: unlike agent mode, the
	// user message is not yet in cli.history at assembly time. Chat variant
	// header: chat has no @session tool, so the model surfaces the pointer
	// to the user instead of pulling.
	if sr := cli.chatSessionAutoRecallBlock(hints, userInput); sr != "" {
		out.addTurn("session_recall", models.ContentBlock{Type: "text", Text: sr})
	}
	if part, ok := cli.dynamicContextPart(); ok { // Part 9
		out.addTurn("dynamic", part)
	}
	cli.promptBreakdowns.recordDegraded("chat", budget.Degraded(), out.sections)
	return out
}

// modeAndLanguagePart returns the Part 0 block — mode-awareness banner
// concatenated with the i18n response-language directive and the
// persistent-memory bootstrap card. Always cacheable: the card is a
// session-start snapshot (memory_bootstrap.go), byte-stable across turns.
func (cli *ChatCLI) modeAndLanguagePart() models.ContentBlock {
	// Output-token reduction: the verbosity directive is a static string per
	// level, so appending it keeps this Part 0 block cacheable.
	// Attended REPL only: the model proposes the switch to coder mode and
	// the user confirms at the prompt (coder_handoff.go). The banner's
	// redirect rule gives way to the handoff rule and the handoff
	// instruction follows the banner directly, so the model reads one
	// consistent rule. Static text either way, so the block stays
	// cacheable; headless surfaces keep the exact previous bytes.
	text := ChatModeSystemHint
	if cli.coderHandoffActive() {
		text = chatModeBanner(true) + coderHandoffInstruction
	}
	text += "\n" + i18n.T("ai.response_language") + verbosityDirectiveBlock()
	// Where the session is rooted and how to read a relative path against
	// it is fixed for the whole session, so it belongs in the cached
	// prefix. It used to ride in the per-turn context message, which paid
	// for the same paragraph again on every request.
	if cli.contextBuilder != nil {
		if dir := cli.contextBuilder.BuildWorkspaceDirective(); dir != "" {
			text += "\n\n" + dir
		}
	}
	if card := cli.memoryBootstrapCardChat(); card != "" {
		text += "\n\n" + card
	}
	return models.ContentBlock{
		Type:         "text",
		Text:         text,
		CacheControl: &models.CacheControl{Type: "ephemeral"},
	}
}

// workspaceStablePart is the half of the workspace context that does not
// change with the question: bootstrap files, the memory index, and the
// knowledge-graph card. It carries a cache hint and is memoized for the
// conversation — see ChatCLI.workspaceStableMemo for why the freeze is what
// makes caching it worthwhile.
func (cli *ChatCLI) workspaceStablePart(ctx context.Context) (models.ContentBlock, bool) {
	mode := cli.chatEffectiveMemoryMode()
	recallHint := ""
	if mode == memModeIndex {
		recallHint = chatMemoryRecallHint
	}
	stable := cli.workspaceStableText(ctx, mode, recallHint)
	if stable == "" {
		return models.ContentBlock{}, false
	}
	return cachedTextBlock(stable), true
}

// workspaceStableText is the shared turn-independent workspace text, memoized
// for the conversation. Chat and agent/coder both place it in their cached
// region; only the surrounding prompt differs.
func (cli *ChatCLI) workspaceStableText(ctx context.Context, mode, recallHint string) string {
	if cli.contextBuilder == nil {
		return ""
	}
	if cli.workspaceStableMemo != nil {
		return *cli.workspaceStableMemo
	}
	stable, _ := cli.contextBuilder.SplitWorkspaceContextMode(ctx, "", nil, nil, mode, recallHint)
	// The graph card is a deterministic map of content, not a retrieval:
	// stable for the session and pull-oriented, so it belongs here.
	if mode != memModeOff {
		stable = joinPromptBlocks(stable, cli.graphIndexBlock())
	}
	cli.workspaceStableMemo = &stable
	return stable
}

// workspaceTurnPart is the remainder that genuinely varies with the turn:
// the rules matched from this turn's hints, and in full memory mode the
// query-driven retrieval. No cache hint — it changes per turn by design.
func (cli *ChatCLI) workspaceTurnPart(ctx context.Context, userInput string, hints []string) (models.ContentBlock, bool) {
	if cli.contextBuilder == nil {
		return models.ContentBlock{}, false
	}
	mode := cli.chatEffectiveMemoryMode()
	recallHint := ""
	if mode == memModeIndex {
		recallHint = chatMemoryRecallHint
	}
	aug := cli.hydeAugmenterFor(quality.LoadFromEnv())
	_, turn := cli.contextBuilder.SplitWorkspaceContextMode(ctx, userInput, hints, aug, mode, recallHint)
	if turn == "" {
		return models.ContentBlock{}, false
	}
	return models.ContentBlock{Type: "text", Text: turn}, true
}

// cachedTextBlock is a text block that carries the prefix cache hint.
func cachedTextBlock(text string) models.ContentBlock {
	return models.ContentBlock{
		Type:         "text",
		Text:         text,
		CacheControl: &models.CacheControl{Type: "ephemeral"},
	}
}

// joinPromptBlocks concatenates non-empty prompt blocks with one blank line,
// so an absent block never leaves stray separators in the prompt.
func joinPromptBlocks(blocks ...string) string {
	parts := make([]string, 0, len(blocks))
	for _, b := range blocks {
		if s := strings.TrimSpace(b); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n\n")
}

// dynamicContextPart emits the time-sensitive context (current wall-clock time
// plus the cwd disambiguation directive). It is the single most volatile block
// — the timestamp changes on every turn by definition — so it is appended last
// and never carries a cache hint. Keeping it out of every cached block is what
// lets the stable prefix above produce warm-cache reads.
func (cli *ChatCLI) dynamicContextPart() (models.ContentBlock, bool) {
	if cli.contextBuilder == nil {
		return models.ContentBlock{}, false
	}
	dyn := cli.contextBuilder.BuildDynamicContext()
	if dyn == "" {
		return models.ContentBlock{}, false
	}
	return models.ContentBlock{Type: "text", Text: dyn}, true
}

// chatEffectiveMemoryMode resolves the memory injection mode a chat turn can
// actually honor. "index" is a pull contract: it only works when the chat
// memory tool exception (chat_memory.go) is active so the model can recall
// the detail behind the digest. With the exception disabled
// (CHATCLI_CHAT_MEMORY=off) chat has no pull path, and starving it of memory
// would be a regression — so "index" degrades to "full" (the historical push
// model). "full" and "off" pass through unchanged.
func (cli *ChatCLI) chatEffectiveMemoryMode() string {
	mode := loadMemoryMode()
	if mode == memModeIndex && !cli.chatMemoryActive() {
		return memModeFull
	}
	return mode
}

// retrieveWorkspaceContext assembles the workspace context for a chat turn,
// honoring the effective memory injection mode. In "index" mode the block
// carries only the compact memory digest plus the recall hint — the chat
// memory tool pulls detail on demand, exactly like agent/coder. HyDE
// augmentation is wired when /config quality has it enabled, matching the
// historical behavior for users on the default "full" mode.
func (cli *ChatCLI) retrieveWorkspaceContext(ctx context.Context, userInput string, hints []string) string {
	mode := cli.chatEffectiveMemoryMode()
	recallHint := ""
	if mode == memModeIndex {
		recallHint = chatMemoryRecallHint
	}
	aug := cli.hydeAugmenterFor(quality.LoadFromEnv())
	return cli.contextBuilder.BuildWorkspaceContextMode(ctx, userInput, hints, aug, mode, recallHint)
}

// recentHistoryHints returns up to three keyword hints extracted from the
// tail of cli.history. Empty slice when history is empty.
func (cli *ChatCLI) recentHistoryHints() []string {
	return cli.turnHints("")
}

// turnHints extracts keyword hints from the tail of cli.history PLUS the
// current (not-yet-appended) user input. The history-only version left the
// very first turn of a fresh session hintless — the user's opening question
// is the only signal that exists at that point, and skipping it made
// [MEMORY AUTO-RECALL] and ambient [SESSION RECALL] structurally mute on
// turn one of every new session.
func (cli *ChatCLI) turnHints(userInput string) []string {
	const hintWindow = 3
	window := hintWindow
	if len(cli.history) < window {
		window = len(cli.history)
	}
	texts := make([]string, 0, window+1)
	for _, msg := range cli.history[len(cli.history)-window:] {
		if msg.IsInjectedContext() {
			continue // injected context is not a hint about what the user wants
		}
		texts = append(texts, msg.Content)
	}
	if s := strings.TrimSpace(userInput); s != "" {
		texts = append(texts, s)
	}
	if len(texts) == 0 {
		return nil
	}
	return memory.ExtractKeywords(texts)
}

// attachedContextParts collects every `/context attach`ed entry for the
// current session and turns each into its own cacheable ContentBlock.
func (cli *ChatCLI) attachedContextParts() []models.ContentBlock {
	return cli.attachedContextPartsBudgeted(nil)
}

// attachedContextPartsBudgeted is attachedContextParts under the prefix
// budget (nil = unbounded): digests shrink and whole-content attachments
// fold into index cards past what remains, recorded as "attached".
func (cli *ChatCLI) attachedContextPartsBudgeted(budget *prefixBudget) []models.ContentBlock {
	sessionID := cli.currentSessionName
	if sessionID == "" {
		sessionID = "default"
	}
	maxChars := 0
	if budget != nil {
		maxChars = budget.remaining()
		if maxChars == 0 {
			maxChars = 1 // fold everything, never "unbounded"
		}
	}
	contextMessages, folded, err := cli.contextHandler.GetManager().BuildPromptMessagesBudgeted(
		sessionID,
		ctxmgr.FormatOptions{
			IncludeMetadata:  true,
			IncludeTimestamp: false,
			Compact:          false,
			Role:             "system",
		},
		maxChars,
	)
	if len(folded) > 0 {
		budget.noteDegraded("attached")
		decideFolded("", 0, folded)
	}
	if err != nil {
		cli.logger.Warn("Erro ao construir mensagens de contexto", zap.Error(err))
		return nil
	}
	out := make([]models.ContentBlock, 0, len(contextMessages))
	for _, msg := range contextMessages {
		out = append(out, models.ContentBlock{
			Type:         "text",
			Text:         msg.Content,
			CacheControl: &models.CacheControl{Type: "ephemeral"},
		})
	}
	return out
}

// retrievedContextParts runs semantic retrieval for any `--rag` attached context
// and returns volatile (uncached) blocks holding only the passages relevant to
// this turn. Volatile because the content is query-driven: placing it in the
// cached prefix would defeat the cache for every block after it. Returns nil when
// no context opted into retrieval or no embedding provider is configured.
func (cli *ChatCLI) retrievedContextParts(ctx context.Context, userInput string) []models.ContentBlock {
	sessionID := cli.currentSessionName
	if sessionID == "" {
		sessionID = "default"
	}
	msgs, err := cli.contextHandler.GetManager().BuildRetrievedContextMessages(ctx, sessionID, userInput)
	if err != nil {
		cli.logger.Warn("Erro ao recuperar contexto semântico", zap.Error(err))
		return nil
	}
	out := make([]models.ContentBlock, 0, len(msgs))
	for _, msg := range msgs {
		out = append(out, models.ContentBlock{Type: "text", Text: msg.Content})
	}
	return out
}

// consumePendingManualSkill reads and clears the manual-skill staging slot.
// Returns (nil, "") when nothing is staged.
func (cli *ChatCLI) consumePendingManualSkill() (*persona.Skill, string) {
	if cli.pendingManualSkill == nil {
		return nil, ""
	}
	skill := cli.pendingManualSkill
	args := cli.pendingManualSkillArgs
	cli.pendingManualSkill = nil
	cli.pendingManualSkillArgs = ""
	return skill, args
}

// resolveSkillsForTurn loads pinned and auto-activated skills for the given
// input. Auto-activated skills are deduplicated against the pinned set so
// nothing is injected twice. Returns the extracted file paths for diagnostics.
func (cli *ChatCLI) resolveSkillsForTurn(
	userInput, additionalContext string,
) (pinned, autoActivated []*persona.Skill, filePaths []string) {
	if cli.personaHandler == nil {
		return nil, nil, nil
	}
	mgr := cli.personaHandler.GetManager()
	if mgr == nil {
		return nil, nil, nil
	}
	if cli.skillHandler != nil {
		pinned = cli.skillHandler.GetPinnedSkills()
	}
	filePaths = extractFilePaths(userInput + " " + additionalContext)
	autoActivated = mgr.FindAutoActivatedSkills(userInput, filePaths)
	autoActivated = dedupAutoAgainstPinned(autoActivated, pinned)
	pulseSkillsActivated("", pulseSkillSourceChat, skillNames(autoActivated)...)
	return pinned, autoActivated, filePaths
}

// pinnedSkillBlock renders the pinned-skills (`/skill pin`) block. Pinned
// skills are stable across turns within a session, so the block lives in the
// cached prefix and carries a cache_control:ephemeral hint. Returns ok=false
// when there are no pinned skills (or they render empty).
func pinnedSkillBlock(pinned []*persona.Skill) (models.ContentBlock, bool) {
	return pinnedSkillBlockLimited(pinned, skillInjectBudget())
}

// pinnedSkillBlockLimited is pinnedSkillBlock under an explicit body budget.
func pinnedSkillBlockLimited(pinned []*persona.Skill, budget int) (models.ContentBlock, bool) {
	return pinnedSkillBlockObserved(pinned, budget, nil, skillFilesOnDisk)
}

// pinnedSkillBlockObserved is pinnedSkillBlockLimited that reports how each
// skill was delivered.
func pinnedSkillBlockObserved(pinned []*persona.Skill, budget int, observe func(skillRendering), files skillFileAccess) (models.ContentBlock, bool) {
	if len(pinned) == 0 {
		return models.ContentBlock{}, false
	}
	block, _ := buildPinnedSkillInjectionBlockCurated(pinned, skillCuration{Budget: budget, Observe: observe, Files: files})
	if block == "" {
		return models.ContentBlock{}, false
	}
	return models.ContentBlock{
		Type:         "text",
		Text:         block,
		CacheControl: &models.CacheControl{Type: "ephemeral"},
	}, true
}

// autoSkillBlock renders the auto-activated skills (triggers + path globs)
// block. Auto-activation is query-driven, so the block is volatile: it carries
// NO cache hint and belongs in the volatile suffix. Returns ok=false when no
// skills auto-activated (or they render empty).
func autoSkillBlock(autoActivated []*persona.Skill) (models.ContentBlock, bool) {
	return autoSkillBlockLimited(autoActivated, skillInjectBudget())
}

// autoSkillBlockLimited is autoSkillBlock under an explicit body budget.
func autoSkillBlockLimited(autoActivated []*persona.Skill, budget int) (models.ContentBlock, bool) {
	block, _ := autoSkillBlockCurated(autoActivated, skillCuration{Budget: budget})
	if block.Text == "" {
		return models.ContentBlock{}, false
	}
	return block, true
}

// autoSkillBlockCurated is autoSkillBlockLimited under a curation policy. It
// returns the bodies it inlined so the session can remember them.
func autoSkillBlockCurated(autoActivated []*persona.Skill, cur skillCuration) (models.ContentBlock, map[string]string) {
	if len(autoActivated) == 0 {
		return models.ContentBlock{}, nil
	}
	block, inlined := buildSkillInjectionBlockCurated(autoActivated, cur)
	if block == "" {
		return models.ContentBlock{}, nil
	}
	return models.ContentBlock{Type: "text", Text: block}, inlined
}

// chatSkillCuration is the policy for a chat turn's auto-activated skills.
//
// De-duplication is armed ONLY when the recovery path is available: without
// context_pull a "you already have it" note would point at a copy the model
// may no longer be able to see after compaction, and a prompt that withholds
// binding guidance is worse than a prompt that repeats it.
func (cli *ChatCLI) chatSkillCuration(budget int) skillCuration {
	cur := skillCuration{Budget: budget, Files: cli.chatSkillFiles()}
	if !cli.chatContextPullActive() {
		return cur
	}
	cur.Recovery = "call context_pull with kind=skill and this skill's name to read its full instructions"
	cur.Injected = cli.skillBodiesInjected
	cur.StillVisible = cli.skillBodyStillInHistory
	return cur
}

// chatSkillFiles is how a chat turn can open a skill's bundled files. Chat
// has no file tools: with context_pull on, a file is read through it; with
// it off the files are not named at all.
func (cli *ChatCLI) chatSkillFiles() skillFileAccess {
	if cli.chatContextPullActive() {
		return skillFilesByPull
	}
	return skillFilesHidden
}

// skillBodyStillInHistory reports whether the body inlined on an earlier
// turn is still part of the conversation the model receives. Checked against
// the live history rather than tracked through every place that can drop it
// (compaction, /clear, /rewind, session load, checkpoint restore): a missed
// site there would silently withhold binding guidance, and this check cannot
// miss one. The probe is the head of the body, which is unique enough in
// practice and costs a substring scan only for skills that already fired.
func (cli *ChatCLI) skillBodyStillInHistory(skill *persona.Skill) bool {
	body := strings.TrimSpace(skill.Content)
	if body == "" {
		return false
	}
	probe := body
	if len(probe) > skillVisibilityProbeChars {
		probe = textfold.Cut(probe, skillVisibilityProbeChars)
	}
	for _, msg := range cli.history {
		if strings.Contains(msg.Content, probe) {
			return true
		}
	}
	return false
}

// skillVisibilityProbeChars is how much of a body identifies it in history.
// Long enough not to collide across skills, short enough to survive a
// trailing trim.
const skillVisibilityProbeChars = 160

// agentSkillCuration is the policy for the agent/coder skills block. Unlike
// chat it always arms: the deferred form cites the skill's source path, and
// both loops have file tools to read it with, so nothing depends on an
// optional exception being enabled.
func (cli *ChatCLI) agentSkillCuration() skillCuration {
	return skillCuration{
		Budget:       skillInjectBudget(),
		Injected:     cli.skillBodiesInjected,
		StillVisible: cli.skillBodyStillInHistory,
		Recovery:     "re-read it from the source path above",
	}
}

// rememberInjectedSkillBodies records the bodies this turn actually inlined.
func (cli *ChatCLI) rememberInjectedSkillBodies(inlined map[string]string) {
	if len(inlined) == 0 {
		return
	}
	if cli.skillBodiesInjected == nil {
		cli.skillBodiesInjected = make(map[string]string, len(inlined))
	}
	for name, fingerprint := range inlined {
		cli.skillBodiesInjected[name] = fingerprint
	}
}

// pickSkillHints resolves model/effort hints across pinned + auto-activated
// skills. Pinned skills come first so they win ties under the
// "first non-empty wins" rule from pickSkillModelAndEffort. filePaths is
// forwarded only to the diagnostic Debug log so operators can see why a
// path-matched skill fired without rerunning the request with --verbose.
func (cli *ChatCLI) pickSkillHints(
	pinned, autoActivated []*persona.Skill,
	filePaths []string,
) (modelHint string, effort client.SkillEffort) {
	merged := append([]*persona.Skill(nil), pinned...)
	merged = append(merged, autoActivated...)
	if len(merged) == 0 {
		return "", client.SkillEffort("")
	}
	model, effortRaw, conflict := pickSkillModelAndEffort(merged)
	if conflict != "" {
		cli.logger.Warn("multiple skills disagree on model; using the first",
			zap.String("losing_skill", conflict),
			zap.String("chosen_model", model))
	}
	normalized := client.NormalizeEffort(effortRaw)
	cli.logger.Debug("skills injected (pinned + auto)",
		zap.Int("pinned", len(pinned)),
		zap.Int("auto", len(autoActivated)),
		zap.Strings("file_paths", filePaths),
		zap.String("skill_model", model),
		zap.String("skill_effort", string(normalized)))
	return model, normalized
}

// applyManualSkillHints lets manual `/<skill-name>` invocation override any
// pinned/auto hint for the current turn. Empty fields on the manual skill
// leave the existing values alone, so the precedence is
// manual > pinned > auto > base.
func applyManualSkillHints(manualSkill *persona.Skill, modelHint *string, effort *client.SkillEffort) {
	if manualSkill == nil {
		return
	}
	if m := strings.TrimSpace(manualSkill.Model); m != "" {
		*modelHint = m
	}
	if e := strings.TrimSpace(manualSkill.Effort); e != "" {
		*effort = client.NormalizeEffort(e)
	}
}

// mcpChannelPart renders the recent push-message ring from connected MCP
// servers. Returns (zero, false) when MCP is not configured or the ring is
// empty for this turn.
func (cli *ChatCLI) mcpChannelPart() (models.ContentBlock, bool) {
	if cli.mcpManager == nil {
		return models.ContentBlock{}, false
	}
	channelCtx := cli.mcpManager.Channels().FormatForPrompt(5)
	if channelCtx == "" {
		return models.ContentBlock{}, false
	}
	return models.ContentBlock{Type: "text", Text: channelCtx}, true
}

// mcpToolsPart emits the catalog of MCP tools the client has access to,
// plus a hint that they are callable only in agent/coder mode.
//
// Chat cannot call these tools, so their descriptions are read at most once
// per conversation — usually never — while being paid for in every cached
// prefix. A catalog of a few dozen tools from a single server is easily the
// largest block in a chat prefix.
//
// So chat gets the NAMES, which is what the model needs to know what exists
// and to answer "what can you reach", and the descriptions become one
// context_pull away. The trade is only taken when that recovery path is
// actually available: with the exception disabled the full catalog is
// inlined exactly as before, because a summary the model cannot expand is
// a capability loss, not a saving.
func (cli *ChatCLI) mcpToolsPart() (models.ContentBlock, bool) {
	if cli.mcpManager == nil {
		return models.ContentBlock{}, false
	}
	if cli.pluginManager != nil {
		cli.pluginManager.SetShadowedBuiltins(cli.mcpManager.GetShadowedBuiltins())
	}
	mcpTools := cli.mcpManager.GetToolsSummary()
	if len(mcpTools) == 0 {
		return models.ContentBlock{}, false
	}
	var b strings.Builder
	b.WriteString("# Available MCP Tools\n\n")
	b.WriteString("The following external tools are available via MCP servers. ")
	b.WriteString("In agent/coder mode they can be invoked directly.\n\n")
	if cli.chatContextPullActive() {
		fmt.Fprintf(&b, "%d tools, listed by name. Call context_pull with kind=mcp_tools "+
			"to read what any of them does before describing it to the user.\n\n", len(mcpTools))
		for _, t := range mcpTools {
			fmt.Fprintf(&b, "- %s\n", t.Function.Name)
		}
	} else {
		for _, t := range mcpTools {
			fmt.Fprintf(&b, "- **%s**: %s\n", t.Function.Name, t.Function.Description)
		}
	}
	// Stable across a session (the catalog changes only on connect/disconnect),
	// so it sits in the cached prefix and carries a cache hint.
	return models.ContentBlock{
		Type:         "text",
		Text:         b.String(),
		CacheControl: &models.CacheControl{Type: "ephemeral"},
	}, true
}

// watcherContextPart returns the K8s watcher snapshot when an active watcher
// is producing context. Volatile (no cache hint) because the watcher updates
// continuously.
func (cli *ChatCLI) watcherContextPart() (models.ContentBlock, bool) {
	if cli.WatcherContextFunc == nil {
		return models.ContentBlock{}, false
	}
	k8sCtx := cli.WatcherContextFunc()
	if k8sCtx == "" {
		return models.ContentBlock{}, false
	}
	return models.ContentBlock{Type: "text", Text: k8sCtx}, true
}

// buildChatTempHistory splices the assembled system message at the head of
// the temporary history, then re-emits the prior history split into the
// "system messages first / user+assistant after" order Anthropic expects.
// The current user turn is appended last. cli.history is NOT mutated — that
// happens only after a successful LLM response.
func (cli *ChatCLI) buildChatTempHistory(
	parts []models.ContentBlock, userInput, additionalContext string, images []models.ImageContent,
) []models.Message {
	return cli.buildChatTempHistoryWithContext(parts, nil, userInput, additionalContext, images)
}

// turnContextText joins the volatile blocks into the text of the turn
// context message ("" when there is nothing volatile this turn).
func turnContextText(blocks []models.ContentBlock) string {
	var b strings.Builder
	for _, blk := range blocks {
		t := strings.TrimSpace(blk.Text)
		if t == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(t)
	}
	if b.Len() == 0 {
		return ""
	}
	return turnContextHeader + b.String()
}

// turnContextHeader tells the model what the injected message is. English
// on purpose: it is model-facing, like the mode banners.
const turnContextHeader = "[TURN CONTEXT — injected by ChatCLI for this turn, not written by the user]\n"

// buildChatTempHistoryWithContext is buildChatTempHistory with the turn
// context message spliced right before the user's turn.
func (cli *ChatCLI) buildChatTempHistoryWithContext(
	parts []models.ContentBlock, turnContext []models.ContentBlock, userInput, additionalContext string, images []models.ImageContent,
	docs ...models.DocumentContent,
) []models.Message {
	// Purge stale `[ACTIVE MODE: …]` system messages left behind by a
	// previous /agent or /coder run in the same session. Without this,
	// the chat LLM call would receive the fresh ChatModeSystemHint in
	// slot 0 AND the leftover CoderSystemPrompt / agent system prompt
	// further down — contradictory format rules ("don't emit tool_call"
	// next to "you MUST emit tool_call"), which historically caused
	// smaller models to vacillate mid-response.
	filtered := purgeStaleModeSystems(cli.history, ModeChat)

	tempHistory := make([]models.Message, 0, len(filtered)+4)
	if len(parts) > 0 {
		tempHistory = append(tempHistory, combinedSystemMessage(parts))
	}
	for _, msg := range filtered {
		if msg.Role == "system" {
			tempHistory = append(tempHistory, msg)
		}
	}
	for _, msg := range filtered {
		if msg.Role != "system" {
			tempHistory = append(tempHistory, msg)
		}
	}
	if text := turnContextText(turnContext); text != "" {
		tempHistory = append(tempHistory, models.TurnContextMessage(text))
	}
	tempHistory = append(tempHistory, models.Message{
		Role:      "user",
		Content:   userInput + additionalContext,
		Images:    images,
		Documents: docs,
	})
	return tempHistory
}

// combinedSystemMessage flattens the structured parts into a single
// `Content`-string message (used by non-Anthropic providers) while keeping
// the per-block `SystemParts` slice intact (used by Anthropic for
// fine-grained cache-control). The two views never disagree.
func combinedSystemMessage(parts []models.ContentBlock) models.Message {
	var combined strings.Builder
	for i, part := range parts {
		if i > 0 {
			combined.WriteString("\n\n---\n\n")
		}
		combined.WriteString(part.Text)
	}
	return models.Message{
		Role:        "system",
		Content:     combined.String(),
		SystemParts: parts,
	}
}

// noticeSkillResolution surfaces a user-visible notice when the skill model
// hint forced a cross-provider client swap, and a yellow warning when the
// hint could not be honored at all. Silent when the resolution stayed on
// the user's current provider/model.
func (cli *ChatCLI) noticeSkillResolution(resolution SkillClientResolution) {
	if resolution.Changed {
		cli.logger.Info("skill model hint honored",
			zap.String("note", resolution.Note),
			zap.String("from_provider", cli.Provider),
			zap.String("to_provider", resolution.Provider),
			zap.String("from_model", cli.Model),
			zap.String("to_model", resolution.Model))
		if resolution.CrossProvider {
			fmt.Printf("  %s\n", colorize(
				i18n.T("sw.cmd.skill_swap_provider", resolution.Provider, resolution.Model),
				ColorGray))
		}
		return
	}
	if resolution.UserMessage != "" {
		fmt.Printf("  %s\n", colorize("⚠ "+resolution.UserMessage, ColorYellow))
	}
}

// applyChatEffortHint attaches the reasoning-effort hint to ctx so the
// provider's SendPrompt can opt into extended thinking for this turn. When
// the user has issued a `/thinking` override the override wins; an explicit
// EffortUnset override means "thinking off" and detaches the hint entirely.
func (cli *ChatCLI) applyChatEffortHint(ctx context.Context, skillEffort client.SkillEffort) context.Context {
	effective, overridden := cli.applyThinkingOverride(skillEffort)
	if !overridden {
		effective = skillEffort
	}
	// Chat carries no task budget, so effort plus the sanctioned exception
	// tools are the whole of this surface's request shape. Both move on
	// their own: the router changes effort turn to turn, and the tool set
	// follows /config toggles, a knowledge attach or an MCP server
	// connecting (context_pull). Declare the change so the rebuild it
	// causes is not counted against prefix stability.
	cli.noteWireShape(effective, buildChatExceptionTools(cli.chatExceptionsForTurn()), false)
	// An active override resolving to Unset means thinking is explicitly
	// off: send no hint at all. Unset without an override is just "nothing
	// chosen" and travels as before.
	if overridden && effective == client.EffortUnset {
		return ctx
	}
	return client.WithEffortHint(ctx, effective)
}

// executeLLMTurn delegates to the streaming path when the active client
// implements StreamingClient, falling back to the buffered path otherwise.
// stopSpinner is called as soon as the LLM has acknowledged the request so
// the prompt prefix stops animating before we render the response.
func (cli *ChatCLI) executeLLMTurn(
	ctx context.Context,
	activeClient client.LLMClient,
	userInput, additionalContext string,
	tempHistory []models.Message,
	effectiveMaxTokens int,
	resolution SkillClientResolution,
	stopSpinner func(),
) (string, error) {
	// Budget hard stop: refuse the turn before any provider call when the
	// session budget is exhausted and CHATCLI_BUDGET_HARD_STOP is armed.
	if err := cli.budgetBlockedErr(); err != nil {
		stopSpinner()
		return "", err
	}

	// Controlled chat exception: when CHATCLI_CHAT_ASK is on and the provider
	// supports native tools, chat may use ONLY ask_user (no execution tools).
	// Off by default, so chat keeps streaming on every turn.
	if out, handled, err := cli.maybeChatAskTurn(ctx, activeClient, userInput, additionalContext,
		tempHistory, effectiveMaxTokens, resolution, stopSpinner); handled {
		return out, err
	}

	if sc, ok := client.AsStreamingClient(activeClient); ok {
		return cli.executeStreamingTurn(ctx, sc, activeClient, userInput, additionalContext,
			tempHistory, effectiveMaxTokens, resolution, stopSpinner)
	}
	return cli.executeBufferedTurn(ctx, activeClient, userInput, additionalContext,
		tempHistory, effectiveMaxTokens, resolution, stopSpinner)
}

// executeStreamingTurn runs the streaming path. It also drives the
// watchdog for stalled streams and pushes provider-reported usage into the
// cost tracker against whichever provider+model actually served the turn.
func (cli *ChatCLI) executeStreamingTurn(
	ctx context.Context,
	sc client.StreamingClient,
	activeClient client.LLMClient,
	userInput, additionalContext string,
	tempHistory []models.Message,
	effectiveMaxTokens int,
	resolution SkillClientResolution,
	stopSpinner func(),
) (string, error) {
	chunks, err := sc.SendPromptStream(ctx, userInput+additionalContext, tempHistory, effectiveMaxTokens)
	if err != nil && cli.refreshClientOnAuthError(err) {
		// The refresh rebuilt cli.Client; sc still holds the expired
		// credential unless the turn was routed to another model.
		if fresh, ok := client.AsStreamingClient(cli.clientAfterRefresh(activeClient, resolution.Changed)); ok {
			sc = fresh
		}
		chunks, err = sc.SendPromptStream(ctx, userInput+additionalContext, tempHistory, effectiveMaxTokens)
	}
	if err != nil && cli.describeRejectedImages(ctx, err, resolution.Provider, resolution.Model, &tempHistory) {
		chunks, err = sc.SendPromptStream(ctx, userInput+additionalContext, tempHistory, effectiveMaxTokens)
	}

	cli.animation.StopThinkingAnimation()
	stopSpinner()
	cli.interactionState = StateNormal
	cli.forceRefreshPrompt()
	time.Sleep(50 * time.Millisecond)

	if err != nil {
		return "", err
	}
	fmt.Printf("%s\n", colorize(activeClient.GetModelName()+":", ColorPurple))

	result := client.WatchStream(ctx, chunks, client.DefaultWatchdogConfig(), cli.logger)
	if result.WasStalled {
		fmt.Printf("\n%s\n", colorize(i18n.T("sw.cmd.stream_stalled"), ColorYellow))
	}
	if cli.costTracker != nil {
		usage := result.Usage
		if usage == nil {
			// A stream that ended without a usage block (a gateway that
			// ignores stream_options, a cancelled or stalled stream) is not
			// free: book a character estimate, flagged as such.
			usage = models.EstimateFromChars(cli.lastPromptChars, len(result.Text))
		}
		cli.costTracker.RecordRealUsage(resolution.Provider, resolution.Model, usage)
		cli.observeTokenCalibrationChars(resolution.Provider, resolution.Model, cli.lastPromptChars, usage)
		cli.maybeAnnounceBudget()
		cli.maybeAnnounceCacheMisses()
	}
	return result.Text, nil
}

// executeBufferedTurn runs the non-streaming path. The animation/spinner
// must stop as soon as the provider responds (success or failure) so the
// caller can render the answer or the error cleanly.
func (cli *ChatCLI) executeBufferedTurn(
	ctx context.Context,
	activeClient client.LLMClient,
	userInput, additionalContext string,
	tempHistory []models.Message,
	effectiveMaxTokens int,
	resolution SkillClientResolution,
	stopSpinner func(),
) (string, error) {
	aiResponse, err := activeClient.SendPrompt(ctx, userInput+additionalContext, tempHistory, effectiveMaxTokens)
	if cli.refreshClientOnAuthError(err) {
		activeClient = cli.clientAfterRefresh(activeClient, false)
		aiResponse, err = activeClient.SendPrompt(ctx, userInput+additionalContext, tempHistory, effectiveMaxTokens)
	}
	if err != nil && cli.describeRejectedImages(ctx, err, resolution.Provider, resolution.Model, &tempHistory) {
		aiResponse, err = activeClient.SendPrompt(ctx, userInput+additionalContext, tempHistory, effectiveMaxTokens)
	}
	cli.animation.StopThinkingAnimation()
	stopSpinner()
	cli.interactionState = StateNormal
	cli.forceRefreshPrompt()
	time.Sleep(50 * time.Millisecond)
	return aiResponse, err
}

// handleChatTurnResult is the post-execution branch. On error it surfaces
// the error to the user; on success it appends the user+assistant pair to
// history, tracks cost (buffered path), and renders the assistant message.
// elapsed is measured from just before executeLLMTurn so it covers both
// latency to first byte and full streaming time.
func (cli *ChatCLI) handleChatTurnResult(
	ctx context.Context,
	err error,
	userMessage models.Message,
	aiResponse string,
	activeClient client.LLMClient,
	resolution SkillClientResolution,
	userInput, additionalContext string,
	elapsed time.Duration,
) {
	if err != nil {
		if errors.Is(err, context.Canceled) {
			fmt.Println(i18n.T("status.operation_canceled"))
			return
		}
		fmt.Println(i18n.T("error.generic", err.Error()))
		return
	}

	// A coder handoff proposal rides as a tag at the end of the reply: it
	// is stripped before the reply is stored and rendered, and shown as a
	// proposal under the envelope once the turn is finalized.
	if task, cleaned := takeCoderHandoff(aiResponse); task != "" {
		aiResponse = cleaned
		if cli.coderHandoffActive() {
			defer cli.noteCoderHandoff(task)
		}
	}

	// A blank reply is never stored nor drawn as an empty envelope: the user
	// is told plainly and may ask again, and the history keeps no empty
	// assistant turn (strict providers reject one on every later request).
	if strings.TrimSpace(aiResponse) == "" {
		cli.takePendingTurnContext()
		cli.bookBufferedTurnUsage(activeClient, resolution, userInput, additionalContext, aiResponse)
		fmt.Println(colorize(i18n.T("chat.empty_answer.notice"), ColorYellow))
		return
	}

	// The turn context message is persisted too: the next request must
	// replay exactly the bytes this one sent, or the prefix cache misses at
	// this position. Flagged, so exports and extraction can tell it apart.
	if text := cli.takePendingTurnContext(); text != "" {
		cli.history = append(cli.history, models.TurnContextMessage(text))
	}
	cli.history = append(cli.history, userMessage)
	thinking := turnThinkingBlocks(nil, activeClient)
	shareTurnThinking(pulse.ParentFrom(ctx), 0, thinking)
	cli.history = append(cli.history, models.Message{
		Role:    "assistant",
		Content: aiResponse,
		// Reasoning blocks belong to the turn that produced them: chat is
		// tool-less, but the replay contract is the same one the agent
		// loop follows, and a session that switches to /coder mid-thread
		// carries a correct history into it.
		Thinking: thinking,
	})

	// Mirror the turn onto the shared cross-channel conversation so other
	// channels (Telegram/Slack) see it as context, and write it through to
	// the active named session so other surfaces can pick the thread up.
	cli.mirrorHubTurn(ctx, userMessage.Content, aiResponse)
	cli.persistBoundSession()
	cli.syncTranscript()

	usage := cli.bookBufferedTurnUsage(activeClient, resolution, userInput, additionalContext, aiResponse)
	cli.renderAssistantResponse(activeClient, aiResponse, elapsed, usage, resolution.Provider, resolution.Model)
	cli.maybeAnnounceBudget()
	cli.maybeAnnounceCacheMisses()
	cli.reinforceRecalledFacts(aiResponse)

	if cli.memWorker != nil {
		cli.memWorker.nudge(ctx)
	}
}

// bookBufferedTurnUsage resolves the turn's usage and books it on the
// buffered path. It skips the record when the chat exception loop already
// booked this turn per tool round — usage stays in hand for the envelope.
func (cli *ChatCLI) bookBufferedTurnUsage(
	activeClient client.LLMClient,
	resolution SkillClientResolution,
	userInput, additionalContext, aiResponse string,
) *models.UsageInfo {
	usage := client.GetUsageOrEstimate(activeClient, len(userInput+additionalContext), len(aiResponse))
	alreadyRecorded := cli.turnUsageRecorded
	cli.turnUsageRecorded = false
	if cli.costTracker != nil && !client.IsStreamingCapable(activeClient) && !alreadyRecorded {
		cli.costTracker.RecordRealUsage(resolution.Provider, resolution.Model, usage)
		cli.observeTokenCalibrationChars(resolution.Provider, resolution.Model, cli.lastPromptChars, usage)
	}
	return usage
}

// renderAssistantResponse draws the assistant message wrapped in a
// fully bordered, responsive envelope:
//
//	╭─ <model> ─────────── <latency> · <tokens> ─╮
//	│  <wrapped markdown body>                   │
//	│  …                                         │
//	╰────────────────────────────────────────────╯
//
// All width math is delegated to agent.RenderResponseEnvelope, which:
//   - reads the live terminal width (no hardcoded columns),
//   - wraps the body to the inner width preserving ANSI escapes,
//   - normalizes emoji width so the right border never drifts,
//   - paints both vertical borders so long lines stay inside the box,
//   - drives the typewriter effect on the body.
//
// Streaming clients already painted raw chunks inline during the call;
// we clear that line and overwrite with the markdown-rendered version
// so the user sees the same boxed output regardless of transport.
func (cli *ChatCLI) renderAssistantResponse(
	activeClient client.LLMClient,
	aiResponse string,
	elapsed time.Duration,
	usage *models.UsageInfo,
	servedProvider, servedModel string,
) {
	rendered := ensureANSIReset(cli.renderMarkdown(aiResponse))
	if client.IsStreamingCapable(activeClient) {
		// Clear the in-progress stream line so the envelope draws cleanly.
		fmt.Print("\033[2K\r")
	}

	left, right := chatEnvelopeLabels(activeClient, elapsed, usage)
	footerRight := cli.chatEnvelopeFooter(servedProvider, servedModel, usage)
	renderer := agent.NewUIRendererWithStyle(cli.logger, agent.UIStyleFull)
	renderer.RenderResponseEnvelope(agent.ResponseEnvelopeOptions{
		HeaderLeft:  left,
		HeaderRight: right,
		FooterRight: footerRight,
		Body:        rendered,
		Color:       agent.ColorGray,
		Typewriter:  true,
	})
	fmt.Println()
}

// chatEnvelopeFooter builds the bottom-border telemetry shown on the right of
// the chat reply: the estimated cost of THIS turn and how full the model's
// context window is after it. Both derive from data already in hand — the
// usage counts plus the model's pricing/context-window from the catalog — so
// the footer adds no new bookkeeping. It returns "" (no footer drawn) when
// usage is unreported, keeping the box clean for providers that omit counts.
func (cli *ChatCLI) chatEnvelopeFooter(servedProvider, servedModel string, usage *models.UsageInfo) string {
	if usage == nil || (usage.InputTotal() == 0 && usage.CompletionTokens == 0) {
		return ""
	}

	// Price the turn against the provider+model pair that actually served
	// it — the SAME pair the tracker records under (a skill hint or route
	// override may have swapped both), with the same cache semantics. The
	// footer and /cost must never disagree about the same turn.
	if servedProvider == "" {
		servedProvider = cli.Provider
	}
	if servedModel == "" {
		servedModel = cli.Model
	}
	turnCost := estimateTurnCostUSD(servedProvider, servedModel, usage)

	parts := cli.telemetryParts(servedProvider, servedModel, usage, turnCost, false)
	if len(parts) == 0 {
		return ""
	}
	return colorize(" "+strings.Join(parts, " · ")+" ", ColorGray)
}

// telemetryParts builds the shared cost/context/savings telemetry rendered both
// in the chat envelope footer and the agent/coder per-turn line, so the two
// stay in lockstep. costUSD is the cost figure to show — per-turn for the chat
// footer, accumulated-session for agent/coder where many turns run unattended.
// When includeTokens is set, a leading "in↑ out↓" token summary is prepended
// (the agent line has no header to carry it, unlike the chat envelope). Returns
// nil when usage is unreported so callers can omit the telemetry cleanly.
//
// provider/model are the pair that actually SERVED the turn (a skill hint or
// route override may have swapped both). Window sizing, cache semantics and
// the cost beside them must all read the same pair, or one turn is described
// by two different models.
// contextWindowUsage reports how full the served model's context window is
// after a turn, as the footer prints it and the dashboard shows it: the
// projection for the NEXT request (current history plus the prefix that
// will front it) when one is available — that is what decides whether the
// next turn compacts, and it may legitimately exceed 100% — otherwise the
// share this turn's usage took. Cached input counts (see contextTokens):
// PromptTokens alone is only the uncached delta on Anthropic/Bedrock
// schemas. window is 0 for a model whose context window is unknown.
func (cli *ChatCLI) contextWindowUsage(provider, model string, usage *models.UsageInfo) (pct, reserve float64, window int) {
	window = catalog.GetContextWindow(provider, model)
	if window <= 0 {
		return 0, 0, 0
	}
	pct = float64(contextTokens(provider, model, usage)) / float64(window) * 100
	if used, res, ok := cli.projectedContextParts(window); ok {
		pct, reserve = used, res
	}
	return pct, reserve, window
}

func (cli *ChatCLI) telemetryParts(provider, model string, usage *models.UsageInfo, costUSD float64, includeTokens bool) []string {
	if usage == nil || (usage.InputTotal() == 0 && usage.CompletionTokens == 0) {
		return nil
	}
	if provider == "" {
		provider = cli.Provider
	}
	if model == "" {
		model = cli.Model
	}
	parts := make([]string, 0, 4)
	if includeTokens {
		// The whole input, cache included — see UsageInfo.InputTotal. The
		// raw PromptTokens rendered a 22K-token turn as "3↑" on every
		// additive schema.
		parts = append(parts, i18n.T("chat.envelope.tokens", usage.InputTotal(), usage.CompletionTokens))
	}
	if costUSD > 0 {
		parts = append(parts, formatTurnCost(costUSD))
	}
	if pct, reserve, window := cli.contextWindowUsage(provider, model, usage); window > 0 {
		pulseContextWindow(roundPct(pct), window)
		if roundPct(reserve) > 0 {
			parts = append(parts, i18n.T("chat.envelope.context_pct_reserve", roundPct(pct), roundPct(reserve)))
		} else {
			parts = append(parts, i18n.T("chat.envelope.context_pct", roundPct(pct)))
		}
	}
	// Prompt-cache share of this turn's input, on every provider that
	// reports cache tokens (Anthropic/Bedrock additive counts, OpenAI/
	// Gemini/Grok/Kimi subset counts). Omitted when nothing was reported.
	if hit, ok := TurnCacheHitPct(provider, model, usage); ok {
		parts = append(parts, i18n.T("chat.envelope.cache_pct", clampPct(hit)))
	}
	// Compression savings SINCE THE LAST RENDER — per-turn, matching the cost
	// and ctx% figures beside it (the session total lives in /config
	// compression stats and the agent close-out summary). The high-water mark
	// makes each render report only fresh savings, whichever surface (chat
	// footer or agent turn line) renders first.
	if cli.compressionLayer != nil {
		if s, _ := cli.compressionLayer.Stats(); s.SavedBytes() > cli.compressionSavedShown {
			delta := s.SavedBytes() - cli.compressionSavedShown
			cli.compressionSavedShown = s.SavedBytes()
			if savedTok := cli.estimateTokens64(delta); savedTok > 0 {
				parts = append(parts, i18n.T("chat.envelope.compression_saved", formatTokenCount(savedTok)))
			}
		}
	}
	return parts
}

// formatTurnCost renders a per-turn cost compactly: sub-cent costs keep four
// decimals ($0.0004) so cheap turns are not all shown as "$0.00", while
// larger costs use two ($0.12).
func formatTurnCost(usd float64) string {
	if usd < 0.01 {
		return fmt.Sprintf("$%.4f", usd)
	}
	return fmt.Sprintf("$%.2f", usd)
}

// projectedContextPct estimates the share of the window the next request
// will occupy: the live history (which holds the system message in agent
// mode) plus the chat prefix when the history carries no system message.
func (cli *ChatCLI) projectedContextPct(window int) (float64, bool) {
	if window <= 0 || cli == nil {
		return 0, false
	}
	// One estimate for the footer, the compactor and /context status; the
	// answer reserve is capped against the window the caller measures.
	used, reserve, ok := cli.projectedContextParts(window)
	return used + reserve, ok
}

// projectedContextParts splits the projection into what already occupies
// the window (prefix, history, tool definitions) and the answer reserve
// (max_tokens as sent, capped at a quarter of the window). The footer
// shows them apart: a lone "ctx 16%" on an empty conversation read as a
// capped window when it was only the reserve.
func (cli *ChatCLI) projectedContextParts(window int) (used, reserve float64, ok bool) {
	e := cli.contextEstimate()
	e.Window = window
	e.ReserveTokens = answerReserveTokens(cli.getMaxTokensForCurrentLLM(), window)
	total, ok := e.Pct()
	if !ok {
		return 0, 0, false
	}
	reserve = float64(e.ReserveTokens) / float64(window) * 100
	return total - reserve, reserve, true
}

// roundPct rounds a percentage to an int, floored at 0 and deliberately
// NOT capped at 100: a projected 104% is the signal that the next turn
// compacts, and hiding it as 100% would take that signal away.
func roundPct(p float64) int {
	if p < 0 {
		return 0
	}
	return int(p + 0.5)
}

// clampPct bounds a percentage to [0,100] so an over-window prompt (possible
// with provider-side counting differences) never prints "ctx 103%".
func clampPct(p float64) int {
	switch {
	case p < 0:
		return 0
	case p > 100:
		return 100
	default:
		return int(p + 0.5)
	}
}

// chatEnvelopeLabels builds the bilateral labels for the chat reply
// envelope: model name on the left (purple + bold), latency · tokens
// on the right (gray). Each label includes the leading/trailing space
// the envelope renderer expects so the dash fill bites cleanly into
// the labels instead of sitting flush against the text.
//
// Returning the two strings separately (instead of a pre-built header
// line) lets the unified envelope renderer own the border math while
// the chat path still owns its content. Locale-aware token formatting
// flows through formatTokenSummary, which respects the active i18n
// locale (en/pt) for the digit grouping separator.
func chatEnvelopeLabels(activeClient client.LLMClient, elapsed time.Duration, usage *models.UsageInfo) (string, string) {
	model := activeClient.GetModelName()
	latency := formatLatency(elapsed)
	tokens := formatTokenSummary(usage)

	left := colorize(" "+model+" ", ColorPurple+ColorBold)
	right := colorize(" "+latency+" · "+tokens+" ", ColorGray)
	return left, right
}

// formatLatency renders a duration in a human-friendly shape:
// 380ms / 1.4s / 12.3s. Picked over time.Duration.String() so the
// header stays compact at any latency.
func formatLatency(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return fmt.Sprintf("%.1fs", d.Seconds())
}

// formatTokenSummary renders usage as "312↑ 1.8k↓". Returns the i18n
// placeholder when usage is unreported (provider didn't return counts).
func formatTokenSummary(u *models.UsageInfo) string {
	if u == nil || (u.InputTotal() == 0 && u.CompletionTokens == 0) {
		return i18n.T("chat.envelope.no_tokens")
	}
	// InputTotal, not PromptTokens: on the Anthropic/Bedrock schemas the
	// latter is only the uncached delta, so a turn that shipped a 22K
	// prefix (and paid to write it into the cache) rendered as "3↑".
	return i18n.T("chat.envelope.tokens", u.InputTotal(), u.CompletionTokens)
}

// clientAfterRefresh returns the client a retry should use once
// refreshClientOnAuthError rebuilt cli.Client: the rebuilt default client
// when the turn ran on it, or the routed client unchanged when a skill or
// override routed the turn elsewhere (that route was not refreshed and is
// not the one that expired).
func (cli *ChatCLI) clientAfterRefresh(routed client.LLMClient, routedElsewhere bool) client.LLMClient {
	if routedElsewhere {
		return routed
	}
	cli.mu.Lock()
	defer cli.mu.Unlock()
	if cli.Client != nil {
		return cli.Client
	}
	return routed
}
