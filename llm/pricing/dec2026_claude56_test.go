/*
 * ChatCLI - Tests for the Dec 22 2026 pricing refresh
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package pricing

import (
	"testing"
	"time"
)

// Claude Opus 5.6 and Sonnet 5.6 keep the 5.5 prices, 5% cache reads
// included, under every provider spelling; Gemini Helium bills as Hydrogen.
func TestDec2026b_ListAndCacheRates(t *testing.T) {
	withClock(t, time.Date(2026, time.December, 22, 12, 0, 0, 0, time.UTC))
	for _, tc := range []struct {
		provider, model      string
		in, out, write, read float64
	}{
		// platform.claude.com pricing: Opus $4/$20, write $5, read $0.20.
		{"CLAUDEAI", "claude-opus-5-6", 4, 20, 5, 0.20},
		{"BEDROCK", "global.anthropic.claude-opus-5-6", 4, 20, 5, 0.20},
		{"OPENROUTER", "anthropic/claude-opus-5.6", 4, 20, 5, 0.20},
		{"CLAUDEAI", "claude-opus-5-5", 4, 20, 5, 0.20},
		{"CLAUDEAI", "claude-opus-5", 5, 25, 6.25, 0.50},
		// Sonnet $2/$10, write $2.50, read $0.10.
		{"CLAUDEAI", "claude-sonnet-5-6", 2, 10, 2.5, 0.10},
		{"BEDROCK", "global.anthropic.claude-sonnet-5-6", 2, 10, 2.5, 0.10},
		{"OPENROUTER", "anthropic/claude-sonnet-5.6", 2, 10, 2.5, 0.10},
		{"CLAUDEAI", "claude-sonnet-5", 2, 10, 2.5, 0.20},
		// aistudio.google.com pricing: Helium $1.50/$7.50, cached $0.075.
		{"GOOGLEAI", "gemini-helium", 1.50, 7.50, 0, 0.075},
		{"GOOGLEAI", "gemini-4-helium", 1.50, 7.50, 0, 0.075},
		{"OPENROUTER", "google/gemini-helium", 1.50, 7.50, 0, 0.075},
		{"GOOGLEAI", "gemini-4-hydrogen", 1.50, 7.50, 0, 0.075},
	} {
		in, out, known := ListPrice(tc.provider, tc.model)
		if !known || !near(in, tc.in) || !near(out, tc.out) {
			t.Errorf("%s/%s list %v/%v known=%v, want %v/%v", tc.provider, tc.model, in, out, known, tc.in, tc.out)
		}
		write, read := CacheRates(tc.provider, tc.model)
		if !near(write, tc.write) || !near(read, tc.read) {
			t.Errorf("%s/%s cache write=%v read=%v, want %v/%v", tc.provider, tc.model, write, read, tc.write, tc.read)
		}
	}
}

// Devin bills the 5.6 models at the vendor list price, effort suffix or not.
func TestDec2026b_DevinRates(t *testing.T) {
	for _, tc := range []struct {
		model   string
		in, out float64
	}{
		{"claude-opus-5.6", 4, 20},
		{"claude-opus-5-6-high", 4, 20},
		{"claude-sonnet-5-6-medium", 2, 10},
		{"claude-opus-5-5-high", 4, 20},
		{"claude-opus-5-high", 5, 25},
	} {
		in, out, known := ListPrice("DEVIN", tc.model)
		if !known || !near(in, tc.in) || !near(out, tc.out) {
			t.Errorf("DEVIN/%s list %v/%v known=%v, want %v/%v", tc.model, in, out, known, tc.in, tc.out)
		}
	}
}
