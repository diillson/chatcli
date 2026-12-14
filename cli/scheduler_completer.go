/*
 * ChatCLI - scheduler_completer.go
 *
 * Context-aware autocomplete for /schedule, /wait and /jobs. Follows
 * the same pattern as getContextSuggestions / getSessionSuggestions:
 *
 *   - Subcommand suggestions when the user is at position 1.
 *   - Flag suggestions after the subcommand, with short descriptions.
 *   - Value suggestions right after a flag that has a fixed-vocabulary
 *     (like --status, --on-timeout, --owner), plus live lookups of
 *     active job IDs for --depends-on / --triggers / show / cancel /
 *     pause / resume / logs.
 *
 * All descriptions go through i18n so a future translation pass is
 * trivial. Lookups hit the local scheduler, or the remote daemon via
 * schedulerList when running in thin-client mode.
 */
package cli

import (
	"sort"
	"strings"
	"time"

	prompt "github.com/c-bata/go-prompt"
	"github.com/diillson/chatcli/cli/agent/workers"
	"github.com/diillson/chatcli/cli/gateway"
	"github.com/diillson/chatcli/cli/scheduler"
	"github.com/diillson/chatcli/i18n"
)

// ─── Shared value vocabularies ─────────────────────────────────

// scheduleStatusValues() are the JobStatus strings the user may filter
// on via --status. Terminal statuses appear after the active ones so
// the dropdown ordering matches mental model.
func scheduleStatusValues() []prompt.Suggest {
	return []prompt.Suggest{
		{Text: "pending", Description: i18n.T("sched.status.pending")},
		{Text: "blocked", Description: i18n.T("sched.status.blocked")},
		{Text: "waiting", Description: i18n.T("sched.status.waiting")},
		{Text: "running", Description: i18n.T("sched.status.running")},
		{Text: "paused", Description: i18n.T("sched.status.paused")},
		{Text: "completed", Description: i18n.T("sched.status.completed")},
		{Text: "failed", Description: i18n.T("sched.status.failed")},
		{Text: string(scheduler.StatusCancelled), Description: i18n.T("sched.status.cancelled")},
		{Text: "timed_out", Description: i18n.T("sched.status.timed_out")},
		{Text: "skipped", Description: i18n.T("sched.status.skipped")},
	}
}

func scheduleOwnerValues() []prompt.Suggest {
	return []prompt.Suggest{
		{Text: "me", Description: i18n.T("sched.owner.me")},
		{Text: "user", Description: i18n.T("sched.owner.user")},
		{Text: "agent", Description: i18n.T("sched.owner.agent")},
		{Text: "worker", Description: i18n.T("sched.owner.worker")},
		{Text: "system", Description: i18n.T("sched.owner.system")},
		{Text: "hook", Description: i18n.T("sched.owner.hook")},
	}
}

func scheduleOnTimeoutValues() []prompt.Suggest {
	return []prompt.Suggest{
		{Text: "fail", Description: i18n.T("sched.ontimeout.fail")},
		{Text: "fire_anyway", Description: i18n.T("sched.ontimeout.fire_anyway")},
		{Text: "fallback", Description: i18n.T("sched.ontimeout.fallback")},
	}
}

// scheduleWhenHints() are DSL templates the user can pick as a starting
// point for --when. Values are copy-pasteable literals.
func scheduleWhenHints() []prompt.Suggest {
	return []prompt.Suggest{
		{Text: "+5m", Description: i18n.T("sched.when.relative_5m")},
		{Text: "+30s", Description: i18n.T("sched.when.relative_30s")},
		{Text: "in 2h", Description: i18n.T("sched.when.relative_in_2h")},
		{Text: "every 30s", Description: i18n.T("sched.when.every_30s")},
		{Text: "every 5m", Description: i18n.T("sched.when.every_5m")},
		{Text: "every 1h", Description: i18n.T("sched.when.every_1h")},
		{Text: "@hourly", Description: i18n.T("sched.when.at_hourly")},
		{Text: "@daily", Description: i18n.T("sched.when.at_daily")},
		{Text: "@weekly", Description: i18n.T("sched.when.at_weekly")},
		{Text: "cron:0 2 * * *", Description: i18n.T("sched.when.cron_0_2")},
		{Text: "when-ready", Description: i18n.T("sched.when.when_ready")},
		{Text: "manual", Description: i18n.T("sched.when.manual")},
	}
}

