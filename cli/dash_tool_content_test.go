/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cli

import (
	"testing"

	"github.com/diillson/chatcli/pkg/pulse"
)

// The model reads telemetry through @dash. Content a viewer asked for is in
// the same spool and must never come back through the tool.
func TestDashToolSpoolReaderNeverReturnsContent(t *testing.T) {
	root := t.TempDir()
	sp, err := pulse.OpenSpool(root, pulse.Meta{Instance: "proc-m", PID: 3, Surface: "repl"})
	if err != nil {
		t.Fatal(err)
	}
	err = sp.Append(
		pulse.Event{Seq: 1, Instance: "proc-m", Kind: pulse.KindDecision, Phase: pulse.PhasePoint, ID: "decision-1", Name: pulse.AreaThought,
			Attrs: map[string]string{"text": "private reasoning"}},
		pulse.Event{Seq: 2, Instance: "proc-m", Kind: pulse.KindDecision, Phase: pulse.PhasePoint, ID: "decision-2", Name: pulse.AreaSkill,
			Attrs: map[string]string{"subject": "go-review", "named": "private name"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	got := readSpool(root, "proc-m")
	if len(got) != 1 || got[0].Name != pulse.AreaSkill || got[0].Attrs["named"] != "" || got[0].Attrs["subject"] != "go-review" {
		t.Fatalf("readSpool = %+v", got)
	}
}
