/*
 * ChatCLI - Builtin @bot tool
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * @bot is how a model manages the user's bots: recurring agent tasks that
 * run on a schedule, may call builtin and MCP tools, deliver their result
 * to a chat and remember their last runs. "Every weekday at 9 send me on
 * Telegram the pull requests waiting for my review" is one create call.
 *
 * A bot is a scheduler job; the operations go to the adapter the
 * scheduler wires (SchedulerBotManager), so this file holds only the
 * tool's surface: the verbs, the words a model reaches for, the schema.
 */
package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/diillson/chatcli/i18n"
)

// SchedulerBotManager is an OPTIONAL capability of the wired
// SchedulerAdapter: the bot operations. verb is one of create, list,
// show, logs, edit, pause, resume, run, delete; inputJSON its arguments.
type SchedulerBotManager interface {
	BotCommand(ctx context.Context, verb, inputJSON string) (string, error)
}

// BuiltinBotPlugin exposes the bots as a tool.
type BuiltinBotPlugin struct{}

// NewBuiltinBotPlugin constructs the plugin.
func NewBuiltinBotPlugin() *BuiltinBotPlugin { return &BuiltinBotPlugin{} }

// Name returns "@bot".
func (*BuiltinBotPlugin) Name() string { return "@bot" }

// Description surfaces the tool in /plugin list and the help.
func (*BuiltinBotPlugin) Description() string {
	return "Bots — recurring agent tasks that run on a schedule (also with the terminal closed), may use builtin and MCP tools, deliver their result to a chat and remember their last runs. Create, list, inspect, edit, pause, resume, run and delete them."
}

// Version is the semver of the tool's surface.
func (*BuiltinBotPlugin) Version() string { return "1.6.0" }

// Path is empty: the tool is built in.
func (*BuiltinBotPlugin) Path() string { return "" }

// Usage explains the call to the model.
func (*BuiltinBotPlugin) Usage() string {
	return `@bot — the user's bots: recurring agent tasks. Envelope: {"cmd":"<verb>","args":{...}}

  create  {name, instructions, when, tools?, deliver?, deliver_on?,
           description?, skills?, recall?, timeout?, i_know?,
           model?, fallback?}
            name          short, no spaces ("pr-digest")
            instructions  what the bot does on EVERY run, written as a
                          complete task for an agent that starts from
                          nothing each time
            when          a RECURRING schedule: "every 30m", "every 6h",
                          or cron "0 9 * * 1-5" (weekdays 09:00)
            tools         what the run may call beyond files/search/shell/
                          git: "@websearch", "mcp:<server>" (every tool of
                          one MCP server), "mcp_<tool>", "mcp" (all MCP)
            deliver       where the result goes, one or a list: a chat
                          ("telegram", "slack:C123"), a file
                          ("file:~/out.jsonl"; .jsonl, .csv, .json or text
                          by extension), an HTTP API that receives the
                          record as JSON ("https://host/path"), a SQLite
                          table ("sqlite:~/bots.db#results"), Redis
                          ("redis://host:6379/0#list:key", also #stream:,
                          #channel:, #key:), DynamoDB
                          ("dynamodb://table?region=us-east-1"), MongoDB
                          or DocumentDB ("mongodb://host/db#collection"),
                          or an installed plugin ("plugin:name:argument")
                          for anything else
            deliver_headers  headers for the HTTP targets: "Name: value".
                          Write a secret as ${CHATCLI_DELIVER_NAME} (in a
                          target or a header); it is read from the
                          environment when the result is sent
            deliver_on    "always" (default) | "success" | "failure" |
                          "change" (only when the result differs from the
                          previous one — use it for monitors)
            recall        how many previous results each run is shown
                          (default 3, 0 = none)
            i_know        true when the instructions need shell commands
                          or other calls the security policy asks about:
                          a run has nobody to ask, so WITHOUT it such a
                          call FAILS the run. A denied call stays denied.
            model         the model the bot runs on: "claude-sonnet-5-5"
                          or "PROVIDER:model". Omit to run on the model
                          the session (or the daemon) is on at that time
            fallback      models tried, in order, when the one before is
                          refused by its provider (no credit, bad key,
                          unknown model, provider down); up to 3
  list    {}                       the live bots
  show    {name}                   one bot: schedule, tools, last result
  logs    {name}                   its run history: each run's answer, the
                                   model it ran on and what its tools printed
  trail   {name, runs?}            what the last runs did, step by step with
                                   times: model, refusals, every tool call
                                   (outcome, duration), answer, deliveries,
                                   how it ended and why. Use it to explain a
                                   failure or a slow run
  tail    {name?, lines?, cursor?} the latest steps of one bot or of all,
                                   with a cursor; send the cursor back to
                                   get only what happened since (follow a
                                   run while it is going)
  stats   {name?, days?}           numbers of one bot, or of all with their
                                   total: runs, success rate, durations,
                                   failures by reason, tools, models,
                                   deliveries, runs per day (default 7 days)
  edit    {name, ...}              change only the fields sent (same fields
                                   as create); [] or "none" removes tools,
                                   skills or delivery
  pause   {name}   resume {name}   hold a bot / put it back
  run     {name}                   run it now, ahead of its schedule
  delete  {name}                   stop it for good

A reply to create or edit may carry "warning": tell the user what it says.
A run's "result" is the bot's answer alone; "transcript" (logs only) is
what its tools printed. Every reply carries daemon_running. When false, the bots only run while a
chatcli session is open: tell the user, and offer to start the daemon
(@scheduler {"cmd":"daemon","args":{"action":"start"}}).
For a one-off or a wait on a condition use @scheduler, not a bot.`
}

