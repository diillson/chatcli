/*
 * BuiltinSchedulerPlugin — exposes the scheduler as an @scheduler
 * ReAct tool. Subcommands:
 *
 *   schedule   { name, when, do, wait?, timeout?, poll?, …}  → job_id
 *   wait       { until, every?, timeout?, async?, then? }    → outcome
 *   query      { id }                                         → job
 *   list       { filter? }                                    → []summary
 *   cancel     { id, reason? }                                → ok
 *   pause      { id, reason? }                                → ok (queued job held; resume brings it back)
 *   resume     { id }                                         → ok
 *
 * Because the top-level ChatCLI owns the scheduler but the plugin is
 * instantiated before it, the plugin uses a package-level adapter
 * supplied via SetSchedulerAdapter (called from NewChatCLI after
 * initScheduler).
 */
package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
)

// SchedulerAdapter is the interface the BuiltinSchedulerPlugin uses to
// reach the live scheduler. The chatcli top-level package provides an
// implementation bound to the current session.
type SchedulerAdapter interface {
	// Owner returns the principal for this invocation (e.g. agent name,
	// session id). Agents typically call with their own owner.
	Owner() SchedulerOwner
	ScheduleJob(ctx context.Context, owner SchedulerOwner, inputJSON string) (string, error)
	WaitUntil(ctx context.Context, owner SchedulerOwner, inputJSON string) (string, error)
	QueryJob(ctx context.Context, owner SchedulerOwner, inputJSON string) (string, error)
	ListJobs(ctx context.Context, owner SchedulerOwner, inputJSON string) (string, error)
	CancelJob(ctx context.Context, owner SchedulerOwner, inputJSON string) (string, error)
}

// SchedulerPauser is an OPTIONAL capability of the wired SchedulerAdapter:
// pausing a queued job and resuming it. Separate interface because
// SchedulerAdapter is exported API.
type SchedulerPauser interface {
	PauseJob(ctx context.Context, owner SchedulerOwner, inputJSON string) (string, error)
	ResumeJob(ctx context.Context, owner SchedulerOwner, inputJSON string) (string, error)
}

// SchedulerEditor is an OPTIONAL capability of the wired SchedulerAdapter:
// changing a queued job in place and firing one ahead of its schedule.
// Separate interface for the same reason as SchedulerPauser.
type SchedulerEditor interface {
	EditJob(ctx context.Context, owner SchedulerOwner, inputJSON string) (string, error)
	RunJobNow(ctx context.Context, owner SchedulerOwner, inputJSON string) (string, error)
}

// SchedulerCleaner is an OPTIONAL capability of the wired SchedulerAdapter:
// dropping finished jobs from the history. Separate interface for the same
// reason as SchedulerPauser.
type SchedulerCleaner interface {
	ClearJobs(ctx context.Context, owner SchedulerOwner, inputJSON string) (string, error)
}

// SchedulerDaemonController is an OPTIONAL capability of the wired
// SchedulerAdapter: reading, starting and stopping the detached daemon
// that keeps the jobs running after the session closes. Separate interface
// for the same reason as SchedulerPauser.
type SchedulerDaemonController interface {
	// DaemonControl runs action ("status", "start", "stop", "restart")
	// and returns a JSON report of the daemon afterwards.
	DaemonControl(ctx context.Context, action string) (string, error)
}

// SchedulerOwner is the package-local mirror of scheduler.Owner (the
// plugins package cannot import cli/scheduler without an import cycle).
type SchedulerOwner struct {
	Kind string
	ID   string
	Tag  string
}

// schedulerAdapterHolder wraps the adapter so the atom always stores one
// concrete type: atomic.Value panics when two stores carry different
// concrete types, which is what swapping the live adapter for another
// implementation (or a test fake) did.
type schedulerAdapterHolder struct{ a SchedulerAdapter }

var schedulerAdapterAtom atomic.Value // stores schedulerAdapterHolder

// SetSchedulerAdapter wires the live adapter. Called from the top-level
// cli package after initScheduler; pass nil to detach.
func SetSchedulerAdapter(a SchedulerAdapter) {
	schedulerAdapterAtom.Store(schedulerAdapterHolder{a: a})
}

// currentSchedulerAdapter returns the wired adapter or nil.
func currentSchedulerAdapter() SchedulerAdapter {
	v := schedulerAdapterAtom.Load()
	if v == nil {
		return nil
	}
	h, _ := v.(schedulerAdapterHolder)
	return h.a
}

// SchedulerTrailReader is the optional part of the adapter that reads
// the step-by-step trail of a job's runs.
type SchedulerTrailReader interface {
	JobTrail(ctx context.Context, owner SchedulerOwner, inputJSON string) (string, error)
}

// BuiltinSchedulerPlugin is the @scheduler tool.
type BuiltinSchedulerPlugin struct{}

// NewBuiltinSchedulerPlugin returns a ready-to-register plugin.
func NewBuiltinSchedulerPlugin() *BuiltinSchedulerPlugin { return &BuiltinSchedulerPlugin{} }

// Name returns "@scheduler".
func (*BuiltinSchedulerPlugin) Name() string { return "@scheduler" }

// Description surfaces the tool in /plugin list and the help.
func (*BuiltinSchedulerPlugin) Description() string {
	return "Durable job scheduler — schedule, wait on conditions, query or cancel jobs programmatically from the ReAct loop."
}

