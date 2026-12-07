/*
 * ChatCLI - Persona System
 * pkg/persona/resources.go
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 *
 * A skill is a package, not a single file. Besides SKILL.md it may carry:
 *
 *   <doc>.md        knowledge documents next to SKILL.md
 *   references/     long-form detail the body points at instead of inlining
 *   examples/       worked examples
 *   templates/      files to copy and fill in
 *   assets/         anything else the procedure needs
 *   scripts/        commands to run instead of retyping them
 *
 * This file is the one place that knows that layout: the loader uses it to
 * map what is on disk, the authoring tool to decide where a file may be
 * written, and every injection block to tell the model what it can open.
 */
package persona

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// ScriptsDir is the package folder that holds runnable scripts.
const ScriptsDir = "scripts"

// ResourceDirs are the package folders, besides scripts/, whose files ride
// with a skill. Order is the order they are listed to the model.
var ResourceDirs = []string{"references", "examples", "templates", "assets"}

const (
	// MaxResourceDepth bounds how deep a bundled file may sit, counted in
	// path segments from the skill directory (references/api/auth.md = 3).
	MaxResourceDepth = 4
	// maxResourceFiles bounds how many files one resource folder maps, so
	// a stray node_modules under assets/ cannot stall every catalog load.
	maxResourceFiles = 200
	// defaultResourceListing is how many bundled files a block names
	// before it says "and N more".
	defaultResourceListing = 24
)

// pythonOnPath is exec.LookPath, replaceable in tests.
var pythonOnPath = exec.LookPath

// pythonCommand names the interpreter a bundled .py script is run with.
// Current macOS and most Linux distributions ship python3 and no python,
// so the bare name the listing used to print failed with "command not
// found" exactly where a skill told the model to run its script. Windows
// keeps python: the python.org installer provides that name, and python3
// there is usually the Store stub.
func pythonCommand() string {
	if runtime.GOOS != "windows" {
		if _, err := pythonOnPath("python3"); err == nil {
			return "python3"
		}
	}
	return "python"
}

// IsResourceDir reports whether name is one of the package folders that
// hold bundled files (scripts/ included).
func IsResourceDir(name string) bool {
	if name == ScriptsDir {
		return true
	}
	for _, d := range ResourceDirs {
		if d == name {
			return true
		}
	}
	return false
}

// hiddenName reports whether a directory entry is a dotfile. Finder and
// editors leave them everywhere (.DS_Store, .swp); none is skill content.
func hiddenName(name string) bool {
	return strings.HasPrefix(name, ".")
}

// collectSkillDocs maps the markdown documents that sit next to SKILL.md:
// file name -> absolute path.
func collectSkillDocs(absDir string) map[string]string {
	out := make(map[string]string)
	entries, err := os.ReadDir(absDir)
	if err != nil {
		return out
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || hiddenName(name) {
			continue
		}
		if strings.HasSuffix(strings.ToLower(name), ".md") && !strings.EqualFold(name, "SKILL.md") {
			out[name] = filepath.Join(absDir, name)
		}
	}
	return out
}

// collectSkillScripts maps the files directly under scripts/. The key is
// the relative path shown to the model, the value the absolute path a
// command runs.
func collectSkillScripts(absDir string) map[string]string {
	out := make(map[string]string)
	entries, err := os.ReadDir(filepath.Join(absDir, ScriptsDir))
	if err != nil {
		return out
	}
	for _, entry := range entries {
		if entry.IsDir() || hiddenName(entry.Name()) {
			continue
		}
		out[filepath.Join(ScriptsDir, entry.Name())] = filepath.Join(absDir, ScriptsDir, entry.Name())
	}
	return out
}

// PackageFiles lists what the skill package at dir carries besides
// SKILL.md, exactly as a loaded skill would advertise it.
func PackageFiles(dir string) []BundledFile {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil
	}
	pkg := &Skill{
		Dir:       absDir,
		Subskills: collectSkillDocs(absDir),
		Scripts:   collectSkillScripts(absDir),
		Resources: collectSkillResources(absDir),
	}
	return pkg.BundledFiles()
}