func scheduleUntilHints() []prompt.Suggest {
	return []prompt.Suggest{
		{Text: "http://localhost:8080/health==200", Description: i18n.T("sched.until.http_200")},
		{Text: "tcp://localhost:5432", Description: i18n.T("sched.until.tcp_port")},
		{Text: "k8s:pod/prod/api:Ready", Description: i18n.T("sched.until.k8s_pod")},
		{Text: "k8s:deployment/prod/api:Available", Description: i18n.T("sched.until.k8s_deploy")},
		{Text: "docker:container-name:healthy", Description: i18n.T("sched.until.docker_healthy")},
		{Text: "file:/tmp/done", Description: i18n.T("sched.until.file_exists")},
		{Text: "shell: test -f /tmp/done", Description: i18n.T("sched.until.shell_exit")},
		{Text: "llm: is the deploy healthy?", Description: i18n.T("sched.until.llm_check")},
	}
}

func scheduleDoHints() []prompt.Suggest {
	return []prompt.Suggest{
		{Text: "/run ", Description: i18n.T("sched.do.slash_run")},
		{Text: "shell: ", Description: i18n.T("sched.do.shell")},
		{Text: "agent: ", Description: i18n.T("sched.do.agent")},
		{Text: "llm: ", Description: i18n.T("sched.do.llm")},
		{Text: "noop", Description: i18n.T("sched.do.noop")},
		{Text: "POST https://", Description: i18n.T("sched.do.webhook")},
		{Text: "hook:PostToolUse", Description: i18n.T("sched.do.hook")},
	}
}

// scheduleDurationHints() offers reasonable defaults for duration-valued
// flags (--timeout, --poll, --every, --ttl, --wait-timeout).
func scheduleDurationHints() []prompt.Suggest {
	return []prompt.Suggest{
		{Text: "5s", Description: ""},
		{Text: "30s", Description: ""},
		{Text: "1m", Description: ""},
		{Text: "5m", Description: ""},
		{Text: "10m", Description: ""},
		{Text: "30m", Description: ""},
		{Text: "1h", Description: ""},
		{Text: "6h", Description: ""},
		{Text: "24h", Description: ""},
	}
}

// ─── /schedule ────────────────────────────────────────────────

// getScheduleSuggestions completes /schedule subcommands and flags.
func (cli *ChatCLI) getScheduleSuggestions(d prompt.Document) []prompt.Suggest {
	line := strings.TrimPrefix(d.TextBeforeCursor(), "/schedule")
	line = strings.TrimLeft(line, " ")
	args := strings.Fields(line)
	current := d.GetWordBeforeCursor()
	trailingSpace := strings.HasSuffix(d.TextBeforeCursor(), " ")

	// First positional (job name) — no suggestions unless the user is
	// clearly starting a flag. "help" is a valid subcommand so we list
	// it.
	if len(args) == 0 {
		return []prompt.Suggest{
			{Text: "help", Description: i18n.T("sched.complete.help")},
		}
	}

	prevFlag := lastFlag(args, trailingSpace)

	// Flag value completion.
	if values, ok := cli.jobAgentFlagValues(prevFlag); ok {
		return prompt.FilterHasPrefix(values, current, true)
	}
	switch prevFlag {
	case "--when", "--cron", "--every":
		if prevFlag == "--when" {
			return prompt.FilterHasPrefix(scheduleWhenHints(), current, true)
		}
		if prevFlag == "--every" {
			return prompt.FilterHasPrefix(scheduleDurationHints(), current, true)
		}
	case "--do":
		return prompt.FilterHasPrefix(scheduleDoHints(), current, true)
	case "--wait", "--until":
		return prompt.FilterHasPrefix(scheduleUntilHints(), current, true)
	case "--timeout", "--wait-timeout", "--poll", "--ttl":
		return prompt.FilterHasPrefix(scheduleDurationHints(), current, true)
	case "--on-timeout":
		return prompt.FilterHasPrefix(scheduleOnTimeoutValues(), current, true)
	case "--depends-on", "--triggers":
		return prompt.FilterHasPrefix(cli.schedulerJobIDSuggestions(true), current, true)
	case "--tag":
		// No fixed vocabulary — let the user type freely.
		return nil
	case "--max-polls", "--max-retries", "--description", "--recall", "--max-runs":
		return nil
	case "--ends":
		return prompt.FilterHasPrefix(scheduleEndHints(), current, true)
	}

	// Flag listing.
	if strings.HasPrefix(current, "-") || (trailingSpace && len(args) >= 1) {
		return prompt.FilterHasPrefix(scheduleFlagSuggestions(), current, true)
	}
	return nil
}