// Usage explains how the ReAct loop invokes the tool. Shows the
// canonical JSON envelope first because it is the most copy-pasteable
// form, then summarizes the per-subcommand fields with concrete value
// examples so the LLM can pattern-match without guessing.
//
// Action DSL (do=) — all forms below fire from a scheduled job:
//
//	"/coder <task>"    full agent loop in coder profile (preferred for tasks)
//	"/run <task>"      task delegated to the agent ReAct loop
//	"/agent <task>"    same as /run; explicit agent invocation
//	"shell: <cmd>"     raw shell command (policy-classified, captured)
//	"agent: <task>"    boots the agent loop with the given task (DSL form)
//	"@<tool> <args>"   invokes a registered tool (e.g. "@coder exec ls")
//	"POST <url> | b"   webhook (also GET/PUT, with optional body)
//	"llm: <prompt>"    single-shot LLM call, no tools
//	"hook:<event>"     fires a chatcli hook event by name
//	"noop"             do nothing (used for pure wait/dependency jobs)
func (*BuiltinSchedulerPlugin) Usage() string {
	return `<tool_call name="@scheduler" args='{"cmd":"schedule","args":{"name":"docker-up","when":"+5m","do":"/run open -a Docker"}}' />

Subcommands (use cmd + args; do/when are required for schedule):
  schedule  {name, when:"+5m"|"in 10s"|"at 14:00"|"@every 1m"|"0 9 * * *",
             do:"/coder <task>"|"/run <task>"|"/agent <task>"|"shell: <cmd>"|"agent: <task>"|"@<tool> <args>"|"POST <url>"|"noop",
             wait?:{condition:"docker:NAME:running"|"http://...==200"|"file:/path"},
             until?:"<condition DSL>", timeout?, poll?, max_polls?,
             max_retries?, depends_on?, triggers?, ttl?, tags?, i_know?,
             skills?:["skill-name",...] (persona skills re-resolved and
             injected into the headless run at fire time; defaults to the
             creating run's active skills when omitted),
             tools?:["@websearch","mcp:github","mcp_search_docs","mcp"]
             (session tools the agent run may call: a builtin tool, one
             MCP tool, every tool of one MCP server, or every MCP tool —
             without this a scheduled run has only files, search, shell
             and git),
             deliver?:"telegram"|"slack:C123"|[...] (send the result to
             a chat; a bare platform means its home channel — or to a
             file "file:~/out.jsonl", an HTTP API "https://host/path", a
             SQLite table "sqlite:~/bots.db#results", Redis
             "redis://host:6379/0#list:key", DynamoDB
             "dynamodb://table?region=us-east-1", MongoDB or DocumentDB
             "mongodb://host/db#collection", or an installed plugin
             "plugin:name:argument"),
             deliver_headers?:["Name: value"] (headers for the HTTP
             targets; a secret is written ${CHATCLI_DELIVER_NAME}),
             deliver_on?:"always"|"success"|"failure"|"change" ("change"
             sends only when the result differs from the previous one —
             use it for monitors),
             keep_going?:true (recurring jobs: a failed run does not end
             the job; after 5 failed runs in a row it is paused),
             model?:"claude-sonnet-5-5"|"PROVIDER:model" (the model an
             agent run or an llm: prompt runs on; omit for the model the
             session or the daemon is on when the job fires),
             fallback?:["PROVIDER:model", ...] (models tried, in order,
             when the one before is refused by its provider; up to 3)}
            An agent run that makes a call the security policy asks about
            FAILS unless the job has i_know:true: a scheduled run has
            nobody to ask. A denied call stays denied.
             wait_timeout?, on_timeout?:"fail"|"fire_anyway", notify?:true
             (the user's terminal announces the end of the job / of each cycle)
  wait      {until:"<condition>", then?:"<action DSL>", every?, timeout?,
             max_polls?, on_timeout?, name?, notify?, i_know?,
             async?:true  (return the job id at once; the wait keeps running),
             max_block?:"60s" (sync only: stop holding the turn after this
             long; the job keeps running and you query it later)}
            Without async the call HOLDS YOUR TURN until the condition is met
            or the wait times out. For anything that may take minutes, pass
            async:true (or a short max_block) and check back with query.
  query     {id}              id accepts the job id, its name, or an id prefix
  trail     {id, runs?}       what the job's last runs did, step by step with
            times: model, refusals, each tool call (outcome, duration),
            answer, deliveries, how the run ended and why
  list      {filter?:{owner, statuses, tag, name_substr, include_terminal}}
            a waiting job reports wait_polls, wait_deadline and wait_detail
  cancel    {id, reason?}
  pause     {id, reason?}     hold a pending/blocked/waiting job (a running one must be cancelled)
  resume    {id}              put a paused job back in the queue
  edit      {id, when?, do?, description?, tools?, skills?, deliver?,
             deliver_on?, timeout?, max_retries?, i_know?, notify?,
             model?, fallback?}
                              change a queued job in place — only the
                              fields sent change; it keeps id, name and
                              history (prefer this to cancel + schedule)
  run       {id}              fire a pending job now, ahead of its schedule
  clear     {filter?:{statuses, name_substr}, older_than?:"24h"}
            drop FINISHED jobs from history (live jobs are never touched)
  daemon    {action:"status"|"start"|"stop"|"restart"}
            the detached process that runs the jobs. Without it jobs only
            fire while a chatcli session is open; "start" moves every job
            to the daemon, which keeps firing them (agent tasks, prompts,
            shell, webhooks) after the terminal closes. Start it when the
            user wants something to keep running in the background.

Durations accept "30s", "5m", "2h", "1d", "10 min", "2 hours". A duration
that cannot be read is an error, not a silent default.

Aliases accepted for natural phrasing: delay→when, command/cmd/exec/run→do,
  in/after→when, i-know/iKnow/iknow/know→i_know. Bare durations like "5m"
  auto-prefix to "+5m".

For shell commands that would normally need approval, set i_know:true so
the job pre-authorizes itself at fire time (denylist rules still reject):
  {"cmd":"schedule","args":{"when":"+1m","do":"shell: open -a Docker","i_know":true}}`
}

