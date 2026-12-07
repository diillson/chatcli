/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package plugins

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func runSkill(t *testing.T, payload string) (string, error) {
	t.Helper()
	return NewBuiltinSkillPlugin().Execute(context.Background(), []string{payload})
}

func mustRunSkill(t *testing.T, payload string) string {
	t.Helper()
	out, err := runSkill(t, payload)
	if err != nil {
		t.Fatalf("@skill %s: %v", payload, err)
	}
	return out
}

func readFile(t *testing.T, parts ...string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		t.Fatalf("read %s: %v", filepath.Join(parts...), err)
	}
	return string(data)
}

func TestCleanSkillFilePath(t *testing.T) {
	valid := map[string]string{
		"scripts/check.sh":        "scripts/check.sh",
		" ./templates/pr.md ":     "templates/pr.md",
		`references\api\auth.md`:  "references/api/auth.md",
		"examples/a/b/case.md":    "examples/a/b/case.md",
		"assets/_partial.tmpl":    "assets/_partial.tmpl",
		"glossary.md":             "glossary.md",
		"GLOSSARY.MD":             "GLOSSARY.MD",
		"templates/Dockerfile":    "templates/Dockerfile",
		"references/v1.2-beta.md": "references/v1.2-beta.md",
	}
	for raw, want := range valid {
		got, err := CleanSkillFilePath(raw)
		if err != nil || got != want {
			t.Errorf("CleanSkillFilePath(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	invalid := []string{
		"", "   ",
		"/etc/passwd", `C:\Windows\system.ini`, "c:/x.md",
		"../other/SKILL.md", "scripts/../../x.sh", "references/../../../etc/hosts", "..",
		"SKILL.md", "skill.md", "notes.txt", "run.sh",
		"scripts/sub/deep.sh", "scripts",
		"bin/tool", "notes/a.md",
		".env", "scripts/.hidden", "references/.git/config",
		"scripts/has space.sh", "scripts/a;rm.sh", "templates/$(x).md", "references/a\x00b.md",
		"references/a/b/c/d.md",
	}
	for _, raw := range invalid {
		if got, err := CleanSkillFilePath(raw); err == nil {
			t.Errorf("CleanSkillFilePath(%q) accepted as %q", raw, got)
		}
	}
}

func TestSkill_CreateWithFilesWritesThePackage(t *testing.T) {
	dir := withSkillsDir(t)
	out := mustRunSkill(t, `{"cmd":"create","args":{"name":"release-notes","description":"Write release notes",
		"content":"# Release notes\n\n1. Run scripts/merged.sh <tag>.\n2. Fill templates/notes.md.",
		"files":[
			{"path":"scripts/merged.sh","content":"#!/usr/bin/env bash\ngit log --merges \"$1\"..HEAD\n"},
			{"path":"templates/notes.md","content":"## Highlights\n\n- \n"},
			{"path":"examples/v1.md","content":"# v1.0 notes\n"}
		]}}`)

	if got := readFile(t, dir, "release-notes", "templates", "notes.md"); got != "## Highlights\n\n- \n" {
		t.Fatalf("template content: %q", got)
	}
	if got := readFile(t, dir, "release-notes", "scripts", "merged.sh"); !strings.HasPrefix(got, "#!/usr/bin/env bash") {
		t.Fatalf("script content: %q", got)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(dir, "release-notes", "scripts", "merged.sh"))
		if err != nil || info.Mode().Perm() != 0o700 {
			t.Fatalf("a script with a shebang must be runnable by its owner only: %v %v", info.Mode().Perm(), err)
		}
		info, _ = os.Stat(filepath.Join(dir, "release-notes", "templates", "notes.md"))
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("a template is never executable: %v", info.Mode().Perm())
		}
	}
	for _, want := range []string{"Wrote 3 bundled file(s)", "scripts/merged.sh (script", "templates/notes.md (template", "examples/v1.md (example"} {
		if !strings.Contains(out, want) {
			t.Errorf("result missing %q:\n%s", want, out)
		}
	}
	// examples/v1.md is never mentioned in the body: the author is told.
	if !strings.Contains(out, "never mentions examples/v1.md") || strings.Contains(out, "never mentions scripts/merged.sh") {
		t.Errorf("only the unreferenced file must be flagged:\n%s", out)
	}

	show := mustRunSkill(t, `{"cmd":"show","args":{"name":"release-notes"}}`)
	if !strings.Contains(show, "# Release notes") || !strings.Contains(show, "- scripts/merged.sh (script") {
		t.Fatalf("show must print the body and the bundled files:\n%s", show)
	}
	if file := mustRunSkill(t, `{"cmd":"show","args":{"name":"release-notes","file":"templates/notes.md"}}`); file != "## Highlights\n\n- \n" {
		t.Fatalf("show file: %q", file)
	}
	if _, err := runSkill(t, `{"cmd":"show","args":{"name":"release-notes","file":"templates/nope.md"}}`); err == nil ||
		!strings.Contains(err.Error(), "templates/notes.md") {
		t.Fatalf("a missing file must list what the package bundles: %v", err)
	}
	if _, err := runSkill(t, `{"cmd":"show","args":{"name":"release-notes","file":"../../x"}}`); err == nil {
		t.Fatal("show must refuse a path outside the package")
	}
}

