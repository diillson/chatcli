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
