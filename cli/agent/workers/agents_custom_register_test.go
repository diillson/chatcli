/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package workers

import (
	"testing"

	"github.com/diillson/chatcli/pkg/persona"
	"go.uber.org/zap"
)

func TestRegisterCustomAgentIntoRunningSquad(t *testing.T) {
	if !IsBuiltinAgentType(" Coder ") || IsBuiltinAgentType("doc-writer") {
		t.Fatal("built-in names are recognized whatever their case")
	}
	if got := UnknownPersonaTools([]string{"Read", "Teleport", "bash"}); len(got) != 1 || got[0] != "Teleport" {
		t.Fatalf("unknown tools: %v", got)
	}

	if CurrentAgentRegistry() != nil {
		t.Fatal("no squad is registered before one is set up")
	}
	reg := SetupDefaultRegistry()
	RegisterAgentRegistry(reg)
	defer RegisterAgentRegistry(nil)
	if CurrentAgentRegistry() != reg {
		t.Fatal("the registered squad is the current one")
	}

	mgr := persona.NewManager(zap.NewNop())
	pa := &persona.Agent{Name: "doc-writer", Description: "Writes docs.", Tools: persona.StringList{"Read"}, Skills: persona.StringList{" ", "no-such-skill"}, Content: "You write docs."}
	if !RegisterCustomAgent(reg, mgr, pa, zap.NewNop()) {
		t.Fatal("a custom agent is registered")
	}
	first, ok := reg.Get("doc-writer")
	if !ok || !first.IsReadOnly() {
		t.Fatalf("registered read-only by its tools: %v %v", first, ok)
	}
	// Registering again replaces the definition.
	pa.Tools = persona.StringList{"Read", "Edit"}
	RegisterCustomAgent(reg, mgr, pa, zap.NewNop())
	if again, _ := reg.Get("doc-writer"); again == nil || again.IsReadOnly() {
		t.Fatal("a second registration replaces the first")
	}

	coder, _ := reg.Get(AgentTypeCoder)
	if RegisterCustomAgent(reg, mgr, &persona.Agent{Name: "Coder", Content: "x"}, zap.NewNop()) {
		t.Fatal("a built-in is never replaced")
	}
	if still, _ := reg.Get(AgentTypeCoder); still != coder {
		t.Fatal("the built-in coder is untouched")
	}
	if RegisterCustomAgent(nil, mgr, pa, zap.NewNop()) || RegisterCustomAgent(reg, mgr, nil, zap.NewNop()) {
		t.Fatal("nothing to register")
	}
}