func TestSkill_FilesAcceptTheMapSpelling(t *testing.T) {
	dir := withSkillsDir(t)
	mustRunSkill(t, `{"cmd":"create","args":{"name":"lint-fix","description":"d","content":"Run scripts/lint.sh, see style.md",
		"files":{"scripts/lint.sh":"golangci-lint run\n","style.md":"# Style\n"}}}`)
	if got := readFile(t, dir, "lint-fix", "scripts", "lint.sh"); got != "golangci-lint run\n" {
		t.Fatalf("script: %q", got)
	}
	if got := readFile(t, dir, "lint-fix", "style.md"); got != "# Style\n" {
		t.Fatalf("doc: %q", got)
	}
	// A list using the other key names a model reaches for.
	mustRunSkill(t, `{"cmd":"update","args":{"name":"lint-fix","files":[{"file":"examples/run.md","body":"# Run\n"}]}}`)
	if got := readFile(t, dir, "lint-fix", "examples", "run.md"); got != "# Run\n" {
		t.Fatalf("example: %q", got)
	}
}

// The agent loop flattens {cmd, args} into flags before a plugin sees it, so
// each file object arrives as a JSON string. That is the form every real
// call takes, and it must write the same package as the envelope does.
func TestSkill_FilesSurviveTheFlattenedArgvForm(t *testing.T) {
	dir := withSkillsDir(t)
	p := NewBuiltinSkillPlugin()
	run := func(argv ...string) string {
		t.Helper()
		out, err := p.Execute(context.Background(), argv)
		if err != nil {
			t.Fatalf("@skill %v: %v", argv, err)
		}
		return out
	}

	// Two files: repeated flag, one JSON object string each.
	run("create", "--name", "flat-two", "--description", "d", "--content", "Run scripts/a.sh, fill templates/t.md",
		"--files", `{"path":"scripts/a.sh","content":"#!/bin/sh\necho a\n"}`,
		"--files", `{"path":"templates/t.md","content":"## T\n"}`)
	if got := readFile(t, dir, "flat-two", "scripts", "a.sh"); got != "#!/bin/sh\necho a\n" {
		t.Fatalf("script: %q", got)
	}
	if got := readFile(t, dir, "flat-two", "templates", "t.md"); got != "## T\n" {
		t.Fatalf("template: %q", got)
	}

	// One file: a single flag, which the argv parser would otherwise hand
	// over as a bare string.
	run("create", "--name", "flat-one", "--description", "d", "--content", "See examples/e.md",
		"--files", `{"path":"examples/e.md","content":"# E\n"}`)
	if got := readFile(t, dir, "flat-one", "examples", "e.md"); got != "# E\n" {
		t.Fatalf("example: %q", got)
	}

	// The map spelling, flattened to one JSON string.
	run("create", "--name", "flat-map", "--description", "d", "--content", "Run scripts/m.sh, read notes.md",
		"--files", `{"scripts/m.sh":"echo m\n","notes.md":"# N\n"}`)
	if got := readFile(t, dir, "flat-map", "scripts", "m.sh"); got != "echo m\n" {
		t.Fatalf("script: %q", got)
	}

	// Removal by repeated and by single flag.
	run("update", "--name", "flat-two", "--remove_files", "scripts/a.sh", "--remove_files", "templates/t.md")
	if entries, _ := os.ReadDir(filepath.Join(dir, "flat-two")); len(entries) != 1 {
		t.Fatalf("both files must be removed, %d entries left", len(entries))
	}
	run("update", "--name", "flat-one", "--remove_files", "examples/e.md")
	if _, err := os.Stat(filepath.Join(dir, "flat-one", "examples")); !os.IsNotExist(err) {
		t.Fatal("single --remove_files did not remove the file")
	}

	// A single object and a list wrapped in a string, in the envelope form.
	mustRunSkill(t, `{"cmd":"create","args":{"name":"env-single","description":"d","content":"See a.md","files":{"path":"a.md","content":"# A\n"}}}`)
	if got := readFile(t, dir, "env-single", "a.md"); got != "# A\n" {
		t.Fatalf("single object: %q", got)
	}
	mustRunSkill(t, `{"cmd":"create","args":{"name":"env-wrapped","description":"d","content":"See b.md","files":"[{\"path\":\"b.md\",\"content\":\"# B\\n\"}]"}}`)
	if got := readFile(t, dir, "env-wrapped", "b.md"); got != "# B\n" {
		t.Fatalf("string-wrapped list: %q", got)
	}

	// What is not a file object is refused, never guessed at.
	for _, bad := range [][]string{
		{"create", "--name", "flat-bad", "--description", "d", "--content", "b", "--files", "scripts/a.sh"},
		{"create", "--name", "flat-bad", "--description", "d", "--content", "b", "--files", `{"scripts/a.sh":{"nested":true}}`},
		{"create", "--name", "flat-bad", "--description", "d", "--content", "b", "--files", `{"path":"scripts/a.sh","content":7}`},
	} {
		if _, err := p.Execute(context.Background(), bad); err == nil {
			t.Errorf("%v must be refused", bad)
		}
		if _, err := os.Stat(filepath.Join(dir, "flat-bad")); !os.IsNotExist(err) {
			t.Errorf("%v left a skill behind", bad)
			_ = os.RemoveAll(filepath.Join(dir, "flat-bad"))
		}
	}
}