func scheduleFlagSuggestions() []prompt.Suggest {
	return []prompt.Suggest{
		{Text: "--when", Description: i18n.T("sched.flag.when")},
		{Text: "--cron", Description: i18n.T("sched.flag.cron")},
		{Text: "--every", Description: i18n.T("sched.flag.every")},
		{Text: "--do", Description: i18n.T("sched.flag.do")},
		{Text: "--wait", Description: i18n.T("sched.flag.wait")},
		{Text: "--timeout", Description: i18n.T("sched.flag.timeout")},
		{Text: "--wait-timeout", Description: i18n.T("sched.flag.wait_timeout")},
		{Text: "--poll", Description: i18n.T("sched.flag.poll")},
		{Text: "--max-polls", Description: i18n.T("sched.flag.max_polls")},
		{Text: "--max-retries", Description: i18n.T("sched.flag.max_retries")},
		{Text: "--depends-on", Description: i18n.T("sched.flag.depends_on")},
		{Text: "--triggers", Description: i18n.T("sched.flag.triggers")},
		{Text: "--ttl", Description: i18n.T("sched.flag.ttl")},
		{Text: "--description", Description: i18n.T("sched.flag.description")},
		{Text: "--tag", Description: i18n.T("sched.flag.tag")},
		{Text: "--on-timeout", Description: i18n.T("sched.flag.on_timeout")},
		{Text: "--notify", Description: i18n.T("sched.flag.notify")},
		{Text: "--i-know", Description: i18n.T("sched.flag.i_know")},
		{Text: "--tools", Description: i18n.T("sched.flag.tools")},
		{Text: "--deliver", Description: i18n.T("sched.flag.deliver")},
		{Text: "--deliver-on", Description: i18n.T("sched.flag.deliver_on")},
		{Text: "--deliver-header", Description: i18n.T("sched.flag.deliver_header")},
		{Text: "--keep-going", Description: i18n.T("sched.flag.keep_going")},
		{Text: "--recall", Description: i18n.T("sched.edit.flag.recall")},
		{Text: "--model", Description: i18n.T("sched.flag.model")},
		{Text: "--provider", Description: i18n.T("sched.flag.provider")},
		{Text: "--fallback", Description: i18n.T("sched.flag.fallback")},
		{Text: "--ends", Description: i18n.T("sched.flag.ends")},
		{Text: "--max-runs", Description: i18n.T("sched.flag.max_runs")},
	}
}

// jobAgentFlagValues suggests the values of the flags that say what an
// agent run may call and where the job's result goes. ok is false when
// flag is not one of them.
func (cli *ChatCLI) jobAgentFlagValues(flag string) (values []prompt.Suggest, ok bool) {
	switch flag {
	case "--deliver-on":
		return []prompt.Suggest{
			{Text: scheduler.DeliverAlways, Description: i18n.T("sched.deliver_on.always")},
			{Text: scheduler.DeliverOnSuccess, Description: i18n.T("sched.deliver_on.success")},
			{Text: scheduler.DeliverOnFailure, Description: i18n.T("sched.deliver_on.failure")},
			{Text: scheduler.DeliverOnChange, Description: i18n.T("sched.deliver_on.change")},
		}, true
	case "--deliver":
		// The platforms the gateway knows; which are configured is only
		// known when the message is sent.
		names := gateway.RegisteredNames()
		sort.Strings(names)
		for _, name := range names {
			values = append(values, prompt.Suggest{Text: name})
		}
		// And the places that are not a chat.
		for _, scheme := range scheduler.SinkSchemes() {
			values = append(values, prompt.Suggest{Text: sinkTargetStart(scheme), Description: i18n.T("sched.sink." + strings.ReplaceAll(scheme, "+", "_"))})
		}
		return values, true
	case "--provider":
		if cli.manager != nil {
			for _, name := range cli.manager.GetAvailableProviders() {
				values = append(values, prompt.Suggest{Text: name})
			}
		}
		return values, true
	case "--model", "--fallback":
		// The models of the provider the session is on; any other is
		// typed as PROVIDER:model.
		cli.cachedModelsMu.RLock()
		for _, m := range cli.cachedModels {
			values = append(values, prompt.Suggest{Text: m.ID, Description: m.DisplayName})
		}
		cli.cachedModelsMu.RUnlock()
		return values, true
	case "--tools":
		values = append(values, prompt.Suggest{Text: "mcp", Description: i18n.T("sched.tools.mcp")})
		if cli.mcpManager != nil {
			for _, server := range cli.mcpManager.ServerNames() {
				values = append(values, prompt.Suggest{Text: "mcp:" + server, Description: i18n.T("sched.tools.mcp_server")})
			}
		}
		if cli.pluginManager != nil {
			for _, p := range cli.pluginManager.GetPlugins() {
				if name := p.Name(); strings.HasPrefix(name, "@") && !workers.PluginGrantDenied(name) {
					values = append(values, prompt.Suggest{Text: name, Description: i18n.T("sched.tools.builtin")})
				}
			}
		}
		return values, true
	}
	return nil, false
}