// Version is semver; bumped when the surface changes.
func (*BuiltinSchedulerPlugin) Version() string { return "1.13.0" }

// Path is empty for builtin plugins.
func (*BuiltinSchedulerPlugin) Path() string { return "" }

// Schema exposes a structured description that the agent prompt builder
// in cli/agent_mode.go (getToolContextString) renders into per-subcommand
// flag lists with examples. Keep examples concrete and copy-pasteable —
// the LLM uses these to learn field names without reinvention.
func (*BuiltinSchedulerPlugin) Schema() string {
	schema := map[string]interface{}{
		"argsFormat": "JSON envelope {cmd, args} preferred; argv form (subcommand --flag value) also accepted",
		"subcommands": []map[string]interface{}{
			{
				"name": "schedule",
				"description": "Enqueue a durable job. when= sets the trigger (relative/absolute/cron); do= sets the action. " +
					"Use wait= or until= when the action must block on a precondition.",
				"flags": []map[string]interface{}{
					{"name": "name", "type": "string", "description": "Human-readable job name (auto-generated if omitted)"},
					{"name": "when", "type": "string", "required": true,
						"description": "Trigger DSL: \"+5m\", \"in 10s\", \"after 1h\", \"5m\" (bare duration), \"at 14:00\", \"at 2026-04-25T10:00\", \"@every 30s\", \"0 9 * * *\" (cron)"},
					{"name": "do", "type": "string", "required": true,
						"description": "Action DSL: \"/coder <task>\" (full agent loop in coder profile — preferred for tasks), \"/run <task>\" (agent loop), \"/agent <task>\" (same as /run), \"shell: <cmd>\" (raw shell, policy-classified), \"agent: <task>\" (DSL alias), \"@<tool> <args>\" (e.g. \"@coder exec ls\"), \"POST <url> | <body>\" (webhook), \"llm: <prompt>\", \"hook:<event>\", \"/<other slash>\" (e.g. \"/jobs list\"), or \"noop\""},
					{"name": "until", "type": "string",
						"description": "Optional precondition before the action fires (e.g. \"docker:my-container:running\", \"http://host/health==200\", \"file:/tmp/done\", \"tcp://host:5432\")"},
					{"name": "wait", "type": "object", "description": "Explicit wait spec (condition, timeout, on_timeout). Prefer until= for the common case."},
					{"name": "timeout", "type": "string", "description": "Action timeout (30s, 5m, 1h, \"10 min\")"},
					{"name": "poll", "type": "string", "description": "Wait poll interval when until/wait is set"},
					{"name": "wait_timeout", "type": "string", "description": "How long until/wait may stay unmet before the job times out (default 30m)"},
					{"name": "on_timeout", "type": "string", "description": "What a timed-out wait does: \"fail\" (default) or \"fire_anyway\" (run the action regardless)"},
					{"name": "notify", "type": "boolean", "description": "Announce the end of the job (each cycle, for a recurring one) in the user's terminal"},
					{"name": "max_polls", "type": "integer", "description": "Cap wait iterations"},
					{"name": "max_retries", "type": "integer", "description": "Retry the action this many times on failure"},
					{"name": "depends_on", "type": "array", "description": "Job IDs that must finish before this one runs"},
					{"name": "triggers", "type": "array", "description": "Job IDs that should run when this one finishes"},
					{"name": "ttl", "type": "string", "description": "Auto-cancel after this duration"},
					{"name": "tools", "type": "array", "description": "Session tools the agent run may call, by name: a builtin (\"@websearch\", \"@send\"), one MCP tool (\"mcp_search_docs\"), every tool of one MCP server (\"mcp:github\") or every MCP tool (\"mcp\"). Only for jobs whose do= starts an agent (/run, /coder, agent:). Without it the run has only files, search, shell and git."},
					{"name": "deliver", "type": "array", "description": "Where the result goes, one or several: a chat (\"telegram\", \"slack:C123\"), a file (\"file:~/out.jsonl\"; .jsonl, .csv, .json or text by extension), an HTTP API that receives the record as JSON (\"https://api.example.com/hook\"), a SQLite table (\"sqlite:~/bots.db#results\") or Redis (\"redis://host:6379/0#list:key\", also #stream:, #channel:, #key:), DynamoDB (\"dynamodb://table?region=us-east-1\"), MongoDB or DocumentDB (\"mongodb://host/db#collection\") or an installed plugin (\"plugin:name:argument\"). A secret is written as ${CHATCLI_DELIVER_NAME}, never in clear"},
					{"name": "deliver_headers", "type": "array", "description": "Headers sent to the HTTP targets, \"Name: value\" (e.g. \"Authorization: Bearer ${CHATCLI_DELIVER_TOKEN}\"); \"none\" removes them"},
					{"name": "deliver_on", "type": "string", "description": "When to deliver: \"always\" (default), \"success\", \"failure\", or \"change\" (only when the result differs from the previous one)"},
					{"name": "recall", "type": "integer", "description": "Show each agent run of a recurring job its last N results (0-10), so it can tell what is new. For a recurring agent task a person manages by name, prefer the @bot tool."},
					{"name": "ends", "type": "string", "description": "When a recurring job stops firing: a duration from now (\"7d\"), a date (\"2026-12-31\"), a date and time (\"2026-12-31 18:00\"), a time (\"18:00\") or a cron expression (the next match). Not the same as until, the condition a job waits on"},
					{"name": "max_runs", "type": "integer", "description": "How many runs a recurring job makes in all (0 = no limit). At its end the job is held (paused, ended_by set), not removed; an edit that moves the end puts it back to work"},
					{"name": "model", "type": "string", "description": "Model an agent run or a prompt of the job runs on: a model name or \"PROVIDER:model\". Omit for the model the session (or the daemon) is on when the job fires"},
					{"name": "fallback", "type": "array", "description": "Models tried, in order, when the one before is refused by its provider (max 3)"},
					{"name": "keep_going", "type": "boolean", "description": "Recurring jobs only: a failed run does not end the job, it fires again at its next time. After 5 failed runs in a row the job is paused. Without it, the first failed run ends a recurring job."},
					{"name": "tags", "type": "object", "description": "Free-form key/value tags for filtering"},
					{"name": "i_know", "type": "boolean", "description": "Pre-authorize shell commands that would otherwise hit ShellPolicyAsk (no human at fire-time to approve). Denylist rules still reject. Mirrors --i-know on the /schedule slash command. Aliases: i-know, iKnow, iknow, know — all map to this field."},
				},
				"examples": []string{
					`{"cmd":"schedule","args":{"name":"docker-up","when":"+5m","do":"shell: open -a Docker","i_know":true}}`,
					`{"cmd":"schedule","args":{"name":"validate","when":"+6m","do":"shell: docker info","until":"docker:Docker:running","i_know":true}}`,
					`{"cmd":"schedule","args":{"name":"nightly","when":"0 2 * * *","do":"shell: ./backup.sh","i_know":true}}`,
					`{"cmd":"schedule","args":{"name":"refactor","when":"+30s","do":"/coder refactor cli/agent_mode.go to extract dispatch loop"}}`,
					`{"cmd":"schedule","args":{"name":"pr-digest","when":"0 18 * * 1-5","do":"/run summarize the pull requests opened today","tools":["mcp:github"],"deliver":"telegram"}}`,
					`{"cmd":"schedule","args":{"name":"price-watch","when":"@every 30m","do":"/run report the current price of the item","tools":["@websearch"],"deliver":"slack:C123","deliver_on":"change"}}`,
					`schedule --name docker-up --when +5m --do "shell: open -a Docker" --i_know`,
				},
			},
			{
				"name": "wait",
				"description": "Wait until a condition holds, optionally running an action when it does. Without async the call HOLDS THE TURN until the condition is met or the wait times out; " +
					"for anything that may take minutes pass async=true (returns the job id at once) or a short max_block, then check back with query.",
				"flags": []map[string]interface{}{
					{"name": "until", "type": "string", "required": true, "description": "Condition DSL (same shapes as schedule.until); \"not <cond>\", \"and(a, b)\" and \"or(a, b)\" compose"},
					{"name": "then", "type": "string", "description": "Action DSL to run once the condition holds (same shapes as schedule.do). Omit for a bare wait."},
					{"name": "every", "type": "string", "description": "Poll interval (default 5s)"},
					{"name": "timeout", "type": "string", "description": "Maximum total wait time (default 30m)"},
					{"name": "max_polls", "type": "integer", "description": "Iteration cap"},
					{"name": "on_timeout", "type": "string", "description": "\"fail\" (default) or \"fire_anyway\" (run then= even though the condition never held)"},
					{"name": "async", "type": "boolean", "description": "Return immediately with the job id instead of holding the turn"},
					{"name": "max_block", "type": "string", "description": "Sync only: hold the turn at most this long (e.g. \"60s\"); afterwards the job keeps running and the reply says how to query it"},
					{"name": "notify", "type": "boolean", "description": "Announce the end of the wait in the user's terminal (useful with async)"},
					{"name": "i_know", "type": "boolean", "description": "Pre-authorize a shell condition/action that would otherwise need approval"},
					{"name": "name", "type": "string", "description": "Optional name for the wait job; query/cancel accept it in place of the id"},
				},
				"examples": []string{
					`{"cmd":"wait","args":{"until":"docker:Docker:running","timeout":"2m","every":"5s"}}`,
					`{"cmd":"wait","args":{"name":"api-up","until":"http://localhost:8080/health==200","async":true,"notify":true}}`,
					`{"cmd":"wait","args":{"until":"tcp://localhost:5432","then":"shell: make migrate","max_block":"90s","i_know":true}}`,
				},
			},
			{
				"name":        "query",
				"description": "Inspect a single job by id.",
				"flags": []map[string]interface{}{
					{"name": "id", "type": "string", "required": true, "description": "Job id returned by schedule/wait, the job's name, or the start of its id"},
				},
				"examples": []string{`{"cmd":"query","args":{"id":"job-abc123"}}`},
			},
			{
				"name":        "trail",
				"description": "What a job's last runs did, step by step, each step with its time: the model it went to, a model that was refused, every tool call with its outcome and duration, the answer, each delivery, how the run ended and why. Use it to explain a failed or a slow run.",
				"flags": []map[string]interface{}{
					{"name": "id", "type": "string", "required": true, "description": "Job id, the job's name, or the start of its id"},
					{"name": "runs", "type": "integer", "description": "How many of the newest runs (default 3)"},
				},
				"examples": []string{`{"cmd":"trail","args":{"id":"job-abc123","runs":1}}`},
			},
			{
				"name":        "list",
				"description": "List jobs the current owner can see, optionally filtered.",
				"flags": []map[string]interface{}{
					{"name": "filter", "type": "object", "description": "{owner, statuses:[\"queued\",\"running\"], tag, name_substr, include_terminal}"},
				},
				"examples": []string{
					`{"cmd":"list","args":{}}`,
					`{"cmd":"list","args":{"filter":{"statuses":["queued","running"]}}}`,
				},
			},
			{
				"name":        "cancel",
				"description": "Cancel a queued or running job.",
				"flags": []map[string]interface{}{
					{"name": "id", "type": "string", "required": true, "description": "Job id to cancel"},
					{"name": "reason", "type": "string", "description": "Free-form reason (audited)"},
				},
				"examples": []string{`{"cmd":"cancel","args":{"id":"job-abc123","reason":"superseded"}}`},
			},
			{
				"name":        "pause",
				"description": "Hold a pending, blocked or waiting job out of the queue until resumed (a running job must be cancelled instead).",
				"flags": []map[string]interface{}{
					{"name": "id", "type": "string", "required": true, "description": "Job id to pause"},
					{"name": "reason", "type": "string", "description": "Free-form reason (audited)"},
				},
				"examples": []string{`{"cmd":"pause","args":{"id":"job-abc123","reason":"waiting for the fix"}}`},
			},
			{
				"name":        "resume",
				"description": "Put a paused job back in the queue.",
				"flags": []map[string]interface{}{
					{"name": "id", "type": "string", "required": true, "description": "Job id to resume"},
				},
				"examples": []string{`{"cmd":"resume","args":{"id":"job-abc123"}}`},
			},
			{
				"name":        "edit",
				"description": "Change a queued job in place: it keeps its id, name and history. Only the fields you send change. Works on a pending, paused or blocked job; a job in the middle of a run is edited when that run ends. Prefer this to cancel + schedule.",
				"flags": []map[string]interface{}{
					{"name": "id", "type": "string", "required": true, "description": "Job id, name, or the start of the id"},
					{"name": "when", "type": "string", "description": "New schedule, as in schedule (\"+10m\", \"0 9 * * 1-5\", \"every 30m\")"},
					{"name": "do", "type": "string", "description": "New action, as in schedule. The job's tools and skills are kept when the new action can use them."},
					{"name": "description", "type": "string", "description": "New description"},
					{"name": "tools", "type": "array", "description": "Replace the tools the agent run may call; [] or \"none\" removes them"},
					{"name": "skills", "type": "array", "description": "Replace the persona skills of an agent: job; [] removes them"},
					{"name": "deliver", "type": "array", "description": "Replace the delivery targets (chats, file:, https://, sqlite:, redis://); [] or \"none\" stops delivering"},
					{"name": "deliver_headers", "type": "array", "description": "Headers sent to the HTTP targets, \"Name: value\" (e.g. \"Authorization: Bearer ${CHATCLI_DELIVER_TOKEN}\"); \"none\" removes them"},
					{"name": "deliver_on", "type": "string", "description": "always | success | failure | change"},
					{"name": "timeout", "type": "string", "description": "New action timeout (e.g. \"10m\")"},
					{"name": "max_retries", "type": "integer", "description": "New retry count (0 = no retries)"},
					{"name": "i_know", "type": "boolean", "description": "Pre-authorize shell commands the policy would ask about"},
					{"name": "notify", "type": "boolean", "description": "Announce the end of each run in the user's terminal"},
					{"name": "keep_going", "type": "boolean", "description": "Whether a recurring job survives a failed run"},
					{"name": "recall", "type": "integer", "description": "How many previous results an agent run is shown (0-10)"},
					{"name": "ends", "type": "string", "description": "Move the end of a recurring job (same forms as in schedule); \"none\" removes it"},
					{"name": "max_runs", "type": "integer", "description": "Change how many runs a recurring job makes in all; 0 removes the limit. Must be above the runs already made"},
					{"name": "model", "type": "string", "description": "Model an agent run or a prompt of the job runs on: a model name or \"PROVIDER:model\". Omit for the model the session (or the daemon) is on when the job fires"},
					{"name": "fallback", "type": "array", "description": "Models tried, in order, when the one before is refused by its provider (max 3)"},
				},
				"examples": []string{
					`{"cmd":"edit","args":{"id":"pr-digest","when":"0 9 * * 1-5"}}`,
					`{"cmd":"edit","args":{"id":"price-watch","deliver":["telegram","slack:C123"],"deliver_on":"change"}}`,
					`{"cmd":"edit","args":{"id":"pr-digest","do":"/run summarize the pull requests merged today","tools":["mcp:github"]}}`,
				},
			},
			{
				"name":        "run",
				"description": "Fire a pending job now instead of at its next scheduled time. A recurring job goes back to its schedule afterwards. Use it to try a job right after creating or editing it.",
				"flags": []map[string]interface{}{
					{"name": "id", "type": "string", "required": true, "description": "Job id, name, or the start of the id"},
				},
				"examples": []string{`{"cmd":"run","args":{"id":"pr-digest"}}`},
			},
			{
				"name":        "clear",
				"description": "Drop FINISHED jobs (completed, failed, cancelled, timed_out, skipped) from the history. Live jobs are never touched — cancel those instead.",
				"flags": []map[string]interface{}{
					{"name": "filter", "type": "object", "description": "{statuses:[\"failed\",\"timed_out\"], name_substr}; empty clears every finished job you may clear"},
					{"name": "older_than", "type": "string", "description": "Only jobs finished at least this long ago (e.g. \"24h\")"},
				},
				"examples": []string{
					`{"cmd":"clear","args":{"older_than":"24h"}}`,
					`{"cmd":"clear","args":{"filter":{"statuses":["failed","timed_out"]}}}`,
				},
			},
			{
				"name": "daemon",
				"description": "Read, start or stop the detached daemon that runs the jobs. Without a daemon, jobs only fire while a chatcli session is open; " +
					"start moves every job to the daemon, which keeps firing them after the terminal closes.",
				"flags": []map[string]interface{}{
					{"name": "action", "type": "string", "description": "\"status\" (default), \"start\", \"stop\" or \"restart\""},
				},
				"examples": []string{
					`{"cmd":"daemon","args":{"action":"status"}}`,
					`{"cmd":"daemon","args":{"action":"start"}}`,
				},
			},
		},
	}
	data, _ := json.Marshal(schema)
	return string(data)
}