// One bad file must leave nothing behind: not the other files, and not a
// SKILL.md pointing at files that were never written.
func TestSkill_InvalidFileWritesNothing(t *testing.T) {
	dir := withSkillsDir(t)
	cases := map[string]string{
		"traversal":  `[{"path":"scripts/ok.sh","content":"echo ok\n"},{"path":"../../escape.sh","content":"x"}]`,
		"absolute":   `[{"path":"/tmp/escape.sh","content":"x"}]`,
		"skill md":   `[{"path":"SKILL.md","content":"hijack"}]`,
		"empty":      `[{"path":"scripts/a.sh","content":"   "}]`,
		"binary":     `[{"path":"assets/a.bin","content":"a\u0000b"}]`,
		"bad folder": `[{"path":"bin/a.sh","content":"x"}]`,
		"not a list": `"scripts/a.sh"`,
		"bad shape":  `[{"path":123}]`,
	}
	for name, files := range cases {
		_, err := runSkill(t, `{"cmd":"create","args":{"name":"bad-pkg","description":"d","content":"body","files":`+files+`}}`)
		if err == nil {
			t.Errorf("%s: create must fail", name)
		}
		if _, statErr := os.Stat(filepath.Join(dir, "bad-pkg")); !os.IsNotExist(statErr) {
			t.Errorf("%s: a refused create left the skill directory behind", name)
			_ = os.RemoveAll(filepath.Join(dir, "bad-pkg"))
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escape.sh")); !os.IsNotExist(err) {
		t.Fatal("a file escaped the skills directory")
	}

	big := strings.Repeat("x", maxSkillFileBytes+1)
	payload, _ := json.Marshal(map[string]interface{}{"cmd": "create", "args": map[string]interface{}{
		"name": "bad-pkg", "description": "d", "content": "body",
		"files": []map[string]string{{"path": "references/big.md", "content": big}},
	}})
	if _, err := runSkill(t, string(payload)); err == nil || !strings.Contains(err.Error(), "at most") {
		t.Fatalf("an oversized file must be refused: %v", err)
	}

	var many []map[string]string
	for i := 0; i <= maxSkillFilesPerCall; i++ {
		many = append(many, map[string]string{"path": "examples/e" + strings.Repeat("x", i+1) + ".md", "content": "x"})
	}
	payload, _ = json.Marshal(map[string]interface{}{"cmd": "create", "args": map[string]interface{}{
		"name": "bad-pkg", "description": "d", "content": "body", "files": many,
	}})
	if _, err := runSkill(t, string(payload)); err == nil {
		t.Fatal("too many files in one call must be refused")
	}
	if _, err := runSkill(t, `{"cmd":"create","args":{"name":"bad-pkg","description":"d","content":"body","remove_files":["scripts/a.sh"]}}`); err == nil {
		t.Fatal("remove_files on create must be refused")
	}
}

func TestSkill_UpdateAddsReplacesAndRemovesFiles(t *testing.T) {
	dir := withSkillsDir(t)
	mustRunSkill(t, `{"cmd":"create","args":{"name":"deploy-x","description":"How to deploy X","content":"Run scripts/deploy.sh",
		"triggers":["deploy x"],
		"files":[{"path":"scripts/deploy.sh","content":"make release\n"},{"path":"scripts/old.sh","content":"legacy\n"},{"path":"references/deep/notes.md","content":"n\n"}]}}`)

	// Files only: the body, description and triggers stay as they were.
	out := mustRunSkill(t, `{"cmd":"update","args":{"name":"deploy-x",
		"files":[{"path":"scripts/deploy.sh","content":"make release-v2\n"},{"path":"scripts/deploy.sh","content":"make release-v3\n"},{"path":"examples/rollback.md","content":"# Rollback\n"}],
		"remove_files":["scripts/old.sh","references/deep/notes.md","scripts/never-there.sh"]}}`)

	if got := readFile(t, dir, "deploy-x", "scripts", "deploy.sh"); got != "make release-v3\n" {
		t.Fatalf("the same path given twice keeps the last content, got %q", got)
	}
	if got := readFile(t, dir, "deploy-x", "examples", "rollback.md"); got != "# Rollback\n" {
		t.Fatalf("example: %q", got)
	}
	for _, gone := range []string{"scripts/old.sh", "references/deep/notes.md", "references/deep", "references"} {
		if _, err := os.Stat(filepath.Join(dir, "deploy-x", filepath.FromSlash(gone))); !os.IsNotExist(err) {
			t.Errorf("%s must be gone (folders left empty are pruned)", gone)
		}
	}
	md := readFile(t, dir, "deploy-x", "SKILL.md")
	for _, want := range []string{"Run scripts/deploy.sh", `description: "How to deploy X"`, `- "deploy x"`} {
		if !strings.Contains(md, want) {
			t.Errorf("a files-only update must keep %q:\n%s", want, md)
		}
	}
	for _, want := range []string{"Removed: scripts/old.sh, references/deep/notes.md.", "Not found (nothing removed): scripts/never-there.sh."} {
		if !strings.Contains(out, want) {
			t.Errorf("result missing %q:\n%s", want, out)
		}
	}
	if _, err := runSkill(t, `{"cmd":"update","args":{"name":"deploy-x","remove_files":"../../x"}}`); err == nil {
		t.Fatal("a removal outside the package must be refused")
	}
	// remove_files as a single string.
	mustRunSkill(t, `{"cmd":"update","args":{"name":"deploy-x","remove_files":"examples/rollback.md"}}`)
	if _, err := os.Stat(filepath.Join(dir, "deploy-x", "examples")); !os.IsNotExist(err) {
		t.Fatal("single-string remove_files did not remove the file")
	}
}

// A link planted inside the package must not carry a write out of it.
func TestSkill_FilesNeverFollowLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating links needs privileges on Windows")
	}
	dir := withSkillsDir(t)
	mustRunSkill(t, `{"cmd":"create","args":{"name":"linked","description":"d","content":"body"}}`)
	outside := t.TempDir()
	victim := filepath.Join(outside, "victim.md")
	if err := os.WriteFile(victim, []byte("untouched"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "linked", "references")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, filepath.Join(dir, "linked", "notes.md")); err != nil {
		t.Fatal(err)
	}
	for _, files := range []string{
		`[{"path":"references/victim.md","content":"overwritten"}]`,
		`[{"path":"references/new.md","content":"planted"}]`,
		`[{"path":"notes.md","content":"overwritten"}]`,
	} {
		if _, err := runSkill(t, `{"cmd":"update","args":{"name":"linked","files":`+files+`}}`); err == nil ||
			!strings.Contains(err.Error(), "link") {
			t.Errorf("write through a link must be refused (%s): %v", files, err)
		}
	}
	if _, err := runSkill(t, `{"cmd":"update","args":{"name":"linked","remove_files":["references/victim.md"]}}`); err == nil {
		t.Error("removal through a link must be refused")
	}
	if got := readFile(t, victim); got != "untouched" {
		t.Fatalf("a file outside the package was changed: %q", got)
	}
	if _, err := os.Stat(filepath.Join(outside, "new.md")); !os.IsNotExist(err) {
		t.Fatal("a file was planted outside the package")
	}
	// A folder where a file is expected, and a file where a folder is.
	mustRunSkill(t, `{"cmd":"create","args":{"name":"shapes","description":"d","content":"body","files":[{"path":"examples/a.md","content":"x"}]}}`)
	if err := os.MkdirAll(filepath.Join(dir, "shapes", "templates", "t.md"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := runSkill(t, `{"cmd":"update","args":{"name":"shapes","files":[{"path":"templates/t.md","content":"x"}]}}`); err == nil {
		t.Error("a folder must not be overwritten as a file")
	}
	if _, err := runSkill(t, `{"cmd":"update","args":{"name":"shapes","files":[{"path":"examples/a.md/b.md","content":"x"}]}}`); err == nil {
		t.Error("a file must not be used as a folder")
	}
}

func TestSkill_ExportImportCarriesThePackage(t *testing.T) {
	dir := withSkillsDir(t)
	mustRunSkill(t, `{"cmd":"create","args":{"name":"release-notes","description":"d","content":"Run scripts/merged.sh, fill templates/notes.md",
		"files":[{"path":"scripts/merged.sh","content":"#!/bin/sh\ngit log\n"},{"path":"templates/notes.md","content":"## Highlights\n"}]}}`)
	// A binary the pack cannot carry is named, not silently dropped.
	if err := os.WriteFile(filepath.Join(dir, "release-notes", "templates", "logo.bin"), []byte{0, 1, 2}, 0o600); err != nil {
		t.Fatal(err)
	}
	packPath := filepath.Join(t.TempDir(), "pack.json")
	out := mustRunSkill(t, `{"cmd":"export","args":{"out":`+quotedJSON(packPath)+`}}`)
	if !strings.Contains(out, "release-notes/templates/logo.bin") {
		t.Fatalf("export must say what it left out:\n%s", out)
	}
	var pack skillPack
	if err := json.Unmarshal([]byte(readFile(t, packPath)), &pack); err != nil {
		t.Fatal(err)
	}
	if pack.Version != skillPackVersion || len(pack.Skills) != 1 || len(pack.Skills[0].Files) != 2 {
		t.Fatalf("pack: version=%d skills=%d files=%v", pack.Version, len(pack.Skills), pack.Skills)
	}

	// Install into a clean directory.
	fresh := withSkillsDir(t)
	mustRunSkill(t, `{"cmd":"import","args":{"path":`+quotedJSON(packPath)+`}}`)
	if got := readFile(t, fresh, "release-notes", "scripts", "merged.sh"); got != "#!/bin/sh\ngit log\n" {
		t.Fatalf("imported script: %q", got)
	}
	if got := readFile(t, fresh, "release-notes", "templates", "notes.md"); got != "## Highlights\n" {
		t.Fatalf("imported template: %q", got)
	}

	// A pack from someone else: a hostile file is left out by name, the
	// skill and its honest files still install.
	pack.Skills[0].Name = "from-outside"
	pack.Skills[0].Files = append(pack.Skills[0].Files, skillFile{Path: "../../../escape.sh", Content: "x"})
	data, _ := json.Marshal(pack)
	hostile := filepath.Join(t.TempDir(), "hostile.json")
	if err := os.WriteFile(hostile, data, 0o600); err != nil {
		t.Fatal(err)
	}
	out = mustRunSkill(t, `{"cmd":"import","args":{"path":`+quotedJSON(hostile)+`}}`)
	if !strings.Contains(out, "escape.sh (invalid file)") {
		t.Fatalf("import must name the rejected file:\n%s", out)
	}
	if got := readFile(t, fresh, "from-outside", "templates", "notes.md"); got != "## Highlights\n" {
		t.Fatalf("honest file of the pack not installed: %q", got)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(fresh), "escape.sh")); !os.IsNotExist(err) {
		t.Fatal("a pack wrote outside the skills directory")
	}
}

