/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
/*
 * BuiltinSkillPlugin — self-authoring skills as an @skill ReAct tool.
 *
 * It lets the agent CREATE and EVOLVE its own skills at runtime: when it learns
 * a reusable procedure, a project convention, or a workflow the user repeats,
 * it writes a SKILL.md into the user's global skills directory, where the loader
 * auto-discovers it on the next turn (and on every future session). This is the
 * "skills that get better over time" capability — inspired by hermes-agent's
 * skill authoring/management, implemented natively against ChatCLI's own skill
 * format.
 *
 * Division of labor with @memory: @memory stores FACTS ("the user prefers X");
 * @skill stores reusable PROCEDURES/KNOWLEDGE with triggers ("how to deploy
 * this project"). The skill is activated automatically when its triggers match
 * a future request.
 *
 * Self-contained: it writes to ~/.chatcli/skills (the same global directory the
 * loader scans and builtin.Seed populates), so no adapter wiring is required.
 */
package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"

	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/pkg/persona/usage"
	"github.com/diillson/chatcli/pkg/stateroot"
)

// skillNameRe constrains skill names to a safe slug (no path traversal).
var skillNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// skillsDirOverride lets tests redirect the skills directory.
var skillsDirOverride string

// SkillSessionAdapter backs the @skill subcommands that need the live
// session: pinning and the read-only registry lookups. Installing from a
// registry is deliberately NOT part of it — fetching third-party
// instructions into the prompt stays a human decision (/skill install).
type SkillSessionAdapter interface {
	Pin(name string) (string, error)
	Unpin(name string) (string, error)
	RegistrySearch(ctx context.Context, query string) (string, error)
	// RegistryInfo reads one registry only when from is set.
	RegistryInfo(ctx context.Context, name, from string) (string, error)
}

// skillAdapterHolder lets a nil adapter be stored (see memAdapterHolder).
type skillAdapterHolder struct{ a SkillSessionAdapter }

var skillAdapterAtom atomic.Value // stores skillAdapterHolder

// SetSkillAdapter wires the live adapter. Pass nil to clear it.
func SetSkillAdapter(a SkillSessionAdapter) { skillAdapterAtom.Store(skillAdapterHolder{a: a}) }

func currentSkillAdapter() SkillSessionAdapter {
	h, _ := skillAdapterAtom.Load().(skillAdapterHolder)
	return h.a
}

// BuiltinSkillPlugin is the @skill tool.
type BuiltinSkillPlugin struct{}

// NewBuiltinSkillPlugin returns a ready-to-register plugin.
func NewBuiltinSkillPlugin() *BuiltinSkillPlugin { return &BuiltinSkillPlugin{} }

// Name returns "@skill".
func (*BuiltinSkillPlugin) Name() string { return "@skill" }

// Description surfaces the tool.
func (*BuiltinSkillPlugin) Description() string {
	return "Author and evolve your own skills. When you learn a reusable procedure, a project convention, or a workflow the user repeats, save it as a skill so it auto-activates in future sessions. A skill is a package: besides its instructions it can bundle scripts to run, templates to fill in, worked examples and reference documents (files). Use create/update/list/show/remove; pin keeps a skill active for the whole session; search/info look a skill up in the registries (read-only)."
}

