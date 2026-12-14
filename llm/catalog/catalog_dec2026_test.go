/*
 * ChatCLI - Tests for the Dec 2026 catalog refresh
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package catalog

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// GPT-6.3 Astra (Dec 11 2026), GLM-5.4, MiniMax M4 and M4 Highspeed and
// MiniMax's DeepSeek-Flash: each under the id its provider serves, with its
// own limits.
func TestDec2026_NewModels(t *testing.T) {
	for _, tc := range []struct {
		provider, id, want string
		ctx, out           int
	}{
		{ProviderOpenAI, "gpt-6.3-astra", "gpt-6.3-astra", 1050000, 128000},
		{ProviderOpenAI, "gpt-6-3-astra", "gpt-6.3-astra", 1050000, 128000},
		{ProviderOpenAI, "gpt-6.3", "gpt-6.3-astra", 1050000, 128000},
		{ProviderOpenAI, "gpt-6.3-astra-2026-12-11", "gpt-6.3-astra", 1050000, 128000},
		{ProviderCopilot, "gpt-6.3-astra", "gpt-6.3-astra", 1050000, 128000},
		{ProviderCopilot, "copilot-gpt-6-3-astra", "gpt-6.3-astra", 1050000, 128000},
		{ProviderOpenRouter, "openai/gpt-6.3-astra", "openai/gpt-6.3-astra", 1050000, 128000},
		{ProviderOpenRouter, "z-ai/glm-5.4", "z-ai/glm-5.4", 1048576, 128000},
		{ProviderOpenRouter, "minimax/minimax-m4", "minimax/minimax-m4", 1000000, 128000},
		{ProviderZAI, "glm-5.4", "glm-5.4", 1000000, 128000},
		{ProviderZAI, "GLM-5-4", "glm-5.4", 1000000, 128000},
		{ProviderMiniMax, "MiniMax-M4", "MiniMax-M4", 1000000, 128000},
		{ProviderMiniMax, "minimax-m4", "MiniMax-M4", 1000000, 128000},
		{ProviderMiniMax, "MiniMax-M4-Highspeed", "MiniMax-M4-Highspeed", 1000000, 128000},
		{ProviderMiniMax, "minimax-m4-highspeed", "MiniMax-M4-Highspeed", 1000000, 128000},
		{ProviderMiniMax, "DeepSeek-Flash", "DeepSeek-Flash", 1000000, 64000},
	} {
		meta, ok := Resolve(tc.provider, tc.id)
		require.True(t, ok, "%s %s", tc.provider, tc.id)
		assert.Equal(t, tc.want, meta.ID, "%s %s", tc.provider, tc.id)
		assert.Equal(t, tc.ctx, meta.ContextWindow, "%s %s context", tc.provider, tc.id)
		assert.Equal(t, tc.out, meta.MaxOutputTokens, "%s %s output", tc.provider, tc.id)
	}
}

// The new ids must not capture their neighbors, nor be captured by them.
func TestDec2026_NeighborsKeepTheirEntries(t *testing.T) {
	for _, tc := range []struct{ provider, id, want string }{
		{ProviderOpenAI, "gpt-6.2-astra", "gpt-6.2-astra"},
		{ProviderOpenAI, "gpt-6.2", "gpt-6.2-sol"},
		{ProviderOpenAI, "gpt-6-astra", "gpt-6-astra"},
		{ProviderCopilot, "gpt-6.2-astra", "gpt-6.2-astra"},
		{ProviderZAI, "glm-5.3", "glm-5.3"},
		{ProviderZAI, "glm-5.3-flash", "glm-5.3-flash"},
		{ProviderMiniMax, "MiniMax-M3", "MiniMax-M3"},
		{ProviderMiniMax, "MiniMax-M3.1-Flash", "MiniMax-M3.1-Flash"},
	} {
		meta, ok := Resolve(tc.provider, tc.id)
		require.True(t, ok, "%s %s", tc.provider, tc.id)
		assert.Equal(t, tc.want, meta.ID, "%s %s", tc.provider, tc.id)
	}
}

// The always-thinking newcomers take images; GLM-5.4 is the first GLM-5.x
// flagship that does.
func TestDec2026_Capabilities(t *testing.T) {
	for _, tc := range []struct{ provider, id string }{
		{ProviderOpenAI, "gpt-6.3-astra"},
		{ProviderZAI, "glm-5.4"},
		{ProviderMiniMax, "MiniMax-M4"},
		{ProviderMiniMax, "MiniMax-M4-Highspeed"},
		{ProviderOpenRouter, "z-ai/glm-5.4"},
	} {
		assert.True(t, HasCapability(tc.provider, tc.id, "vision"), "%s %s vision", tc.provider, tc.id)
		assert.True(t, HasCapability(tc.provider, tc.id, "tools"), "%s %s tools", tc.provider, tc.id)
	}
	assert.Equal(t, APIResponses, GetPreferredAPI(ProviderOpenAI, "gpt-6.3-astra"))
}

// Shut down by their vendors and no longer listed by the APIs: o3 (OpenAI,
// Dec 11 2026), Claude Sonnet 4.5 on the Claude API (Nov 30 2026), and three
// OpenRouter slugs its listing dropped. A stale pin is shown as itself and
// must not land on another entry.
func TestDec2026_RetiredModelsLeftTheRegistry(t *testing.T) {
	for provider, ids := range map[string][]string{
		ProviderOpenAI:     {"o3"},
		ProviderClaudeAI:   {"claude-sonnet-4-5", "claude-sonnet-4-5-20250929"},
		ProviderOpenRouter: {"google/gemini-2.5-pro", "google/gemini-2.5-flash", "mistralai/mistral-large"},
	} {
		for _, id := range ids {
			_, ok := Resolve(provider, id)
			assert.False(t, ok, "%s %s was retired and must not resolve", provider, id)
			assert.Equal(t, id, GetDisplayName(provider, id), "%s is shown as itself", id)
		}
	}
	// What still serves next to them stays.
	for provider, id := range map[string]string{
		ProviderOpenAI:     "gpt-5.1",
		ProviderClaudeAI:   "claude-sonnet-4-6",
		ProviderBedrock:    "global.anthropic.claude-sonnet-4-5-20250929-v1:0",
		ProviderGoogleAI:   "gemini-2.5-pro",
		ProviderOpenRouter: "google/gemini-4-neon",
	} {
		_, ok := Resolve(provider, id)
		assert.True(t, ok, "%s %s", provider, id)
	}
}
