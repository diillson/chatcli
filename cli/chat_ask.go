/*
 * ChatCLI - Chat-mode controlled exception for ask_user.
 * Copyright (c) 2024 Edilson Freitas. License: Apache-2.0.
 *
 * Chat mode is tool-less by design. Sanctioned exceptions only: ask_user
 * (interactive choice), read-only knowledge retrieval when a knowledge base
 * is attached (chat_knowledge.go), graphview rendering (chat_graphview.go)
 * and long-term memory/profile persistence (chat_memory.go). No exec/file/
 * search tools, ever.
 * Native providers use a buffered SendPromptWithTools turn; non-native ones
 * (Claude OAuth) use a buffered XML turn with the formats injected and the
 * markup suppressed. In both cases the turn is BUFFERED and the text RETURNED
 * — handleChatTurnResult renders it; printing here (after the alt-screen
 * overlay) is what made the answer vanish.
 */
package cli

import (
	"context"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/diillson/chatcli/cli/agent"
	"github.com/diillson/chatcli/cli/agent/ask"
	"github.com/diillson/chatcli/cli/agent/workers"
	"github.com/diillson/chatcli/cli/palette"
	"github.com/diillson/chatcli/i18n"
	client "github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/models"
	"golang.org/x/term"
)

// chatAskEnvVar is the env knob backing the chat-mode ask_user exception. It is
// read live on every turn (so /config chat ask on|off flips it at runtime) and
// can also be set in .env. Default ON.
const chatAskEnvVar = "CHATCLI_CHAT_ASK"

// chatAskEnabled reports whether the chat-mode ask_user exception is on.
// Default is ON when the env var is unset.
func chatAskEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(chatAskEnvVar))) {
	case "false", "0", "off", "no":
		return false
	case "true", "1", "on", "yes":
		return true
	default:
		return true // default ON
	}
}

// maybeChatAskTurn runs the chat-mode tool exceptions (ask_user and, when a
// knowledge base is attached, read-only knowledge retrieval) when enabled. It
// returns (response, handled, error): when handled is false the caller proceeds
// with the normal streaming/buffered path.
func (cli *ChatCLI) maybeChatAskTurn(
	ctx context.Context,
	activeClient client.LLMClient,
	userInput, additionalContext string,
	tempHistory []models.Message,
	effectiveMaxTokens int,
	resolution SkillClientResolution,
	stopSpinner func(),
) (string, bool, error) {
	on := cli.chatExceptionsForTurn()
	if !on.any() {
		return "", false, nil
	}
	// Native tool-use providers: buffered decision turn offering only the
	// sanctioned exception tools.
	if tac, ok := client.AsToolAware(activeClient); ok && tac.SupportsNativeTools() {
		out, err := cli.executeChatAskNative(ctx, tac, activeClient, userInput, additionalContext,
			tempHistory, effectiveMaxTokens, resolution, stopSpinner, on)
		return out, true, err
	}
	// Providers without native tools (e.g. Claude in OAuth mode): XML transport.
	out, err := cli.executeChatAskXML(ctx, activeClient, userInput, additionalContext,
		tempHistory, effectiveMaxTokens, resolution, stopSpinner, on)
	return out, true, err
}

// chatExceptions is the set of sanctioned chat-mode tools enabled for one
// turn. A struct rather than a parade of booleans: each new exception used
// to widen four signatures, and a caller passing them out of order was a
// silent behavior change no compiler would catch.
type chatExceptions struct {
	ask  bool // ask_user — interactive question overlay
	kb   bool // knowledge — read attached corpora
	gv   bool // graphview — render the knowledge graph
	mem  bool // memory — read/write long-term memory
	pull bool // context_pull — recover material curated out of the prompt
}

func (e chatExceptions) any() bool {
	return e.ask || e.kb || e.gv || e.mem || e.pull
}