// Usage explains the canonical invocation.
func (*BuiltinSkillPlugin) Usage() string {
	return `<tool_call name="@skill" args='{"cmd":"create","args":{"name":"deploy-this-project","description":"How to deploy this project. Triggers on deploy requests.","triggers":["deploy","ship it"],"content":"# Deploy\n\nRun make release then ..."}}' />

Subcommands (cmd + args):
  create {name, description, content, triggers?, allowed_tools?, files?}
       name           kebab-case slug (a-z, 0-9, dash)
       description    one line; this is what decides relevance — make it good
       content        the skill body (markdown)
       triggers       optional keywords that auto-activate the skill
       allowed_tools  optional tool/capability list
       files          optional bundled files: [{"path":"scripts/check.sh","content":"..."}]
  update {name, ..., files?, remove_files?}
                       same fields; the skill must already exist. Fields left out keep
                       their stored value; files are added or replaced one by one, and
                       remove_files deletes bundled files by path
  list                 list saved skills
  show {name, file?}   print a skill's content and the files it bundles; with file, print that file

Bundled files (the "files" argument) — a skill is a package, not one markdown file:
  scripts/<file>       a command sequence worth running instead of retyping (text; give it a
                       shebang or a known extension: .sh .py .js .ts .rb .go .php .ps1)
  templates/<file>     a file to copy and fill in (a config, a PR body, a report skeleton)
  examples/<file>      a worked example of the input and the expected result
  references/<file>    long detail the body should point at instead of inlining
  assets/<file>        any other text the procedure needs
  <name>.md            a knowledge document next to SKILL.md
Write one when it saves a future run real work: a script when the same commands would be
retyped, a template when the output has a fixed shape, an example when the steps are easier
to follow than to describe, a reference when detail would bloat the body. Keep the body
short and make it say WHEN to read or run each file, by its relative path — a file the
body never mentions is never used. Paths are relative, inside the skill; text only,
up to 256 KB each.
  remove {name}        delete a skill
  restore {name}       bring back the previous version of a skill (after an update or self-evolve went wrong)
  stats                show activation analytics (which skills earn their keep)
  export {names?, out} bundle skills into a shareable JSON pack
  import {path}        install skills from a pack (overwrite optional)
  pin {name}           inject the skill into every turn of this session (until unpin)
  unpin {name}         stop injecting a pinned skill
  search {query}       read-only: find skills in the configured registries
  info {name, from?}   read-only: local install + registry metadata of one skill (from = one registry)

Installing or uninstalling registry skills is NOT available to this tool, by
design: third-party skills enter the prompt only when the user runs
/skill install <name>. Use search/info to recommend one and ask the user.
(The install alias here means import: a local pack file.)`
}

// Version is semver.
func (*BuiltinSkillPlugin) Version() string { return "1.3.0" }

// Path is empty for builtin plugins.
func (*BuiltinSkillPlugin) Path() string { return "" }

