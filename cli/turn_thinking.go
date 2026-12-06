/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/pkg/pulse"
)

// turnThinkingBlocks resolves the reasoning blocks to attach to the
// assistant turn just produced.
//
// Two sources, in order of confidence: the structured response of a
// tool-aware call already carries them, and the plain send paths leave
// them on the client because their signature returns only a string. The
// blocks are bound to the model that produced them, so a client that
// reports a different model than the one it just answered with — a
// mid-turn route change, a fallback chain — contributes nothing rather
// than a block the next request would be rejected for.
// shareTurnThinking publishes the model's own reasoning for a turn to the
// decisions page. Every surface that receives a model response calls it, so
// reasoning shows for chat and one-shot turns as it does for agent runs.
// The bus drops it unless the user asked a viewer for reasoning text, and
// the check comes first so a turn nobody watches pays one atomic load.
func shareTurnThinking(parent string, turn int, blocks []models.ThinkingBlock) {
	if !pulse.ContentShared() || len(blocks) == 0 {
		return
	}
	pulse.Thought(parent, turn, models.ThinkingText(blocks))
}

func turnThinkingBlocks(resp *models.LLMResponse, c client.LLMClient) []models.ThinkingBlock {
	if resp != nil && len(resp.Thinking) > 0 {
		return resp.Thinking
	}
	ta, ok := client.AsThinkingAware(c)
	if !ok {
		return nil
	}
	blocks := ta.LastThinking()
	if len(blocks) == 0 {
		return nil
	}
	if m := ta.LastThinkingModel(); m != "" && m != c.GetModelName() {
		return nil
	}
	return blocks
}