// chatExceptionsForTurn resolves which exceptions apply right now. Each one
// is read live so /config toggles take effect on the next turn.
func (cli *ChatCLI) chatExceptionsForTurn() chatExceptions {
	return chatExceptions{
		ask:  chatAskEnabled(),
		kb:   cli.chatKnowledgeActive(),
		gv:   chatGraphViewEnabled(),
		mem:  cli.chatMemoryActive(),
		pull: cli.chatContextPullActive(),
	}
}

// finishSpinner stops the thinking animation and the prefix spinner and resets
// the prompt — the same teardown the normal chat paths run before returning, so
// handleChatTurnResult renders the envelope cleanly.
func (cli *ChatCLI) finishSpinner(stopSpinner func()) {
	cli.animation.StopThinkingAnimation()
	stopSpinner()
	cli.interactionState = StateNormal
	cli.forceRefreshPrompt()
	time.Sleep(50 * time.Millisecond)
}

// executeChatAskNative runs the buffered decision turn for native tool-use
// providers, offering only the enabled exception tools (ask_user, knowledge).
// Knowledge calls loop for a bounded number of rounds before the answer.
func (cli *ChatCLI) executeChatAskNative(
	ctx context.Context,
	tac client.ToolAwareClient,
	activeClient client.LLMClient,
	userInput, additionalContext string,
	tempHistory []models.Message,
	effectiveMaxTokens int,
	resolution SkillClientResolution,
	stopSpinner func(),
	on chatExceptions,
) (string, error) {
	tools := buildChatExceptionTools(on)
	prompt := userInput + additionalContext
	// The chat temp history copies agent-mode messages verbatim, ToolCalls
	// included. An agent run that ended on a non-standard exit (cancel,
	// stagnation) can have left dangling tool_calls that only the AGENT
	// pipeline repairs — repair the outgoing copy here or strict
	// OpenAI-compat providers reject the request with a 400.
	history, _ := agent.EnsureToolResultPairing(tempHistory, cli.logger)
	cli.notePrefixShape(history, tools)
	var budget chatToolBudget

	for {
		resp, err := client.SendWithTools(ctx, tac, prompt, history, tools, effectiveMaxTokens)
		if err != nil && cli.refreshClientOnAuthError(err) {
			resp, err = client.SendWithTools(ctx, tac, prompt, history, tools, effectiveMaxTokens)
		}
		if err != nil && cli.describeRejectedImages(ctx, err, resolution.Provider, resolution.Model, &history) {
			resp, err = client.SendWithTools(ctx, tac, prompt, history, tools, effectiveMaxTokens)
		}
		if err != nil {
			cli.finishSpinner(stopSpinner)
			return "", err
		}
		if resp != nil && resp.Usage != nil && cli.costTracker != nil {
			cli.costTracker.RecordRealUsage(resolution.Provider, resolution.Model, resp.Usage)
			// Flag the turn as recorded: handleChatTurnResult would otherwise
			// record the SAME usage again via LastUsage() on the buffered
			// path, doubling every chat-ask turn's tokens and dollars.
			cli.turnUsageRecorded = true
			cli.maybeAnnounceBudget()
		}

		var calls chatExceptionCalls
		if resp != nil {
			for _, tc := range resp.ToolCalls {
				calls.collect(tc.Name, tc.ArgumentsJSON(), on)
			}
		}

		// Knowledge pull: execute, fold into the conversation, decide again.
		if calls.kb != "" && budget.takeKnowledge() {
			result := cli.runChatKnowledge(ctx, calls.kb)
			history, prompt = appendKnowledgeRound(history, prompt, calls.kb, result)
			continue
		}

		// Memory write/read: execute, fold the result in, decide again — the
		// model may chain recall → update → verify before confirming.
		if calls.mem != "" && budget.takeMemory() {
			result := cli.runChatMemory(ctx, calls.mem)
			history, prompt = appendMemoryRound(history, prompt, calls.mem, result)
			continue
		}

		// Graph render: a one-shot action — render once, fold the result in, and
		// let the next round produce the natural-language confirmation.
		if calls.gv != "" && budget.takeGraphView() {
			result := cli.runChatGraphView(ctx, calls.gv)
			history, prompt = appendGraphViewRound(history, prompt, calls.gv, result)
			continue
		}

		// Context recovery: hand back the material curated out of the prompt
		// and decide again. This is what makes the curation lossless — a
		// deferred skill body or the full MCP catalog is one round away.
		if calls.pull != "" && budget.takeContextPull() {
			result := cli.runChatContextPull(calls.pull)
			history, prompt = appendContextPullRound(history, prompt, calls.pull, result)
			continue
		}

		decideChatRoundCaps(ctx, calls)

		// No ask: the buffered content is the answer. A reply with no text —
		// a tool call past its budget, a call to a tool not offered, or an
		// empty completion — gets one tool-free closing round instead of
		// reaching the user as a blank answer.
		if calls.ask == "" {
			answer := ""
			if resp != nil {
				answer = resp.Content
			}
			if strings.TrimSpace(answer) == "" {
				answer, err = cli.chatToolFreeAnswer(ctx, activeClient, prompt, history, effectiveMaxTokens, resolution)
			}
			cli.finishSpinner(stopSpinner)
			return answer, err
		}

		// Ask: stop the spinner, render the overlay, then buffered follow-up.
		// The accumulated history keeps any pulled passages in context.
		cli.finishSpinner(stopSpinner)
		result := cli.runChatAsk(ctx, calls.ask)
		return cli.chatAskFollowup(ctx, activeClient, prompt, "", history, result, effectiveMaxTokens)
	}
}

