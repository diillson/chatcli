/*
 * ChatCLI - /bot: recurring agent tasks managed by name
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cli

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/diillson/chatcli/cli/scheduler"
	"github.com/diillson/chatcli/i18n"
)

// botCommandTimeout bounds one /bot round trip to the scheduler.
const botCommandTimeout = 15 * time.Second

// handleBotCommand implements /bot.
func (cli *ChatCLI) handleBotCommand(ctx context.Context, input string) {
	if !cli.schedulerEnabled() {
		fmt.Println(colorize("  "+i18n.T("scheduler.disabled"), ColorYellow))
		return
	}
	args, err := tokenizeSchedulerInput(strings.TrimPrefix(input, "/bot"))
	if err != nil {
		fmt.Println(colorize("  ❌ "+err.Error(), ColorRed))
		return
	}
	if len(args) == 0 {
		args = []string{"list"}
	}
	a := &schedulerPluginAdapter{cli: cli}
	verb, rest := args[0], args[1:]
	if botObserveVerbs[verb] {
		// A tail runs until it is interrupted: it takes no time limit.
		cli.botObserve(ctx, a, verb, rest)
		return
	}
	ctx, cancel := context.WithTimeout(ctx, botCommandTimeout)
	defer cancel()
	switch verb {
	case "help":
		cli.printBotUsage()
		return
	case "list", "ls":
		cli.botList(ctx, a)
		return
	}
	if !botNameVerbs[verb] {
		fmt.Println(colorize("  "+i18n.T("bot.unknown", verb), ColorYellow))
		cli.printBotUsage()
		return
	}
	if len(rest) == 0 {
		fmt.Println(colorize("  "+i18n.T("bot.need_name"), ColorYellow))
		return
	}
	name, flags := rest[0], rest[1:]
	var view *BotView
	switch verb {
	case "create", "new":
		view, err = cli.botCreateFromFlags(ctx, a, name, flags)
	case "edit", "set":
		view, err = cli.botEditFromFlags(ctx, a, name, flags)
	case "show", "logs":
		var job *scheduler.Job
		if job, err = a.botJob(ctx, name); err == nil {
			v := botViewOf(job, verb == "logs")
			view = &v
		}
	default: // pause, resume, run, delete
		view, err = a.botAct(ctx, canonicalBotCommand(verb), name)
	}
	if err != nil {
		fmt.Println(colorize("  ❌ "+err.Error(), ColorRed))
		return
	}
	if verb == "logs" {
		printBotLogs(view)
		return
	}
	if msg := botDoneMessage(verb, view.Name); msg != "" {
		fmt.Println(colorize("  ✔ "+msg, ColorGreen))
	}
	if verb != "delete" && verb != "rm" {
		printBotView(view)
	}
	if verb == "create" || verb == "new" || verb == "edit" || verb == "set" {
		if warn := botApprovalWarning(view); warn != "" {
			fmt.Println(colorize("  "+warn, ColorYellow))
		}
	}
	if verb == "create" || verb == "new" {
		if note := a.botDaemonNote(ctx); note != "" {
			fmt.Println(colorize("  "+note, ColorYellow))
		}
	}
}

// botNameVerbs are the /bot subcommands that act on one bot.
var botNameVerbs = map[string]bool{
	"create": true, "new": true, "edit": true, "set": true, "show": true, "logs": true,
	"pause": true, "resume": true, "run": true, "delete": true, "rm": true,
}

func canonicalBotCommand(verb string) string {
	if verb == "rm" {
		return "delete"
	}
	return verb
}

func botDoneMessage(verb, name string) string {
	switch verb {
	case "create", "new":
		return i18n.T("bot.created", name)
	case "edit", "set":
		return i18n.T("bot.edited", name)
	case "pause":
		return i18n.T("bot.paused", name)
	case "resume":
		return i18n.T("bot.resumed", name)
	case "run":
		return i18n.T("bot.running", name)
	case "delete", "rm":
		return i18n.T("bot.deleted", name)
	}
	return ""
}

// botCreateFromFlags reads /bot create <name> [flags]; the flags are the
// ones of /jobs edit, with --do holding the instructions.
func (cli *ChatCLI) botCreateFromFlags(ctx context.Context, a *schedulerPluginAdapter, name string, flags []string) (*BotView, error) {
	p, err := parseJobPatchFlags("/bot create", flags)
	if err != nil {
		return nil, err
	}
	spec := scheduler.BotSpec{Name: name, Recall: p.Recall}
	text := func(v *string) string {
		if v == nil {
			return ""
		}
		return *v
	}
	list := func(v *scheduler.FlexStrings) scheduler.FlexStrings {
		if v == nil {
			return nil
		}
		return *v
	}
	spec.Instructions, spec.When, spec.Description = text(p.Do), text(p.When), text(p.Description)
	spec.DeliverOn, spec.Timeout = text(p.DeliverOn), text(p.Timeout)
	spec.Tools, spec.Skills, spec.Deliver = list(p.Tools), list(p.Skills), list(p.Deliver)
	spec.DeliverHeaders = list(p.DeliverHeaders)
	spec.IKnow = p.IKnow != nil && *p.IKnow
	spec.Model, spec.Fallback = text(p.Model), list(p.Fallback)
	spec.Ends = text(p.Ends)
	if p.MaxRuns != nil {
		spec.MaxRuns = *p.MaxRuns
	}
	return a.botCreate(ctx, spec)
}

func (cli *ChatCLI) botEditFromFlags(ctx context.Context, a *schedulerPluginAdapter, name string, flags []string) (*BotView, error) {
	if len(flags) == 0 {
		return nil, fmt.Errorf("%s", i18n.T("bot.edit_usage"))
	}
	p, err := parseJobPatchFlags("/bot edit", flags)
	if err != nil {
		return nil, err
	}
	patch := botPatch{JobPatch: p, Instructions: p.Do}
	return a.botEdit(ctx, name, patch)
}

func (cli *ChatCLI) botList(ctx context.Context, a *schedulerPluginAdapter) {
	bots, err := a.botList(ctx, false)
	if err != nil {
		fmt.Println(colorize("  ❌ "+err.Error(), ColorRed))
		return
	}
	if len(bots) == 0 {
		fmt.Println(colorize("  "+i18n.T("bot.none"), ColorGray))
		return
	}
	rows := [][]string{{i18n.T("bot.col.name"), i18n.T("bot.col.status"), i18n.T("bot.col.schedule"), i18n.T("bot.col.next"), i18n.T("bot.col.last"), i18n.T("bot.col.delivers")}}
	for _, b := range bots {
		last := "-"
		if b.LastRun != nil {
			last = b.LastRun.Outcome
		}
		rows = append(rows, []string{b.Name, b.Status, b.Schedule, botNextLabel(b), last, firstNonEmptyString(strings.Join(b.Deliver, ", "), "-")})
	}
	widths := make([]int, len(rows[0]))
	for _, r := range rows {
		for i, c := range r {
			if n := len([]rune(c)); n > widths[i] {
				widths[i] = n
			}
		}
	}
	for ri, r := range rows {
		var line strings.Builder
		for i, c := range r {
			line.WriteString(c + strings.Repeat(" ", widths[i]-len([]rune(c))+2))
		}
		text := "  " + strings.TrimRight(line.String(), " ")
		if ri == 0 {
			text = colorize(text, ColorCyan+ColorBold)
		}
		fmt.Println(text)
	}
	if note := a.botDaemonNote(ctx); note != "" {
		fmt.Println(colorize("  "+note, ColorYellow))
	}
}

func botNextLabel(b BotView) string {
	if b.NextRun.IsZero() {
		return "-"
	}
	d := time.Until(b.NextRun).Round(time.Second)
	if d <= 0 {
		return i18n.T("bot.next_now")
	}
	return i18n.T("bot.next_in", d.String())
}

func printBotView(b *BotView) {
	row := func(label, value string) {
		if strings.TrimSpace(value) != "" {
			fmt.Printf("  %s: %s\n", colorize(label, ColorCyan), value)
		}
	}
	row(i18n.T("bot.col.name"), b.Name+" ("+b.ID+")")
	row(i18n.T("bot.col.status"), b.Status)
	row(i18n.T("bot.field.paused_because"), b.PausedBecause)
	row(i18n.T("bot.col.schedule"), b.Schedule)
	row(i18n.T("bot.col.next"), strings.TrimPrefix(botNextLabel(*b), "-"))
	row(i18n.T("bot.field.description"), b.Description)
	row(i18n.T("bot.field.instructions"), b.Instructions)
	row(i18n.T("bot.field.tools"), strings.Join(b.Tools, ", "))
	row(i18n.T("bot.field.skills"), strings.Join(b.Skills, ", "))
	if len(b.Deliver) > 0 {
		row(i18n.T("bot.col.delivers"), strings.Join(b.Deliver, ", ")+" ("+b.DeliverOn+")")
		if len(b.DeliverHeaders) > 0 {
			row(i18n.T("bot.field.deliver_headers"), strings.Join(b.DeliverHeaders, ", "))
		}
	}
	row(i18n.T("bot.field.model"), firstNonEmptyString(b.Model, i18n.T("bot.model_session")))
	row(i18n.T("bot.field.fallback"), strings.Join(b.Fallback, ", "))
	row(i18n.T("bot.field.timeout"), b.Timeout)
	row(i18n.T("bot.field.i_know"), i18n.T(map[bool]string{true: "bot.i_know_yes", false: "bot.i_know_no"}[b.IKnow]))
	row(i18n.T("bot.field.recall"), i18n.T("scheduler.render.recall_value", strconv.Itoa(b.Recall)))
	left := 0
	if b.RunsLeft != nil {
		left = *b.RunsLeft
	}
	row(i18n.T("bot.field.ends"), scheduler.DescribeEnd(b.Ends, b.MaxRuns, left))
	row(i18n.T("bot.field.runs"), strconv.Itoa(b.Runs))
	if r := b.LastRun; r != nil {
		row(i18n.T("bot.col.last"), r.Outcome+" · "+r.At.Format(time.RFC3339))
		if body := firstNonEmptyString(r.Result, r.Error); body != "" {
			fmt.Println(colorize(indent("    ", body), ColorGray))
		}
		row(i18n.T("bot.field.delivery"), r.Delivery)
		row(i18n.T("bot.field.ran_on"), r.Model)
	}
}

func printBotLogs(b *BotView) {
	if len(b.History) == 0 {
		fmt.Println(colorize("  "+i18n.T("bot.no_runs", b.Name), ColorGray))
		return
	}
	for _, r := range b.History {
		head := r.At.Format(time.RFC3339) + " " + r.Outcome
		if r.Model != "" {
			head += " · " + r.Model
		}
		fmt.Println("  " + head)
		if r.Transcript != "" {
			fmt.Println(colorize(indent("    ", i18n.T("bot.logs.transcript")), ColorGray))
			fmt.Println(colorize(indent("      ", r.Transcript), ColorGray))
			fmt.Println(colorize(indent("    ", i18n.T("bot.logs.answer")), ColorGray))
		}
		if r.Result != "" {
			fmt.Println(colorize(indent("    ", r.Result), ColorGray))
		}
		if r.Error != "" {
			fmt.Println(colorize(indent("    ", i18n.T("scheduler.jobs.err_prefix")+r.Error), ColorRed))
		}
		if r.Delivery != "" {
			fmt.Println(colorize(indent("    ", i18n.T("scheduler.jobs.delivery_prefix")+r.Delivery), ColorGray))
		}
	}
}

func (cli *ChatCLI) printBotUsage() {
	fmt.Println(colorize(i18n.T("bot.usage_header"), ColorCyan+ColorBold))
	fmt.Println("  /bot list")
	fmt.Println("  /bot create <name> (--every D | --cron EXPR) --do \"<instructions>\" [--tools T] [--deliver TARGET]")
	fmt.Println("              [--deliver-on always|success|failure|change] [--description T] [--skill S] [--recall N] [--timeout D] [--i-know]")
	fmt.Println("              [--deliver-header \"Name: value\"]   TARGET: telegram | slack:C1 | file:PATH | https://URL | sqlite:PATH[#table] | redis://HOST")
	fmt.Println("                      | dynamodb://TABLE | mongodb://HOST/DB[#collection] | plugin:NAME[:ARG]")
	fmt.Println("              [--model M | --provider P --model M] [--fallback M]")
	fmt.Println("              [--until 7d | 2026-12-31 | \"2026-12-31 18:00\" | 18:00 | \"0 18 * * 5\"] [--max-runs N]")
	fmt.Println("  /bot show <name>")
	fmt.Println("  /bot edit <name> [the flags of create; none removes --tools, --skill or --deliver]")
	fmt.Println("  /bot pause <name> | resume <name> | run <name> | logs <name> | delete <name>")
	fmt.Println("  /bot trail <name> [--runs N]")
	fmt.Println("  /bot tail [name] [--lines N] [--no-follow]")
	fmt.Println("  /bot stats [name] [--days N]")
	fmt.Println("  " + i18n.T("bot.usage_note"))
}