// ─── /wait ────────────────────────────────────────────────────

func (cli *ChatCLI) getWaitSuggestions(d prompt.Document) []prompt.Suggest {
	line := strings.TrimPrefix(d.TextBeforeCursor(), "/wait")
	line = strings.TrimLeft(line, " ")
	args := strings.Fields(line)
	current := d.GetWordBeforeCursor()
	trailingSpace := strings.HasSuffix(d.TextBeforeCursor(), " ")

	if len(args) == 0 || (len(args) == 1 && !trailingSpace) {
		// The condition may be given bare (/wait tcp://db:5432): offer the
		// one-word condition shapes next to --until.
		first := []prompt.Suggest{
			{Text: "--until", Description: i18n.T("sched.flag.until")},
			{Text: "help", Description: i18n.T("sched.complete.help")},
		}
		for _, h := range scheduleUntilHints() {
			if !strings.Contains(h.Text, " ") {
				first = append(first, h)
			}
		}
		return prompt.FilterHasPrefix(first, current, true)
	}

	prevFlag := lastFlag(args, trailingSpace)
	if values, ok := cli.jobAgentFlagValues(prevFlag); ok {
		return prompt.FilterHasPrefix(values, current, true)
	}
	switch prevFlag {
	case "--until":
		return prompt.FilterHasPrefix(scheduleUntilHints(), current, true)
	case "--then":
		return prompt.FilterHasPrefix(scheduleDoHints(), current, true)
	case "--every", "--timeout", "--action-timeout", "--ttl":
		return prompt.FilterHasPrefix(scheduleDurationHints(), current, true)
	case "--on-timeout":
		return prompt.FilterHasPrefix(scheduleOnTimeoutValues(), current, true)
	case "--max-polls", "--max-retries", "--name", "--description", "--tag", "--depends-on", "--skill":
		return nil
	}

	if strings.HasPrefix(current, "-") || trailingSpace {
		return prompt.FilterHasPrefix(waitFlagSuggestions(), current, true)
	}
	return nil
}

func waitFlagSuggestions() []prompt.Suggest {
	return []prompt.Suggest{
		{Text: "--until", Description: i18n.T("sched.flag.until")},
		{Text: "--then", Description: i18n.T("sched.flag.then")},
		{Text: "--every", Description: i18n.T("sched.flag.every")},
		{Text: "--timeout", Description: i18n.T("sched.flag.timeout")},
		{Text: "--max-polls", Description: i18n.T("sched.flag.max_polls")},
		{Text: "--on-timeout", Description: i18n.T("sched.flag.on_timeout")},
		{Text: "--block", Description: i18n.T("sched.flag.block")},
		{Text: "--quiet", Description: i18n.T("sched.flag.quiet")},
		{Text: "--name", Description: i18n.T("sched.flag.name")},
		{Text: "--description", Description: i18n.T("sched.flag.description")},
		{Text: "--tag", Description: i18n.T("sched.flag.tag")},
		{Text: "--action-timeout", Description: i18n.T("sched.flag.action_timeout")},
		{Text: "--max-retries", Description: i18n.T("sched.flag.max_retries")},
		{Text: "--depends-on", Description: i18n.T("sched.flag.depends_on")},
		{Text: "--ttl", Description: i18n.T("sched.flag.ttl")},
		{Text: "--i-know", Description: i18n.T("sched.flag.i_know")},
		{Text: "--tools", Description: i18n.T("sched.flag.tools")},
		{Text: "--deliver", Description: i18n.T("sched.flag.deliver")},
		{Text: "--deliver-on", Description: i18n.T("sched.flag.deliver_on")},
		{Text: "--deliver-header", Description: i18n.T("sched.flag.deliver_header")},
		{Text: "--model", Description: i18n.T("sched.flag.model")},
		{Text: "--provider", Description: i18n.T("sched.flag.provider")},
		{Text: "--fallback", Description: i18n.T("sched.flag.fallback")},
	}
}

// ─── /jobs ────────────────────────────────────────────────────

// Subcommands that take a single <id> positional argument. We offer
// active job IDs for the first few; history/tree/list take flags.
var jobsIDSubcommands = map[string]bool{
	"show":   true,
	"cancel": true,
	"pause":  true,
	"resume": true,
	"edit":   true,
	"run":    true,
	"logs":   true,
	"trail":  true,
	"wait":   true,
}

// jobsInspectSubcommands look at a job's past, so they complete with ended
// jobs too.
var jobsInspectSubcommands = map[string]bool{"logs": true, "show": true, "trail": true}