// Schema is the machine-readable form of Usage.
func (*BuiltinBotPlugin) Schema() string {
	name := map[string]interface{}{"name": "name", "type": "string", "required": true, "description": "The bot's name (or job id)"}
	fields := []map[string]interface{}{
		{"name": "instructions", "type": "string", "description": "What the bot does on every run: a complete task for an agent that starts from nothing each time"},
		{"name": "when", "type": "string", "description": "Recurring schedule: \"every 30m\", \"every 6h\", or cron \"0 9 * * 1-5\""},
		{"name": "tools", "type": "array", "description": "Tools the run may call: \"@websearch\", \"mcp:<server>\", \"mcp_<tool>\", \"mcp\""},
		{"name": "deliver", "type": "array", "description": "Where the result goes, one or several: a chat (\"telegram\", \"slack:C123\"), a file (\"file:~/out.jsonl\"; .jsonl, .csv, .json or text by extension), an HTTP API that receives the record as JSON (\"https://api.example.com/hook\"), a SQLite table (\"sqlite:~/bots.db#results\") or Redis (\"redis://host:6379/0#list:key\", also #stream:, #channel:, #key:), DynamoDB (\"dynamodb://table?region=us-east-1\"), MongoDB or DocumentDB (\"mongodb://host/db#collection\") or an installed plugin (\"plugin:name:argument\"). A secret is written as ${CHATCLI_DELIVER_NAME}, never in clear"},
		{"name": "deliver_headers", "type": "array", "description": "Headers sent to the HTTP targets, \"Name: value\" (e.g. \"Authorization: Bearer ${CHATCLI_DELIVER_TOKEN}\"); \"none\" removes them"},
		{"name": "deliver_on", "type": "string", "description": "always | success | failure | change"},
		{"name": "description", "type": "string", "description": "One line on what the bot is for"},
		{"name": "skills", "type": "array", "description": "Persona skills injected into each run"},
		{"name": "recall", "type": "integer", "description": "Previous results shown to each run (default 3, 0 = none, max 10)"},
		{"name": "timeout", "type": "string", "description": "Time limit of one run (e.g. \"10m\")"},
		{"name": "i_know", "type": "boolean", "description": "Pre-authorize shell commands and other calls the policy would ask about. Without it such a call fails the run: a scheduled run has nobody to ask"},
		{"name": "model", "type": "string", "description": "Model the bot runs on: a model name or \"PROVIDER:model\". Omit for the session's model; \"none\" on edit goes back to it"},
		{"name": "fallback", "type": "array", "description": "Models tried, in order, when the one before is refused by its provider (max 3)"},
		{"name": "ends", "type": "string", "description": "When the bot stops running (alias: until): a duration from now (\"7d\"), a date (\"2026-12-31\", the end of that day), a date and time (\"2026-12-31 18:00\"), a time (\"18:00\", the next one) or a cron expression (\"0 18 * * 5\", the next match). \"none\" removes it. Omit for a bot that runs until paused or deleted"},
		{"name": "max_runs", "type": "integer", "description": "How many runs the bot makes in all, then it stops (0 = no limit). At its end, by time or by runs, the bot is kept with status \"ended\" and runs again once its end is moved or removed by an edit"},
	}
	byName := func(description string, examples ...string) map[string]interface{} {
		return map[string]interface{}{"description": description, "flags": []map[string]interface{}{name}, "examples": examples}
	}
	sub := func(n string, m map[string]interface{}) map[string]interface{} { m["name"] = n; return m }
	schema := map[string]interface{}{
		"argsFormat": "JSON envelope {cmd, args} preferred; argv form (verb --flag value) also accepted",
		"subcommands": []map[string]interface{}{
			sub("create", map[string]interface{}{
				"description": "Create a bot: a recurring agent task. name, instructions and when are required.",
				"flags":       append([]map[string]interface{}{name}, fields...),
				"examples": []string{
					`{"cmd":"create","args":{"name":"pr-digest","when":"0 9 * * 1-5","instructions":"List the open pull requests waiting for my review, oldest first, with a one-line summary each.","tools":["mcp:github"],"deliver":"telegram"}}`,
					`{"cmd":"create","args":{"name":"price-watch","when":"every 30m","instructions":"Report the current price of the item at the given URL.","tools":["@websearch"],"deliver":"slack:C123","deliver_on":"change"}}`,
				},
			}),
			sub("list", map[string]interface{}{"description": "List the live bots.", "examples": []string{`{"cmd":"list"}`}}),
			sub("show", byName("One bot: schedule, instructions, tools, delivery, last result.", `{"cmd":"show","args":{"name":"pr-digest"}}`)),
			sub("logs", byName("A bot's run history with full results.", `{"cmd":"logs","args":{"name":"pr-digest"}}`)),
			sub("trail", map[string]interface{}{
				"description": "What a bot's last runs did, step by step, each step with its time: the model it went to, a model that was refused, every tool call with its outcome and duration, the answer, each delivery, how the run ended and why. Use it to explain a failure or a slow run.",
				"flags":       []map[string]interface{}{name, {"name": "runs", "type": "integer", "description": "How many of the newest runs (default 3)"}},
				"examples":    []string{`{"cmd":"trail","args":{"name":"pr-digest","runs":1}}`},
			}),
			sub("tail", map[string]interface{}{
				"description": "The latest steps of one bot, or of every bot when name is omitted, oldest first, with a cursor. Send the cursor back to get only the steps written since: that is how to follow a run while it is going.",
				"flags": []map[string]interface{}{
					{"name": "name", "type": "string", "description": "The bot's name; omit for all bots"},
					{"name": "lines", "type": "integer", "description": "How many of the latest steps on the first call (default 20)"},
					{"name": "cursor", "type": "string", "description": "The cursor of the previous reply: only newer steps are returned"},
				},
				"examples": []string{`{"cmd":"tail","args":{"name":"pr-digest"}}`, `{"cmd":"tail","args":{"cursor":"<cursor of the last reply>"}}`},
			}),
			sub("stats", map[string]interface{}{
				"description": "The numbers of one bot, or of every bot plus their total when name is omitted: runs, success rate, durations (average, p50, p95), failures by reason (provider, needs_approval, timeout, task), tools used, models, deliveries, runs per day.",
				"flags": []map[string]interface{}{
					{"name": "name", "type": "string", "description": "The bot's name; omit for all bots"},
					{"name": "days", "type": "integer", "description": "Window in days (default 7, 0 = everything kept)"},
				},
				"examples": []string{`{"cmd":"stats","args":{"name":"pr-digest","days":30}}`, `{"cmd":"stats"}`},
			}),
			sub("edit", map[string]interface{}{
				"description": "Change a bot in place; only the fields sent change. [] or \"none\" removes tools, skills or delivery.",
				"flags":       append([]map[string]interface{}{name}, fields...),
				"examples": []string{
					`{"cmd":"edit","args":{"name":"pr-digest","when":"0 8 * * 1-5"}}`,
					`{"cmd":"edit","args":{"name":"price-watch","deliver":["telegram","slack:C123"]}}`,
				},
			}),
			sub("pause", byName("Hold a bot until resumed.", `{"cmd":"pause","args":{"name":"pr-digest"}}`)),
			sub("resume", byName("Put a paused bot back on its schedule.", `{"cmd":"resume","args":{"name":"pr-digest"}}`)),
			sub("run", byName("Run a bot now, ahead of its schedule.", `{"cmd":"run","args":{"name":"pr-digest"}}`)),
			sub("delete", byName("Stop a bot for good.", `{"cmd":"delete","args":{"name":"pr-digest"}}`)),
		},
	}
	b, _ := json.Marshal(schema)
	return string(b)
}

