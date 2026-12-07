/*
 * ChatCLI - Persona System
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package persona

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"go.uber.org/zap"
)

// writePackage lays a skill package out on disk: relative path -> content.
func writePackage(t *testing.T, root, name string, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(root, name)
	for rel, content := range files {
		target := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func loadPackage(t *testing.T, dir string) *Skill {
	t.Helper()
	skill, err := NewLoader(zap.NewNop()).loadSkillFromPackage(dir)
	if err != nil {
		t.Fatalf("loadSkillFromPackage: %v", err)
	}
	return skill
}

const packageSkillMD = "---\nname: release-notes\ndescription: write release notes\n---\nRun scripts/merged.sh, then fill templates/notes.md.\n"

func TestLoader_MapsEveryKindOfBundledFile(t *testing.T) {
	dir := writePackage(t, t.TempDir(), "release-notes", map[string]string{
		"SKILL.md":               packageSkillMD,
		"SKILL.md.bak":           "old",
		"glossary.md":            "# Glossary",
		".DS_Store":              "junk",
		"scripts/merged.sh":      "#!/bin/sh\necho hi\n",
		"scripts/.hidden":        "junk",
		"references/api/auth.md": "# Auth",
		"references/.cache/x.md": "junk",
		"examples/v1.md":         "# Example",
		"templates/notes.md":     "## Highlights",
		"assets/logo.txt":        "ascii",
		"assets/a/b/c/deep.txt":  "too deep",
		"notes/stray.md":         "not a package folder",
	})
	skill := loadPackage(t, dir)

	var got []string
	for _, f := range skill.BundledFiles() {
		got = append(got, f.Kind+":"+f.Rel)
		if !filepath.IsAbs(f.Abs) {
			t.Errorf("%s: path not absolute: %s", f.Rel, f.Abs)
		}
	}
	want := []string{
		"doc:glossary.md",
		"reference:references/api/auth.md",
		"example:examples/v1.md",
		"template:templates/notes.md",
		"asset:assets/logo.txt",
		"script:scripts/merged.sh",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("bundled files:\n got %v\nwant %v", got, want)
	}
	if !skill.HasBundledFiles() {
		t.Fatal("HasBundledFiles must be true for a package with files")
	}

	// PackageFiles sees the same package without parsing SKILL.md.
	var fromDir []string
	for _, f := range PackageFiles(dir) {
		fromDir = append(fromDir, f.Kind+":"+f.Rel)
	}
	if strings.Join(fromDir, "|") != strings.Join(want, "|") {
		t.Fatalf("PackageFiles disagrees with the loader:\n got %v\nwant %v", fromDir, want)
	}
}

func TestLoader_ResourceLinksAreNotFollowed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating links needs privileges on Windows")
	}
	root := t.TempDir()
	secret := filepath.Join(root, "secret.txt")
	if err := os.WriteFile(secret, []byte("not part of the skill"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := writePackage(t, root, "linked", map[string]string{
		"SKILL.md":           packageSkillMD,
		"references/real.md": "# Real",
	})
	if err := os.Symlink(secret, filepath.Join(dir, "references", "leak.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root, filepath.Join(dir, "assets")); err != nil {
		t.Fatal(err)
	}
	skill := loadPackage(t, dir)
	if len(skill.Resources) != 1 || skill.Resources["references/real.md"] == "" {
		t.Fatalf("only the real file may be mapped, got %v", skill.Resources)
	}
}

func TestSkill_BundledFileLookupIsConfinedToThePackage(t *testing.T) {
	dir := writePackage(t, t.TempDir(), "release-notes", map[string]string{
		"SKILL.md":           packageSkillMD,
		"templates/notes.md": "## Highlights",
	})
	skill := loadPackage(t, dir)

	for _, ask := range []string{"templates/notes.md", " ./templates/notes.md ", `templates\notes.md`} {
		if runtime.GOOS != "windows" && strings.Contains(ask, `\`) {
			continue // a backslash is a separator only on Windows
		}
		f, ok := skill.BundledFile(ask)
		if !ok || f.Kind != "template" {
			t.Errorf("BundledFile(%q) = %+v, %v", ask, f, ok)
		}
	}
	for _, ask := range []string{"", "SKILL.md", "../release-notes/templates/notes.md", "/etc/hosts", "templates/missing.md"} {
		if f, ok := skill.BundledFile(ask); ok {
			t.Errorf("BundledFile(%q) must not resolve, got %+v", ask, f)
		}
	}
}

func TestSkillResourceBlock_OnDiskAndByFetch(t *testing.T) {
	dir := writePackage(t, t.TempDir(), "release-notes", map[string]string{
		"SKILL.md":           packageSkillMD,
		"scripts/merged.sh":  "#!/bin/sh\n",
		"templates/notes.md": "## Highlights",
	})
	skill := loadPackage(t, dir)

	onDisk := SkillResourceBlock(skill, ResourceListing{})
	for _, want := range []string{
		"template `templates/notes.md` — " + filepath.Join(dir, "templates", "notes.md"),
		"script `scripts/merged.sh` — run: `bash '" + filepath.Join(dir, "scripts", "merged.sh") + "'`",
		"never guess their contents",
	} {
		if !strings.Contains(onDisk, want) {
			t.Errorf("on-disk listing missing %q:\n%s", want, onDisk)
		}
	}

	// A surface without file tools: no paths, no scripts, and the way to
	// read a file spelled out.
	fetched := SkillResourceBlock(skill, ResourceListing{Fetch: "call the reader"})
	if !strings.Contains(fetched, "call the reader") || !strings.Contains(fetched, "- template `templates/notes.md`\n") {
		t.Errorf("fetch listing wrong:\n%s", fetched)
	}
	if strings.Contains(fetched, "scripts/merged.sh") || strings.Contains(fetched, dir) {
		t.Errorf("fetch listing must not name scripts or absolute paths:\n%s", fetched)
	}

	// Past the cap the rest is counted, not dropped without a word.
	capped := SkillResourceBlock(skill, ResourceListing{Max: 1})
	if !strings.Contains(capped, "and 1 more in "+dir) {
		t.Errorf("capped listing must say what it left out:\n%s", capped)
	}

	// Nothing bundled, nothing said.
	bare := &Skill{Name: "bare", Content: "body"}
	if got := SkillResourceBlock(bare, ResourceListing{}); got != "" {
		t.Errorf("a skill without files must render nothing, got %q", got)
	}
	if bare.HasBundledFiles() || (*Skill)(nil).HasBundledFiles() {
		t.Error("HasBundledFiles must be false for a bare or nil skill")
	}
	onlyScript := &Skill{Name: "s", Scripts: map[string]string{"scripts/a.sh": "/x/scripts/a.sh"}}
	if got := SkillResourceBlock(onlyScript, ResourceListing{Fetch: "call the reader"}); got != "" {
		t.Errorf("a script-only package has nothing a tool-less surface can use, got %q", got)
	}
}

func TestInferExecutionCommand_PythonUsesTheInterpreterThatExists(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows always runs python")
	}
	original := pythonOnPath
	t.Cleanup(func() { pythonOnPath = original })

	pythonOnPath = func(string) (string, error) { return "/usr/bin/python3", nil }
	if got := InferExecutionCommand("a.py", "/s/scripts/a.py"); got != "python3 '/s/scripts/a.py'" {
		t.Fatalf("with python3 on PATH: %q", got)
	}
	pythonOnPath = func(string) (string, error) { return "", os.ErrNotExist }
	if got := InferExecutionCommand("a.py", "/s/scripts/a.py"); got != "python '/s/scripts/a.py'" {
		t.Fatalf("without python3: %q", got)
	}
	// The other interpreters are untouched.
	for name, want := range map[string]string{"a.sh": "bash '/x'", "a.js": "node '/x'", "run": "'/x'"} {
		if got := InferExecutionCommand(name, "/x"); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

func TestIsResourceDir(t *testing.T) {
	for _, d := range []string{"scripts", "references", "examples", "templates", "assets"} {
		if !IsResourceDir(d) {
			t.Errorf("%q must be a package folder", d)
		}
	}
	for _, d := range []string{"", "notes", "Scripts", "..", "."} {
		if IsResourceDir(d) {
			t.Errorf("%q must not be a package folder", d)
		}
	}
}

func TestBuilder_ListsReferencesExamplesAndTemplates(t *testing.T) {
	dir := writePackage(t, t.TempDir(), "release-notes", map[string]string{
		"SKILL.md":           packageSkillMD,
		"templates/notes.md": "## Highlights",
		"examples/v1.md":     "# Example",
	})
	skill := loadPackage(t, dir)
	var parts []string
	NewBuilder(zap.NewNop(), NewLoader(zap.NewNop())).appendSkillResources(&parts, skill)
	text := strings.Join(parts, "\n")
	for _, want := range []string{"[REFERENCES, EXAMPLES AND TEMPLATES]", `template: "templates/notes.md"`, `example: "examples/v1.md"`, filepath.Join(dir, "examples", "v1.md")} {
		if !strings.Contains(text, want) {
			t.Errorf("builder resources missing %q:\n%s", want, text)
		}
	}
}