// jobsSubcommandSuggestions() lists the top-level subcommand table.
func jobsSubcommandSuggestions() []prompt.Suggest {
	return []prompt.Suggest{
		{Text: "list", Description: i18n.T("sched.jobs.sub.list")},
		{Text: "show", Description: i18n.T("sched.jobs.sub.show")},
		{Text: "tree", Description: i18n.T("sched.jobs.sub.tree")},
		{Text: "cancel", Description: i18n.T("sched.jobs.sub.cancel")},
		{Text: "pause", Description: i18n.T("sched.jobs.sub.pause")},
		{Text: "resume", Description: i18n.T("sched.jobs.sub.resume")},
		{Text: "edit", Description: i18n.T("sched.jobs.sub.edit")},
		{Text: "run", Description: i18n.T("sched.jobs.sub.run")},
		{Text: "logs", Description: i18n.T("sched.jobs.sub.logs")},
		{Text: "trail", Description: i18n.T("sched.jobs.sub.trail")},
		{Text: "wait", Description: i18n.T("sched.jobs.sub.wait")},
		{Text: "history", Description: i18n.T("sched.jobs.sub.history")},
		{Text: "clear", Description: i18n.T("sched.jobs.sub.clear")},
		{Text: "clean", Description: i18n.T("sched.jobs.sub.clear")},
		{Text: "prune", Description: i18n.T("sched.jobs.sub.clear")},
		{Text: "daemon", Description: i18n.T("sched.jobs.sub.daemon")},
		{Text: "gc", Description: i18n.T("sched.jobs.sub.gc")},
		{Text: "help", Description: i18n.T("sched.complete.help")},
	}
}

func jobsListFlagSuggestions() []prompt.Suggest {
	return []prompt.Suggest{
		{Text: "--all", Description: i18n.T("sched.jobs.flag.all")},
		{Text: "--status", Description: i18n.T("sched.jobs.flag.status")},
		{Text: "--owner", Description: i18n.T("sched.jobs.flag.owner")},
		{Text: "--tag", Description: i18n.T("sched.jobs.flag.tag")},
		{Text: "--name", Description: i18n.T("sched.jobs.flag.name")},
	}
}

// jobsClearFlagSuggestions() are the flags accepted by /jobs clear (and
// its aliases /jobs clean / /jobs prune). Status shortcuts appear
// before the more verbose --status to keep the dropdown ergonomic.
func jobsClearFlagSuggestions() []prompt.Suggest {
	return []prompt.Suggest{
		{Text: "--failed", Description: i18n.T("sched.jobs.clear.flag.failed")},
		{Text: "--succeeded", Description: i18n.T("sched.jobs.clear.flag.succeeded")},
		{Text: "--" + string(scheduler.StatusCancelled), Description: i18n.T("sched.jobs.clear.flag.cancelled")},
		{Text: "--timed-out", Description: i18n.T("sched.jobs.clear.flag.timed_out")},
		{Text: "--status", Description: i18n.T("sched.jobs.clear.flag.status")},
		{Text: "--older-than", Description: i18n.T("sched.jobs.clear.flag.older_than")},
		{Text: "--name", Description: i18n.T("sched.jobs.clear.flag.name")},
		{Text: "--mine", Description: i18n.T("sched.jobs.clear.flag.mine")},
		{Text: "--yes", Description: i18n.T("sched.jobs.clear.flag.yes")},
	}
}

// jobsClearStatusValues() lists only terminal statuses since /jobs clear
// won't ever match active jobs (Prune ignores non-terminal). Surfacing
// non-terminals would just frustrate the user.
func jobsClearStatusValues() []prompt.Suggest {
	return []prompt.Suggest{
		{Text: "completed", Description: i18n.T("sched.status.completed")},
		{Text: "failed", Description: i18n.T("sched.status.failed")},
		{Text: string(scheduler.StatusCancelled), Description: i18n.T("sched.status.cancelled")},
		{Text: "timed_out", Description: i18n.T("sched.status.timed_out")},
		{Text: "skipped", Description: i18n.T("sched.status.skipped")},
	}
}

func jobsDaemonSubcommands() []prompt.Suggest {
	return []prompt.Suggest{
		{Text: "status", Description: i18n.T("sched.jobs.daemon.status")},
		{Text: "start", Description: i18n.T("sched.jobs.daemon.start")},
		{Text: "stop", Description: i18n.T("sched.jobs.daemon.stop")},
		{Text: "restart", Description: i18n.T("sched.jobs.daemon.restart")},
	}
}

