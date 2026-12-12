/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package catalog

import (
	"testing"

	"github.com/diillson/chatcli/config"
)

// The Nemotron entries carry the figures of each model card; a card that
// gives no output limit leaves it to the provider fallback.
func TestNvidiaCatalog(t *testing.T) {
	cases := []struct {
		id       string
		name     string
		window   int
		maxOut   int
		vision   bool
		thinking bool
	}{
		{"nvidia/nemotron-3-ultra-550b-a55b", "Nemotron 3 Ultra", 1048576, 32768, false, true},
		{"nvidia/nemotron-3-nano-omni-30b-a3b-reasoning", "Nemotron 3 Nano Omni", 262144, 65536, true, true},
		{"nvidia/nemotron-3.5-lightning-30b-a3b", "Nemotron 3.5 Lightning", 1048576, 16384, false, true},
		{"nvidia/nemotron-3.5-super-vl-120b-a12b", "Nemotron 3.5 Super VL", 262144, 16384, true, true},
		{"nvidia/nemotron-3.5-bolt-e4b", "Nemotron 3.5 Bolt", 65536, 16384, false, false},
	}
	for _, c := range cases {
		meta, ok := ResolveExact(ProviderNvidia, c.id)
		if !ok {
			t.Fatalf("%s is not in the catalog", c.id)
		}
		if meta.DisplayName != c.name {
			t.Errorf("%s: display name %q, want %q", c.id, meta.DisplayName, c.name)
		}
		if got := GetContextWindow(ProviderNvidia, c.id); got != c.window {
			t.Errorf("%s: context window %d, want %d", c.id, got, c.window)
		}
		if got := GetMaxTokens(ProviderNvidia, c.id, 0); got != c.maxOut {
			t.Errorf("%s: max tokens %d, want %d", c.id, got, c.maxOut)
		}
		if !HasCapability(ProviderNvidia, c.id, "tools") {
			t.Errorf("%s: tools capability missing", c.id)
		}
		if got := HasCapability(ProviderNvidia, c.id, "vision"); got != c.vision {
			t.Errorf("%s: vision = %v, want %v", c.id, got, c.vision)
		}
		if got := HasCapability(ProviderNvidia, c.id, "thinking"); got != c.thinking {
			t.Errorf("%s: thinking = %v, want %v", c.id, got, c.thinking)
		}
	}
}

// The partner and other chat models NVIDIA serves carry what their cards
// and request schemas state; a capability the closed schema lacks is not
// declared, and none of them takes the enable_thinking switch.
func TestNvidiaPartnerCatalog(t *testing.T) {
	cases := []struct {
		id, alias, name string
		window, maxOut  int
		tools, vision   bool
	}{
		{"moonshotai/kimi-k3.1-pro", "kimi-k3.1-pro", "Kimi K3.1 Pro", 1048576, 65536, true, true},
		{"minimaxai/minimax-m3.1-flash", "minimax-m3.1", "MiniMax M3.1 Flash", 262144, 65536, true, true},
		{"mistralai/mistral-large-4-1t-a52b", "mistral-large-4", "Mistral Large 4", 262144, 16384, true, true},
		{"stepfun-ai/step-5-preview", "step-5", "Step 5 Preview", 1048576, 16384, true, true},
		{"thinkingmachines/inkling-2-small", "inkling-2-small", "Inkling 2 Small", 1048576, 131072, true, true},
		{"thinkingmachines/inkling-2-mini", "inkling-2-mini", "Inkling 2 Mini", 1048576, 16384, true, true},
		{"z-ai/glm-5.3-flash", "glm-5.3", "GLM-5.3 Flash", 1048576, 16384, false, false},
		{"poolside/laguna-xs-2.1", "laguna-xs", "Laguna XS 2.1", 262144, 16384, false, false},
		{"nvidia/ising-calibration-1.5-31b", "ising-calibration", "Ising Calibration 1.5", 262144, 32768, false, true},
		{"nvidia/riva-translate-4b-instruct-v2", "riva-translate", "Riva Translate 4B Instruct v2", 8000, 4096, false, false},
	}
	for _, c := range cases {
		meta, ok := ResolveExact(ProviderNvidia, c.id)
		if !ok || meta.DisplayName != c.name {
			t.Fatalf("%s: catalog entry %+v, %v; want name %q", c.id, meta, ok, c.name)
		}
		if byAlias, ok := ResolveExact(ProviderNvidia, c.alias); !ok || byAlias.ID != c.id {
			t.Errorf("alias %s resolved to %q, want %s", c.alias, byAlias.ID, c.id)
		}
		if got := GetContextWindow(ProviderNvidia, c.id); got != c.window {
			t.Errorf("%s: context window %d, want %d", c.id, got, c.window)
		}
		if got := GetMaxTokens(ProviderNvidia, c.id, 0); got != c.maxOut {
			t.Errorf("%s: max tokens %d, want %d", c.id, got, c.maxOut)
		}
		if got := HasCapability(ProviderNvidia, c.id, "tools"); got != c.tools {
			t.Errorf("%s: tools = %v, want %v", c.id, got, c.tools)
		}
		if got := HasCapability(ProviderNvidia, c.id, "vision"); got != c.vision {
			t.Errorf("%s: vision = %v, want %v", c.id, got, c.vision)
		}
		if HasCapability(ProviderNvidia, c.id, "thinking") {
			t.Errorf("%s: must not take the enable_thinking switch", c.id)
		}
	}
}