// Execute parses the args and dispatches to the adapter.
func (p *BuiltinSchedulerPlugin) Execute(ctx context.Context, args []string) (string, error) {
	return p.ExecuteWithStream(ctx, args, nil)
}

// ExecuteWithStream mirrors Execute — this plugin does not produce
// incremental output, so stream is ignored.
//
// The agent's tool dispatcher (cli/agent_tool_sanitizer.go,
// buildArgvFromJSONMap) flattens {"cmd":"schedule","args":{...}} into
// argv form ["schedule","--name","x","--when","+5m",...] before this
// plugin is invoked. Historically the plugin only json.Unmarshaled the
// joined argv string, so the agent's call always failed with
// "parse envelope: invalid character 's'". parseSchedulerInvocation
// now accepts JSON envelopes, flat JSON without args wrapper, and the
// flattened argv form, then applies field aliases (delay→when,
// command→do, …) so common LLM phrasings work first try.
func (p *BuiltinSchedulerPlugin) ExecuteWithStream(ctx context.Context, args []string, _ func(string)) (string, error) {
	adapter := currentSchedulerAdapter()
	if adapter == nil {
		return "", errors.New("@scheduler: scheduler not initialized in this session")
	}
	if len(args) == 0 {
		return "", errors.New(`@scheduler: empty args. Example: <tool_call name="@scheduler" args='{"cmd":"schedule","args":{"name":"docker-up","when":"+5m","do":"/run open -a Docker"}}' />`)
	}

	cmd, inner, err := parseSchedulerInvocation(args)
	if err != nil {
		return "", fmt.Errorf("@scheduler: %w", err)
	}

	inner = normalizeSchedulerArgs(cmd, inner)

	switch cmd {
	case "clear":
		cl, ok := adapter.(SchedulerCleaner)
		if !ok {
			return "", errors.New("@scheduler clear: not available in this session")
		}
		return cl.ClearJobs(ctx, adapter.Owner(), inner)
	case "daemon":
		dc, ok := adapter.(SchedulerDaemonController)
		if !ok {
			return "", errors.New("@scheduler daemon: not available in this session")
		}
		return dc.DaemonControl(ctx, schedulerDaemonAction(inner))
	case "schedule":
		return adapter.ScheduleJob(ctx, adapter.Owner(), inner)
	case "wait":
		return adapter.WaitUntil(ctx, adapter.Owner(), inner)
	case "query":
		return adapter.QueryJob(ctx, adapter.Owner(), inner)
	case "trail":
		tr, ok := adapter.(SchedulerTrailReader)
		if !ok {
			return "", errors.New("@scheduler trail: not available in this session")
		}
		return tr.JobTrail(ctx, adapter.Owner(), inner)
	case "list":
		return adapter.ListJobs(ctx, adapter.Owner(), inner)
	case "cancel":
		return adapter.CancelJob(ctx, adapter.Owner(), inner)
	case "pause", "resume":
		pz, ok := adapter.(SchedulerPauser)
		if !ok {
			return "", fmt.Errorf("@scheduler %s: not available in this session", cmd)
		}
		if cmd == "pause" {
			return pz.PauseJob(ctx, adapter.Owner(), inner)
		}
		return pz.ResumeJob(ctx, adapter.Owner(), inner)
	case "edit", "run":
		ed, ok := adapter.(SchedulerEditor)
		if !ok {
			return "", fmt.Errorf("@scheduler %s: not available in this session", cmd)
		}
		if cmd == "edit" {
			return ed.EditJob(ctx, adapter.Owner(), inner)
		}
		return ed.RunJobNow(ctx, adapter.Owner(), inner)
	default:
		return "", fmt.Errorf(
			"@scheduler: unknown cmd %q (valid: schedule|wait|query|list|cancel|pause|resume|edit|run|clear|daemon). "+
				`Example: {"cmd":"schedule","args":{"name":"x","when":"+5m","do":"/run echo hi"}}`,
			cmd,
		)
	}
}