func (cli *ChatCLI) getJobsSuggestions(d prompt.Document) []prompt.Suggest {
	line := strings.TrimPrefix(d.TextBeforeCursor(), "/jobs")
	line = strings.TrimLeft(line, " ")
	args := strings.Fields(line)
	current := d.GetWordBeforeCursor()
	trailingSpace := strings.HasSuffix(d.TextBeforeCursor(), " ")

	// "/jobs" alone — suggest subcommand.
	if len(args) == 0 || (len(args) == 1 && !trailingSpace) {
		return prompt.FilterHasPrefix(jobsSubcommandSuggestions(), current, true)
	}

	sub := args[0]

	// `/jobs <sub> ` — positional completion or flag listing.
	if jobsIDSubcommands[sub] {
		// `show <id>` etc. — complete with live IDs.
		if len(args) == 1 || (len(args) == 2 && !trailingSpace) {
			// Active jobs for show/cancel/pause/resume/logs — include
			// terminal entries for logs/show since users often inspect
			// completed jobs.
			return prompt.FilterHasPrefix(cli.schedulerJobIDSuggestions(!jobsInspectSubcommands[sub]), current, true)
		}
		if sub == "wait" {
			return jobsWaitFlagSuggestions(args[1:], current, trailingSpace)
		}
		if sub == "edit" {
			return cli.jobsEditSuggestions(args[1:], current, trailingSpace)
		}
		return nil
	}

	if sub == "list" || sub == "history" {
		prevFlag := lastFlag(args[1:], trailingSpace)
		switch prevFlag {
		case "--status":
			return prompt.FilterHasPrefix(scheduleStatusValues(), current, true)
		case "--owner":
			return prompt.FilterHasPrefix(scheduleOwnerValues(), current, true)
		case "--tag", "--name":
			return nil
		}
		if strings.HasPrefix(current, "-") || trailingSpace {
			return prompt.FilterHasPrefix(jobsListFlagSuggestions(), current, true)
		}
		return nil
	}

	if sub == "tree" {
		return nil
	}

	if sub == "daemon" {
		if len(args) == 1 || (len(args) == 2 && !trailingSpace) {
			return prompt.FilterHasPrefix(jobsDaemonSubcommands(), current, true)
		}
		return nil
	}

	// /jobs clear|clean|prune — flag-based subcommand. Surface flags
	// after subcommand, value vocabularies after --status / --older-than.
	if sub == "clear" || sub == "clean" || sub == "prune" {
		prevFlag := lastFlag(args[1:], trailingSpace)
		switch prevFlag {
		case "--status":
			return prompt.FilterHasPrefix(jobsClearStatusValues(), current, true)
		case "--name", "--older-than":
			// Free-form values; let the user type. Could surface
			// duration hints here but keeping the dropdown empty
			// is less noisy.
			return nil
		}
		if strings.HasPrefix(current, "-") || trailingSpace {
			return prompt.FilterHasPrefix(jobsClearFlagSuggestions(), current, true)
		}
		return nil
	}

	return nil
}

// jobsWaitFlagSuggestions completes `/jobs wait <id> --timeout <duration>`.
func jobsWaitFlagSuggestions(args []string, current string, trailingSpace bool) []prompt.Suggest {
	if lastFlag(args, trailingSpace) == "--timeout" {
		return prompt.FilterHasPrefix(scheduleDurationHints(), current, true)
	}
	if strings.HasPrefix(current, "-") || trailingSpace {
		return prompt.FilterHasPrefix([]prompt.Suggest{
			{Text: "--timeout", Description: i18n.T("sched.jobs.wait.flag.timeout")},
		}, current, true)
	}
	return nil
}

// ─── Helpers ──────────────────────────────────────────────────

// schedulerJobIDSuggestions pulls live IDs from the scheduler so the
// user can tab-complete `/jobs cancel <id>`. activeOnly filters to
// non-terminal jobs; pass false to include history.
func (cli *ChatCLI) schedulerJobIDSuggestions(activeOnly bool) []prompt.Suggest {
	if !cli.schedulerEnabled() {
		return nil
	}
	filter := scheduler.ListFilter{IncludeTerminal: !activeOnly}
	list := cli.schedulerList(cli.sessionCtx, filter)
	out := make([]prompt.Suggest, 0, len(list))
	for _, s := range list {
		desc := s.Name + "  [" + string(s.Status) + "]"
		if s.Description != "" {
			desc = s.Description + "  [" + string(s.Status) + "]"
		}
		out = append(out, prompt.Suggest{Text: string(s.ID), Description: desc})
	}
	// A job answers to its name too (/jobs show api-up). Names follow the
	// IDs; one that needs quoting is left out, the ID covers it.
	seen := map[string]bool{}
	for _, s := range list {
		if s.Name == "" || seen[s.Name] || strings.ContainsAny(s.Name, " \t\"'") {
			continue
		}
		seen[s.Name] = true
		out = append(out, prompt.Suggest{Text: s.Name, Description: string(s.ID) + "  [" + string(s.Status) + "]"})
	}
	return out
}

