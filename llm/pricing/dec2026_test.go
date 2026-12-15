/*
 * ChatCLI - Tests for the Dec 2026 pricing refresh
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package pricing

import (
	"testing"
	"time"
)

// List and cache rates of GPT-6.3 Astra, GLM-5.4, MiniMax M4 / M4 Highspeed
// and MiniMax's DeepSeek-Flash, next to the siblings whose ids they extend.
func TestDec2026_ListAndCacheRates(t *testing.T) {
	withClock(t, time.Date(2026, time.December, 14, 12, 0, 0, 0, time.UTC))
	for _, tc := range []struct {
		provider, model      string
		in, out, write, read float64
	}{
		// developers.openai.com pricing: $8/$40, write $10, read $0.40.
		{"OPENAI", "gpt-6.3-astra", 8, 40, 10, 0.40},
		{"OPENROUTER", "openai/gpt-6.3-astra", 8, 40, 10, 0.40},
		{"OPENAI", "gpt-6.2-astra", 8, 40, 10, 0.40},
		// docs.z.ai pricing: $1.40/$4.40, cached $0.26.
		{"ZAI", "glm-5.4", 1.40, 4.40, 0, 0.26},
		{"OPENROUTER", "z-ai/glm-5.4", 1.40, 4.40, 0, 0.26},
		{"ZAI", "glm-5.3", 1.40, 4.40, 0, 0.26},
		{"ZAI", "glm-5.3-flash", 0.15, 0.50, 0, 0.03},
		// platform.minimax.io pricing-paygo: M4 $0.80/$3.10, read $0.05;
		// Highspeed $1.60/$6.20, read $0.10.
		{"MINIMAX", "MiniMax-M4", 0.80, 3.10, 0, 0.05},
		{"OPENROUTER", "minimax/minimax-m4", 0.80, 3.10, 0, 0.05},
		{"MINIMAX", "MiniMax-M4-Highspeed", 1.60, 6.20, 0, 0.10},
		{"MINIMAX", "MiniMax-M3", 0.30, 1.20, 0, 0.06},
		{"MINIMAX", "MiniMax-M3.1-Flash", 0.15, 0.60, 0, 0.015},
		// DeepSeek-Flash on MiniMax: peak $0.30/$1.20, read $0.006.
		{"MINIMAX", "DeepSeek-Flash", 0.30, 1.20, 0, 0.006},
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

// GPT-6.3 Astra keeps the 272K tier of the family (2x input, 1.5x output);
// MiniMax M4 is flat, unlike M3.
func TestDec2026_LongContextTiers(t *testing.T) {
	for _, tc := range []struct {
		provider, model string
		prompt          int
		in, out         float64
	}{
		{"OPENAI", "gpt-6.3-astra", 272_000, 1, 1},
		{"OPENAI", "gpt-6.3-astra", 272_001, 2, 1.5},
		{"MINIMAX", "MiniMax-M4", 900_000, 1, 1},
		{"MINIMAX", "MiniMax-M4-Highspeed", 900_000, 1, 1},
		{"MINIMAX", "MiniMax-M3", 900_000, 2, 2},
		{"ZAI", "glm-5.4", 900_000, 1, 1},
	} {
		in, out := LongContextMultipliers(tc.provider, tc.model, tc.prompt)
		if !near(in, tc.in) || !near(out, tc.out) {
			t.Errorf("%s/%s @%d = %v/%v, want %v/%v", tc.provider, tc.model, tc.prompt, in, out, tc.in, tc.out)
		}
	}
}
