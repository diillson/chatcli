/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package persona

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"
)

func storeTestLoader(t *testing.T) (*Loader, string) {
	t.Helper()
	root := t.TempDir()
	project := filepath.Join(root, "project")
	l := &Loader{logger: zap.NewNop(), agentsDir: filepath.Join(root, "global", "agents"), skillsDir: filepath.Join(root, "global", "skills"), projectDir: project}
	return l, project
}

func TestSaveAgentCreatesUpdatesAndDeletes(t *testing.T) {
	l, _ := storeTestLoader(t)
	edit := AgentEdit{Name: "api-doc", Description: " Writes  API\nreference pages. ", Tools: []string{"Read", " ", "Grep"}, Model: "inherit", Effort: "HIGH", Content: "# API docs\n\nYou document endpoints."}

	a, err := l.SaveAgent(edit, true)
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != "api-doc" || a.Description != "Writes API reference pages." || strings.Join(a.Tools, ",") != "Read,Grep" || a.Effort != "high" || !strings.Contains(a.Content, "You document endpoints.") {
		t.Fatalf("created: %+v", a)
	}
	if !l.AgentEditable(a) {
		t.Fatal("an agent of the user's directory is editable")
	}
	if info, err := os.Stat(a.Path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file mode: %v %v", info, err)
	}
	if _, err := l.SaveAgent(edit, true); !errors.Is(err, ErrAgentExists) {
		t.Fatalf("creating twice: %v", err)
	}

	// Fields a form does not show survive an update, in their place.
	raw, _ := os.ReadFile(a.Path)
	withExtras := strings.Replace(string(raw), "description:", "skills: clean-code, api-patterns\ncategory: docs\ndescription:", 1)
	if err := os.WriteFile(a.Path, []byte(withExtras), 0o600); err != nil {
		t.Fatal(err)
	}
	edit.Name = "API-DOC" // matched without case, never renamed
	edit.Name = strings.ToLower(edit.Name)
	edit.Description = "Documents the public API."
	edit.Tools = nil
	edit.Model = ""
	edit.Effort = ""
	edit.Content = "New instructions."
	b, err := l.SaveAgent(edit, false)
	if err != nil {
		t.Fatal(err)
	}
	if b.Description != "Documents the public API." || len(b.Tools) != 0 || b.Model != "" || b.Effort != "" || strings.TrimSpace(b.Content) != "New instructions." {
		t.Fatalf("updated: %+v", b)
	}
	if strings.Join(b.Skills, ",") != "clean-code,api-patterns" || b.Category != "docs" {
		t.Fatalf("the rest of the frontmatter is kept: %+v", b)
	}
	out, _ := os.ReadFile(b.Path)
	if strings.Contains(string(out), "tools:") || strings.Contains(string(out), "model:") || strings.Index(string(out), "skills:") > strings.Index(string(out), "description:") {
		t.Fatalf("emptied keys leave the file and the order holds:\n%s", out)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(b.Path), ".agent-*.tmp")); len(left) != 0 {
		t.Fatalf("temporary files left behind: %v", left)
	}

	if err := l.DeleteAgent("api-doc"); err != nil {
		t.Fatal(err)
	}
	if err := l.DeleteAgent("api-doc"); !errors.Is(err, ErrAgentNotFound) {
		t.Fatalf("deleting twice: %v", err)
	}
	if _, err := l.SaveAgent(edit, false); !errors.Is(err, ErrAgentNotFound) {
		t.Fatalf("updating a missing agent: %v", err)
	}
}

func TestSaveAgentRefusals(t *testing.T) {
	l, project := storeTestLoader(t)
	ok := AgentEdit{Name: "x", Description: "d", Content: "c"}
	for name, edit := range map[string]AgentEdit{
		"path":        {Name: "../evil", Description: "d", Content: "c"},
		"upper":       {Name: "Evil", Description: "d", Content: "c"},
		"slash":       {Name: "a/b", Description: "d", Content: "c"},
		"empty":       {Name: "", Description: "d", Content: "c"},
		"no desc":     {Name: "x", Content: "c"},
		"no content":  {Name: "x", Description: "d"},
		"effort":      {Name: "x", Description: "d", Content: "c", Effort: "extreme"},
		"model lines": {Name: "x", Description: "d", Content: "c", Model: "a\nb: c"},
		"long desc":   {Name: "x", Description: strings.Repeat("d", MaxAgentDescription+1), Content: "c"},
		"long body":   {Name: "x", Description: "d", Content: strings.Repeat("c", MaxAgentContent+1)},
	} {
		if _, err := l.SaveAgent(edit, true); err == nil {
			t.Fatalf("%s: saved %+v", name, edit)
		}
	}
	if entries, _ := os.ReadDir(l.agentsDir); len(entries) != 0 {
		t.Fatalf("a refused definition wrote something: %v", entries)
	}

	// An agent of the project is listed but not changed from a form.
	dir := filepath.Join(project, ".agent", "agents")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "x.md"), []byte("---\nname: x\ndescription: project agent\n---\n\nbody\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := l.SaveAgent(ok, false); !errors.Is(err, ErrAgentReadOnly) {
		t.Fatalf("updating a project agent: %v", err)
	}
	if err := l.DeleteAgent("x"); !errors.Is(err, ErrAgentReadOnly) {
		t.Fatalf("deleting a project agent: %v", err)
	}
	if _, err := l.SaveAgent(ok, true); !errors.Is(err, ErrAgentExists) {
		t.Fatalf("a name the project already uses: %v", err)
	}
	if l.AgentEditable(nil) {
		t.Fatal("nil is not editable")
	}
}

// The manager offers the store to the surfaces that hold a manager.
func TestManagerAgentStore(t *testing.T) {
	l, _ := storeTestLoader(t)
	m := &Manager{logger: zap.NewNop(), loader: l}
	a, err := m.SaveAgent(AgentEdit{Name: "mine", Description: "d", Content: "body"}, true)
	if err != nil || !m.AgentEditable(a) {
		t.Fatalf("save: %+v, %v", a, err)
	}
	if got, err := m.FindAgent("MINE"); err != nil || got.Name != "mine" {
		t.Fatalf("find: %+v, %v", got, err)
	}
	if err := m.DeleteAgent("mine"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.FindAgent("mine"); !errors.Is(err, ErrAgentNotFound) {
		t.Fatalf("after delete: %v", err)
	}
}