// lastFlag returns the last "--foo" token that the current word could
// be a value for. Respects trailingSpace: "/x --foo bar" with space
// after "bar" means prevFlag="--foo" only if "bar" is the value being
// typed — otherwise "bar" is consumed and prevFlag is empty.
func lastFlag(args []string, trailingSpace bool) string {
	// When the caret has no trailing space, the last token is what
	// the user is typing now — look one back.
	end := len(args)
	if !trailingSpace && end > 0 {
		end--
	}
	if end <= 0 {
		return ""
	}
	last := args[end-1]
	if strings.HasPrefix(last, "--") || strings.HasPrefix(last, "-") {
		return last
	}
	// Not a flag; the user already moved past a flag's value.
	return ""
}

// jobsEditSuggestions completes /jobs edit <id> …: the value of the flag
// before the cursor, else the flags.
func (cli *ChatCLI) jobsEditSuggestions(args []string, current string, trailingSpace bool) []prompt.Suggest {
	prevFlag := lastFlag(args, trailingSpace)
	if values, ok := cli.jobAgentFlagValues(prevFlag); ok {
		return prompt.FilterHasPrefix(values, current, true)
	}
	switch prevFlag {
	case "--when":
		return prompt.FilterHasPrefix(scheduleWhenHints(), current, true)
	case "--every", "--timeout":
		return prompt.FilterHasPrefix(scheduleDurationHints(), current, true)
	case "--do":
		return prompt.FilterHasPrefix(scheduleDoHints(), current, true)
	case "--cron", "--description", "--skill", "--max-retries", "--recall", "--memory", "--max-runs":
		return nil
	case "--until", "--ends":
		return prompt.FilterHasPrefix(scheduleEndHints(), current, true)
	}
	if strings.HasPrefix(current, "-") || trailingSpace {
		return prompt.FilterHasPrefix(jobsEditFlagSuggestions(), current, true)
	}
	return nil
}

func jobsEditFlagSuggestions() []prompt.Suggest {
	return []prompt.Suggest{
		{Text: "--when", Description: i18n.T("sched.flag.when")},
		{Text: "--cron", Description: i18n.T("sched.flag.cron")},
		{Text: "--every", Description: i18n.T("sched.flag.every")},
		{Text: "--do", Description: i18n.T("sched.flag.do")},
		{Text: "--description", Description: i18n.T("sched.flag.description")},
		{Text: "--tools", Description: i18n.T("sched.flag.tools")},
		{Text: "--skill", Description: i18n.T("sched.edit.flag.skill")},
		{Text: "--deliver", Description: i18n.T("sched.flag.deliver")},
		{Text: "--deliver-on", Description: i18n.T("sched.flag.deliver_on")},
		{Text: "--deliver-header", Description: i18n.T("sched.flag.deliver_header")},
		{Text: "--timeout", Description: i18n.T("sched.flag.timeout")},
		{Text: "--max-retries", Description: i18n.T("sched.flag.max_retries")},
		{Text: "--recall", Description: i18n.T("sched.edit.flag.recall")},
		{Text: "--model", Description: i18n.T("sched.flag.model")},
		{Text: "--provider", Description: i18n.T("sched.flag.provider")},
		{Text: "--fallback", Description: i18n.T("sched.flag.fallback")},
		{Text: "--ends", Description: i18n.T("sched.flag.ends")},
		{Text: "--max-runs", Description: i18n.T("sched.flag.max_runs")},
		{Text: "--i-know", Description: i18n.T("sched.flag.i_know")},
		{Text: "--no-i-know", Description: i18n.T("sched.edit.flag.no_i_know")},
		{Text: "--notify", Description: i18n.T("sched.flag.notify")},
		{Text: "--no-notify", Description: i18n.T("sched.edit.flag.no_notify")},
		{Text: "--keep-going", Description: i18n.T("sched.flag.keep_going")},
		{Text: "--no-keep-going", Description: i18n.T("sched.edit.flag.no_keep_going")},
	}
}

// sinkTargetStart is how a target of the sink scheme begins.
func sinkTargetStart(scheme string) string {
	switch scheme {
	case "file", "sqlite":
		return scheme + ":~/"
	case "plugin":
		return "plugin:"
	}
	return scheme + "://"
}

// ─── /bot ─────────────────────────────────────────────────────