// Schema describes the subcommands.
func (*BuiltinSkillPlugin) Schema() string {
	field := func(name, typ string, req bool, desc string) map[string]interface{} {
		return map[string]interface{}{"name": name, "type": typ, "required": req, "description": desc}
	}
	schema := map[string]interface{}{
		"argsFormat": "JSON envelope {cmd, args} preferred",
		"subcommands": []map[string]interface{}{
			{
				"name":        "create",
				"description": "Create a new skill that auto-activates on its triggers in future sessions.",
				"flags": []map[string]interface{}{
					field("name", "string", true, "kebab-case slug."),
					field("description", "string", true, "One line; decides relevance."),
					field("content", "string", true, "Skill body (markdown)."),
					field("triggers", "array", false, "Keywords that auto-activate it."),
					field("allowed_tools", "array", false, "Tools the skill may use."),
					field("files", "array", false, "Bundled files, each {path, content}: scripts/<file> to run, templates/<file> to fill in, examples/<file>, references/<file>, assets/<file>, or <name>.md. Relative paths, text only. The body must say when to use each."),
				},
				"examples": []string{
					`{"cmd":"create","args":{"name":"deploy-x","description":"How to deploy project X","content":"# Deploy\n...","triggers":["deploy x"]}}`,
					`{"cmd":"create","args":{"name":"release-notes","description":"Write release notes from merged PRs","triggers":["release notes"],"content":"# Release notes\n\n1. Run scripts/merged-prs.sh <from-tag> to list the merged PRs.\n2. Fill templates/notes.md with them.","files":[{"path":"scripts/merged-prs.sh","content":"#!/usr/bin/env bash\nset -euo pipefail\ngit log --merges --oneline \"$1\"..HEAD\n"},{"path":"templates/notes.md","content":"## Highlights\n\n- \n\n## Fixes\n\n- \n"}]}}`,
				},
			},
			{
				"name":        "update",
				"description": "Update an existing skill (same fields as create). Fields left out keep their stored value; files are added or replaced one by one.",
				"flags": []map[string]interface{}{
					field("name", "string", true, "Skill to update."),
					field("files", "array", false, "Bundled files to add or replace, each {path, content}."),
					field("remove_files", "array", false, "Bundled files to delete, by relative path."),
				},
				"examples": []string{
					`{"cmd":"update","args":{"name":"deploy-x","content":"# Deploy (v2)\n..."}}`,
					`{"cmd":"update","args":{"name":"deploy-x","files":[{"path":"examples/rollback.md","content":"# Rollback, step by step\n..."}],"remove_files":["scripts/old.sh"]}}`,
				},
			},
			{"name": "list", "description": "List saved skills.", "examples": []string{`{"cmd":"list"}`}},
			{
				"name":        "show",
				"description": "Print a skill's content and the files it bundles; with file, print that bundled file.",
				"flags": []map[string]interface{}{
					field("name", "string", true, "Skill to show."),
					field("file", "string", false, "A bundled file to print instead (relative path)."),
				},
				"examples": []string{`{"cmd":"show","args":{"name":"deploy-x"}}`, `{"cmd":"show","args":{"name":"deploy-x","file":"scripts/check.sh"}}`},
			},
			{"name": "remove", "description": "Delete a skill.", "examples": []string{`{"cmd":"remove","args":{"name":"deploy-x"}}`}},
			{"name": "restore", "description": "Bring back the previous version of a skill (undo an update or self-evolve).", "examples": []string{`{"cmd":"restore","args":{"name":"deploy-x"}}`}},
			{"name": "stats", "description": "Show skill activation analytics.", "examples": []string{`{"cmd":"stats"}`}},
			{
				"name":        "export",
				"description": "Bundle skills into a shareable JSON pack.",
				"flags": []map[string]interface{}{
					field("names", "array", false, "Skills to export (empty = all)."),
					field("out", "string", false, "Output pack path (default temp)."),
				},
				"examples": []string{`{"cmd":"export","args":{"names":["deploy-x"],"out":"team-pack.json"}}`},
			},
			{
				"name":        "import",
				"description": "Install skills from a pack.",
				"flags": []map[string]interface{}{
					field("path", "string", true, "Pack file to import."),
					field("overwrite", "boolean", false, "Overwrite existing skills."),
				},
				"examples": []string{`{"cmd":"import","args":{"path":"team-pack.json"}}`},
			},
			{
				"name":        "pin",
				"description": "Inject a skill into every turn of this session regardless of its triggers, until unpin. Manual-only skills cannot be pinned.",
				"flags":       []map[string]interface{}{field("name", "string", true, "Skill to pin.")},
				"examples":    []string{`{"cmd":"pin","args":{"name":"deploy-x"}}`},
			},
			{
				"name":        "unpin",
				"description": "Stop injecting a pinned skill.",
				"flags":       []map[string]interface{}{field("name", "string", true, "Pinned skill to release.")},
				"examples":    []string{`{"cmd":"unpin","args":{"name":"deploy-x"}}`},
			},
			{
				"name":        "search",
				"description": "Read-only: search the configured skill registries. Installing is the user's call (/skill install) — this tool cannot install.",
				"flags":       []map[string]interface{}{field("query", "string", true, "What to look for.")},
				"examples":    []string{`{"cmd":"search","args":{"query":"frontend design"}}`},
			},
			{
				"name":        "info",
				"description": "Read-only: what is known about one skill — the local install and the registry metadata (version, author, moderation).",
				"flags": []map[string]interface{}{
					field("name", "string", true, "Skill name or registry slug."),
					field("from", "string", false, "Only this registry."),
				},
				"examples": []string{`{"cmd":"info","args":{"name":"frontend-design"}}`, `{"cmd":"info","args":{"name":"frontend-design","from":"skills.sh"}}`},
			},
		},
	}
	data, _ := json.Marshal(schema)
	return string(data)
}

// Execute parses args and dispatches.
func (p *BuiltinSkillPlugin) Execute(ctx context.Context, args []string) (string, error) {
	return p.ExecuteWithStream(ctx, args, nil)
}

type skillInput struct {
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Content      string   `json:"content"`
	Triggers     []string `json:"triggers"`
	AllowedTools []string `json:"allowed_tools"`

	// Files are written into the skill package beside SKILL.md (scripts,
	// templates, examples, references); RemoveFiles deletes bundled files
	// on update. See skill_files.go for the layout.
	Files       skillFileList `json:"files"`
	RemoveFiles skillPathList `json:"remove_files"`
	File        string        `json:"file"` // show: one bundled file instead of SKILL.md

	// pack operations
	Names     []string `json:"names"`     // export: which skills (empty = all)
	Out       string   `json:"out"`       // export: output pack path
	Path      string   `json:"path"`      // import: pack path to read
	Overwrite bool     `json:"overwrite"` // import: overwrite existing skills
}

// skillPackVersion is the pack format written by export. Version 2 added
// each skill's bundled files; a version 1 pack is still read as it was.
const skillPackVersion = 2

// skillPack is the export/import bundle: each entry carries the raw SKILL.md so
// the round-trip is lossless (no frontmatter re-parsing).
type skillPack struct {
	Version int             `json:"version"`
	Skills  []skillPackItem `json:"skills"`
}

