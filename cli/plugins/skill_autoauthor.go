/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
/*
 * skill_autoauthor.go — programmatic entry points into the @skill writer.
 *
 * The self-evolution engine (cli package) needs to create and evolve skills
 * WITHOUT going through the agent's tool-call path: it acts on candidates the
 * background extraction pass detected. Rather than re-implement the validated
 * write/render logic (slug validation, create-vs-update guard, YAML-safe
 * frontmatter), it calls these thin exported wrappers, which delegate to the
 * exact same writeSkill/renderSkill/resolveSkillsDir used by @skill. This keeps
 * a single source of truth for the on-disk skill format.
 */
package plugins

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/diillson/chatcli/pkg/persona"
	"github.com/diillson/chatcli/utils"
)

// AutoSkillInput is the cross-package payload for programmatic skill authoring.
// It mirrors the @skill create/update fields the self-evolution engine needs;
// pack-only fields are intentionally omitted.
type AutoSkillInput struct {
	Name         string
	Description  string
	Content      string
	Triggers     []string
	AllowedTools []string
	// Files are bundled files to write into the package (scripts,
	// templates, examples, references). Paths are validated like the
	// tool's own; one invalid file fails the save before anything is
	// written, so callers filter with ValidSkillFile first.
	Files []AutoSkillFile
}

// AutoSkillFile is one bundled file of an AutoSkillInput.
type AutoSkillFile struct {
	Path    string
	Content string
}

// SkillsDir returns the global skills directory the loader scans
// (~/.chatcli/skills, or the test override). The self-evolution engine uses it
// to locate its edit-safety manifest alongside the skills it authors.
func SkillsDir() (string, error) {
	return resolveSkillsDir()
}

// SaveSkill creates (update=false) or evolves (update=true) a skill, reusing
// the @skill writer. It enforces the same invariants: a valid slug, refusing
// to clobber an existing skill on create, and refusing to evolve a missing one
// on update. It returns the path of the SKILL.md written.
func SaveSkill(in AutoSkillInput, update bool) (string, error) {
	dir, err := resolveSkillsDir()
	if err != nil {
		return "", err
	}
	files := make(skillFileList, 0, len(in.Files))
	for _, f := range in.Files {
		files = append(files, skillFile(f))
	}
	return writeSkill(dir, update, skillInput{
		Name:         in.Name,
		Description:  in.Description,
		Content:      in.Content,
		Triggers:     in.Triggers,
		AllowedTools: in.AllowedTools,
		Files:        files,
	})
}

// ReadSkillContent returns the raw SKILL.md for name and whether it exists.
// The self-evolution engine compares this against its manifest hash to decide
// whether a skill is still engine-owned (safe to evolve) or has been authored
// or hand-edited by the user (must not be clobbered).
func ReadSkillContent(name string) (string, bool) {
	if !skillNameRe.MatchString(name) {
		return "", false
	}
	dir, err := resolveSkillsDir()
	if err != nil {
		return "", false
	}
	data, err := os.ReadFile(filepath.Join(dir, name, "SKILL.md")) // #nosec G304 -- name validated against slug regex
	if err != nil {
		return "", false
	}
	return string(data), true
}

// SkillExists reports whether a skill with the given name is saved.
func SkillExists(name string) bool {
	_, ok := ReadSkillContent(name)
	return ok
}

// skillBackupName is the one-time snapshot the self-evolution engine takes
// before it first modifies a user-authored skill, so the original is always
// recoverable via @skill restore.
const skillBackupName = "SKILL.md.bak"

func skillPaths(name string) (skillMD, backup string, err error) {
	if !skillNameRe.MatchString(name) {
		return "", "", os.ErrInvalid
	}
	dir, err := resolveSkillsDir()
	if err != nil {
		return "", "", err
	}
	return filepath.Join(dir, name, "SKILL.md"), filepath.Join(dir, name, skillBackupName), nil
}

// SkillRestoreFiles returns the two files RestoreSkill works on: the
// authored SKILL.md it overwrites and the backup it restores from. It lets
// a caller show what a restore would do before doing it.
func SkillRestoreFiles(name string) (skillMD, backup string, err error) {
	return skillPaths(name)
}

// HasBackup reports whether a recoverable backup exists for name.
func HasBackup(name string) bool {
	_, backup, err := skillPaths(name)
	if err != nil {
		return false
	}
	_, statErr := os.Stat(backup)
	return statErr == nil
}

