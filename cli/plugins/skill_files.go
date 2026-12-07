/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
/*
 * Skill packages — the files a skill carries besides its SKILL.md.
 *
 * A procedure written only as prose makes the model retype the same
 * commands, re-derive the same output shape and re-explain the same edge
 * cases every time the skill fires. A package lets the skill keep those as
 * files: a script that is run, a template that is filled in, an example
 * that is followed, a reference that is read only when it is needed.
 *
 * This file is what lets @skill write, read, remove and ship those files,
 * and it is deliberately strict about where they may go: a path the model
 * invents must never leave the skill's own directory.
 */
package plugins

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/diillson/chatcli/pkg/persona"
	"github.com/diillson/chatcli/utils"
)

const (
	// maxSkillFilesPerCall bounds how many bundled files one create,
	// update or pack entry may carry.
	maxSkillFilesPerCall = 32
	// maxSkillFileBytes bounds one bundled file. A skill bundles text a
	// model reads or a short script it runs — not datasets or binaries.
	maxSkillFileBytes = 256 * 1024
)

// skillFileSegmentRe constrains every path segment of a bundled file: it
// starts with a letter, digit or underscore (so never a dotfile, and never
// the ".." that climbs out of the package) and holds nothing a shell or a
// file system gives a second meaning to.
var skillFileSegmentRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,99}$`)

// skillFileLayout is the sentence every path error ends with, so a model
// that guessed wrong learns the whole layout from one failure.
const skillFileLayout = "a bundled file is a relative path inside the skill: <name>.md next to SKILL.md, " +
	"scripts/<file>, or a file under references/, examples/, templates/ or assets/"

// skillFile is one bundled file as @skill receives it.
type skillFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// skillFileList decodes the "files" argument leniently. Models spell it as
// a list of {path, content} objects or as one object mapping each path to
// its content, and the agent loop flattens the envelope into flags before
// the plugin sees it, so each object also arrives as a JSON string
// (--files '{"path":...}'). Every one of those must mean the same files: a
// strict parser here would save the skill without the files its body
// points at, or cost a retry.
type skillFileList []skillFile

// UnmarshalJSON accepts every spelling decodeSkillFiles understands.
func (l *skillFileList) UnmarshalJSON(data []byte) error {
	files, err := decodeSkillFiles(data, 0)
	if err != nil {
		return fmt.Errorf(`"files" must be a list of {path, content} objects: %w`, err)
	}
	*l = append(*l, files...)
	return nil
}

// skillFileKeys are the keys of a single-file object; any other key makes
// the object a path -> content map.
var skillFileKeys = map[string]bool{"path": true, "file": true, "name": true, "content": true, "body": true, "text": true}

// decodeSkillFiles turns one JSON value into files. depth bounds how many
// layers of string-wrapped JSON are unwrapped.
func decodeSkillFiles(data []byte, depth int) ([]skillFile, error) {
	trimmed := bytes.TrimSpace(data)
	switch {
	case len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")):
		return nil, nil
	case depth > 3:
		return nil, errors.New("nested too deep")
	}
	switch trimmed[0] {
	case '"':
		var wrapped string
		if err := json.Unmarshal(trimmed, &wrapped); err != nil {
			return nil, err
		}
		wrapped = strings.TrimSpace(wrapped)
		if wrapped == "" {
			return nil, nil
		}
		if wrapped[0] != '{' && wrapped[0] != '[' {
			return nil, fmt.Errorf("got the text %q where a file object was expected", cutForError(wrapped))
		}
		return decodeSkillFiles([]byte(wrapped), depth+1)
	case '[':
		var items []json.RawMessage
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil, err
		}
		var out []skillFile
		for _, item := range items {
			files, err := decodeSkillFiles(item, depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, files...)
		}
		return out, nil
	case '{':
		return decodeSkillFileObject(trimmed)
	}
	return nil, fmt.Errorf("got %s where a file object was expected", cutForError(string(trimmed)))
}

// decodeSkillFileObject reads either one {path, content} file or a map of
// path -> content.
func decodeSkillFileObject(data []byte) ([]skillFile, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, err
	}
	single := len(obj) > 0
	for k := range obj {
		if !skillFileKeys[k] {
			single = false
			break
		}
	}
	text := func(keys ...string) (string, error) {
		for _, k := range keys {
			raw, ok := obj[k]
			if !ok {
				continue
			}
			var v string
			if err := json.Unmarshal(raw, &v); err != nil {
				return "", fmt.Errorf("%q must be text", k)
			}
			if strings.TrimSpace(v) != "" {
				return v, nil
			}
		}
		return "", nil
	}
	if single {
		p, err := text("path", "file", "name")
		if err != nil {
			return nil, err
		}
		content, err := text("content", "body", "text")
		if err != nil {
			return nil, err
		}
		return []skillFile{{Path: p, Content: content}}, nil
	}
	paths := make([]string, 0, len(obj))
	for p := range obj {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	out := make([]skillFile, 0, len(paths))
	for _, p := range paths {
		var content string
		if err := json.Unmarshal(obj[p], &content); err != nil {
			return nil, fmt.Errorf("the content of %q must be text", p)
		}
		out = append(out, skillFile{Path: p, Content: content})
	}
	return out, nil
}

// cutForError shortens a value quoted back in an error message.
func cutForError(s string) string {
	if r := []rune(s); len(r) > 40 {
		return string(r[:40]) + "…"
	}
	return s
}

// skillPathList decodes a list of paths that may arrive as one string.
type skillPathList []string

// UnmarshalJSON accepts ["a","b"] and "a".
func (l *skillPathList) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	if trimmed[0] == '"' {
		var one string
		if err := json.Unmarshal(trimmed, &one); err != nil {
			return err
		}
		*l = append(*l, one)
		return nil
	}
	var many []string
	if err := json.Unmarshal(trimmed, &many); err != nil {
		return fmt.Errorf(`"remove_files" must be a list of paths: %w`, err)
	}
	*l = append(*l, many...)
	return nil
}

// CleanSkillFilePath validates the relative path of a bundled file and
// returns it normalized (forward slashes, no leading ./). It is the single
// gate every write, read and removal of a bundled file goes through.
func CleanSkillFilePath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", errors.New("empty file path; " + skillFileLayout)
	}
	// A backslash is a separator on one platform and a legal name
	// character on the others; taking it as a separator everywhere keeps
	// one path meaning one file wherever the skill is later installed.
	p = strings.ReplaceAll(p, `\`, "/")
	if strings.HasPrefix(p, "/") || strings.Contains(p, ":") {
		return "", fmt.Errorf("%q is not relative; %s", raw, skillFileLayout)
	}
	p = strings.TrimPrefix(p, "./")
	segments := strings.Split(p, "/")
	for _, seg := range segments {
		if !skillFileSegmentRe.MatchString(seg) {
			return "", fmt.Errorf("%q has an invalid segment %q (letters, digits, dot, dash, underscore; no leading dot); %s",
				raw, seg, skillFileLayout)
		}
	}
	if len(segments) == 1 {
		lower := strings.ToLower(segments[0])
		if lower == "skill.md" {
			return "", errors.New(`SKILL.md is the skill itself: change it through "content", not "files"`)
		}
		if !strings.HasSuffix(lower, ".md") {
			return "", fmt.Errorf("%q: only markdown documents sit next to SKILL.md; %s", raw, skillFileLayout)
		}
		return p, nil
	}
	if !persona.IsResourceDir(segments[0]) {
		return "", fmt.Errorf("%q: unknown folder %q; %s", raw, segments[0], skillFileLayout)
	}
	if segments[0] == persona.ScriptsDir && len(segments) != 2 {
		return "", fmt.Errorf("%q: scripts sit directly under scripts/ (scripts/<file>)", raw)
	}
	if len(segments) > persona.MaxResourceDepth {
		return "", fmt.Errorf("%q is nested too deep (at most %d levels)", raw, persona.MaxResourceDepth)
	}
	return p, nil
}

// checkSkillFileContent refuses what a skill package does not carry: empty
// files, binaries and anything past the size cap.
func checkSkillFileContent(rel, content string) error {
	switch {
	case strings.TrimSpace(content) == "":
		return fmt.Errorf("file %q has no content", rel)
	case len(content) > maxSkillFileBytes:
		return fmt.Errorf("file %q is %d bytes; a bundled file holds at most %d", rel, len(content), maxSkillFileBytes)
	case !utf8.ValidString(content) || strings.IndexByte(content, 0) >= 0:
		return fmt.Errorf("file %q is not text; a skill bundles text files only", rel)
	}
	return nil
}

// ValidSkillFile reports the normalized path of a bundled file, or why it
// cannot be part of a skill package.
func ValidSkillFile(rawPath, content string) (string, error) {
	rel, err := CleanSkillFilePath(rawPath)
	if err != nil {
		return "", err
	}
	if err := checkSkillFileContent(rel, content); err != nil {
		return "", err
	}
	return rel, nil
}

// cleanSkillFiles validates a whole batch before anything is written, so a
// bad path in the last file never leaves a half-written package behind.
// The same path given twice keeps the last content.
func cleanSkillFiles(files []skillFile) ([]skillFile, error) {
	if len(files) > maxSkillFilesPerCall {
		return nil, fmt.Errorf("%d files in one call; at most %d", len(files), maxSkillFilesPerCall)
	}
	index := make(map[string]int, len(files))
	out := make([]skillFile, 0, len(files))
	for _, f := range files {
		rel, err := ValidSkillFile(f.Path, f.Content)
		if err != nil {
			return nil, err
		}
		if i, dup := index[rel]; dup {
			out[i].Content = f.Content
			continue
		}
		index[rel] = len(out)
		out = append(out, skillFile{Path: rel, Content: f.Content})
	}
	return out, nil
}

// cleanSkillPaths validates the paths of a removal batch.
func cleanSkillPaths(paths []string) ([]string, error) {
	out := make([]string, 0, len(paths))
	for _, raw := range paths {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		rel, err := CleanSkillFilePath(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, rel)
	}
	return out, nil
}

// guardSkillFileTarget resolves rel inside skillDir and refuses a target
// that would be reached through a link or that is not a plain file. The
// path is already confined by CleanSkillFilePath; this closes the other
// way out — a link planted inside the package that points elsewhere.
func guardSkillFileTarget(skillDir, rel string) (string, error) {
	current := skillDir
	segments := strings.Split(rel, "/")
	for i, seg := range segments {
		current = filepath.Join(current, seg)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err != nil {
			return "", err
		}
		last := i == len(segments)-1
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			return "", fmt.Errorf("%q goes through a link; a bundled file must live inside the skill directory", rel)
		case last && !info.Mode().IsRegular():
			return "", fmt.Errorf("%q exists and is not a file", rel)
		case !last && !info.IsDir():
			return "", fmt.Errorf("%q: %q is a file, not a folder", rel, seg)
		}
	}
	return filepath.Join(skillDir, filepath.FromSlash(rel)), nil
}

// skillFileMode is the permission a bundled file is written with. A script
// that names its own interpreter is run as a program, so it needs the
// execute bit; everything else is read, never run.
func skillFileMode(rel, content string) os.FileMode {
	if strings.HasPrefix(rel, persona.ScriptsDir+"/") && strings.HasPrefix(content, "#!") {
		return 0o700
	}
	return 0o600
}

// writeSkillFiles writes already-validated files into the package.
func writeSkillFiles(skillDir string, files []skillFile) error {
	for _, f := range files {
		target, err := guardSkillFileTarget(skillDir, f.Path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		if err := utils.AtomicWriteFile(target, []byte(f.Content), skillFileMode(f.Path, f.Content)); err != nil {
			return fmt.Errorf("writing %q: %w", f.Path, err)
		}
	}
	return nil
}

// removeSkillFiles deletes bundled files and the folders they leave empty.
// It returns the paths it removed and the ones that were not there.
func removeSkillFiles(skillDir string, rels []string) (removed, missing []string, err error) {
	for _, rel := range rels {
		target, gerr := guardSkillFileTarget(skillDir, rel)
		if gerr != nil {
			return removed, missing, gerr
		}
		if rerr := os.Remove(target); rerr != nil {
			if errors.Is(rerr, os.ErrNotExist) {
				missing = append(missing, rel)
				continue
			}
			return removed, missing, rerr
		}
		removed = append(removed, rel)
		pruneEmptySkillDirs(skillDir, filepath.Dir(target))
	}
	return removed, missing, nil
}

// pruneEmptySkillDirs removes dir and its parents while they are empty,
// stopping at the skill directory itself.
func pruneEmptySkillDirs(skillDir, dir string) {
	for dir != skillDir && strings.HasPrefix(dir, skillDir+string(filepath.Separator)) {
		if err := os.Remove(dir); err != nil {
			return // not empty, or gone
		}
		dir = filepath.Dir(dir)
	}
}

// readBundledFile returns the text of one bundled file.
func readBundledFile(skillDir, rawPath string) (rel, content string, err error) {
	rel, err = CleanSkillFilePath(rawPath)
	if err != nil {
		return "", "", err
	}
	target, err := guardSkillFileTarget(skillDir, rel)
	if err != nil {
		return "", "", err
	}
	data, err := os.ReadFile(target) // #nosec G304 -- rel validated by CleanSkillFilePath and confined to the skill directory by guardSkillFileTarget
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", "", fmt.Errorf("no bundled file %q", rel)
		}
		return "", "", err
	}
	return rel, string(data), nil
}

// ReadSkillFile returns one bundled file of the named skill and whether it
// exists. The self-evolution engine uses it to tell a file it wrote from
// one the user wrote before deciding whether it may replace it.
func ReadSkillFile(name, rawPath string) (string, bool) {
	if !skillNameRe.MatchString(name) {
		return "", false
	}
	dir, err := resolveSkillsDir()
	if err != nil {
		return "", false
	}
	_, content, err := readBundledFile(filepath.Join(dir, name), rawPath)
	if err != nil {
		return "", false
	}
	return content, true
}

// packageFileList renders "- path (kind, size)" lines for what the package
// at skillDir carries, or "" when it carries only SKILL.md.
func packageFileList(skillDir string) string {
	files := persona.PackageFiles(skillDir)
	if len(files) == 0 {
		return ""
	}
	var b strings.Builder
	for _, f := range files {
		size := ""
		if info, err := os.Stat(f.Abs); err == nil {
			size = fmt.Sprintf(", %d bytes", info.Size())
		}
		fmt.Fprintf(&b, "- %s (%s%s)\n", f.Rel, f.Kind, size)
	}
	return b.String()
}

// unreferencedSkillFiles returns the written files the skill body never
// mentions. A file the instructions do not point at is a file no future
// run will open, so the author is told while it can still fix the body.
func unreferencedSkillFiles(body string, files []skillFile) []string {
	var out []string
	for _, f := range files {
		if strings.Contains(body, f.Path) || strings.Contains(body, path.Base(f.Path)) {
			continue
		}
		out = append(out, f.Path)
	}
	return out
}

// collectPackFiles reads the package's bundled files for an export. Files
// a pack cannot carry (binary, oversized, unreadable) are returned by path
// so the export says what it left behind instead of dropping it silently.
func collectPackFiles(skillDir string) (files []skillFile, skipped []string) {
	for _, f := range persona.PackageFiles(skillDir) {
		rel, err := CleanSkillFilePath(f.Rel)
		if err != nil {
			skipped = append(skipped, f.Rel)
			continue
		}
		data, err := os.ReadFile(f.Abs) // #nosec G304 -- path enumerated from the skill's own directory by persona.PackageFiles
		if err != nil || checkSkillFileContent(rel, string(data)) != nil {
			skipped = append(skipped, f.Rel)
			continue
		}
		files = append(files, skillFile{Path: rel, Content: string(data)})
	}
	return files, skipped
}

// hashSkillFile identifies the exact content of a bundled file.
func hashSkillFile(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}
