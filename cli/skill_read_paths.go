/*
 * ChatCLI - Skill directories are readable by the file tools
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"github.com/diillson/chatcli/cli/agent"
	"github.com/diillson/chatcli/pkg/coder/engine"
	"github.com/diillson/chatcli/pkg/persona"
)

// registerSkillReadPaths opens the skill directories to the file tools,
// for reading only.
//
// Every surface tells the model where a skill lives: a body that did not
// fit the prompt becomes "read its full instructions from <path>", and a
// skill package lists its bundled documents, templates and scripts by
// path. The global skills directory sits in the user's state root, outside
// almost every workspace, so those reads were refused by the workspace
// boundary and the model was left with a description and a pointer it
// could not follow. Registering the directories makes the promise in the
// prompt one the tools keep.
//
// Read-only on purpose: skills are changed through the @skill tool, which
// validates, backs up and records what it writes.
func registerSkillReadPaths(mgr *persona.Manager) {
	if mgr == nil {
		return
	}
	for _, dir := range mgr.SkillDirs() {
		engine.RegisterAuxReadPath(dir)
		agent.RegisterAuxReadPath(dir)
	}
}
