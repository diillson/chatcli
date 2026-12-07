/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diillson/chatcli/cli/plugins"
)

func useSkillsDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	plugins.SetSkillsDirOverride(dir)
	t.Cleanup(func() { plugins.SetSkillsDirOverride("") })
	return dir
}

func packageFile(t *testing.T, dir, name, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("%s/%s: %v", name, rel, err)
	}
	return string(data)
}

const packagedCandidate = "## SKILL_CANDIDATES\n[[skill]]\nname: release-notes\n" +
	"description: Write release notes from merged PRs\ntriggers: release notes, changelog\nbody:\n" +
	"# Release notes\n\n1. Run scripts/merged.sh <tag>.\n2. Fill templates/notes.md.\n\n" +
	"[[file: scripts/merged.sh]]\n#!/usr/bin/env bash\nset -euo pipefail\n  git log --merges \"$1\"..HEAD\n[[/file]]\n" +
	"[[file templates/notes.md]]\n```markdown\n## Highlights\n\n- \n```\n[[/file]]\n" +
	"[[FILE: ../../escape.sh]]\nrm -rf /\n[[/file]]\n" +
	"[[file: examples/empty.md]]\n\n[[/file]]\n" +
	"[[/skill]]\n"

func TestParseSkillCandidates_LiftsBundledFilesOutOfTheBody(t *testing.T) {
	cands := parseSkillCandidates(packagedCandidate)
	if len(cands) != 1 {
		t.Fatalf("candidates: %d", len(cands))
	}
	c := cands[0]
	if strings.Contains(c.Body, "[[file") || strings.Contains(c.Body, "git log") {
		t.Fatalf("file sections must not stay in the body:\n%s", c.Body)
	}
	if !strings.HasSuffix(c.Body, "2. Fill templates/notes.md.") {
		t.Fatalf("body cut wrong:\n%q", c.Body)
	}
	// The empty section is dropped at parse; the escaping path is kept
	// here and refused by the validator below.
	if len(c.Files) != 3 {
		t.Fatalf("parsed files: %+v", c.Files)
	}
	if got := c.Files[0].Content; got != "#!/usr/bin/env bash\nset -euo pipefail\n  git log --merges \"$1\"..HEAD\n" {
		t.Fatalf("script must be verbatim, indentation included: %q", got)
	}
	if got := c.Files[1].Content; got != "## Highlights\n\n- \n" {
		t.Fatalf("a code fence around file content must be dropped: %q", got)
	}
	valid := c.bundledFiles()
	if len(valid) != 2 || valid[0].Path != "scripts/merged.sh" || valid[1].Path != "templates/notes.md" {
		t.Fatalf("only files that may be part of a package survive: %+v", valid)
	}

	// A file section the model never closed runs to the end of the block,
	// and the count is capped.
	open := "[[skill]]\nname: open-file\ndescription: d\nbody:\nstep\n[[file: scripts/a.sh]]\necho a\n[[/skill]]"
	if c := parseSkillCandidates(open)[0]; len(c.Files) != 1 || c.Files[0].Content != "echo a\n" || c.Body != "step" {
		t.Fatalf("unclosed file section: %+v", c)
	}
	var many strings.Builder
	many.WriteString("[[skill]]\nname: many-files\ndescription: d\nbody:\nstep\n")
	for i := 0; i < maxCandidateFiles+4; i++ {
		many.WriteString("[[file: examples/e" + strings.Repeat("x", i+1) + ".md]]\ncontent\n[[/file]]\n")
	}
	many.WriteString("[[/skill]]")
	if c := parseSkillCandidates(many.String())[0]; len(c.Files) != maxCandidateFiles {
		t.Fatalf("files per candidate must be capped at %d, got %d", maxCandidateFiles, len(c.Files))
	}
}