// parseSchedulerInvocation accepts three input shapes and returns the
// canonical (cmd, innerJSON):
//
//  1. JSON envelope:  {"cmd":"schedule","args":{"when":"+5m","do":"..."}}
//  2. Flat JSON:      {"cmd":"schedule","when":"+5m","do":"..."}
//  3. Argv form:      ["schedule","--when","+5m","--do","..."]
//
// The argv form is what the agent's tool sanitizer produces when it
// converts a JSON envelope (with args.command) into CLI flags — the
// plugin must accept it because the conversion is unconditional.
func parseSchedulerInvocation(args []string) (string, string, error) {
	payload := strings.TrimSpace(strings.Join(args, " "))
	if payload == "" {
		return "", "", fmt.Errorf("missing cmd: expected the JSON envelope {cmd, args} or a subcommand")
	}

	if strings.HasPrefix(payload, "{") {
		var raw map[string]json.RawMessage
		if err := json.Unmarshal([]byte(payload), &raw); err != nil {
			return "", "", fmt.Errorf(
				`parse envelope: %w. Expected {"cmd":"schedule","args":{"when":"+5m","do":"/run cmd"}}`, err,
			)
		}
		var cmdStr string
		if rc, ok := raw["cmd"]; ok {
			_ = json.Unmarshal(rc, &cmdStr)
		}
		canon := canonicalSchedulerCmd(cmdStr)
		if canon == "" {
			return "", "", fmt.Errorf(
				"missing or unknown cmd %q (valid: schedule|wait|query|list|cancel|pause|resume|edit|run|clear|daemon)", cmdStr,
			)
		}
		var inner string
		if rargs, ok := raw["args"]; ok && len(rargs) > 0 {
			inner = string(rargs)
		} else {
			delete(raw, "cmd")
			b, _ := json.Marshal(raw)
			inner = string(b)
		}
		return canon, applySchedulerAliases(inner), nil
	}

	canon := canonicalSchedulerCmd(args[0])
	if canon == "" {
		return "", "", fmt.Errorf(
			`expected JSON envelope or subcommand argv; got %q. Example: {"cmd":"schedule","args":{"when":"+5m","do":"/run cmd"}}`,
			args[0],
		)
	}
	inner, err := schedulerFlagsToJSON(args[1:])
	if err != nil {
		return "", "", err
	}
	return canon, applySchedulerAliases(inner), nil
}