type skillPackItem struct {
	Name    string `json:"name"`
	Content string `json:"content"` // raw SKILL.md
	// Files are the package's bundled files (pack version 2). A version 1
	// pack has none and imports exactly as it always did.
	Files []skillFile `json:"files,omitempty"`
}

// ExecuteWithStream ignores the stream callback.
func (p *BuiltinSkillPlugin) ExecuteWithStream(ctx context.Context, args []string, _ func(string)) (string, error) {
	if len(args) == 0 {
		return "", errors.New(`@skill: empty args. Example: <tool_call name="@skill" args='{"cmd":"list"}' />`)
	}
	cmd, inner, err := parseSkillInvocation(args)
	if err != nil {
		return "", fmt.Errorf("@skill: %w", err)
	}
	if skillSessionCmds[cmd] != nil {
		return executeSkillSessionCmd(ctx, cmd, inner)
	}
	dir, err := resolveSkillsDir()
	if err != nil {
		return "", fmt.Errorf("@skill: %w", err)
	}

	switch cmd {
	case "create", "update":
		var in skillInput
		if err := json.Unmarshal([]byte(inner), &in); err != nil && mentionsSkillFiles(inner) {
			// A malformed "files" must not degrade into a skill silently
			// saved without the files its body points at.
			return "", fmt.Errorf("@skill %s: %w", cmd, err)
		}
		return writeSkill(dir, cmd == "update", in)
	case "list":
		return listSkills(dir)
	case "show":
		var in skillInput
		_ = json.Unmarshal([]byte(inner), &in)
		return showSkill(dir, in.Name, in.File)
	case "remove":
		var in skillInput
		_ = json.Unmarshal([]byte(inner), &in)
		return removeSkill(dir, in.Name)
	case "restore":
		var in skillInput
		_ = json.Unmarshal([]byte(inner), &in)
		return restoreSkillCmd(in.Name)
	case "stats":
		return statsSkills(dir)
	case "export":
		var in skillInput
		_ = json.Unmarshal([]byte(inner), &in)
		return exportSkills(dir, in.Names, in.Out)
	case "import":
		var in skillInput
		_ = json.Unmarshal([]byte(inner), &in)
		return importSkills(dir, in.Path, in.Overwrite)
	default:
		return "", fmt.Errorf("@skill: unknown cmd %q (valid: create|update|list|show|remove|restore|stats|export|import|pin|unpin|search|info)", cmd)
	}
}

// skillSessionCmds: per subcommand, the required argument, then the rest.
var skillSessionCmds = map[string][]string{
	"pin":    {"name"},
	"unpin":  {"name"},
	"search": {"query"},
	"info":   {"name", "from"},
}

// executeSkillSessionCmd runs pin/unpin/search/info against the session
// adapter. An argument the subcommand does not take is refused: ignored, a
// mistyped "from" would silently widen info to every registry.
func executeSkillSessionCmd(ctx context.Context, cmd, inner string) (string, error) {
	adapter := currentSkillAdapter()
	if adapter == nil {
		return "", fmt.Errorf("@skill %s: not available in this session", cmd)
	}
	accepted := skillSessionCmds[cmd]
	if unknown := unknownArgKeys(inner, accepted...); len(unknown) > 0 {
		return "", fmt.Errorf("@skill %s: unknown argument(s) %s (accepted: %s)", cmd, strings.Join(unknown, ", "), strings.Join(accepted, ", "))
	}
	var raw map[string]json.RawMessage
	_ = json.Unmarshal([]byte(inner), &raw)
	primary := strings.TrimSpace(jsonString(raw, accepted[0]))
	if primary == "" {
		return "", fmt.Errorf("@skill %s: %q is required", cmd, accepted[0])
	}
	switch cmd {
	case "pin":
		return adapter.Pin(primary)
	case "unpin":
		return adapter.Unpin(primary)
	case "search":
		return adapter.RegistrySearch(ctx, primary)
	default:
		return adapter.RegistryInfo(ctx, primary, strings.TrimSpace(jsonString(raw, "from")))
	}
}

// restoreSkillCmd reverts a skill to the backup the self-evolution engine took
// before it first modified a user-authored skill.
func restoreSkillCmd(name string) (string, error) {
	if !skillNameRe.MatchString(strings.TrimSpace(name)) {
		return "", fmt.Errorf("@skill restore: invalid name %q", name)
	}
	restored, err := RestoreSkill(name)
	if err != nil {
		return "", fmt.Errorf("@skill restore: %w", err)
	}
	if !restored {
		return i18n.T("skill.tool.restore_none", name), nil
	}
	return i18n.T("skill.tool.restored", name), nil
}

