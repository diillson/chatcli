/*
 * ChatCLI - Bots: delivering to a file, an API or a database
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	prompt "github.com/c-bata/go-prompt"
)

// The targets that are not a chat are set the same way, from the tool and
// from the prompt, and what is shown of them never carries a secret.
func TestBotDeliversToSinks(t *testing.T) {
	c, a := botSession(t)
	ctx := context.Background()
	out := filepath.Join(t.TempDir(), "digest.jsonl")
	created := botCall(t, a, "create", `{"name":"digest","when":"every 1h","instructions":"list the PRs",
		"deliver":["file:`+out+`","https://app:hunter2@api.example.com/in","redis://:${CHATCLI_DELIVER_REDIS}@cache:6379#stream:digests","telegram"],
		"deliver_headers":"Authorization: Bearer ${CHATCLI_DELIVER_TOKEN}"}`).Bot
	shown := strings.Join(created.Deliver, " | ")
	if !strings.Contains(shown, "file:"+out) || !strings.Contains(shown, "https://app:***@api.example.com/in") ||
		!strings.Contains(shown, "${CHATCLI_DELIVER_REDIS}") || !strings.Contains(shown, "telegram") || strings.Contains(shown, "hunter2") {
		t.Fatalf("the targets as a person may see them: %s", shown)
	}
	if len(created.DeliverHeaders) != 1 || created.DeliverHeaders[0] != "Authorization" {
		t.Fatalf("only the names of the headers are shown: %v", created.DeliverHeaders)
	}
	for _, bad := range []string{
		`{"name":"b1","when":"every 1h","instructions":"x","deliver":"file:~/.ssh/authorized_keys"}`,
		`{"name":"b2","when":"every 1h","instructions":"x","deliver":"https://h/?k=${ANTHROPIC_API_KEY}"}`,
		`{"name":"b3","when":"every 1h","instructions":"x","deliver":"sqlite:relative.db"}`,
	} {
		if _, err := a.BotCommand(ctx, "create", bad); err == nil {
			t.Errorf("must be refused: %s", bad)
		}
	}

	view := stripANSI(captureStdout(t, func() {
		c.handleBotCommand(ctx, `/bot create notes --every 1h --do "summarize" --deliver file:`+filepath.Join(t.TempDir(), "notes.md")+
			` --deliver sqlite:`+filepath.Join(t.TempDir(), "bots.db")+`#notes --deliver https://api.example.com/in --deliver-header "X-Api-Key: ${CHATCLI_DELIVER_KEY}"`)
	}))
	for _, want := range []string{"notes.md", "bots.db#notes", "https://api.example.com/in", "X-Api-Key"} {
		if !strings.Contains(view, want) {
			t.Errorf("/bot create must show %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "CHATCLI_DELIVER_KEY") {
		t.Errorf("the value of a header is not shown:\n%s", view)
	}
	edited := stripANSI(captureStdout(t, func() { c.handleBotCommand(ctx, `/bot edit notes --deliver-header none`) }))
	if strings.Contains(edited, "X-Api-Key") {
		t.Errorf("none removes the headers:\n%s", edited)
	}

	buf := prompt.NewBuffer()
	buf.InsertText("/bot edit notes --deliver ", false, true)
	var texts []string
	for _, s := range c.getBotSuggestions(*buf.Document()) {
		texts = append(texts, s.Text)
	}
	got := strings.Join(texts, " ")
	for _, want := range []string{"telegram", "file:~/", "https://", "sqlite:~/", "redis://"} {
		if !strings.Contains(got, want) {
			t.Errorf("--deliver must offer %q, got %s", want, got)
		}
	}
}