// canonicalSchedulerCmd folds aliases into the five canonical names.
// Returns "" for unknown values.
func canonicalSchedulerCmd(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "schedule":
		return "schedule"
	case "wait", "wait_until":
		return "wait"
	case "query", "get":
		return "query"
	case "trail", "steps", "timeline", "trace":
		return "trail"
	case "list":
		return "list"
	case "cancel":
		return "cancel"
	case "pause", "hold", "suspend":
		return "pause"
	case "resume", "unpause", "unhold", "continue":
		return "resume"
	case "edit", "update", "modify", "change", "edit_job", "update_job":
		return "edit"
	case "run", "run_now", "fire", "trigger", "run_job":
		return "run"
	case "clear", "clean", "prune", "clear_jobs":
		return "clear"
	case "daemon", "background":
		return "daemon"
	}
	return ""
}

// schedulerDaemonAction reads the action of a daemon call, "status" when
// none is given. It accepts the object form and a bare word, which is what
// the argv spelling ("daemon start") leaves in inner.
func schedulerDaemonAction(inner string) string {
	var in struct {
		Action string `json:"action"`
		Op     string `json:"op"`
		ID     string `json:"id"`
	}
	_ = json.Unmarshal([]byte(inner), &in)
	for _, v := range []string{in.Action, in.Op, in.ID, strings.Trim(inner, "\"{} ")} {
		switch v = strings.ToLower(strings.TrimSpace(v)); v {
		case "status", "start", "stop", "restart":
			return v
		}
	}
	return "status"
}