// statsSkills reports activation analytics, most-used first, and flags authored
// skills that have never activated (candidates to evolve or remove).
func statsSkills(dir string) (string, error) {
	// The usage file is a sibling of the skills dir (~/.chatcli/skill-usage.json
	// when skills live in ~/.chatcli/skills), so this matches what the manager
	// records to in production and stays isolated under a test override.
	ranking := usage.New(filepath.Join(filepath.Dir(dir), "skill-usage.json")).Ranking()
	var b strings.Builder
	if len(ranking) == 0 {
		b.WriteString("No skill activations recorded yet.")
	} else {
		b.WriteString("Skill activations (most used first):\n")
		used := map[string]bool{}
		for _, r := range ranking {
			used[r.Name] = true
			last := r.LastUsed
			if last == "" {
				last = "—"
			}
			fmt.Fprintf(&b, "  • %s — %d (last: %s)\n", r.Name, r.Count, last)
		}
		// Authored skills with zero activations.
		var unused []string
		if entries, err := os.ReadDir(dir); err == nil {
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				if _, statErr := os.Stat(filepath.Join(dir, e.Name(), "SKILL.md")); statErr == nil && !used[e.Name()] {
					unused = append(unused, e.Name())
				}
			}
		}
		if len(unused) > 0 {
			b.WriteString("\nNever activated (consider evolving or removing):\n  • " + strings.Join(unused, "\n  • "))
		}
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

// exportSkills bundles the named skills (or all) into a JSON pack at out (or a
// temp file), carrying each raw SKILL.md for a lossless round-trip.
func exportSkills(dir string, names []string, out string) (string, error) {
	var selected []string
	if len(names) > 0 {
		selected = names
	} else {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return "", fmt.Errorf("@skill export: %w", err)
		}
		for _, e := range entries {
			if e.IsDir() {
				if _, statErr := os.Stat(filepath.Join(dir, e.Name(), "SKILL.md")); statErr == nil {
					selected = append(selected, e.Name())
				}
			}
		}
	}
	if len(selected) == 0 {
		return "", errors.New("@skill export: no skills to export")
	}

	pack := skillPack{Version: skillPackVersion}
	var leftOut []string
	for _, name := range selected {
		if !skillNameRe.MatchString(strings.TrimSpace(name)) {
			return "", fmt.Errorf("@skill export: invalid name %q", name)
		}
		raw, err := os.ReadFile(filepath.Join(dir, name, "SKILL.md")) // #nosec G304 -- name slug-validated
		if err != nil {
			return "", fmt.Errorf("@skill export: %q: %w", name, err)
		}
		files, skipped := collectPackFiles(filepath.Join(dir, name))
		for _, rel := range skipped {
			leftOut = append(leftOut, name+"/"+rel)
		}
		pack.Skills = append(pack.Skills, skillPackItem{Name: name, Content: string(raw), Files: files})
	}

	data, err := json.MarshalIndent(pack, "", "  ")
	if err != nil {
		return "", err
	}
	path := out
	if strings.TrimSpace(path) == "" {
		f, ferr := os.CreateTemp("", "chatcli-skillpack-*.json")
		if ferr != nil {
			return "", ferr
		}
		path = f.Name()
		_ = f.Close()
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	abs, _ := filepath.Abs(path)
	msg := i18n.T("skill.tool.exported", len(pack.Skills), abs)
	if len(leftOut) > 0 {
		// A pack carries text files up to the size cap; saying what stayed
		// behind beats a pack that quietly installs an incomplete skill.
		msg += "\n" + i18n.T("skill.tool.export_left_out", len(leftOut), strings.Join(leftOut, ", "))
	}
	return msg, nil
}

// importSkills installs skills from a JSON pack. Existing skills are skipped
// unless overwrite is set.
func importSkills(dir, path string, overwrite bool) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New(`@skill import: "path" is required`)
	}
	raw, err := os.ReadFile(path) // #nosec G304 -- user-supplied pack path
	if err != nil {
		return "", fmt.Errorf("@skill import: %w", err)
	}
	var pack skillPack
	if err := json.Unmarshal(raw, &pack); err != nil {
		return "", fmt.Errorf("@skill import: invalid pack: %w", err)
	}
	if len(pack.Skills) == 0 {
		return "", errors.New("@skill import: pack contains no skills")
	}

	installed := make([]string, 0, len(pack.Skills))
	var skipped []string
	for _, item := range pack.Skills {
		name := strings.TrimSpace(item.Name)
		if !skillNameRe.MatchString(name) || strings.TrimSpace(item.Content) == "" {
			skipped = append(skipped, item.Name+" (invalid)")
			continue
		}
		file := filepath.Join(dir, name, "SKILL.md")
		if _, statErr := os.Stat(file); statErr == nil && !overwrite {
			skipped = append(skipped, name+" (exists)")
			continue
		}
		// A pack comes from someone else: its files are held to the same
		// rules as files the model writes, and one that breaks them is
		// left out by name rather than failing the whole skill.
		files, rejected := packFilesForImport(item.Files)
		for _, rel := range rejected {
			skipped = append(skipped, name+"/"+rel+" (invalid file)")
		}
		if err := os.MkdirAll(filepath.Join(dir, name), 0o700); err != nil {
			return "", err
		}
		if err := os.WriteFile(file, []byte(item.Content), 0o600); err != nil {
			return "", err
		}
		if err := writeSkillFiles(filepath.Join(dir, name), files); err != nil {
			return "", fmt.Errorf("@skill import: %q: %w", name, err)
		}
		installed = append(installed, name)
	}
	msg := i18n.T("skill.tool.imported", len(installed))
	if len(installed) > 0 {
		msg += ": " + strings.Join(installed, ", ")
	}
	if len(skipped) > 0 {
		msg += fmt.Sprintf("; skipped %d (%s)", len(skipped), strings.Join(skipped, ", "))
	}
	return msg, nil
}