// buildChatExceptionTools assembles the native tool definitions for the
// enabled chat exceptions, in a stable order.
func buildChatExceptionTools(on chatExceptions) []models.ToolDefinition {
	var tools []models.ToolDefinition
	if on.ask {
		tools = append(tools, workers.AskUserToolDefinition())
	}
	if on.kb {
		tools = append(tools, knowledgeToolDefinition())
	}
	if on.gv {
		tools = append(tools, graphViewToolDefinition())
	}
	if on.mem {
		tools = append(tools, memoryToolDefinition())
	}
	if on.pull {
		tools = append(tools, contextPullToolDefinition())
	}
	return tools
}

// chatExceptionCalls carries the FIRST call captured per exception tool in one
// decision round; collect ignores disabled tools and later duplicates.
type chatExceptionCalls struct {
	ask, kb, gv, mem, pull string
}

func (c *chatExceptionCalls) collect(name, args string, on chatExceptions) {
	switch {
	case on.ask && isAskToolName(name) && c.ask == "":
		c.ask = args
	case on.kb && isKnowledgeToolName(name) && c.kb == "":
		c.kb = args
	case on.gv && isGraphViewToolName(name) && c.gv == "":
		c.gv = args
	case on.mem && isMemoryToolName(name) && c.mem == "":
		c.mem = args
	case on.pull && isContextPullToolName(name) && c.pull == "":
		c.pull = args
	}
}

