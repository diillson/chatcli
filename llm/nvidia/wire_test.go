/*
 * ChatCLI - NVIDIA request-shape contract
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package nvidia

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/diillson/chatcli/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// capture sends one plain and one tool request for model with the given
// NVIDIA_THINKING value and returns both payloads.
func capture(t *testing.T, model, thinking string) []map[string]interface{} {
	t.Helper()
	t.Setenv("NVIDIA_THINKING", thinking)
	var payloads []map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p map[string]interface{}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&p))
		payloads = append(payloads, p)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
	}))
	defer server.Close()

	c := NewNvidiaClient(testProvider("k"), model, zap.NewNop(), 1, 0)
	c.apiURL = server.URL
	history := []models.Message{{Role: "system", Content: "You are helpful."}, {Role: "user", Content: "Hi"}}
	_, err := c.SendPrompt(context.Background(), "Hi", history, 0)
	require.NoError(t, err)
	_, err = c.SendPromptWithTools(context.Background(), "Hi", history, nil, 0)
	require.NoError(t, err)
	require.Len(t, payloads, 2)
	return payloads
}

// The request schema is closed to undeclared fields, so the routing hint
// other OpenAI-compatible providers accept must not be sent.
func TestRequest_OmitsPromptCacheKey(t *testing.T) {
	for _, p := range capture(t, "nvidia/nemotron-3-ultra-550b-a55b", "") {
		assert.NotContains(t, p, "prompt_cache_key")
		assert.NotContains(t, p, "chat_template_kwargs", "no NVIDIA_THINKING: the model's default applies")
	}
}

func TestRequest_ThinkingToggle(t *testing.T) {
	for value, want := range map[string]bool{"enabled": true, "on": true, "disabled": false, "off": false} {
		for _, p := range capture(t, "nvidia/nemotron-3-ultra-550b-a55b", value) {
			kwargs, ok := p["chat_template_kwargs"].(map[string]interface{})
			require.True(t, ok, "NVIDIA_THINKING=%s must set chat_template_kwargs", value)
			assert.Equal(t, want, kwargs["enable_thinking"], value)
		}
	}
	for _, p := range capture(t, "nvidia/nemotron-3-ultra-550b-a55b", "auto") {
		assert.NotContains(t, p, "chat_template_kwargs")
	}
}

// A model the catalog does not list with the toggle never gets the field:
// it may not know it.
func TestRequest_ThinkingIgnoredWithoutTheToggle(t *testing.T) {
	for _, model := range []string{"nvidia/nemotron-3.5-bolt-e4b", "google/gemma-3-12b-it", "acme/custom-nim"} {
		for _, p := range capture(t, model, "enabled") {
			assert.NotContains(t, p, "chat_template_kwargs", model)
		}
	}
}