// mentionsSkillFiles reports whether a create/update payload tried to
// carry bundled files, however badly spelled.
func mentionsSkillFiles(payload string) bool {
	return strings.Contains(payload, `"files"`) || strings.Contains(payload, `"remove_files"`)
}

// packFilesForImport keeps the pack files that may be written and returns
// the paths of the ones that may not.
func packFilesForImport(files []skillFile) (ok []skillFile, rejected []string) {
	for i, f := range files {
		if i >= maxSkillFilesPerCall {
			rejected = append(rejected, f.Path)
			continue
		}
		rel, err := ValidSkillFile(f.Path, f.Content)
		if err != nil {
			rejected = append(rejected, f.Path)
			continue
		}
		ok = append(ok, skillFile{Path: rel, Content: f.Content})
	}
	return ok, rejected
}

// skillFilesReport is the part of a create/update result that covers the
// package's files: what was written and removed, what the package now
// holds, and which written files the body never mentions. Empty when the
// call touched no file. English: it is read by the model that made the
// call, like the tool's usage text.
func skillFilesReport(skillDir, body string, written []skillFile, removed, missing []string) string {
	if len(written) == 0 && len(removed) == 0 && len(missing) == 0 {
		return ""
	}
	var b strings.Builder
	if len(written) > 0 {
		paths := make([]string, 0, len(written))
		for _, f := range written {
			paths = append(paths, f.Path)
		}
		fmt.Fprintf(&b, "\nWrote %d bundled file(s): %s.", len(written), strings.Join(paths, ", "))
	}
	if len(removed) > 0 {
		fmt.Fprintf(&b, "\nRemoved: %s.", strings.Join(removed, ", "))
	}
	if len(missing) > 0 {
		fmt.Fprintf(&b, "\nNot found (nothing removed): %s.", strings.Join(missing, ", "))
	}
	if list := packageFileList(skillDir); list != "" {
		b.WriteString("\nThe package now bundles:\n" + strings.TrimRight(list, "\n"))
	}
	if loose := unreferencedSkillFiles(body, written); len(loose) > 0 {
		fmt.Fprintf(&b, "\nNOTE: the skill body never mentions %s. A bundled file is only used when the "+
			"instructions say when to read or run it — update the content to reference each one by its relative path.",
			strings.Join(loose, ", "))
	}
	return b.String()
}

