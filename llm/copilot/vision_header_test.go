/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package copilot

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/diillson/chatcli/models"
)

// The Copilot API refuses a request with images that lacks the header, and
// counts one that carries it against the vision rate limit.
func TestSendPrompt_VisionHeaderFollowsTheImages(t *testing.T) {
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Copilot-Vision-Request")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer server.Close()
	t.Setenv("COPILOT_API_BASE_URL", server.URL)
	c := NewClient(testProvider("t"), "gpt-4o", testLogger(), 1, 0)
	img := []models.ImageContent{{MediaType: "image/png", Data: []byte("\x89PNG\r\n\x1a\n")}}
	for want, history := range map[string][]models.Message{
		"":     {{Role: "user", Content: "x"}},
		"true": {{Role: "user", Content: "look", Images: img}, {Role: "assistant", Content: "ok"}, {Role: "user", Content: "x"}},
	} {
		if _, err := c.SendPrompt(context.Background(), "x", history, 0); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("Copilot-Vision-Request = %q, want %q", got, want)
		}
	}
}
