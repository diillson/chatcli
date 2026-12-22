/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package pricing

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// The Dec 22 2026 audit of every table against the vendors' own pricing
// pages. Each case below was wrong before it.

// OpenAI's cached-input column is 10% for the whole GPT-5 line and 25% for
// GPT-4.1; only the GPT-4o era is 50%. The pro tiers list no cached price.
func TestDec2026Audit_OpenAICachedInput(t *testing.T) {
	t.Setenv(OverrideEnv, "")
	for _, tc := range []struct {
		model       string
		write, read float64
	}{
		{"gpt-5.4-mini", 0, 0.075},
		{"gpt-5.4-nano", 0, 0.02},
		{"gpt-5.3-codex", 0, 0.175},
		{"gpt-5.2", 0, 0.175},
		{"gpt-5.1", 0, 0.125},
		{"gpt-5.5", 0, 0.50},
		{"gpt-5.4", 0, 0.25},
		{"gpt-5.5-pro", 0, 30},
		{"gpt-5.2-pro", 0, 21},
		{"gpt-4.1", 0, 0.50},
		{"gpt-4.1-mini", 0, 0.10},
		{"gpt-4o", 0, 1.25},
		{"gpt-4o-mini", 0, 0.075},
		{"gpt-6.3-astra", 10, 0.40},
		{"gpt-6.1-terra", 1.25, 0.05},
		{"gpt-6-astra", 12.5, 1.0},
		{"gpt-6-luna", 0.125, 0.01},
		{"gpt-5.6-sol", 6.25, 0.50},
		{"gpt-5.6-terra", 2.5, 0.20},
	} {
		write, read := CacheRates("OPENAI", tc.model)
		assert.InDelta(t, tc.write, write, 1e-9, "%s write", tc.model)
		assert.InDelta(t, tc.read, read, 1e-9, "%s read", tc.model)
	}
	// The same ids through OpenRouter and Bedrock keep the same ratios.
	_, read := CacheRates("OPENROUTER", "openai/gpt-5.2")
	assert.InDelta(t, 0.175, read, 1e-9)
	write, read := CacheRates("BEDROCK", "global.openai.gpt-5.6-sol")
	assert.InDelta(t, 6.25, write, 1e-9)
	assert.InDelta(t, 0.50, read, 1e-9)
}

// gpt-4.1-mini has its own price; it used to bill as gpt-4.1. GPT-5.6 Sol
// left its promotion.
func TestDec2026Audit_OpenAIListPrices(t *testing.T) {
	t.Setenv(OverrideEnv, "")
	assertPrices(t, []priceCase{
		{"OPENAI", "gpt-4.1-mini", 0.40, 1.60, true},
		{"OPENAI", "gpt-4.1", 2, 8, true},
		{"OPENROUTER", "openai/gpt-4.1-mini", 0.40, 1.60, true},
		{"OPENAI", "gpt-5.6-sol", 5, 30, true},
		{"OPENAI", "gpt-5.6", 5, 30, true},
		{"OPENROUTER", "openai/gpt-5.6-sol", 5, 30, true},
		{"BEDROCK", "global.openai.gpt-5.6-sol", 5, 30, true},
		{"OPENAI", "gpt-5.6-terra", 2, 12, true},
		{"OPENAI", "gpt-5.6-luna", 0.20, 1.20, true},
	})
}

// Z.AI lists a cached-input price for every paid GLM-4.x id.
func TestDec2026Audit_ZAICachedInput(t *testing.T) {
	t.Setenv(OverrideEnv, "")
	for model, want := range map[string]float64{
		"glm-4.7":         0.11,
		"glm-4.6":         0.11,
		"glm-4.5":         0.11,
		"glm-4.5v":        0.11,
		"glm-4.7-flashx":  0.01,
		"glm-4.6v":        0.05,
		"glm-4.6v-flashx": 0.004,
		"glm-4.5-air":     0.03,
		"glm-4.5-airx":    0.22,
		"glm-4.5-x":       0.45,
		"glm-4.7-flash":   0,
		"glm-4.5-flash":   0,
		"glm-4.6v-flash":  0,
		"glm-5.4":         0.26,
		"glm-5":           0.20,
		"glm-5.3-flash":   0.03,
		"glm-5.3-flashx":  0.075,
	} {
		write, read := CacheRates("ZAI", model)
		assert.Zero(t, write, model)
		assert.InDelta(t, want, read, 1e-9, model)
	}
}

// Gemini 4 cache writes cost 1.25x input from Jan 12 2027 (Pacific); reads
// stay at 5%. Older Gemini models never pay a write fee.
func TestDec2026Audit_Gemini4CacheWriteStep(t *testing.T) {
	t.Setenv(OverrideEnv, "")
	pt := time.FixedZone("PST", -8*60*60)
	for _, tc := range []struct {
		name  string
		at    time.Time
		times float64
	}{
		{"today", time.Date(2026, time.December, 22, 12, 0, 0, 0, time.UTC), 0},
		{"last free minute", time.Date(2027, time.January, 11, 23, 59, 0, 0, pt), 0},
		{"from Jan 12", time.Date(2027, time.January, 12, 0, 0, 0, 0, pt), 1.25},
		{"later", time.Date(2027, time.March, 1, 0, 0, 0, 0, time.UTC), 1.25},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withClock(t, tc.at)
			for model, in := range map[string]float64{
				"gemini-helium":     1.50,
				"gemini-4-hydrogen": 1.50,
				"gemini-4-neon":     3,
				"gemini-4-carbon":   4,
				"gemini-4-argon":    4,
			} {
				write, read := CacheRates("GOOGLEAI", model)
				assert.InDelta(t, in*tc.times, write, 1e-9, "%s write", model)
				assert.InDelta(t, in*0.05, read, 1e-9, "%s read", model)
			}
			write, _ := CacheRates("GOOGLEAI", "gemini-3.5-flash-lite")
			assert.Zero(t, write, "Gemini 3 keeps free cache writes")
			write, _ = CacheRates("OPENROUTER", "google/gemini-helium")
			assert.InDelta(t, 1.50*tc.times, write, 1e-9, "OpenRouter slug follows the same date")
		})
	}
}

// gemini-2.5-pro and gemini-3.5-flash are deprecated ids billed at the
// Flash model Google routes them to: no list price of their own, no
// long-context tier, the 10% cached read.
func TestDec2026Audit_GeminiRoutedIDs(t *testing.T) {
	t.Setenv(OverrideEnv, "")
	withClock(t, time.Date(2026, time.December, 22, 12, 0, 0, 0, time.UTC))
	assertPrices(t, []priceCase{
		{"GOOGLEAI", "gemini-2.5-pro", 0.75, 3.75, true},
		{"GOOGLEAI", "gemini-3.5-flash", 0.75, 3.75, true},
		{"GOOGLEAI", "gemini-3.5-flash-lite", 0.30, 2.50, true},
		{"GOOGLEAI", "gemini-2.5-flash", 0.30, 2.50, true},
		{"GOOGLEAI", "gemini-2.5-flash-lite", 0.10, 0.40, true},
	})
	_, read := CacheRates("GOOGLEAI", "gemini-2.5-pro")
	assert.InDelta(t, 0.075, read, 1e-9)
	in, out := LongContextMultipliers("GOOGLEAI", "gemini-2.5-pro", 900_000)
	assert.Equal(t, 1.0, in)
	assert.Equal(t, 1.0, out)
	in, out = LongContextMultipliers("GOOGLEAI", "gemini-3.1-pro-preview", 250_000)
	assert.Equal(t, 2.0, in)
	assert.Equal(t, 1.5, out)
}