// canonicalBotVerb maps the words a model uses to a verb, "" when unknown.
func canonicalBotVerb(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "create", "new", "add", "make":
		return "create"
	case "list", "ls", "all":
		return "list"
	case "show", "get", "info", "status", "describe":
		return "show"
	case "logs", "log", "history", "runs":
		return "logs"
	case "trail", "steps", "timeline", "trace":
		return "trail"
	case "stats", "analytics", "metrics", "numbers", "report":
		return "stats"
	case "tail", "follow", "watch", "live", "latest":
		return "tail"
	case "edit", "update", "modify", "change", "set":
		return "edit"
	case "pause", "stop", "hold", "disable":
		return "pause"
	case "resume", "start", "unpause", "enable", "continue":
		return "resume"
	case "run", "run_now", "fire", "trigger", "test":
		return "run"
	case "delete", "remove", "rm", "destroy", "cancel":
		return "delete"
	}
	return ""
}

// botArgAliases maps the field names a model reaches for to the canonical
// ones.
var botArgAliases = map[string]string{
	"id": "name", "bot": "name", "job_id": "name",
	"task": "instructions", "prompt": "instructions", "do": "instructions", "instruction": "instructions",
	"schedule": "when", "cron": "when",
	"send_to": "deliver", "notify_to": "deliver", "channel": "deliver",
	"deliver-on": "deliver_on", "i-know": "i_know",
	"deliver-header": "deliver_headers", "deliver_header": "deliver_headers", "headers": "deliver_headers",
	"tool": "tools", "skill": "skills", "memory": "recall", "remember": "recall",
	"fallbacks": "fallback", "fallback_models": "fallback", "fallback_model": "fallback",
	"until": "ends", "end": "ends", "end_at": "ends", "ends_at": "ends", "expires": "ends", "stop_at": "ends",
	"max-runs": "max_runs", "maxruns": "max_runs", "times": "max_runs", "run_limit": "max_runs",
	"i-know-shell": "i_know", "preauthorize": "i_know",
	"last": "runs", "limit": "runs", "window": "days", "since_days": "days", "n": "lines", "since": "cursor",
}

