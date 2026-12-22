/*
 * ChatCLI - Tests for the Dec 22 2026 catalog refresh
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package catalog

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/diillson/chatcli/config"
)

// Claude Opus 5.6 and Sonnet 5.6 (Dec 21 2026), Gemini Helium (Dec 18) and
// Qwen4 35B on NVIDIA: each under the id its provider serves, in every
// spelling a user is likely to type.
func TestDec2026b_NewModels(t *testing.T) {
	for _, tc := range []struct {
		provider, id, want string
		ctx, out           int
	}{
		{ProviderClaudeAI, "claude-opus-5-6", "claude-opus-5-6", 1000000, 128000},
		{ProviderClaudeAI, "claude-opus-5.6", "claude-opus-5-6", 1000000, 128000},
		{ProviderClaudeAI, "opus-5.6", "claude-opus-5-6", 1000000, 128000},
		{ProviderClaudeAI, "claude-sonnet-5-6", "claude-sonnet-5-6", 1000000, 128000},
		{ProviderClaudeAI, "claude-sonnet-5.6", "claude-sonnet-5-6", 1000000, 128000},
		{ProviderClaudeAI, "sonnet-5-6", "claude-sonnet-5-6", 1000000, 128000},
		{ProviderOpenRouter, "anthropic/claude-opus-5.6", "anthropic/claude-opus-5.6", 1000000, 128000},
		{ProviderOpenRouter, "anthropic/claude-opus-5-6", "anthropic/claude-opus-5.6", 1000000, 128000},
		{ProviderOpenRouter, "anthropic/claude-sonnet-5.6", "anthropic/claude-sonnet-5.6", 1000000, 128000},
		{ProviderOpenRouter, "google/gemini-helium", "google/gemini-helium", 1048576, 65536},
		{ProviderBedrock, "global.anthropic.claude-opus-5-6", "global.anthropic.claude-opus-5-6", 1000000, 128000},
		{ProviderBedrock, "us.anthropic.claude-opus-5-6", "global.anthropic.claude-opus-5-6", 1000000, 128000},
		{ProviderBedrock, "claude-opus-5-6", "global.anthropic.claude-opus-5-6", 1000000, 128000},
		{ProviderBedrock, "global.anthropic.claude-sonnet-5-6", "global.anthropic.claude-sonnet-5-6", 1000000, 128000},
		{ProviderBedrock, "in.anthropic.claude-sonnet-5-6", "global.anthropic.claude-sonnet-5-6", 1000000, 128000},
		{ProviderBedrock, "sonnet-5.6", "global.anthropic.claude-sonnet-5-6", 1000000, 128000},
		{ProviderCopilot, "claude-opus-5.6", "claude-opus-5.6", 1000000, 128000},
		{ProviderCopilot, "claude-sonnet-5-6", "claude-sonnet-5.6", 1000000, 128000},
		{ProviderCopilot, "gemini-helium", "gemini-helium", 1048576, 65536},
		{ProviderCopilot, "kimi-k3.1-pro", "kimi-k3.1-pro", 1048576, 65536},
		{ProviderDevin, "claude-opus-5.6", "claude-opus-5.6", 1000000, 128000},
		{ProviderDevin, "claude-opus-5-6-high", "claude-opus-5.6", 1000000, 128000},
		{ProviderDevin, "claude-sonnet-5-6-medium", "claude-sonnet-5.6", 1000000, 128000},
		{ProviderGoogleAI, "gemini-helium", "gemini-helium", 1048576, 65536},
		{ProviderGoogleAI, "gemini-4-helium", "gemini-helium", 1048576, 65536},
		{ProviderNvidia, "qwen/qwen4-35b-a3b", "qwen/qwen4-35b-a3b", 1048576, 0},
	} {
		meta, ok := Resolve(tc.provider, tc.id)
		require.True(t, ok, "%s %s", tc.provider, tc.id)
		assert.Equal(t, tc.want, meta.ID, "%s %s", tc.provider, tc.id)
		assert.Equal(t, tc.ctx, meta.ContextWindow, "%s %s context", tc.provider, tc.id)
		assert.Equal(t, tc.out, meta.MaxOutputTokens, "%s %s output", tc.provider, tc.id)
	}
}

// The 5.6 ids share a stem with 5.5 and 5: none may capture another.
func TestDec2026b_NeighborsKeepTheirEntries(t *testing.T) {
	for _, tc := range []struct{ provider, id, want string }{
		{ProviderClaudeAI, "claude-opus-5-5", "claude-opus-5-5"},
		{ProviderClaudeAI, "claude-opus-5", "claude-opus-5"},
		{ProviderClaudeAI, "claude-sonnet-5-5", "claude-sonnet-5-5"},
		{ProviderClaudeAI, "claude-sonnet-5", "claude-sonnet-5"},
		{ProviderOpenRouter, "anthropic/claude-opus-5.5", "anthropic/claude-opus-5.5"},
		{ProviderOpenRouter, "anthropic/claude-sonnet-5", "anthropic/claude-sonnet-5"},
		{ProviderOpenRouter, "google/gemini-4-hydrogen", "google/gemini-4-hydrogen"},
		{ProviderBedrock, "anthropic.claude-opus-5-5", "anthropic.claude-opus-5-5"},
		{ProviderBedrock, "claude-sonnet-5-5", "global.anthropic.claude-sonnet-5-5"},
		{ProviderCopilot, "claude-opus-5.5", "claude-opus-5.5"},
		{ProviderDevin, "claude-opus-5-5-high", "claude-opus-5.5"},
		{ProviderDevin, "claude-sonnet-5-high", "claude-sonnet-5"},
		{ProviderGoogleAI, "gemini-4-hydrogen", "gemini-4-hydrogen"},
	} {
		meta, ok := Resolve(tc.provider, tc.id)
		require.True(t, ok, "%s %s", tc.provider, tc.id)
		assert.Equal(t, tc.want, meta.ID, "%s %s", tc.provider, tc.id)
	}
}

// What the clients read off the entries. Opus 5.6 has no fast mode, unlike
// Opus 5.5; on Bedrock both 5.6 models are served by bedrock-runtime, not
// by the Mantle endpoint the 5.5 Opus needs; Helium has no explicit cache.
func TestDec2026b_Capabilities(t *testing.T) {
	for _, id := range []string{"claude-opus-5-6", "claude-sonnet-5-6"} {
		for _, c := range []string{"vision", "tools", "adaptive_thinking", "output_effort", "task_budget", "mid_conversation_system"} {
			assert.True(t, HasCapability(ProviderClaudeAI, id, c), "%s %s", id, c)
		}
		assert.False(t, HasCapability(ProviderClaudeAI, id, "fast_mode"), "%s fast_mode", id)
		assert.Equal(t, APIAnthropicMessages, GetPreferredAPI(ProviderClaudeAI, id))

		assert.False(t, HasCapability(ProviderBedrock, id, "bedrock_mantle_only"), "%s on Bedrock", id)
		assert.False(t, HasCapability(ProviderBedrock, id, "task_budget"), "%s task_budget on Bedrock", id)
		assert.True(t, HasCapability(ProviderBedrock, id, "adaptive_thinking"), "%s on Bedrock", id)
	}
	assert.True(t, HasCapability(ProviderClaudeAI, "claude-opus-5-5", "fast_mode"))
	assert.True(t, HasCapability(ProviderBedrock, "claude-opus-5-5", "bedrock_mantle_only"))

	assert.True(t, HasCapability(ProviderGoogleAI, "gemini-helium", CapabilityNoExplicitCache))
	assert.True(t, HasCapability(ProviderGoogleAI, "gemini-helium", "vision"))
	assert.True(t, HasCapability(ProviderNvidia, "qwen/qwen4-35b-a3b", "tools"))
	assert.True(t, HasCapability(ProviderNvidia, "qwen/qwen4-35b-a3b", "vision"))
}

// The defaults that moved must name entries of their own provider.
func TestDec2026b_DefaultsResolve(t *testing.T) {
	meta, ok := ResolveExact(ProviderClaudeAI, config.DefaultClaudeAIModel)
	require.True(t, ok)
	assert.Equal(t, "claude-sonnet-5-6", meta.ID)
	meta, ok = ResolveExact(ProviderGoogleAI, config.DefaultGoogleAIModel)
	require.True(t, ok)
	assert.Equal(t, "gemini-helium", meta.ID)
}

// A refused turn on a 5.6 model is resent on the 5.5 generation, never on
// a 5.6 sibling: the 5.6 models run the same, wider classifier set.
func TestDec2026b_RefusalSiblings(t *testing.T) {
	assert.Equal(t, "CLAUDEAI:claude-sonnet-5-5", RefusalSibling(ProviderClaudeAI, "claude-opus-5-6"))
	assert.Equal(t, "CLAUDEAI:claude-haiku-5-5", RefusalSibling(ProviderClaudeAI, "claude-sonnet-5-6"))
	assert.Equal(t, "CLAUDEAI:claude-opus-5-5", RefusalSibling(ProviderClaudeAI, "claude-fable-5-2"))
	assert.Equal(t, "BEDROCK:global.anthropic.claude-sonnet-5-5", RefusalSibling(ProviderBedrock, "global.anthropic.claude-opus-5-6"))
	assert.Equal(t, "OPENROUTER:anthropic/claude-sonnet-5.5", RefusalSibling(ProviderOpenRouter, "anthropic/claude-opus-5.6"))
}

// Shut down or delisted: Mistral Large 4 on NVIDIA (410 since Dec 15 2026)
// and Gemini 4 Argon in Copilot (retired Dec 14 2026).
func TestDec2026b_RetiredModelsLeftTheRegistry(t *testing.T) {
	for provider, id := range map[string]string{
		ProviderNvidia:  "mistralai/mistral-large-4-1t-a52b",
		ProviderCopilot: "gemini-4-argon",
	} {
		_, ok := ResolveExact(provider, id)
		assert.False(t, ok, "%s %s was retired and must not resolve", provider, id)
	}
	_, ok := Resolve(ProviderGoogleAI, "gemini-4-argon")
	assert.True(t, ok, "Google still lists Argon")
}
