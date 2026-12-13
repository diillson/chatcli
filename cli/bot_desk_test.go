/*
 * ChatCLI - Bots: the desk the web page works at
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// The page and the tool share one implementation: what the desk answers
// is what @bot answers, and a verb @bot does not have is refused.
func TestBotDeskIsTheBotTool(t *testing.T) {
	c, a := botSession(t)
	ctx := context.Background()
	if !c.HasBotDesk() {
		t.Fatal("a session with a scheduler has a bot desk")
	}
	out, err := c.BotDeskRPC(ctx, " Create ", `{"name":"pulse","when":"every 1h","instructions":"look around","deliver":"https://app:hunter2@api.example.com/in"}`)
	if err != nil || strings.Contains(out, "hunter2") || !strings.Contains(out, `"name": "pulse"`) {
		t.Fatalf("create: %s, %v", out, err)
	}
	for _, verb := range []string{"list", "show", "logs", "stats", "trail", "tail", "pause", "resume"} {
		desk, err := c.BotDeskRPC(ctx, verb, `{"name":"pulse"}`)
		if err != nil || !json.Valid([]byte(desk)) {
			t.Fatalf("%s: %s, %v", verb, desk, err)
		}
		if verb == "show" {
			tool, _ := a.BotCommand(ctx, verb, `{"name":"pulse"}`)
			if desk != tool {
				t.Errorf("the desk and the tool answer the same:\n%s\n%s", desk, tool)
			}
		}
	}
	// A target read from a view and sent back would save the mask as the
	// password: it is refused, by the page and by the tool alike.
	if _, err := c.BotDeskRPC(ctx, "edit", `{"name":"pulse","deliver":["https://app:***@api.example.com/in","telegram"]}`); err == nil || !strings.Contains(err.Error(), "hidden") {
		t.Errorf("a hidden password sent back must be refused: %v", err)
	}
	for _, verb := range []string{"", "shell", "list; rm", "../x"} {
		if _, err := c.BotDeskRPC(ctx, verb, `{}`); err == nil {
			t.Errorf("%q is not an operation of the desk", verb)
		}
	}
	if _, err := c.BotDeskRPC(ctx, "delete", `{"name":"pulse"}`); err != nil {
		t.Fatalf("delete: %v", err)
	}
}