// executeChatAskXML runs the buffered decision turn for providers WITHOUT
// native tools, using injected XML formats for the enabled exception tools.
// Buffered so the raw <tool_call> markup never streams to the screen.
func (cli *ChatCLI) executeChatAskXML(
	ctx context.Context,
	activeClient client.LLMClient,
	userInput, additionalContext string,
	tempHistory []models.Message,
	effectiveMaxTokens int,
	resolution SkillClientResolution,
	stopSpinner func(),
	on chatExceptions,
) (string, error) {
	instruction := ""
	if on.ask {
		instruction += chatAskXMLInstruction()
	}
	if on.kb {
		instruction += chatKnowledgeXMLInstruction()
	}
	if on.gv {
		instruction += chatGraphViewXMLInstruction()
	}
	if on.mem {
		instruction += chatMemoryXMLInstruction()
	}
	if on.pull {
		instruction += chatContextPullXMLInstruction()
	}
	// pending is the prompt without the injected call formats: the closing
	// tool-free round must not re-advertise the tools it forbids.
	pending := userInput + additionalContext
	prompt := pending + instruction
	history := tempHistory
	cli.notePrefixShape(history, nil)
	var budget chatToolBudget

	for {
		resp, err := activeClient.SendPrompt(ctx, prompt, history, effectiveMaxTokens)
		if cli.refreshClientOnAuthError(err) {
			resp, err = activeClient.SendPrompt(ctx, prompt, history, effectiveMaxTokens)
		}
		if err != nil && cli.describeRejectedImages(ctx, err, resolution.Provider, resolution.Model, &history) {
			resp, err = activeClient.SendPrompt(ctx, prompt, history, effectiveMaxTokens)
		}
		if err != nil {
			cli.finishSpinner(stopSpinner)
			return "", err
		}

		parsed, _ := agent.ParseToolCalls(resp)
		var calls chatExceptionCalls
		for _, tc := range parsed {
			calls.collect(tc.Name, tc.Args, on)
		}

		// Knowledge pull: execute, fold into the conversation, decide again.
		// The continuation prompt re-pins the call format for the next round.
		if calls.kb != "" && budget.takeKnowledge() {
			result := cli.runChatKnowledge(ctx, calls.kb)
			history, pending = appendKnowledgeRound(history, prompt, calls.kb, result)
			prompt = pending + chatKnowledgeXMLInstruction()
			continue
		}

		// Memory write/read: execute, fold the result in, decide again — the
		// continuation prompt re-pins the call format for the next round.
		if calls.mem != "" && budget.takeMemory() {
			result := cli.runChatMemory(ctx, calls.mem)
			history, pending = appendMemoryRound(history, prompt, calls.mem, result)
			prompt = pending + chatMemoryXMLInstruction()
			continue
		}

		// Graph render: one-shot — render once, fold in the result, then let the
		// next round produce the natural-language confirmation.
		if calls.gv != "" && budget.takeGraphView() {
			result := cli.runChatGraphView(ctx, calls.gv)
			history, pending = appendGraphViewRound(history, prompt, calls.gv, result)
			prompt = pending
			continue
		}

		// Context recovery: same contract as the native path, with the call
		// format re-pinned for the next round.
		if calls.pull != "" && budget.takeContextPull() {
			result := cli.runChatContextPull(calls.pull)
			history, pending = appendContextPullRound(history, prompt, calls.pull, result)
			prompt = pending + chatContextPullXMLInstruction()
			continue
		}

		decideChatRoundCaps(ctx, calls)

		// No ask: the buffered text is the answer, minus any stray tool-call
		// markup. A reply that was ONLY markup — a call past its budget or to
		// a tool not offered — or nothing at all gets one tool-free closing
		// round instead of reaching the user as a blank answer.
		if calls.ask == "" {
			answer := stripToolCallMarkup(resp)
			if answer == "" {
				answer, err = cli.chatToolFreeAnswer(ctx, activeClient, pending, history, effectiveMaxTokens, resolution)
			}
			cli.finishSpinner(stopSpinner)
			return answer, err
		}

		cli.finishSpinner(stopSpinner)
		result := cli.runChatAsk(ctx, calls.ask)
		return cli.chatAskFollowup(ctx, activeClient, prompt, "", history, result, effectiveMaxTokens)
	}
}

