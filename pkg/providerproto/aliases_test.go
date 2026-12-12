/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package providerproto

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestAliasConflicts(t *testing.T) {
	models := []Model{
		{ID: "claude-sonnet", Aliases: []string{"sonnet", "Claude-Sonnet", "smart"}},
		{ID: "gpt-mini", Aliases: []string{"mini", "SONNET", "  ", "claude-sonnet"}},
		{ID: "plain"},
		{ID: "twice", Aliases: []string{"t", "T"}},
	}
	got := AliasConflicts(models)
	want := []AliasConflict{
		{Model: "gpt-mini", Alias: "SONNET", Reason: AliasDuplicate, Other: "claude-sonnet"},
		{Model: "gpt-mini", Alias: "  ", Reason: AliasEmpty},
		{Model: "gpt-mini", Alias: "claude-sonnet", Reason: AliasShadowsID, Other: "claude-sonnet"},
		{Model: "twice", Alias: "T", Reason: AliasDuplicate, Other: "twice"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("conflicts =\n%+v\nwant\n%+v", got, want)
	}
	if c := AliasConflicts([]Model{{ID: "a", Aliases: []string{"x"}}, {ID: "b", Aliases: []string{"y"}}}); len(c) != 0 {
		t.Fatalf("unexpected conflicts: %+v", c)
	}
	if c := AliasConflicts(nil); len(c) != 0 {
		t.Fatalf("unexpected conflicts for an empty list: %+v", c)
	}
}

func TestResolveModel(t *testing.T) {
	models := []Model{
		{ID: "claude-sonnet", Aliases: []string{"sonnet", "mini"}},
		{ID: "mini"},
	}
	for name, want := range map[string]string{
		"claude-sonnet": "claude-sonnet",
		" Sonnet ":      "claude-sonnet",
		"MINI":          "mini", // an id wins over an alias
	} {
		m, ok := ResolveModel(models, name)
		if !ok || m.ID != want {
			t.Errorf("ResolveModel(%q) = %q, %v; want %q", name, m.ID, ok, want)
		}
	}
	for _, name := range []string{"", "  ", "opus"} {
		if m, ok := ResolveModel(models, name); ok {
			t.Errorf("ResolveModel(%q) = %q, want no match", name, m.ID)
		}
	}
}

// Aliases are optional on the wire: a model without them serializes as it
// did before the field existed.
func TestModelAliasesWireFormat(t *testing.T) {
	b, err := json.Marshal(Model{ID: "m"})
	if err != nil || string(b) != `{"id":"m"}` {
		t.Fatalf("model without aliases = %s, %v", b, err)
	}
	var m Model
	if err := json.Unmarshal([]byte(`{"id":"m","aliases":["fast","smart"]}`), &m); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(m.Aliases, []string{"fast", "smart"}) {
		t.Fatalf("aliases = %v", m.Aliases)
	}
}
