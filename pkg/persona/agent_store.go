/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package persona

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// AgentEdit is what a surface may set on an agent definition: the fields a
// form shows. Everything else in the file's frontmatter (skills, plugins,
// tags, version, ...) is kept as it is on an update.
type AgentEdit struct {
	Name        string
	Description string
	Tools       []string
	Model       string
	Effort      string
	Content     string // the markdown body: the agent's instructions
}

// Limits of an agent definition written from a surface.
const (
	MaxAgentDescription = 600
	MaxAgentContent     = 64 * 1024
)

// Errors of writing an agent definition.
var (
	ErrAgentName     = errors.New("agent name must be 1 to 64 lowercase letters, digits or hyphens, starting with a letter or digit")
	ErrAgentExists   = errors.New("an agent with this name already exists")
	ErrAgentNotFound = errors.New("agent not found")
	ErrAgentReadOnly = errors.New("this agent belongs to the project and is edited in its file")
	ErrAgentInvalid  = errors.New("invalid agent definition")
)

var agentNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

var agentEfforts = map[string]bool{"": true, "low": true, "medium": true, "high": true, "max": true}

// ValidAgentName reports whether name can be the file name of an agent.
func ValidAgentName(name string) bool { return agentNamePattern.MatchString(name) }

func (e *AgentEdit) normalize() error {
	e.Name = strings.TrimSpace(e.Name)
	e.Description = strings.Join(strings.Fields(e.Description), " ")
	e.Model = strings.TrimSpace(e.Model)
	e.Effort = strings.ToLower(strings.TrimSpace(e.Effort))
	e.Content = strings.TrimSpace(e.Content)
	switch {
	case !ValidAgentName(e.Name):
		return ErrAgentName
	case e.Description == "":
		return fmt.Errorf("%w: a description is required", ErrAgentInvalid)
	case len(e.Description) > MaxAgentDescription:
		return fmt.Errorf("%w: the description is longer than %d bytes", ErrAgentInvalid, MaxAgentDescription)
	case e.Content == "":
		return fmt.Errorf("%w: the instructions are required", ErrAgentInvalid)
	case len(e.Content) > MaxAgentContent:
		return fmt.Errorf("%w: the instructions are longer than %d bytes", ErrAgentInvalid, MaxAgentContent)
	case !agentEfforts[e.Effort]:
		return fmt.Errorf("%w: effort must be low, medium, high or max", ErrAgentInvalid)
	case strings.ContainsAny(e.Model, "\r\n"):
		return fmt.Errorf("%w: the model is one line", ErrAgentInvalid)
	}
	tools := e.Tools[:0:0]
	for _, t := range e.Tools {
		if t = strings.TrimSpace(t); t != "" {
			tools = append(tools, t)
		}
	}
	e.Tools = tools
	return nil
}

// findAgent returns the agent of that name, matched without case.
func (l *Loader) findAgent(name string) (*Agent, error) {
	agents, err := l.ListAgents()
	if err != nil {
		return nil, err
	}
	for _, a := range agents {
		if strings.EqualFold(a.Name, name) {
			return a, nil
		}
	}
	return nil, ErrAgentNotFound
}

// AgentEditable reports whether the agent lives in the user's own agents
// directory. An agent of the project is part of the repository and is
// changed there, not from a form.
func (l *Loader) AgentEditable(a *Agent) bool {
	if a == nil || a.Path == "" {
		return false
	}
	dir, err := filepath.Abs(l.agentsDir)
	if err != nil {
		return false
	}
	return filepath.Dir(a.Path) == dir
}

