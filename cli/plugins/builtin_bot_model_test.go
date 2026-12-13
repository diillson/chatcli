/*
 * ChatCLI - @bot: what the tool tells the model about a bot's own model
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package plugins

import (
	"strings"
	"testing"
)

func TestBotToolExplainsModelFallbackAndApproval(t *testing.T) {
	p := NewBuiltinBotPlugin()
	for _, word := range []string{"model", "fallback", "i_know", "transcript", "warning"} {
		if !strings.Contains(p.Usage()+p.Schema(), word) {
			t.Errorf("the tool must tell the model about %q", word)
		}
	}
	_, inner, err := parseBotInvocation([]string{`{"cmd":"edit","args":{"name":"pulse","fallback_models":"none"}}`})
	if err != nil || !strings.Contains(inner, `"fallback":"none"`) {
		t.Fatalf("the words a model reaches for map to the field, got %s, %v", inner, err)
	}
}

// The trail and the numbers only read: they never ask for approval.
func TestBotToolTrailAndStatsAreReads(t *testing.T) {
	p := NewBuiltinBotPlugin()
	for _, call := range []string{
		`{"cmd":"trail","args":{"name":"pulse","runs":1}}`,
		`{"cmd":"timeline","args":{"name":"pulse"}}`,
		`{"cmd":"stats"}`,
		`{"cmd":"analytics","args":{"window":30}}`,
		`{"cmd":"tail","args":{"name":"pulse"}}`,
		`{"cmd":"follow","args":{"since":"abc"}}`,
	} {
		if !p.IsReadOnly([]string{call}) {
			t.Errorf("%s only reads", call)
		}
	}
	if p.IsReadOnly([]string{`{"cmd":"delete","args":{"name":"pulse"}}`}) {
		t.Error("delete does not only read")
	}
	verb, inner, err := parseBotInvocation([]string{`{"cmd":"analytics","args":{"bot":"pulse","window":30}}`})
	if err != nil || verb != "stats" || !strings.Contains(inner, `"days":30`) || !strings.Contains(inner, `"name":"pulse"`) {
		t.Fatalf("the words a model reaches for, got %s %s, %v", verb, inner, err)
	}
	for _, word := range []string{"trail", "stats", "step by step", "failures by reason"} {
		if !strings.Contains(p.Usage()+p.Schema(), word) {
			t.Errorf("the tool must tell the model about %q", word)
		}
	}
}

func TestSchedulerToolTrailIsARead(t *testing.T) {
	p := NewBuiltinSchedulerPlugin()
	if !p.IsReadOnly([]string{`{"cmd":"trail","args":{"id":"job-1"}}`}) || !p.IsReadOnly([]string{"timeline", "--id", "job-1"}) {
		t.Error("reading a job's trail asks for no approval")
	}
	if !strings.Contains(p.Usage(), "trail     {id, runs?}") || !strings.Contains(p.Schema(), `"name":"trail"`) {
		t.Error("the tool must tell the model about trail")
	}
}

// A model that writes "headers" means the headers of the delivery.
func TestBotToolDescribesTheSinks(t *testing.T) {
	_, inner, err := parseBotInvocation([]string{`{"cmd":"edit","args":{"name":"pulse","headers":["X-Api-Key: ${CHATCLI_DELIVER_KEY}"]}}`})
	if err != nil || !strings.Contains(inner, `"deliver_headers"`) {
		t.Fatalf("got %s, %v", inner, err)
	}
	for _, p := range []interface{ Usage() string }{NewBuiltinBotPlugin(), NewBuiltinSchedulerPlugin()} {
		for _, word := range []string{"file:~/out.jsonl", "https://host/path", "sqlite:~/bots.db#results", "redis://host:6379/0#list:key", "CHATCLI_DELIVER_"} {
			if !strings.Contains(p.Usage(), word) {
				t.Errorf("the tool must tell the model about %q", word)
			}
		}
	}
}