// Short aliases resolve to their own entry, and never to a sibling whose
// id shares a prefix.
func TestNvidiaAliases(t *testing.T) {
	for alias, id := range map[string]string{
		"nemotron-ultra":               "nvidia/nemotron-3-ultra-550b-a55b",
		"nemotron-3-ultra":             "nvidia/nemotron-3-ultra-550b-a55b",
		"nemotron-nano-omni":           "nvidia/nemotron-3-nano-omni-30b-a3b-reasoning",
		"nemotron-lightning":           "nvidia/nemotron-3.5-lightning-30b-a3b",
		"nemotron-3.5-super-vl":        "nvidia/nemotron-3.5-super-vl-120b-a12b",
		"nemotron-3.5-bolt-e4b":        "nvidia/nemotron-3.5-bolt-e4b",
		"NVIDIA/Nemotron-3.5-Bolt-E4B": "nvidia/nemotron-3.5-bolt-e4b",
	} {
		meta, ok := ResolveExact(ProviderNvidia, alias)
		if !ok || meta.ID != id {
			t.Errorf("alias %q resolved to %q (ok=%v), want %q", alias, meta.ID, ok, id)
		}
	}
	// A model served by the same API without a card of its own is not an
	// alias of any entry: it comes from the live listing.
	if meta, ok := ResolveExact(ProviderNvidia, "google/gemma-3-12b-it"); ok {
		t.Errorf("uncataloged id resolved to the static entry %q", meta.ID)
	}
}

func TestNvidiaDescriptor(t *testing.T) {
	d, ok := LookupProvider(ProviderNvidia)
	if !ok || !d.Builtin() {
		t.Fatalf("NVIDIA descriptor missing or not built in: %+v", d)
	}
	if d.DefaultModel != config.DefaultNvidiaModel || d.ModelEnv != "NVIDIA_MODEL" || d.MaxOutputEnv != "NVIDIA_MAX_TOKENS" {
		t.Errorf("unexpected descriptor: %+v", d)
	}
	if len(d.AuthEnv) != 1 || d.AuthEnv[0] != "NVIDIA_API_KEY" {
		t.Errorf("auth env = %v", d.AuthEnv)
	}
	if _, ok := ResolveExact(ProviderNvidia, config.DefaultNvidiaModel); !ok {
		t.Errorf("the default model %q is not in the catalog", config.DefaultNvidiaModel)
	}
}