// SaveAgent creates the agent in the user's agents directory, or updates the
// one already there. An update changes the fields of the edit and keeps the
// rest of the file's frontmatter.
func (l *Loader) SaveAgent(edit AgentEdit, create bool) (*Agent, error) {
	if err := edit.normalize(); err != nil {
		return nil, err
	}
	existing, err := l.findAgent(edit.Name)
	if err != nil && !errors.Is(err, ErrAgentNotFound) {
		return nil, err
	}
	var front yaml.Node
	path := filepath.Join(l.agentsDir, edit.Name+".md")
	switch {
	case create:
		if existing != nil {
			return nil, ErrAgentExists
		}
		if _, statErr := os.Stat(path); statErr == nil {
			return nil, ErrAgentExists
		}
	case existing == nil:
		return nil, ErrAgentNotFound
	case !l.AgentEditable(existing):
		return nil, ErrAgentReadOnly
	default:
		path = existing.Path
		raw, _, perr := l.parseMarkdownFile(path)
		if perr != nil {
			return nil, perr
		}
		if uerr := yaml.Unmarshal([]byte(raw), &front); uerr != nil {
			return nil, fmt.Errorf("failed to parse agent frontmatter: %w", uerr)
		}
	}

	mapping := frontmatterMapping(&front)
	setFrontmatter(mapping, "name", existingName(existing, edit.Name))
	setFrontmatter(mapping, "description", edit.Description)
	setFrontmatter(mapping, "tools", strings.Join(edit.Tools, ", "))
	setFrontmatter(mapping, "model", edit.Model)
	setFrontmatter(mapping, "effort", edit.Effort)
	head, err := yaml.Marshal(mapping)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(l.agentsDir, 0o700); err != nil {
		return nil, fmt.Errorf("failed to create agents directory: %w", err)
	}
	if err := writeFileAtomic(path, []byte("---\n"+string(head)+"---\n\n"+edit.Content+"\n")); err != nil {
		return nil, err
	}
	return l.loadAgentFile(path)
}

// existingName keeps the name an agent already has in its file, so an update
// never renames it through a difference of case.
func existingName(existing *Agent, name string) string {
	if existing != nil && existing.Name != "" {
		return existing.Name
	}
	return name
}

// DeleteAgent removes an agent of the user's agents directory.
func (l *Loader) DeleteAgent(name string) error {
	a, err := l.findAgent(strings.TrimSpace(name))
	if err != nil {
		return err
	}
	if !l.AgentEditable(a) {
		return ErrAgentReadOnly
	}
	return os.Remove(a.Path)
}

// frontmatterMapping returns the mapping node of a parsed frontmatter,
// making an empty one for a new file or a frontmatter that is not a mapping.
func frontmatterMapping(doc *yaml.Node) *yaml.Node {
	if doc.Kind == yaml.DocumentNode && len(doc.Content) == 1 && doc.Content[0].Kind == yaml.MappingNode {
		return doc.Content[0]
	}
	return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
}

// setFrontmatter sets a string key in place, appends it when missing, and
// removes it when the value is empty.
func setFrontmatter(mapping *yaml.Node, key, value string) {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value != key {
			continue
		}
		if value == "" {
			mapping.Content = append(mapping.Content[:i], mapping.Content[i+2:]...)
			return
		}
		mapping.Content[i+1] = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
		return
	}
	if value == "" {
		return
	}
	mapping.Content = append(mapping.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value})
}

// writeFileAtomic replaces path with data through a temporary file beside
// it, so a reader never sees half a definition.
func writeFileAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".agent-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(name, 0o600)
	}
	if werr == nil {
		werr = os.Rename(name, path)
	}
	if werr != nil {
		_ = os.Remove(name)
	}
	return werr
}

// SaveAgent creates or updates an agent of the user's agents directory.
func (m *Manager) SaveAgent(edit AgentEdit, create bool) (*Agent, error) {
	return m.loader.SaveAgent(edit, create)
}

// DeleteAgent removes an agent of the user's agents directory.
func (m *Manager) DeleteAgent(name string) error { return m.loader.DeleteAgent(name) }

// FindAgent returns the agent of that name, matched without case.
func (m *Manager) FindAgent(name string) (*Agent, error) { return m.loader.findAgent(name) }

// AgentEditable reports whether the agent can be changed from a surface.
func (m *Manager) AgentEditable(a *Agent) bool { return m.loader.AgentEditable(a) }
