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
	"btn.team", "team.tab.talk", "team.tab.work", "team.tab.board", "team.details", "team.idle", "team.others", "team.othersHide",
	"team.turn", "team.unread", "team.count", "team.only", "team.about", "team.ev.mail", "team.ev.start", "team.ev.startAlone",
	"team.ev.completed", "team.ev.failed", "team.ev.cancelled", "team.ev.cardNew", "team.ev.cardMove", "team.ev.cardMoveAlone", "team.ev.cardNote", "team.waiting",
	"team.remote", "team.stale", "team.col.backlog", "team.col.doing", "team.col.review", "team.col.blocked", "team.col.done", "team.status.running",
	"team.status.completed", "team.status.failed", "team.status.cancelled", "team.send.to", "team.send.placeholder", "team.send.sent", "team.stop", "team.stop.confirm",
	"team.stop.done", "team.empty.timeline", "team.empty.runs", "team.empty.board", "team.scope.local", "team.boardError", "team.user",
	"team.ev.ask", "team.ev.askReview", "team.ev.answer", "team.verdict.pass", "team.verdict.fail", "team.verdict.none",
	"view.chat", "prefs.title", "prefs.theme", "prefs.lang", "composer.keys", "side.empty", "side.nomatch",
	"team.clear", "team.clear.title", "team.history", "team.agent.new", "team.agent.details", "team.agent.name", "team.agent.namePh", "team.agent.idea",
	"team.agent.draft", "team.agent.drafting", "team.agent.description", "team.agent.tools", "team.agent.model", "team.agent.effort", "team.agent.effortNone", "team.agent.prompt",
	"team.agent.save", "team.agent.delete", "team.agent.deleteConfirm", "team.agent.saved", "team.agent.deleted", "team.agent.builtin", "team.agent.project", "team.card.new",
	"team.card.title", "team.card.description", "team.card.assignee", "team.card.nobody", "team.card.column", "team.card.note", "team.card.talk", "team.card.create",
	"team.card.saved", "team.card.created",
	"pane.mind", "mind.empty", "mind.hint", "mind.turn",
	"bots.v.deliver", "bots.v.headers",
	"bots.all", "bots.c.avg", "bots.c.blocked", "bots.c.bot", "bots.c.calls", "bots.c.delivery", "bots.c.errors", "bots.c.last",
	"bots.c.max", "bots.c.next", "bots.c.schedule", "bots.c.tool", "bots.count", "bots.days", "bots.daysAll", "bots.delete",
	"bots.deleteConfirm", "bots.done.delete", "bots.done.pause", "bots.done.resume", "bots.done.run", "bots.edit", "bots.empty", "bots.f.deliver",
	"bots.endAt", "bots.endRuns", "bots.ended", "bots.endedHint", "bots.f.addFallback", "bots.f.ends", "bots.f.endsHint", "bots.f.maxRuns", "bots.f.deliverOn", "bots.f.description", "bots.f.fallback", "bots.f.headers", "bots.f.headersKept", "bots.f.iknow", "bots.f.iknowLong", "bots.f.instructions", "bots.f.modelHint", "bots.f.modelsCatalog", "bots.f.modelsLive", "bots.f.pick", "bots.f.useModel",
	"bots.f.model", "bots.f.name", "bots.f.recall", "bots.f.skills", "bots.f.timeout", "bots.f.tools", "bots.f.when", "bots.failed",
	"bots.fleet", "bots.h.bots", "bots.h.config", "bots.h.days", "bots.h.models", "bots.h.reasons", "bots.h.tools", "bots.k.answer",
	"bots.k.delivery", "bots.k.end", "bots.k.model", "bots.k.refused", "bots.k.start", "bots.k.step", "bots.k.tool", "bots.lastResult",
	"bots.liveHint", "bots.new", "bots.next", "bots.no", "bots.noRuns", "bots.ok", "bots.pause", "bots.paused",
	"bots.pausedBecause", "bots.reload", "bots.resultsHint", "bots.resume", "bots.run", "bots.running", "bots.save", "bots.saved",
	"bots.steps", "bots.t.bots", "bots.t.botsSub", "bots.t.deliveries", "bots.t.notSent", "bots.t.p50", "bots.t.p95", "bots.t.refusals",
	"bots.t.runs", "bots.t.runsSub", "bots.t.streak", "bots.t.success", "bots.t.tokens", "bots.tab.live", "bots.tab.overview", "bots.tab.results",
	"bots.tab.trail", "bots.trailHint", "bots.transcript", "bots.window", "bots.yes", "btn.bots",
	"btn.views", "views.dash", "views.dash.about", "views.mind", "views.mind.about", "views.tasks",
	"views.tasks.about", "views.memory", "views.memory.about", "views.conversation", "views.conversation.about", "views.operator",
	"views.operator.about", "views.s.on", "views.s.off", "views.s.empty", "views.s.unavailable", "views.s.elsewhere",
	"views.off.title", "views.off.body", "views.off.command", "views.turnOn", "views.turningOn", "views.turnOff",
	"views.turnOff.hint", "views.others", "views.newTab", "views.list.hide", "views.list.show", "views.list.drag", "views.refresh", "views.tasks.empty", "views.tasks.emptyBody",
	"views.memory.empty", "views.conversation.empty", "views.unavailable.title", "views.unavailable.body", "views.operator.title", "views.operator.body",
	"mind.full",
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
