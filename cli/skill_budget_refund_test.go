/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diillson/chatcli/pkg/coder/engine"
	"github.com/diillson/chatcli/pkg/persona"
	"go.uber.org/zap"
)

// The run budget bounds what rides in the window. A block that aged out is
// in no request any more, so its characters must come back: before this, a
// long run that cycled through skills delivered every later one as a
// pointer, however empty of skills the window had become.
func TestRunSkillBudget_RefundedWhenBlockAgesOut(t *testing.T) {
	a := newRescanFixture(t, map[string]string{
		"helm-authoring": rescanFixtureHelm,
		"perf-audit":     rescanFixtureWithModel,
	})
	// A run whose startup blocks left room for exactly nothing more.
	startup := skillRunBudget()
	a.skillCharsInjected = startup

	block, names := a.rescanSkillsMidLoop("writing a helm chart", 0)
	if len(names) != 1 || !strings.Contains(block, "Body not inlined") {
		t.Fatalf("control: a spent budget must defer the body; names=%v\n%s", names, block)
	}
	charged := a.skillCharsInjected - startup
	if charged != len(block) || a.skillBlockChars["helm-authoring"] != len(block) {
		t.Fatalf("block not booked: charged=%d share=%d len=%d", charged, a.skillBlockChars["helm-authoring"], len(block))
	}

	a.releaseCollapsedSkills(names, 3)
	if a.skillCharsInjected != startup {
		t.Fatalf("collapse must hand the block's budget back: got %d, want %d", a.skillCharsInjected, startup)
	}
	if _, still := a.skillBlockChars["helm-authoring"]; still {
		t.Fatal("share must be forgotten once refunded")
	}

	// With room back in the window the next skill arrives whole.
	a.skillCharsInjected = 0
	block, names = a.rescanSkillsMidLoop("time for some profiling", 4)
	if len(names) != 1 || !strings.Contains(block, "Collect a pprof profile") {
		t.Fatalf("a skill activating into a free window must be inlined; names=%v\n%s", names, block)
	}
}

func TestChargeSkillBlock_SharesAddUpAndNeverGoNegative(t *testing.T) {
	a := &AgentMode{logger: zap.NewNop()}
	a.chargeSkillBlock([]string{"a", "b", "c"}, 100)
	if a.skillCharsInjected != 100 {
		t.Fatalf("charged %d, want 100", a.skillCharsInjected)
	}
	if sum := a.skillBlockChars["a"] + a.skillBlockChars["b"] + a.skillBlockChars["c"]; sum != 100 {
		t.Fatalf("shares add up to %d, want 100 (%v)", sum, a.skillBlockChars)
	}
	// A block with no names (nothing to refund later) still counts.
	a.chargeSkillBlock(nil, 7)
	if a.skillCharsInjected != 107 {
		t.Fatalf("anonymous block not counted: %d", a.skillCharsInjected)
	}
	// A startup skill has no share: naming it refunds nothing.
	a.refundSkillBlocks([]string{"startup-skill"})
	if a.skillCharsInjected != 107 {
		t.Fatalf("refund of an unknown skill changed the total: %d", a.skillCharsInjected)
	}
	a.refundSkillBlocks([]string{"a", "b", "c"})
	if a.skillCharsInjected != 7 {
		t.Fatalf("after refund got %d, want 7", a.skillCharsInjected)
	}
	// The counter is reset per run; a refund after the reset must not sink it.
	a.chargeSkillBlock([]string{"d"}, 50)
	a.skillCharsInjected = 0
	a.refundSkillBlocks([]string{"d"})
	if a.skillCharsInjected != 0 {
		t.Fatalf("budget went negative: %d", a.skillCharsInjected)
	}
}

// Every block tells the model where a skill lives. That is only useful if
// the file tools can open it from a workspace that does not contain it.
func TestRegisterSkillReadPaths_SkillReadableFromAnotherWorkspace(t *testing.T) {
	project := t.TempDir()
	skillDir := filepath.Join(project, ".agent", "skills", "deploy")
	if err := os.MkdirAll(skillDir, 0o700); err != nil {
		t.Fatal(err)
	}
	skillMD := filepath.Join(skillDir, "SKILL.md")
	if err := os.WriteFile(skillMD, []byte("---\nname: deploy\ndescription: d\n---\nrun make release"), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr := persona.NewManager(zap.NewNop())
	mgr.SetProjectDir(project)

	workspace := t.TempDir() // unrelated to the project
	read := func() (string, string) {
		var out, errOut bytes.Buffer
		e := engine.NewEngine(&out, &errOut, workspace)
		_ = e.Execute(context.Background(), "read", []string{"--file", skillMD})
		return out.String(), errOut.String()
	}

	registered := func(dir string) bool {
		for _, p := range engine.AuxReadPaths() {
			if p == dir {
				return true
			}
		}
		return false
	}
	// Control: nothing has opened this project's skills yet. (Whether the
	// read itself is refused cannot be asserted here: other tests in the
	// package allow the whole temp directory, where this fixture lives.
	// The engine's own test proves the refusal.)
	projectSkills := filepath.Join(project, ".agent", "skills")
	if registered(projectSkills) {
		t.Fatal("control: the project's skills directory must not be registered yet")
	}

	registerSkillReadPaths(nil) // no manager: nothing to do, no panic
	registerSkillReadPaths(mgr)
	t.Cleanup(func() {
		for _, d := range mgr.SkillDirs() {
			engine.UnregisterAuxReadPath(d)
		}
	})
	for _, d := range mgr.SkillDirs() {
		if !registered(d) {
			t.Fatalf("skill directory %s not registered as readable", d)
		}
	}

	out, errOut := read()
	if !strings.Contains(out, "run make release") {
		t.Fatalf("skill not readable after registration:\nout=%s\nerr=%s", out, errOut)
	}
}

// The merge call returns the whole improved body, so it must be given the
// whole body or nothing: a cut body used to be written back as the skill.
func TestMergeSkillBody_RefusesBodyItCannotRewriteWhole(t *testing.T) {
	cli := newTestCLI()
	huge := strings.Repeat("step that must survive\n", selfEvolveMergeBodyCap/20)
	if len(huge) <= selfEvolveMergeBodyCap {
		t.Fatalf("fixture too small: %d", len(huge))
	}
	if _, err := cli.mergeSkillBody(context.Background(), "big-skill", huge, "add a step"); err == nil ||
		!strings.Contains(err.Error(), "big-skill") {
		t.Fatalf("an oversized body must be refused, not truncated; err=%v", err)
	}
}

func TestMergeTimeoutFor_GrowsWithBodyAndIsCapped(t *testing.T) {
	if got := mergeTimeoutFor(0); got != selfEvolveMergeTimeout {
		t.Fatalf("empty body: %v, want %v", got, selfEvolveMergeTimeout)
	}
	short, long := mergeTimeoutFor(2_000), mergeTimeoutFor(20_000)
	if short <= selfEvolveMergeTimeout || long <= short {
		t.Fatalf("deadline must grow with the body: short=%v long=%v", short, long)
	}
	if got := mergeTimeoutFor(10_000_000); got != selfEvolveMergeTimeoutMax {
		t.Fatalf("deadline must be capped: %v", got)
	}
}