// verbThenObject splits "verb {json}" into its two parts.
func verbThenObject(payload string) (verb, object string, ok bool) {
	verb, rest, found := strings.Cut(payload, " ")
	rest = strings.TrimSpace(rest)
	if !found || !strings.HasPrefix(rest, "{") {
		return "", "", false
	}
	return verb, rest, true
}

// botArgvError keeps an argv error short: the flag parser quotes the
// argument it could not place, and that can be a whole set of
// instructions.
func botArgvError(err error) error {
	const limit = 160
	msg := err.Error()
	if r := []rune(msg); len(r) > limit {
		msg = string(r[:limit]) + "…"
	}
	return errors.New(msg + ` — pass --flag value pairs, or JSON: {"cmd":"create","args":{…}}`)
}

// parseBotInvocation reads a @bot call in any shape (JSON envelope, flat
// JSON, argv) into its verb and its canonical arguments as JSON.
func parseBotInvocation(args []string) (verb, inner string, err error) {
	payload := strings.TrimSpace(strings.Join(args, " "))
	if payload == "" {
		return "", "", errors.New(`@bot: empty args. Example: {"cmd":"list"}`)
	}
	m := map[string]interface{}{}
	var rawVerb string
	if strings.HasPrefix(payload, "{") {
		var raw map[string]json.RawMessage
		if err := json.Unmarshal([]byte(payload), &raw); err != nil {
			return "", "", fmt.Errorf(`@bot: parse envelope: %w. Expected {"cmd":"create","args":{...}}`, err)
		}
		for _, k := range []string{"cmd", "command", "action", "verb"} {
			if rc, ok := raw[k]; ok && rawVerb == "" {
				_ = json.Unmarshal(rc, &rawVerb)
				delete(raw, k)
			}
		}
		if rargs, ok := raw["args"]; ok && len(rargs) > 0 {
			if err := json.Unmarshal(rargs, &m); err != nil {
				return "", "", fmt.Errorf("@bot: args must be an object: %w", err)
			}
		} else {
			for k, v := range raw {
				var val interface{}
				_ = json.Unmarshal(v, &val)
				m[k] = val
			}
		}
	} else if verbWord, object, ok := verbThenObject(payload); ok {
		// "create {...}": the verb, then its arguments as one JSON object.
		rawVerb = verbWord
		if err := json.Unmarshal([]byte(object), &m); err != nil {
			return "", "", fmt.Errorf(`@bot: the arguments after %q are not a JSON object: %w. Expected %s {"name":"…", …} or {"cmd":"%s","args":{…}}`,
				verbWord, err, verbWord, verbWord)
		}
		if nested, isMap := m["args"].(map[string]interface{}); isMap && len(m) == 1 {
			m = nested
		}
	} else {
		words := args
		if len(args) == 1 {
			// An argv call that arrived as one string.
			words = strings.Fields(args[0])
		}
		rawVerb = words[0]
		flat, flagErr := schedulerFlagsToJSON(words[1:])
		if flagErr != nil {
			return "", "", fmt.Errorf("@bot: %w", botArgvError(flagErr))
		}
		_ = json.Unmarshal([]byte(flat), &m)
	}
	verb = canonicalBotVerb(rawVerb)
	if verb == "" {
		return "", "", fmt.Errorf("@bot: unknown cmd %q (valid: create|list|show|logs|edit|pause|resume|run|delete)", rawVerb)
	}
	// every="30m" is the schedule "every 30m".
	if v, ok := m["every"].(string); ok {
		if _, has := m["when"]; !has {
			m["when"] = "every " + v
		}
		delete(m, "every")
	}
	for from, to := range botArgAliases {
		if v, ok := m[from]; ok {
			if _, exists := m[to]; !exists {
				m[to] = v
			}
			delete(m, from)
		}
	}
	b, err := json.Marshal(m)
	return verb, string(b), err
}

