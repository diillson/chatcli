/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package openai

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/diillson/chatcli/models"
	"go.uber.org/zap"
)

// partsReply is the shape Mistral's reasoning models answer with: content
// is a list holding the reasoning and then the reply.
const partsReply = `[{"type":"thinking","thinking":[{"type":"text","text":"17*23 = 391"}]},{"type":"text","text":"391"}]`

func TestMessageText(t *testing.T) {
	for name, tc := range map[string]struct {
		content any
		want    string
		ok      bool
	}{
		"string":        {"hello", "hello", true},
		"empty string":  {"", "", true},
		"text parts":    {[]any{map[string]any{"type": "text", "text": "a"}, map[string]any{"type": "text", "text": "b"}}, "ab", true},
		"thinking only": {[]any{map[string]any{"type": "thinking", "thinking": []any{}}}, "", true},
		"odd parts":     {[]any{"x", map[string]any{"type": "text"}, map[string]any{"type": "text", "text": "kept"}}, "kept", true},
		"null":          {nil, "", false},
		"number":        {float64(3), "", false},
	} {
		t.Run(name, func(t *testing.T) {
			got, ok := messageText(tc.content)
			if got != tc.want || ok != tc.ok {
				t.Fatalf("messageText = %q, %v; want %q, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

// A backend that answers with content parts is read on every path: plain,
// streaming and tool use.
func TestContentPartsAreReadOnEveryPath(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), `"stream":true`) {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, `data: {"choices":[{"delta":{"content":[{"type":"thinking","thinking":[{"type":"text","text":"hm"}]}]}}]}`+"\n\n")
			fmt.Fprint(w, `data: {"choices":[{"delta":{"content":[{"type":"text","text":"39"}]}}]}`+"\n\n")
			fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"1"},"finish_reason":"stop"}]}`+"\n\n")
			fmt.Fprint(w, "data: [DONE]\n\n")
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":` + partsReply + `},"finish_reason":"stop"}]}`))
	}))
	defer server.Close()
	t.Setenv("OPENAI_API_URL", server.URL)

	c := NewOpenAIClient(testProvider("k"), "gpt-4o", zap.NewNop(), 1, 0)
	history := []models.Message{{Role: "user", Content: "17*23?"}}

	got, err := c.SendPrompt(context.Background(), "17*23?", history, 0)
	if err != nil || got != "391" {
		t.Fatalf("SendPrompt = %q, %v; want 391", got, err)
	}

	resp, err := c.SendPromptWithTools(context.Background(), "17*23?", history, []models.ToolDefinition{{
		Type:     "function",
		Function: models.ToolFunctionDef{Name: "calc", Description: "calc", Parameters: map[string]interface{}{"type": "object"}},
	}}, 100)
	if err != nil || resp == nil || resp.Content != "391" {
		t.Fatalf("SendPromptWithTools = %+v, %v; want content 391", resp, err)
	}

	ch, err := c.SendPromptStream(context.Background(), "17*23?", history, 100)
	if err != nil {
		t.Fatal(err)
	}
	var streamed string
	for chunk := range ch {
		if chunk.Error != nil {
			t.Fatalf("stream: %v", chunk.Error)
		}
		streamed += chunk.Text
	}
	if streamed != "391" {
		t.Fatalf("streamed text = %q, want 391", streamed)
	}
}