func writeSkill(dir string, mustExist bool, in skillInput) (string, error) {
	name := strings.TrimSpace(in.Name)
	if !skillNameRe.MatchString(name) {
		return "", fmt.Errorf("@skill: invalid name %q (use kebab-case: a-z, 0-9, dash)", in.Name)
	}
	skillDir := filepath.Join(dir, name)
	file := filepath.Join(skillDir, "SKILL.md")
	_, statErr := os.Stat(file)
	exists := statErr == nil
	if mustExist && !exists {
		return "", fmt.Errorf("@skill update: %q does not exist (use create)", name)
	}
	if !mustExist && exists {
		return "", fmt.Errorf("@skill create: %q already exists (use update to change it)", name)
	}

	// An update starts from what is on disk: whatever the caller left out
	// keeps its stored value instead of being erased.
	var stored *storedSkill
	if mustExist {
		if st, ok := readStoredSkill(file); ok {
			stored = &st
			if strings.TrimSpace(in.Description) == "" {
				in.Description = st.value("description")
			}
			if strings.TrimSpace(in.Content) == "" {
				in.Content = st.body
			}
		}
	}
	if strings.TrimSpace(in.Description) == "" {
		return "", errors.New(`@skill: "description" is required`)
	}
	if strings.TrimSpace(in.Content) == "" {
		return "", errors.New(`@skill: "content" is required`)
	}
	// The whole batch is checked before anything touches disk: a bad path
	// in the last file must not leave a SKILL.md pointing at files that
	// were never written.
	files, err := cleanSkillFiles(in.Files)
	if err != nil {
		return "", fmt.Errorf("@skill: %w", err)
	}
	removals, err := cleanSkillPaths(in.RemoveFiles)
	if err != nil {
		return "", fmt.Errorf("@skill: %w", err)
	}
	if len(removals) > 0 && !mustExist {
		return "", errors.New(`@skill create: "remove_files" only applies to update`)
	}

	if err := os.MkdirAll(skillDir, 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(file, []byte(renderSkill(name, in, stored)), 0o600); err != nil {
		return "", err
	}
	if err := writeSkillFiles(skillDir, files); err != nil {
		return "", fmt.Errorf("@skill: %w", err)
	}
	removed, missing, err := removeSkillFiles(skillDir, removals)
	if err != nil {
		return "", fmt.Errorf("@skill: %w", err)
	}
	key := "skill.tool.created"
	if mustExist {
		key = "skill.tool.updated"
	}
	return i18n.T(key, name, file) + skillFilesReport(skillDir, in.Content, files, removed, missing), nil
}

// renderedSkillKeys are the frontmatter keys renderSkill writes from the
// input; every other stored key is carried over on update.
var renderedSkillKeys = map[string]bool{
	"name": true, "description": true, "allowed-tools": true, "triggers": true,
}

// renderSkill builds the SKILL.md text. Scalars are JSON-encoded, which is valid
// YAML for double-quoted strings — safe for descriptions with colons/quotes.
// stored, when non-nil, is the skill being updated: allowed-tools and triggers
// the input left out, and every key renderSkill does not own, are kept as
// they were written.
func renderSkill(name string, in skillInput, stored *storedSkill) string {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("name: " + skillScalar(name) + "\n")
	b.WriteString("description: " + skillScalar(in.Description) + "\n")
	switch {
	case len(in.AllowedTools) > 0:
		b.WriteString("allowed-tools: " + skillFlowList(in.AllowedTools) + "\n")
	case stored != nil && stored.has("allowed-tools"):
		stored.renderField(&b, "allowed-tools")
	}
	switch {
	case hasNonBlank(in.Triggers):
		b.WriteString("triggers:\n")
		for _, t := range in.Triggers {
			if strings.TrimSpace(t) == "" {
				continue
			}
			b.WriteString("  - " + skillScalar(t) + "\n")
		}
	case stored != nil && stored.has("triggers"):
		stored.renderField(&b, "triggers")
	}
	if stored != nil {
		for _, key := range stored.order {
			if !renderedSkillKeys[key] {
				stored.renderField(&b, key)
			}
		}
	}
	b.WriteString("---\n\n")
	body := strings.TrimRight(in.Content, "\n")
	b.WriteString(body)
	b.WriteString("\n")
	return b.String()
}

// hasNonBlank reports whether items holds at least one non-blank entry.
func hasNonBlank(items []string) bool {
	for _, it := range items {
		if strings.TrimSpace(it) != "" {
			return true
		}
	}
	return false
}

func listSkills(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return "No skills saved yet.", nil
		}
		return "", err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, e.Name(), "SKILL.md")); err == nil {
			names = append(names, e.Name())
		}
	}
	if len(names) == 0 {
		return "No skills saved yet.", nil
	}
	return "Saved skills:\n  • " + strings.Join(names, "\n  • "), nil
}