// NormalizeBotCall reads one bot operation the way the tool reads it, for a
// caller that is not the tool (the web page's API): the same verbs, the same
// field aliases ("schedule" for "when", "every": "30m"), so a field the tool
// takes is never refused by another door.
func NormalizeBotCall(verb, argsJSON string) (string, string, error) {
	if strings.TrimSpace(argsJSON) == "" {
		argsJSON = "{}"
	}
	envelope, err := json.Marshal(map[string]json.RawMessage{
		"cmd":  json.RawMessage(strconv.Quote(verb)),
		"args": json.RawMessage(argsJSON),
	})
	if err != nil {
		return "", "", fmt.Errorf("@bot: %w", err)
	}
	return parseBotInvocation([]string{string(envelope)})
}

// Execute runs one @bot call.
func (p *BuiltinBotPlugin) Execute(ctx context.Context, args []string) (string, error) {
	return p.ExecuteWithStream(ctx, args, nil)
}

// ExecuteWithStream is Execute: a bot operation has no incremental output.
func (p *BuiltinBotPlugin) ExecuteWithStream(ctx context.Context, args []string, _ func(string)) (string, error) {
	verb, inner, err := parseBotInvocation(args)
	if err != nil {
		return "", err
	}
	manager, ok := currentSchedulerAdapter().(SchedulerBotManager)
	if !ok {
		return "", errors.New("@bot: not available in this session (the scheduler is not running)")
	}
	return manager.BotCommand(ctx, verb, inner)
}

// IsReadOnly reports true for the operations that only read.
func (p *BuiltinBotPlugin) IsReadOnly(args []string) bool {
	verb, _, err := parseBotInvocation(args)
	switch verb {
	case "list", "show", "logs", "trail", "stats", "tail":
		return err == nil
	}
	return false
}

// IsConcurrencySafe matches IsReadOnly.
func (p *BuiltinBotPlugin) IsConcurrencySafe(args []string) bool { return p.IsReadOnly(args) }

// DescribeCall is the line shown to the user when the call asks approval.
func (p *BuiltinBotPlugin) DescribeCall(args []string) string {
	verb, inner, err := parseBotInvocation(args)
	if err != nil {
		// A call it cannot read still gets a line: the approval prompt and
		// the spinner must never be blank.
		return i18n.T("plugins.bot.describe.generic")
	}
	return strings.TrimSpace(i18n.T("plugins.bot.describe."+verb, extractStringArg([]string{inner}, "name")))
}