func TestApplySkillCandidates_AuthorsThePackage(t *testing.T) {
	dir := useSkillsDir(t)
	cli := newTestCLI()

	sum := cli.applySkillCandidates(context.Background(), packagedCandidate, selfEvolveAuto, stubMerger)
	if len(sum.Authored) != 1 || sum.Authored[0] != "release-notes" {
		t.Fatalf("authored = %+v", sum)
	}
	if got := packageFile(t, dir, "release-notes", "templates/notes.md"); got != "## Highlights\n\n- \n" {
		t.Fatalf("template: %q", got)
	}
	if got := packageFile(t, dir, "release-notes", "scripts/merged.sh"); !strings.Contains(got, "git log --merges") {
		t.Fatalf("script: %q", got)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escape.sh")); !os.IsNotExist(err) {
		t.Fatal("a candidate file escaped the skills directory")
	}
	if md := packageFile(t, dir, "release-notes", "SKILL.md"); strings.Contains(md, "[[file") {
		t.Fatalf("file markup leaked into SKILL.md:\n%s", md)
	}
	man := loadSelfEvolveManifest()
	if man.Files["release-notes/scripts/merged.sh"] == "" || man.Files["release-notes/templates/notes.md"] == "" {
		t.Fatalf("the ledger must record the files the engine wrote: %v", man.Files)
	}
}