// collectSkillResources maps the files under the package's resource
// folders: slash-separated path relative to the skill directory -> absolute
// path. Hidden entries and links are skipped: a link could point anywhere,
// and what a skill advertises must be what its directory holds.
func collectSkillResources(absDir string) map[string]string {
	out := make(map[string]string)
	for _, folder := range ResourceDirs {
		root := filepath.Join(absDir, folder)
		info, err := os.Lstat(root)
		if err != nil || !info.IsDir() {
			continue
		}
		count := 0
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			if p == root {
				return nil
			}
			if hiddenName(d.Name()) || d.Type()&fs.ModeSymlink != 0 {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			rel, err := filepath.Rel(absDir, p)
			if err != nil {
				return nil
			}
			rel = filepath.ToSlash(rel)
			depth := strings.Count(rel, "/") + 1
			if d.IsDir() {
				if depth >= MaxResourceDepth {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			if count >= maxResourceFiles {
				return filepath.SkipAll
			}
			count++
			out[rel] = p
			return nil
		})
	}
	return out
}

// HasBundledFiles reports whether the skill carries anything besides its
// SKILL.md.
func (s *Skill) HasBundledFiles() bool {
	return s != nil && (len(s.Subskills) > 0 || len(s.Resources) > 0 || len(s.Scripts) > 0)
}

// BundledFile is one file of a skill package as the model is told about it.
type BundledFile struct {
	Kind string // doc | reference | example | template | asset | script
	Rel  string // slash-separated path relative to the skill directory
	Abs  string // absolute path on this machine
}

// resourceKind names a bundled file by the folder it sits in.
func resourceKind(rel string) string {
	switch first, _, _ := strings.Cut(rel, "/"); first {
	case "references":
		return "reference"
	case "examples":
		return "example"
	case "templates":
		return "template"
	case ScriptsDir:
		return "script"
	case "assets":
		return "asset"
	}
	return "doc"
}

// BundledFiles lists everything the package carries besides SKILL.md, in a
// stable order: documents first, then references, examples, templates and
// assets, scripts last. Stable order keeps the injected block byte-identical
// from one turn to the next, which is what lets a provider cache it.
func (s *Skill) BundledFiles() []BundledFile {
	if !s.HasBundledFiles() {
		return nil
	}
	files := make([]BundledFile, 0, len(s.Subskills)+len(s.Resources)+len(s.Scripts))
	for name, abs := range s.Subskills {
		files = append(files, BundledFile{Kind: "doc", Rel: filepath.ToSlash(name), Abs: abs})
	}
	for rel, abs := range s.Resources {
		rel = filepath.ToSlash(rel)
		files = append(files, BundledFile{Kind: resourceKind(rel), Rel: rel, Abs: abs})
	}
	for rel, abs := range s.Scripts {
		files = append(files, BundledFile{Kind: "script", Rel: filepath.ToSlash(rel), Abs: abs})
	}
	sort.Slice(files, func(i, j int) bool {
		if ri, rj := kindRank(files[i].Kind), kindRank(files[j].Kind); ri != rj {
			return ri < rj
		}
		return files[i].Rel < files[j].Rel
	})
	return files
}

func kindRank(kind string) int {
	switch kind {
	case "doc":
		return 0
	case "reference":
		return 1
	case "example":
		return 2
	case "template":
		return 3
	case "asset":
		return 4
	}
	return 5 // script
}

// BundledFile resolves one bundled file by its relative path, exactly as
// BundledFiles lists it. The lookup goes through the loader's own map, so a
// caller can never be talked into opening a path outside the package.
func (s *Skill) BundledFile(rel string) (BundledFile, bool) {
	want := path.Clean(strings.TrimSpace(filepath.ToSlash(rel)))
	for _, f := range s.BundledFiles() {
		if f.Rel == want {
			return f, true
		}
	}
	return BundledFile{}, false
}

// ResourceListing says how a block tells the model about bundled files.
type ResourceListing struct {
	// Fetch is set on a surface whose model has no file tools: the files
	// are named without paths, scripts are left out (nothing there can run
	// one), and Fetch is the instruction that brings a file back.
	Fetch string
	// Max caps the entries named; 0 means the default.
	Max int
}

// SkillResourceBlock renders the model-facing list of what a skill package
// carries besides its body, or "" when it carries nothing. English on
// purpose: prompt text, like every other injection block.
func SkillResourceBlock(skill *Skill, opt ResourceListing) string {
	files := skill.BundledFiles()
	if opt.Fetch != "" {
		readable := files[:0:0]
		for _, f := range files {
			if f.Kind != "script" {
				readable = append(readable, f)
			}
		}
		files = readable
	}
	if len(files) == 0 {
		return ""
	}
	limit := opt.Max
	if limit <= 0 {
		limit = defaultResourceListing
	}

	var b strings.Builder
	if opt.Fetch != "" {
		fmt.Fprintf(&b, "Bundled files of this skill (not inlined — %s; never guess their contents):\n", opt.Fetch)
	} else {
		b.WriteString("Bundled files of this skill (on disk, not inlined — read or run one when the " +
			"instructions call for it; never guess their contents):\n")
	}
	for i, f := range files {
		if i == limit {
			fmt.Fprintf(&b, "- … and %d more in %s\n", len(files)-limit, skill.Dir)
			break
		}
		switch {
		case opt.Fetch != "":
			fmt.Fprintf(&b, "- %s `%s`\n", f.Kind, f.Rel)
		case f.Kind == "script":
			fmt.Fprintf(&b, "- script `%s` — run: `%s`\n", f.Rel, InferExecutionCommand(path.Base(f.Rel), f.Abs))
		default:
			fmt.Fprintf(&b, "- %s `%s` — %s\n", f.Kind, f.Rel, f.Abs)
		}
	}
	b.WriteString("\n")
	return b.String()
}