func (cli *ChatCLI) getBotSuggestions(d prompt.Document) []prompt.Suggest {
	line := strings.TrimLeft(strings.TrimPrefix(d.TextBeforeCursor(), "/bot"), " ")
	args := strings.Fields(line)
	current := d.GetWordBeforeCursor()
	trailingSpace := strings.HasSuffix(d.TextBeforeCursor(), " ")
	if len(args) == 0 || (len(args) == 1 && !trailingSpace) {
		return prompt.FilterHasPrefix(botSubcommandSuggestions(), current, true)
	}
	sub := args[0]
	if botObserveVerbs[sub] {
		return cli.botObserveSuggestions(sub, args[1:], current, trailingSpace)
	}
	if !botNameVerbs[sub] {
		return nil
	}
	// The name: free for create, a live bot for the rest.
	if len(args) == 1 || (len(args) == 2 && !trailingSpace) {
		if sub == "create" || sub == "new" {
			return nil
		}
		return prompt.FilterHasPrefix(cli.botNameSuggestions(), current, true)
	}
	if sub == "create" || sub == "new" || sub == "edit" || sub == "set" {
		return botEndFlagName(cli.jobsEditSuggestions(args[1:], current, trailingSpace), current)
	}
	return nil
}

// botEndFlagName offers a bot's end as --until, the name it goes by in
// /bot (a job's is --ends, since /schedule already has an --until: the
// condition a job waits on). Both are accepted by both commands.
func botEndFlagName(in []prompt.Suggest, current string) []prompt.Suggest {
	out := make([]prompt.Suggest, 0, len(in))
	for _, s := range in {
		if s.Text == "--ends" {
			s.Text = "--until"
			if !strings.HasPrefix(s.Text, current) {
				continue
			}
		}
		out = append(out, s)
	}
	return out
}

func botSubcommandSuggestions() []prompt.Suggest {
	out := make([]prompt.Suggest, 0, 10)
	for _, sub := range []string{"list", "create", "show", "edit", "pause", "resume", "run", "logs", "trail", "tail", "stats", "delete", "help"} {
		out = append(out, prompt.Suggest{Text: sub, Description: i18n.T("bot.sub." + sub)})
	}
	return out
}

// botObserveFlagNames are the flags of each trail command.
var botObserveFlagNames = map[string][]string{
	"trail": {"--runs"},
	"tail":  {"--lines", "--no-follow"},
	"stats": {"--days"},
}

// botObserveSuggestions completes /bot trail, tail and stats: the bot,
// then the command's own flags.
func (cli *ChatCLI) botObserveSuggestions(sub string, rest []string, current string, trailingSpace bool) []prompt.Suggest {
	var out []prompt.Suggest
	if len(rest) == 0 || (len(rest) == 1 && !trailingSpace && !strings.HasPrefix(current, "-")) {
		out = append(out, cli.botNameSuggestions()...)
	}
	if len(rest) > 0 && trailingSpace && strings.HasPrefix(rest[len(rest)-1], "--") && rest[len(rest)-1] != "--no-follow" {
		return nil // the flag's number
	}
	for _, flag := range botObserveFlagNames[sub] {
		out = append(out, prompt.Suggest{Text: flag, Description: i18n.T("bot.flag." + strings.TrimPrefix(flag, "--"))})
	}
	return prompt.FilterHasPrefix(out, current, true)
}

// botNameSuggestions lists the live bots by name.
func (cli *ChatCLI) botNameSuggestions() []prompt.Suggest {
	if !cli.schedulerEnabled() {
		return nil
	}
	list := cli.schedulerList(cli.sessionCtx, scheduler.ListFilter{Tag: scheduler.BotTag})
	out := make([]prompt.Suggest, 0, len(list))
	for _, s := range list {
		out = append(out, prompt.Suggest{Text: s.Name, Description: firstNonEmptyString(s.Description, string(s.Status))})
	}
	return out
}

// scheduleEndHints are the ways the end of a recurring job is written.
func scheduleEndHints() []prompt.Suggest {
	return []prompt.Suggest{
		{Text: "7d", Description: i18n.T("sched.end.hint.duration")},
		{Text: time.Now().AddDate(0, 1, 0).Format("2006-01-02"), Description: i18n.T("sched.end.hint.date")},
		{Text: "\"" + time.Now().AddDate(0, 0, 7).Format("2006-01-02") + " 18:00\"", Description: i18n.T("sched.end.hint.datetime")},
		{Text: "18:00", Description: i18n.T("sched.end.hint.time")},
		{Text: "\"0 18 * * 5\"", Description: i18n.T("sched.end.hint.cron")},
		{Text: "none", Description: i18n.T("sched.end.hint.none")},
	}
}