// schedulerFlagsToJSON converts ["--key","value","--bool",...] into a
// JSON object. Values that look like JSON scalars/objects/arrays are
// parsed so the underlying ToolInput receives the right Go type
// (e.g. depends_on=["a","b"] survives the round-trip).
func schedulerFlagsToJSON(argv []string) (string, error) {
	obj := map[string]interface{}{}
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		if !strings.HasPrefix(a, "-") {
			return "", fmt.Errorf(
				"unexpected positional argument %q (use --key value pairs or pass JSON envelope)", a,
			)
		}
		key := strings.TrimLeft(a, "-")
		if i+1 >= len(argv) || strings.HasPrefix(argv[i+1], "--") {
			obj[key] = true
			continue
		}
		val := argv[i+1]
		i++
		if v, ok := tryParseJSONScalar(val); ok {
			obj[key] = v
		} else {
			obj[key] = val
		}
	}
	b, err := json.Marshal(obj)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// tryParseJSONScalar returns the JSON-typed value if s is a valid JSON
// scalar / object / array. Bare strings without quotes ("docker-up")
// stay as Go strings — only literal JSON tokens (numbers, true/false/null,
// {…}, […], "quoted") are upgraded. This keeps int fields like
// max_polls=5 typed correctly while not double-parsing free text.
func tryParseJSONScalar(s string) (interface{}, bool) {
	t := strings.TrimSpace(s)
	if t == "" {
		return nil, false
	}
	c := t[0]
	jsonish := c == '{' || c == '[' || c == '"' ||
		c == '-' || (c >= '0' && c <= '9') ||
		t == "true" || t == "false" || t == "null"
	if !jsonish {
		return nil, false
	}
	var v interface{}
	if err := json.Unmarshal([]byte(t), &v); err == nil {
		return v, true
	}
	return nil, false
}