// runChatAsk renders the overlay for the parsed args and returns the formatted
// tool result. Falls back to the non-interactive result when there is no TTY.
func (cli *ChatCLI) runChatAsk(ctx context.Context, argsJSON string) string {
	qs, err := ask.ParseRequest(argsJSON)
	if err != nil {
		return ask.ErrorResult(err)
	}
	fd := int(os.Stdin.Fd())
	if cli.unattended || !term.IsTerminal(fd) {
		return ask.FallbackResult(qs)
	}
	// Chat has no centralized stdin reader (that is agent-mode only); go-prompt
	// is idle inside the executor callback here. Snapshot/restore cooked mode to
	// be safe against a dirty raw-mode exit.
	state, _ := term.GetState(fd)
	answers, canceled, runErr := palette.RunAsk(ctx, palette.NewAsk(qs))
	if state != nil {
		_ = term.Restore(fd, state)
	}
	if runErr != nil {
		return ask.ErrorResult(runErr)
	}
	if canceled {
		return ask.CanceledResult()
	}
	return ask.FormatResult(answers)
}

// chatAskFollowup produces the final answer with the user's selections injected
// as a fresh prompt. It is BUFFERED and returns the text — the caller's
// handleChatTurnResult renders it. It reconstructs a clean text conversation
// (original user turn) so the model has full context.
func (cli *ChatCLI) chatAskFollowup(
	ctx context.Context,
	activeClient client.LLMClient,
	userInput, additionalContext string,
	tempHistory []models.Message,
	toolResult string,
	effectiveMaxTokens int,
) (string, error) {
	follow := make([]models.Message, 0, len(tempHistory)+1)
	follow = append(follow, tempHistory...)
	follow = append(follow, models.Message{Role: "user", Content: userInput + additionalContext})
	prompt := "ask_user result:\n" + toolResult + "\n\n" + i18n.T("ask.chat.continue")

	// Restart the SAME prompt-prefix spinner the normal turn uses for the
	// follow-up wait. ShowThinkingAnimation is suppressed during
	// processLLMRequest, and the original prefix spinner was stopped for the
	// overlay — so we drive it directly: StateProcessing makes livePrefix render
	// the braille glyph, runPrefixSpinner ticks the redraw, both undone after.
	cli.interactionState = StateProcessing
	cli.isExecuting.Store(true)
	spinnerDone := make(chan struct{})
	go cli.runPrefixSpinner(spinnerDone)

	resp, err := activeClient.SendPrompt(ctx, prompt, follow, effectiveMaxTokens)
	if cli.refreshClientOnAuthError(err) {
		resp, err = activeClient.SendPrompt(ctx, prompt, follow, effectiveMaxTokens)
	}

	close(spinnerDone)
	atomic.StoreInt32(&cli.prefixSpinnerIdx, 0)
	cli.interactionState = StateNormal
	cli.forceRefreshPrompt()
	return resp, err
}

// chatAskXMLInstruction is appended to the decision-turn prompt for non-native
// providers. It overrides the "chat is tool-less" framing for THIS turn and
// pins the exact tool-call format the XML parser expects.
func chatAskXMLInstruction() string {
	return "\n\n[Chat exception — ask_user is ENABLED for this turn]\n" +
		"You normally have no tools in chat, but for THIS turn you MAY ask the user a multiple-choice question, " +
		"and it WILL be executed (this overrides the usual tool-less rule). " +
		"If — and only if — you need the user to choose before answering, reply with EXACTLY this single tag and nothing else:\n" +
		`<tool_call name="@ask" args='{"questions":[{"header":"<short label>","question":"<full question>","multiSelect":false,"options":[{"label":"<option>","description":"<why>"}]}]}' />` + "\n" +
		"Set multiSelect to true when the user may pick more than one. Up to 6 questions per call; the user can also type a free-text \"Other\". " +
		"Emit ONLY the tag, with no prose before or after it. You will then receive the user's selections to continue. " +
		"If you do NOT need to ask, just answer normally."
}

// isAskToolName matches the tool name in either its plugin form (@ask) or its
// native form (ask_user), case-insensitively.
func isAskToolName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	return n == "@ask" || n == "ask_user" || n == "ask"
}