// BackupSkill snapshots the current SKILL.md to SKILL.md.bak, but only if no
// backup exists yet (the first engine modification is the one worth preserving;
// later ones would overwrite the user's original with engine output). Returns
// whether a backup was created.
func BackupSkill(name string) (bool, error) {
	skillMD, backup, err := skillPaths(name)
	if err != nil {
		return false, err
	}
	if _, statErr := os.Stat(backup); statErr == nil {
		return false, nil // already preserved
	}
	data, err := os.ReadFile(skillMD) // #nosec G304 -- name validated against slug regex
	if err != nil {
		return false, err
	}
	if err := os.WriteFile(backup, data, 0o600); err != nil { // #nosec G304 G703 -- name validated against slug regex in skillPaths
		return false, err
	}
	return true, nil
}

// RestoreSkill restores a skill from its backup and removes the backup, undoing
// the engine's modifications. Returns false (no error) when there is nothing to
// restore.
func RestoreSkill(name string) (bool, error) {
	skillMD, backup, err := skillPaths(name)
	if err != nil {
		return false, err
	}
	data, err := os.ReadFile(backup) // #nosec G304 -- name validated against slug regex
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if err := os.WriteFile(skillMD, data, 0o600); err != nil { // #nosec G304 G703 -- name validated against slug regex in skillPaths
		return false, err
	}
	removeFilesAddedSinceBackup(filepath.Dir(skillMD))
	return true, os.Remove(backup)
}

// skillBackupFilesName is the ledger kept beside SKILL.md.bak: the bundled
// files added to the package after the backup was taken, each with the
// hash of what was written. Restoring the backup takes those files away
// too, so the restored SKILL.md is not left beside scripts and templates
// it never mentioned.
const skillBackupFilesName = "SKILL.md.bak.files"

// NoteFilesAddedSinceBackup records bundled files (relative path ->
// content) written into a skill that has a backup. A file that already
// existed when the backup was taken must not be passed here: it belongs to
// the original and a restore leaves it alone. No-op without a backup.
func NoteFilesAddedSinceBackup(name string, added map[string]string) {
	if len(added) == 0 || !HasBackup(name) {
		return
	}
	skillMD, _, err := skillPaths(name)
	if err != nil {
		return
	}
	ledgerPath := filepath.Join(filepath.Dir(skillMD), skillBackupFilesName)
	ledger := readBackupFilesLedger(ledgerPath)
	for rel, content := range added {
		ledger[rel] = hashSkillFile(content)
	}
	data, err := json.MarshalIndent(ledger, "", "  ")
	if err != nil {
		return
	}
	_ = utils.AtomicWriteFile(ledgerPath, data, 0o600)
}

func readBackupFilesLedger(ledgerPath string) map[string]string {
	ledger := map[string]string{}
	data, err := os.ReadFile(ledgerPath) // #nosec G304 -- fixed file name inside a slug-validated skill directory
	if err != nil {
		return ledger
	}
	if json.Unmarshal(data, &ledger) != nil || ledger == nil {
		return map[string]string{}
	}
	return ledger
}

// removeFilesAddedSinceBackup deletes the files the ledger lists, each only
// while it still holds exactly what was written: a file the user has since
// edited is theirs and stays.
func removeFilesAddedSinceBackup(skillDir string) {
	ledgerPath := filepath.Join(skillDir, skillBackupFilesName)
	ledger := readBackupFilesLedger(ledgerPath)
	for rel, wantHash := range ledger {
		cleanRel, content, err := readBundledFile(skillDir, rel)
		if err != nil || hashSkillFile(content) != wantHash {
			continue
		}
		_, _, _ = removeSkillFiles(skillDir, []string{cleanRel})
	}
	_ = os.Remove(ledgerPath)
}

// SetSkillsDirOverride redirects the skills directory. Exported for the
// self-evolution engine's integration tests, which exercise authoring against
// a temp directory; production code never calls it.
func SetSkillsDirOverride(dir string) { skillsDirOverride = dir }

// StoredSkillMeta returns the description and triggers saved in name's
// SKILL.md, triggers in either shape the loader accepts (list or
// comma-separated scalar). The self-evolution engine reads them from the
// very file it is about to rewrite — not through the persona loader, which
// may resolve a same-named project-local skill — so an evolution builds on
// exactly what is on disk.
func StoredSkillMeta(name string) (description string, triggers []string) {
	skillMD, _, err := skillPaths(name)
	if err != nil {
		return "", nil
	}
	st, ok := readStoredSkill(skillMD)
	if !ok {
		return "", nil
	}
	if pair, has := st.fields["triggers"]; has {
		var list persona.StringList
		if err := pair[1].Decode(&list); err == nil {
			triggers = []string(list)
		}
	}
	return st.value("description"), triggers
}