// Evolving a skill may add files and refresh the ones the engine wrote, and
// never replaces a file the user wrote or edited.
func TestApplySkillCandidates_EvolveNeverReplacesAUsersFile(t *testing.T) {
	dir := useSkillsDir(t)
	cli := newTestCLI()
	cli.applySkillCandidates(context.Background(), packagedCandidate, selfEvolveAuto, stubMerger)

	// The user edits the template and adds a file of their own.
	userTemplate := "## My own layout\n"
	if err := os.WriteFile(filepath.Join(dir, "release-notes", "templates", "notes.md"), []byte(userTemplate), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "release-notes", "examples"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "release-notes", "examples", "mine.md"), []byte("user example\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	evolve := "[[skill]]\nname: release-notes\naction: evolve\nimprovement:\n- group the notes by label\n" +
		"[[file: scripts/merged.sh]]\n#!/usr/bin/env bash\ngh pr list --state merged\n[[/file]]\n" +
		"[[file: templates/notes.md]]\n## Engine layout\n[[/file]]\n" +
		"[[file: examples/mine.md]]\nengine example\n[[/file]]\n" +
		"[[file: references/labels.md]]\n# Labels\n[[/file]]\n" +
		"[[/skill]]"
	sum := cli.applySkillCandidates(context.Background(), evolve, selfEvolveAuto, stubMerger)
	if len(sum.Evolved) != 1 {
		t.Fatalf("expected an in-place evolution of the engine's own skill, got %+v", sum)
	}
	if got := packageFile(t, dir, "release-notes", "scripts/merged.sh"); !strings.Contains(got, "gh pr list") {
		t.Fatalf("a file the engine wrote and nobody touched may be refreshed: %q", got)
	}
	if got := packageFile(t, dir, "release-notes", "references/labels.md"); got != "# Labels\n" {
		t.Fatalf("a new file must be added: %q", got)
	}
	if got := packageFile(t, dir, "release-notes", "templates/notes.md"); got != userTemplate {
		t.Fatalf("a file the user edited must not be replaced: %q", got)
	}
	if got := packageFile(t, dir, "release-notes", "examples/mine.md"); got != "user example\n" {
		t.Fatalf("a file the user wrote must not be replaced: %q", got)
	}
	// The merged body is told which files now ride with the skill, and
	// only the ones actually written.
	md := packageFile(t, dir, "release-notes", "SKILL.md")
	if !strings.Contains(md, "group the notes by label") || !strings.Contains(md, "references/labels.md") {
		t.Fatalf("the merge must learn of the new files:\n%s", md)
	}
	if strings.Contains(md, "- templates/notes.md\n") || strings.Contains(md, "- examples/mine.md\n") {
		t.Fatalf("the merge must not be told about files that were not written:\n%s", md)
	}
}

// A user's skill evolved with new files goes back exactly to what it was.
func TestApplySkillCandidates_RestoreUndoesFilesAddedToAUsersSkill(t *testing.T) {
	dir := useSkillsDir(t)
	cli := newTestCLI()
	userContent := "---\nname: xpto\ndescription: my xpto skill\n---\n\n# My xpto\n\noriginal step\n"
	if err := os.MkdirAll(filepath.Join(dir, "xpto", "templates"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(skillFile(dir, "xpto"), []byte(userContent), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "xpto", "templates", "mine.md"), []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	evolve := "[[skill]]\nname: xpto\naction: evolve\nimprovement:\n- run scripts/check.sh first\n" +
		"[[file: scripts/check.sh]]\n#!/bin/sh\nexit 0\n[[/file]]\n[[/skill]]"
	if sum := cli.applySkillCandidates(context.Background(), evolve, selfEvolveAuto, stubMerger); len(sum.EvolvedBackup) != 1 {
		t.Fatalf("expected evolved-with-backup, got %+v", sum)
	}
	if got := packageFile(t, dir, "xpto", "scripts/check.sh"); got != "#!/bin/sh\nexit 0\n" {
		t.Fatalf("script not written: %q", got)
	}

	if restored, err := plugins.RestoreSkill("xpto"); err != nil || !restored {
		t.Fatalf("restore: %v %v", restored, err)
	}
	if got := packageFile(t, dir, "xpto", "SKILL.md"); got != userContent {
		t.Fatalf("SKILL.md not restored:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "xpto", "scripts")); !os.IsNotExist(err) {
		t.Fatal("the script the engine added must go away with the restore")
	}
	if got := packageFile(t, dir, "xpto", "templates/mine.md"); got != "mine\n" {
		t.Fatalf("the user's own file must stay: %q", got)
	}
}

// An evolution adds to a skill. A merge that comes back with half the skill
// gone is refused, and the skill on disk is left exactly as it was.
func TestApplySkillCandidates_RefusesAMergeThatDropsTheSkill(t *testing.T) {
	dir := useSkillsDir(t)
	cli := newTestCLI()
	body := "# Long procedure\n\n" + strings.Repeat("- a step that took a long time to learn\n", 40)
	original := "---\nname: long-skill\ndescription: d\n---\n\n" + body
	if err := os.MkdirAll(filepath.Join(dir, "long-skill"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(skillFile(dir, "long-skill"), []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	lossy := func(context.Context, string, string, string) (string, error) {
		return "# Long procedure\n\n- only the new step", nil
	}
	evolve := "[[skill]]\nname: long-skill\naction: evolve\nimprovement:\n- only the new step\n[[/skill]]"
	sum := cli.applySkillCandidates(context.Background(), evolve, selfEvolveAuto, lossy)
	if sum.Failed != 1 || len(sum.Evolved)+len(sum.EvolvedBackup) != 0 {
		t.Fatalf("a lossy merge must be refused, got %+v", sum)
	}
	if got := packageFile(t, dir, "long-skill", "SKILL.md"); got != original {
		t.Fatalf("the skill must be untouched after a refused merge:\n%s", got)
	}
	if plugins.HasBackup("long-skill") {
		t.Fatal("no backup is taken for an evolution that did not happen")
	}

	failing := func(context.Context, string, string, string) (string, error) { return "", errors.New("merge refused") }
	if sum := cli.applySkillCandidates(context.Background(), evolve, selfEvolveAuto, failing); sum.Failed != 1 {
		t.Fatalf("a failed merge is counted, got %+v", sum)
	}
}

func TestLossyMerge(t *testing.T) {
	long := strings.Repeat("x", 1000)
	cases := []struct {
		name            string
		current, merged string
		want            bool
	}{
		{"grew", long, long + "more", false},
		{"tightened", long, long[:700], false},
		{"halved", long, long[:499], true},
		{"short skill rewritten shorter", "a few lines", "fewer", false},
	}
	for _, c := range cases {
		if got := lossyMerge(c.current, c.merged); got != c.want {
			t.Errorf("%s: lossyMerge = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestSelfEvolvePromptsTeachPackages(t *testing.T) {
	for _, want := range []string{"[[file: scripts/check.sh]]", "templates/<file>", "examples/<file>", "references/<file>", "no secrets"} {
		if !strings.Contains(selfEvolveSkillDirective, want) {
			t.Errorf("directive missing %q", want)
		}
	}
	if hint := skillAuthoringHint(); !strings.Contains(hint, "files") || !strings.Contains(hint, "scripts/") {
		t.Errorf("the in-turn authoring hint must mention bundled files:\n%s", hint)
	}
	if note := bundledFilesMergeNote(nil); note != "" {
		t.Errorf("no files, no note: %q", note)
	}
}