// normalizeSchedulerArgs maps the per-subcommand vocabulary the schema
// teaches onto the engine's field names. The schema has always offered
// wait {every, timeout}, but the engine reads poll and wait_timeout — and
// reads "timeout" as the ACTION timeout — so a model's poll interval and
// wait budget were dropped and every wait ran on the 30-minute default.
// Explicit engine names always win.
func normalizeSchedulerArgs(cmd, inner string) string {
	t := strings.TrimSpace(inner)
	if !strings.HasPrefix(t, "{") {
		return inner
	}
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(t), &m); err != nil {
		return inner
	}
	move := func(from, to string) {
		v, ok := m[from]
		if !ok {
			return
		}
		delete(m, from)
		if _, exists := m[to]; !exists {
			m[to] = v
		}
	}
	switch cmd {
	case "wait":
		move("action_timeout", "\x00action_timeout")
		move("timeout", "wait_timeout")
		move("\x00action_timeout", "timeout")
		move("every", "poll")
		move("then", "do")
	case "edit":
		// every= is the new recurring schedule; then= the new action.
		if v, ok := m["every"].(string); ok {
			if _, hasWhen := m["when"]; !hasWhen {
				m["when"] = "every " + v
			}
			delete(m, "every")
		}
		move("then", "do")
		move("name", "id")
	case "schedule":
		// every= is a recurring schedule when nothing else says when to
		// fire; next to an explicit when= it is the poll interval.
		if v, ok := m["every"].(string); ok {
			if _, hasWhen := m["when"]; !hasWhen && m["schedule"] == nil {
				m["when"] = "every " + v
				delete(m, "every")
			}
		}
		move("every", "poll")
		move("then", "do")
	case "clear":
		for _, k := range []string{"statuses", "name_substr"} {
			if v, ok := m[k]; ok {
				f, _ := m["filter"].(map[string]interface{})
				if f == nil {
					f = map[string]interface{}{}
				}
				if _, exists := f[k]; !exists {
					f[k] = v
				}
				m["filter"] = f
				delete(m, k)
			}
		}
	}
	// "max-block" / "on-timeout" / "older-than" arrive hyphenated from the
	// argv form.
	for _, k := range []string{"max_block", "on_timeout", "older_than", "wait_timeout", "max_polls", "max_retries", "depends_on", "deliver_on", "keep_going"} {
		move(strings.ReplaceAll(k, "_", "-"), k)
	}
	b, err := json.Marshal(m)
	if err != nil {
		return inner
	}
	return string(b)
}

// applySchedulerAliases rewrites natural-language field names that LLMs
// commonly produce into the canonical schema names. Operates on the
// inner JSON only and only when the canonical name is absent — explicit
// values always win.
//
// Why: the @scheduler tool's first failure mode is the LLM reaching for
// "delay"/"command" instead of "when"/"do". Aliasing here makes the
// natural phrasing work without weakening the canonical schema.
func applySchedulerAliases(inner string) string {
	t := strings.TrimSpace(inner)
	if t == "" || !strings.HasPrefix(t, "{") {
		return inner
	}
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(t), &m); err != nil {
		return inner
	}
	aliases := map[string]string{
		"delay":     "when",
		"command":   "do",
		"cmd":       "do",
		"exec":      "do",
		"run":       "do",
		"interval":  "every",
		"condition": "until",
		"wait_for":  "until",
		"job_id":    "id",
		"jobid":     "id",
		// Where the result goes and what the run may call, as a model
		// phrases them.
		"send_to":   "deliver",
		"notify_to": "deliver",
		"tool":      "tools",
		// IKnow pre-authorization. The Go field is ToolInput.IKnow with
		// json tag "i_know" — but the LLM (and the slash-CLI form) reach
		// for hyphenated/camelCase variants. Alias all of them so
		// {"i-know":true}, {"iKnow":true}, --i-know argv (decoded as
		// "i-know") all wire through to the canonical i_know field.
		"i-know": "i_know",
		"iknow":  "i_know",
		"iKnow":  "i_know",
		"know":   "i_know",
	}
	for from, to := range aliases {
		if v, ok := m[from]; ok {
			if _, exists := m[to]; !exists {
				m[to] = v
			}
			delete(m, from)
		}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return inner
	}
	return string(b)
}
