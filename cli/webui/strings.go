/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package webui

import "github.com/diillson/chatcli/i18n"

// uiKeys are the page's translatable strings. The page carries English
// defaults for each; the server ships the process language's values and
// the page overlays them. Every key exists as web.ui.<key> in every locale
// fragment, which the i18n parity gate and the embed test both check.
var uiKeys = []string{
	"mode.chat", "mode.coder", "mode.agent", "btn.panel",
	"side.sessions", "side.new", "side.search", "side.attach", "side.fork", "side.delete",
	"empty.title", "empty.body", "empty.h1", "empty.h2", "empty.h3", "empty.h4",
	"composer.placeholder", "composer.attach", "composer.image", "composer.cancel", "composer.send", "composer.busy", "composer.images",
	"pane.status", "pane.tools", "pane.skills", "pane.mcp", "pane.memory", "pane.commands", "pane.filter",
	"status.version", "status.provider", "status.model", "status.policy", "status.maxTokens", "status.session", "status.cost", "status.requests", "status.tokens", "status.daily", "status.budgetBlocked", "status.none",
	"perm.title", "perm.deny_always", "perm.deny_once", "perm.allow_always", "perm.allow_once",
	"work.thinking", "work.tool", "work.waiting", "tool.run", "tool.running", "tool.done", "tool.error", "tool.readonly",
	"skill.view", "skill.use",
	"mcp.connected", "mcp.disconnected", "mcp.tools", "mcp.auth", "mcp.none",
	"mcp.switch", "mcp.starting", "mcp.started", "mcp.stopped", "mcp.note",
	"skill.switch", "skill.pinned", "skill.manualOnly", "skill.pinnedOn", "skill.pinnedOff", "skill.note", "skill.count",
	"drawer.close",
	"memory.none", "commands.none",
	"thought", "cancelled", "error", "copied", "copy",
	"stt.recording", "stt.failed", "tts.speak", "image.prompt", "image.failed",
	"stt.transcribing", "stt.empty", "stt.denied", "stt.unsupported", "stt.cancelled", "stt.hint", "tts.failed",
	"voice.talk", "voice.talkOn", "voice.talkOff", "voice.listening", "voice.none", "voice.notInstalled",
	"voice.install.title", "voice.install.body", "voice.install.download", "voice.install.fallback", "voice.install.later",
	"voice.install.cancel", "voice.install.progress", "voice.install.extract", "voice.install.done", "voice.install.failed",
	"voice.install.offer", "status.voiceIn", "status.voiceOut",
	"session.bound", "session.new", "session.deleted", "session.confirmDelete", "session.forkName", "session.live",
	"theme", "lang", "offline", "busy",
	"skin", "skin.terminal", "skin.default", "skin.attach", "skin.image", "skin.mic",
	"handoff.title", "handoff.accept", "handoff.dismiss", "handoff.dismissed",
	"btn.team", "team.agents", "team.timeline", "team.runs", "team.board", "team.working", "team.idle", "team.custom",
	"team.readonly", "team.turn", "team.unread", "team.openCards", "team.count", "team.filter.all", "team.filter.mail", "team.filter.work",
	"team.filter.board", "team.only", "team.ev.mail", "team.ev.start", "team.ev.startAlone", "team.ev.completed", "team.ev.failed", "team.ev.cancelled",
	"team.ev.cardNew", "team.ev.cardMove", "team.ev.cardMoveAlone", "team.ev.cardNote", "team.delivered", "team.waiting", "team.remote", "team.stale",
	"team.col.backlog", "team.col.doing", "team.col.review", "team.col.blocked", "team.col.done", "team.status.running", "team.status.completed", "team.status.failed",
	"team.status.cancelled", "team.send.to", "team.send.noCard", "team.send.placeholder", "team.send.sent", "team.stop", "team.stop.confirm", "team.stop.done",
	"team.empty.timeline", "team.empty.runs", "team.empty.board", "team.scope.shared", "team.scope.local", "team.boardError", "team.user",
}

// UILanguages are the languages the page can switch between at runtime.
var UILanguages = []string{"en", "pt-BR"}

// UIStrings returns the page strings in the process language.
func UIStrings() map[string]string {
	out := make(map[string]string, len(uiKeys))
	for _, k := range uiKeys {
		out[k] = i18n.T("web.ui." + k)
	}
	return out
}

// UIStringsFor returns the page strings in one language; keys the catalog
// lacks fall back to the process language.
func UIStringsFor(lang string) map[string]string {
	out := make(map[string]string, len(uiKeys))
	for _, k := range uiKeys {
		if v, ok := i18n.LookupIn(lang, "web.ui."+k); ok {
			out[k] = v
		} else {
			out[k] = i18n.T("web.ui." + k)
		}
	}
	return out
}

// UICatalogs returns every switchable language's strings, keyed by tag.
func UICatalogs() map[string]map[string]string {
	out := make(map[string]map[string]string, len(UILanguages))
	for _, lang := range UILanguages {
		out[lang] = UIStringsFor(lang)
	}
	return out
}