// A pack written before skills could bundle files still installs as it did.
func TestSkill_ImportsVersion1Pack(t *testing.T) {
	dir := withSkillsDir(t)
	packPath := filepath.Join(t.TempDir(), "v1.json")
	v1 := `{"version":1,"skills":[{"name":"old-skill","content":"---\nname: old-skill\ndescription: d\n---\nlegacy body\n"}]}`
	if err := os.WriteFile(packPath, []byte(v1), 0o600); err != nil {
		t.Fatal(err)
	}
	mustRunSkill(t, `{"cmd":"import","args":{"path":`+quotedJSON(packPath)+`}}`)
	if got := readFile(t, dir, "old-skill", "SKILL.md"); !strings.Contains(got, "legacy body") {
		t.Fatalf("v1 pack not installed: %q", got)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "old-skill"))
	if len(entries) != 1 {
		t.Fatalf("a v1 pack installs SKILL.md only, got %d entries", len(entries))
	}
}

// Restoring a user's original takes away the files added after the backup —
// unless the user has edited one since, in which case it is theirs.
func TestRestoreSkill_RemovesFilesAddedSinceBackup(t *testing.T) {
	dir := withSkillsDir(t)
	mustRunSkill(t, `{"cmd":"create","args":{"name":"mine","description":"d","content":"original body",
		"files":[{"path":"templates/mine.md","content":"user template\n"}]}}`)

	NoteFilesAddedSinceBackup("mine", map[string]string{"scripts/x.sh": "x"}) // no backup yet: ignored
	if _, err := os.Stat(filepath.Join(dir, "mine", skillBackupFilesName)); !os.IsNotExist(err) {
		t.Fatal("no ledger may be written without a backup")
	}
	if made, err := BackupSkill("mine"); err != nil || !made {
		t.Fatalf("backup: %v %v", made, err)
	}
	if _, err := SaveSkill(AutoSkillInput{Name: "mine", Description: "d", Content: "evolved body", Files: []AutoSkillFile{
		{Path: "scripts/added.sh", Content: "echo added\n"},
		{Path: "examples/edited.md", Content: "as written\n"},
	}}, true); err != nil {
		t.Fatal(err)
	}
	NoteFilesAddedSinceBackup("mine", map[string]string{"scripts/added.sh": "echo added\n", "examples/edited.md": "as written\n"})
	// The user edits one of the added files afterwards.
	if err := os.WriteFile(filepath.Join(dir, "mine", "examples", "edited.md"), []byte("user changed this\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if content, ok := ReadSkillFile("mine", "scripts/added.sh"); !ok || content != "echo added\n" {
		t.Fatalf("ReadSkillFile: %q %v", content, ok)
	}
	if _, ok := ReadSkillFile("mine", "../x"); ok {
		t.Fatal("ReadSkillFile must refuse a path outside the package")
	}
	if _, ok := ReadSkillFile("Bad Name", "scripts/added.sh"); ok {
		t.Fatal("ReadSkillFile must refuse an invalid skill name")
	}

	restored, err := RestoreSkill("mine")
	if err != nil || !restored {
		t.Fatalf("restore: %v %v", restored, err)
	}
	if got := readFile(t, dir, "mine", "SKILL.md"); !strings.Contains(got, "original body") {
		t.Fatalf("SKILL.md not restored: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "mine", "scripts")); !os.IsNotExist(err) {
		t.Fatal("a file added after the backup must go away with the restore")
	}
	if got := readFile(t, dir, "mine", "examples", "edited.md"); got != "user changed this\n" {
		t.Fatalf("a file the user edited must stay: %q", got)
	}
	if got := readFile(t, dir, "mine", "templates", "mine.md"); got != "user template\n" {
		t.Fatalf("a file of the original must stay: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "mine", skillBackupFilesName)); !os.IsNotExist(err) {
		t.Fatal("the ledger is consumed by the restore")
	}
}

func TestSkillSchemaAndUsageDescribeFiles(t *testing.T) {
	p := NewBuiltinSkillPlugin()
	for _, text := range []string{p.Usage(), p.Schema(), p.Description()} {
		if !strings.Contains(text, "scripts") || !strings.Contains(text, "templates") {
			t.Errorf("the model must be told a skill can bundle files:\n%.200s", text)
		}
	}
	if !json.Valid([]byte(p.Schema())) {
		t.Fatal("schema is not valid JSON")
	}
}

func quotedJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