// showSkill prints a skill's SKILL.md followed by the list of files its
// package bundles, or — with file — the content of one of those files.
func showSkill(dir, name, file string) (string, error) {
	if !skillNameRe.MatchString(strings.TrimSpace(name)) {
		return "", fmt.Errorf("@skill show: invalid name %q", name)
	}
	skillDir := filepath.Join(dir, name)
	data, err := os.ReadFile(filepath.Join(skillDir, "SKILL.md")) // #nosec G304 -- name validated against slug regex
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("@skill show: %q not found", name)
		}
		return "", err
	}
	if strings.TrimSpace(file) != "" {
		_, content, ferr := readBundledFile(skillDir, file)
		if ferr != nil {
			if list := packageFileList(skillDir); list != "" {
				return "", fmt.Errorf("@skill show: %w. %q bundles:\n%s", ferr, name, strings.TrimRight(list, "\n"))
			}
			return "", fmt.Errorf("@skill show: %w (%q bundles no files)", ferr, name)
		}
		return content, nil
	}
	out := string(data)
	if list := packageFileList(skillDir); list != "" {
		out = strings.TrimRight(out, "\n") + "\n\n---\nBundled files (show one with {\"name\":\"" + name + "\",\"file\":\"<path>\"}):\n" + list
	}
	return out, nil
}

func removeSkill(dir, name string) (string, error) {
	if !skillNameRe.MatchString(strings.TrimSpace(name)) {
		return "", fmt.Errorf("@skill remove: invalid name %q", name)
	}
	skillDir := filepath.Join(dir, name)
	if _, err := os.Stat(filepath.Join(skillDir, "SKILL.md")); err != nil {
		return "", fmt.Errorf("@skill remove: %q not found", name)
	}
	if err := os.RemoveAll(skillDir); err != nil {
		return "", err
	}
	return i18n.T("skill.tool.removed", name), nil
}

// resolveSkillsDir returns the global skills directory (~/.chatcli/skills),
// matching the persona loader and builtin.Seed.
func resolveSkillsDir() (string, error) {
	if skillsDirOverride != "" {
		return skillsDirOverride, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot resolve home directory: %w", err)
	}
	return filepath.Join(stateroot.Under(home), "skills"), nil
}

func skillScalar(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func skillFlowList(items []string) string {
	b, _ := json.Marshal(items)
	return string(b)
}

func parseSkillInvocation(args []string) (string, string, error) {
	payload := strings.TrimSpace(strings.Join(args, " "))
	if strings.HasPrefix(payload, "{") {
		var raw map[string]json.RawMessage
		if err := json.Unmarshal([]byte(payload), &raw); err != nil {
			return "", "", fmt.Errorf("parse envelope: %w", err)
		}
		var cmdStr string
		if rc, ok := raw["cmd"]; ok {
			_ = json.Unmarshal(rc, &cmdStr)
		}
		canon := canonicalSkillCmd(cmdStr)
		if canon == "" {
			return "", "", fmt.Errorf("missing or unknown cmd %q (valid: create|update|list|show|remove|restore|stats|export|import|pin|unpin|search|info)", cmdStr)
		}
		var inner string
		if rargs, ok := raw["args"]; ok && len(rargs) > 0 {
			inner = string(rargs)
		} else {
			delete(raw, "cmd")
			b, _ := json.Marshal(raw)
			inner = string(b)
		}
		return canon, inner, nil
	}
	if len(args) == 0 {
		return "", "", fmt.Errorf("empty args")
	}
	canon := canonicalSkillCmd(args[0])
	if canon == "" {
		return "", "", fmt.Errorf("expected JSON envelope or subcommand; got %q", args[0])
	}
	// argv form (flattened by the agent): "<cmd> --key value ..." with
	// triggers/allowed_tools/names as repeated flags → arrays.
	primary := "name"
	switch canon {
	case "import":
		primary = "path"
	case "search":
		primary = "query"
	}
	inner := argvInner(args[1:], primary, map[string]bool{"triggers": true, "allowed_tools": true, "names": true, "files": true, "remove_files": true}, nil)
	return canon, inner, nil
}

func canonicalSkillCmd(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "create", "new", "add", "author", "learn":
		return "create"
	case "update", "edit", "evolve":
		return "update"
	case "list", "skills":
		return "list"
	case "show", "view", "get":
		return "show"
	case "remove", "delete", "rm":
		return "remove"
	case "restore", "revert", "undo":
		return "restore"
	case "stats", "usage", "analytics":
		return "stats"
	case "export", "pack":
		return "export"
	case "import", "install":
		return "import"
	case "pin":
		return "pin"
	case "unpin":
		return "unpin"
	case "search", "find", "registry_search":
		return "search"
	case "info", "about", "registry_info":
		return "info"
	}
	return ""
}
