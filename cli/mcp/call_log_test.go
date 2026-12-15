/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// answerTransport answers every call with a fixed result.
type answerTransport struct {
	result string
	err    error
	sent   interface{}
}

func (a *answerTransport) Call(_ string, params interface{}) (json.RawMessage, error) {
	a.sent = params
	return json.RawMessage(a.result), a.err
}
func (a *answerTransport) Close(context.Context) error { return nil }

func loggedCall(t *testing.T, tr *answerTransport, args map[string]interface{}) *observer.ObservedLogs {
	t.Helper()
	core, logs := observer.New(zap.InfoLevel)
	m := NewManager(zap.New(core))
	conn := &ServerConnection{Config: ServerConfig{Name: "obs"}, transport: tr}
	_, _ = m.callTool(context.Background(), conn, "search_logs", args)
	return logs
}

func TestToolCallIsLoggedAsSent(t *testing.T) {
	tr := &answerTransport{result: `{"content":[{"type":"text","text":"3 logs"}]}`}
	args := map[string]interface{}{"query": "a<b", "max_tokens": 5000, "api_key": "super-secret-value"}
	logs := loggedCall(t, tr, args)

	sent := logs.FilterMessage("MCP tools/call sent").All()
	if len(sent) != 1 {
		t.Fatalf("want one line for the request, got %d", len(sent))
	}
	want := `{"arguments":{"api_key":"[REDACTED]","max_tokens":5000,"query":"a<b"},"name":"search_logs"}`
	if got := sent[0].ContextMap()["params"]; got != want {
		t.Fatalf("logged %v\nwant   %s", got, want)
	}
	if sent[0].ContextMap()["server"] != "obs" {
		t.Errorf("the line must name the server: %v", sent[0].ContextMap())
	}
	if got := tr.sent.(toolCallParams).Arguments["api_key"]; got != "super-secret-value" {
		t.Errorf("masking the log must not change the request, server got %v", got)
	}
	if logs.FilterMessage("MCP tools/call answered").Len() != 1 {
		t.Error("the answer must be logged")
	}
}

func TestToolCallFailureIsLoggedWithItsReason(t *testing.T) {
	for name, tr := range map[string]*answerTransport{
		"refused by the server": {err: errors.New("unexpected property max_tokens")},
		"error answer":          {result: `{"isError":true,"content":[{"type":"text","text":"unexpected property max_tokens"}]}`},
	} {
		t.Run(name, func(t *testing.T) {
			failed := loggedCall(t, tr, nil).FilterMessage("MCP tools/call failed").All()
			if len(failed) != 1 || failed[0].Level != zap.WarnLevel {
				t.Fatalf("want one warning, got %v", failed)
			}
			if got := failed[0].ContextMap()["error"]; got != "unexpected property max_tokens" {
				t.Fatalf("error = %v", got)
			}
		})
	}
}

func TestLongToolCallIsCutInTheLog(t *testing.T) {
	tr := &answerTransport{result: `{}`}
	logs := loggedCall(t, tr, map[string]interface{}{"content": strings.Repeat("é", maxLoggedCallBytes)})
	got, _ := logs.FilterMessage("MCP tools/call sent").All()[0].ContextMap()["params"].(string)
	if len(got) > maxLoggedCallBytes+40 || !strings.Contains(got, "more bytes]") {
		t.Fatalf("logged %d bytes ending in %q", len(got), got[len(got)-30:])
	}
}
