/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diillson/chatcli/pkg/persona"
	"go.uber.org/zap"
)

// newPackageFixture installs one skill package (relative path -> content)
// under an isolated project and returns the CLI and the loaded skill.
func newPackageFixture(t *testing.T, name string, files map[string]string) (*ChatCLI, *persona.Skill) {
	t.Helper()
	project := t.TempDir()
	dir := filepath.Join(project, ".agent", "skills", name)
	for rel, content := range files {
		target := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mgr := persona.NewManager(zap.NewNop())
	mgr.SetProjectDir(project)
	if _, err := mgr.RefreshSkills(); err != nil {
		t.Fatalf("RefreshSkills: %v", err)
	}
	skill, err := mgr.GetSkillByName(name)
	if err != nil || skill == nil {
		t.Fatalf("skill %q not loaded: %v", name, err)
	}
	return &ChatCLI{logger: zap.NewNop(), personaHandler: &PersonaHandler{manager: mgr, logger: zap.NewNop()}}, skill
}

var releaseNotesPackage = map[string]string{
	"SKILL.md":           "---\nname: release-notes\ndescription: write release notes\ntriggers:\n  - release notes\n---\nRun scripts/merged.sh, then fill templates/notes.md.\n",
	"scripts/merged.sh":  "#!/bin/sh\ngit log --merges\n",
	"templates/notes.md": "## Highlights\n\n- \n",
	"references/blob.md": "ok\x00binary",
}

// Whatever becomes of the body — inlined, deferred, already shown — the
// package's files are named, or the body's "run scripts/merged.sh" points
// at something the model cannot find.
func TestRenderSkillEntries_NamesBundledFilesInEveryBodyForm(t *testing.T) {
	_, skill := newPackageFixture(t, "release-notes", releaseNotesPackage)
	script := "script `scripts/merged.sh` — run: `bash '" + filepath.Join(skill.Dir, "scripts", "merged.sh") + "'`"

	render := func(cur skillCuration) string {
		var b strings.Builder
		renderSkillEntriesCurated(&b, []*persona.Skill{skill}, cur)
		return b.String()
	}

	inline := render(skillCuration{Budget: 10_000})
	if !strings.Contains(inline, "fill templates/notes.md") || !strings.Contains(inline, script) {
		t.Fatalf("inline form must carry the body and the files:\n%s", inline)
	}

	deferred := render(skillCuration{Budget: 10_000, DeferAll: true})
	if strings.Contains(deferred, "fill templates/notes.md") || !strings.Contains(deferred, "Body not inlined") || !strings.Contains(deferred, script) {
		t.Fatalf("deferred form must point at the body and still name the files:\n%s", deferred)
	}

	repeat := render(skillCuration{Budget: 10_000, Injected: map[string]string{skill.Name: skillBodyFingerprint(skill)}})
	if !strings.Contains(repeat, "already provided earlier") || !strings.Contains(repeat, script) {
		t.Fatalf("repeat form must still name the files:\n%s", repeat)
	}

	// Chat with context_pull: files by name, no paths, no scripts.
	pull := render(skillCuration{Budget: 10_000, Files: skillFilesByPull})
	if !strings.Contains(pull, "- template `templates/notes.md`\n") || !strings.Contains(pull, "context_pull") {
		t.Fatalf("pull form must name the readable files and how to read them:\n%s", pull)
	}
	if strings.Contains(pull, "scripts/merged.sh`") || strings.Contains(pull, filepath.Join(skill.Dir, "templates")) {
		t.Fatalf("pull form must not offer scripts or paths a tool-less model cannot use:\n%s", pull)
	}

	// Chat with nothing to read with: naming files would only invite guessing.
	hidden := render(skillCuration{Budget: 10_000, Files: skillFilesHidden})
	if strings.Contains(hidden, "Bundled files") {
		t.Fatalf("hidden form must not name files:\n%s", hidden)
	}
	if !strings.Contains(hidden, "fill templates/notes.md") {
		t.Fatalf("hidden form must still carry the body:\n%s", hidden)
	}

	// The listing never eats the body budget: a body that fits exactly
	// still inlines although the package has files.
	exact := render(skillCuration{Budget: len(strings.TrimSpace(skill.Content))})
	if !strings.Contains(exact, "fill templates/notes.md") {
		t.Fatalf("the file list must not count against the body budget:\n%s", exact)
	}
}

func TestContextPull_ReadsABundledFileAndNothingElse(t *testing.T) {
	cli, skill := newPackageFixture(t, "release-notes", releaseNotesPackage)

	got := cli.runChatContextPull(`{"kind":"skill","name":"release-notes","file":"templates/notes.md"}`)
	if !strings.Contains(got, "## Highlights") || !strings.Contains(got, "template `templates/notes.md`") {
		t.Fatalf("bundled file not returned:\n%s", got)
	}
	// The nested and the "path" spellings a model may use instead.
	for _, call := range []string{
		`{"cmd":"skill","args":{"name":"release-notes","file":"templates/notes.md"}}`,
		`{"kind":"skill","skill":"release-notes","path":"./templates/notes.md"}`,
	} {
		if out := cli.runChatContextPull(call); !strings.Contains(out, "## Highlights") {
			t.Errorf("call %s did not return the file:\n%s", call, out)
		}
	}

	// The body pull now says which files exist, so the model learns of them
	// even when the body was deferred.
	body := cli.runChatContextPull(`{"kind":"skill","name":"release-notes"}`)
	if !strings.Contains(body, "fill templates/notes.md") || !strings.Contains(body, "- template `templates/notes.md`") {
		t.Fatalf("body pull must list the bundled files:\n%s", body)
	}

	// Only what the package ships can be read.
	outside := filepath.Join(skill.Dir, "..", "..", "..", "secret.txt")
	if err := os.WriteFile(filepath.Clean(outside), []byte("TOP SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"../../../secret.txt", filepath.Clean(outside), "SKILL.md", "templates/missing.md"} {
		out := cli.runChatContextPull(`{"kind":"skill","name":"release-notes","file":` + quoteJSON(file) + `}`)
		if strings.Contains(out, "TOP SECRET") || !strings.Contains(out, "has no bundled file") {
			t.Errorf("file %q must be refused with the list of what exists, got:\n%s", file, out)
		}
	}

	for call, want := range map[string]string{
		`{"kind":"skill","file":"templates/notes.md"}`:                        "needs the skill's name",
		`{"kind":"skill","name":"nope","file":"templates/notes.md"}`:          "no skill named",
		`{"kind":"skill","name":"release-notes","file":"references/blob.md"}`: "not a text file",
	} {
		if out := cli.runChatContextPull(call); !strings.Contains(out, want) {
			t.Errorf("call %s: want %q in:\n%s", call, want, out)
		}
	}

	if out := (&ChatCLI{}).runChatContextPull(`{"kind":"skill","name":"x","file":"a.md"}`); !strings.Contains(out, "no skill manager") {
		t.Errorf("without a manager the call must say so, got %q", out)
	}
}

func TestContextPull_BundledFileIsCappedNotSilentlyCut(t *testing.T) {
	cli, _ := newPackageFixture(t, "big", map[string]string{
		"SKILL.md":           "---\nname: big\ndescription: d\n---\nSee references/all.md.\n",
		"references/all.md":  strings.Repeat("line of reference\n", contextPullFileCap/10),
		"references/tiny.md": "no trailing newline",
	})
	out := cli.runChatContextPull(`{"kind":"skill","name":"big","file":"references/all.md"}`)
	if !strings.Contains(out, "[truncated:") {
		t.Fatalf("an oversized file must say it was cut:\n%s", out[len(out)-200:])
	}
	if out := cli.runChatContextPull(`{"kind":"skill","name":"big","file":"references/tiny.md"}`); !strings.HasSuffix(out, "no trailing newline\n") {
		t.Fatalf("a small file is returned whole, newline-terminated: %q", out)
	}
	bare, _ := newPackageFixture(t, "bare", map[string]string{"SKILL.md": "---\nname: bare\ndescription: d\n---\nbody\n"})
	if out := bare.runChatContextPull(`{"kind":"skill","name":"bare","file":"x.md"}`); !strings.Contains(out, "bundles no files") {
		t.Fatalf("a skill with no files must say so: %q", out)
	}
}

func TestSkillShow_ListsBundledFiles(t *testing.T) {
	cli, _ := newPackageFixture(t, "release-notes", releaseNotesPackage)
	sh := &SkillHandler{personaMgr: cli.personaHandler.GetManager()}
	out := captureStdout(t, func() { sh.Show("release-notes") })
	for _, want := range []string{"scripts/merged.sh", "templates/notes.md", "template", "script"} {
		if !strings.Contains(out, want) {
			t.Errorf("/skill show missing %q:\n%s", want, out)
		}
	}
}

func quoteJSON(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}
