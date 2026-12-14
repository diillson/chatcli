/*
 * ChatCLI - Bots: what a run did, live, and the numbers of many runs
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * Three views over the trail the scheduler keeps of every run:
 *
 *   /bot trail <name>   the last runs, step by step, each with its time
 *   /bot tail [name]    the same steps as they happen, until Ctrl+C
 *   /bot stats [name]   success rate, durations, failures by reason,
 *                       tools, models, deliveries, runs per day
 *
 * The trail is a file the process running the bot writes, so all three
 * read it directly and work the same with or without the daemon.
 */
package cli

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/diillson/chatcli/cli/plugins"
	"github.com/diillson/chatcli/cli/scheduler"
	"github.com/diillson/chatcli/i18n"
)

const (
	botTrailDefaultRuns = 3
	botTailDefaultLines = 20
	botStatsDefaultDays = 7
	botTailPoll         = 300 * time.Millisecond
)

// looseInt reads a number a model or a flag wrote as a number or as text.
type looseInt int

func (n *looseInt) UnmarshalJSON(b []byte) error {
	s := strings.Trim(strings.TrimSpace(string(b)), `"`)
	if s == "" || s == "null" {
		return nil
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return fmt.Errorf("%q is not a whole number", s)
	}
	*n = looseInt(v)
	return nil
}

// BotStats is the numbers of one bot over a window of days.
type BotStats struct {
	Name   string               `json:"name"`
	ID     string               `json:"id,omitempty"`
	Status string               `json:"status,omitempty"`
	Days   int                  `json:"days"`
	Stats  scheduler.TrailStats `json:"stats"`
}

// botTrails returns the trail store of this process's scheduler data.
func (cli *ChatCLI) botTrails() *scheduler.TrailStore {
	if cli.scheduler != nil {
		return cli.scheduler.Trail()
	}
	return scheduler.NewTrailStore(scheduler.LoadConfigFromEnv().DataDir, cli.logger)
}

// botTrail returns the last runs of one bot, step by step.
func (a *schedulerPluginAdapter) botTrail(ctx context.Context, ref string, runs int) (*BotView, []scheduler.TrailRun, error) {
	job, err := a.botJob(ctx, ref)
	if err != nil {
		return nil, nil, err
	}
	if runs <= 0 {
		runs = botTrailDefaultRuns
	}
	entries, _, err := a.cli.botTrails().Read(job.ID)
	if err != nil {
		return nil, nil, err
	}
	view := botViewOf(job, false)
	return &view, scheduler.LastRuns(scheduler.GroupTrail(entries), runs), nil
}

// botStats returns the numbers of one bot, or of every bot that exists
// followed by their total when ref is empty. A deleted bot is out of both:
// its runs showed up in the totals of a fleet it was no longer part of.
func (a *schedulerPluginAdapter) botStats(ctx context.Context, ref string, days int) ([]BotStats, error) {
	var bots []BotView
	if ref != "" {
		job, err := a.botJob(ctx, ref)
		if err != nil {
			return nil, err
		}
		bots = []BotView{botViewOf(job, false)}
	} else {
		all, err := a.botList(ctx, false)
		if err != nil {
			return nil, err
		}
		bots = all
	}
	now := time.Now()
	var since time.Time
	if days > 0 {
		since = now.AddDate(0, 0, -days)
	}
	store := a.cli.botTrails()
	out := make([]BotStats, 0, len(bots)+1)
	var everything []scheduler.TrailRun
	for _, b := range bots {
		entries, _, err := store.Read(scheduler.JobID(b.ID))
		if err != nil {
			continue
		}
		runs := scheduler.GroupTrail(entries)
		everything = append(everything, runs...)
		out = append(out, BotStats{Name: b.Name, ID: b.ID, Status: b.Status, Days: days, Stats: scheduler.SummarizeTrail(runs, since, now)})
	}
	if ref == "" && len(out) > 1 {
		sort.SliceStable(everything, func(i, j int) bool { return everything[i].Started.Before(everything[j].Started) })
		out = append(out, BotStats{Name: botStatsTotal, Days: days, Stats: scheduler.SummarizeTrail(everything, since, now)})
	}
	return out, nil
}

// botStatsTotal names the row that adds every bot up.
const botStatsTotal = "*"

// ─── /bot trail | tail | stats ─────────────────────────────────

// botObserveVerbs are the /bot subcommands that read the trail. Their
// bot name is optional for tail and stats.
var botObserveVerbs = map[string]bool{"trail": true, "tail": true, "stats": true}

// botObserveFlags reads [name] [--runs N] [--lines N] [--days N]
// [--no-follow] of the three commands.
type botObserveFlags struct {
	name     string
	runs     int
	lines    int
	days     int
	noFollow bool
}

func parseBotObserveFlags(args []string) (botObserveFlags, error) {
	f := botObserveFlags{runs: botTrailDefaultRuns, lines: botTailDefaultLines, days: botStatsDefaultDays}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		var target *int
		switch arg {
		case "--no-follow":
			f.noFollow = true
			continue
		case "--runs", "-r":
			target = &f.runs
		case "--lines", "-n":
			target = &f.lines
		case "--days", "-d":
			target = &f.days
		default:
			if strings.HasPrefix(arg, "-") || f.name != "" {
				return f, errors.New(i18n.T("bot.trail.bad_arg", arg))
			}
			f.name = arg
			continue
		}
		if i+1 >= len(args) {
			return f, errors.New(i18n.T("bot.trail.flag_needs_number", arg))
		}
		v, err := strconv.Atoi(args[i+1])
		if err != nil || v < 0 {
			return f, errors.New(i18n.T("bot.trail.flag_needs_number", arg))
		}
		*target = v
		i++
	}
	return f, nil
}

// botObserve runs /bot trail, /bot tail and /bot stats.
func (cli *ChatCLI) botObserve(ctx context.Context, a *schedulerPluginAdapter, verb string, args []string) {
	f, err := parseBotObserveFlags(args)
	if err != nil {
		fmt.Println(colorize("  "+err.Error(), ColorYellow))
		return
	}
	switch verb {
	case "trail":
		if f.name == "" {
			fmt.Println(colorize("  "+i18n.T("bot.need_name"), ColorYellow))
			return
		}
		view, runs, err := a.botTrail(ctx, f.name, f.runs)
		if err != nil {
			fmt.Println(colorize("  ❌ "+err.Error(), ColorRed))
			return
		}
		if len(runs) == 0 {
			fmt.Println(colorize("  "+i18n.T("bot.no_runs", view.Name), ColorGray))
			return
		}
		for _, r := range runs {
			printTrailRun(r)
		}
	case "stats":
		stats, err := a.botStats(ctx, f.name, f.days)
		if err != nil {
			fmt.Println(colorize("  ❌ "+err.Error(), ColorRed))
			return
		}
		printBotStats(stats)
	case "tail":
		cli.botTail(ctx, a, f)
	}
}

// jobsTrail is /jobs trail <id>: the same step-by-step view for any job.
func (cli *ChatCLI) jobsTrail(ctx context.Context, args []string) {
	f, err := parseBotObserveFlags(args)
	if err != nil || f.name == "" {
		fmt.Println(colorize("  "+i18n.T("scheduler.jobs.trail_usage"), ColorYellow))
		return
	}
	id, refMsg := cli.resolveJobRef(ctx, f.name)
	if refMsg != "" {
		fmt.Println(colorize("  "+refMsg, ColorYellow))
		return
	}
	entries, _, err := cli.botTrails().Read(id)
	if err != nil {
		fmt.Println(colorize("  ❌ "+err.Error(), ColorRed))
		return
	}
	runs := scheduler.LastRuns(scheduler.GroupTrail(entries), f.runs)
	if len(runs) == 0 {
		fmt.Println(colorize("  "+i18n.T("scheduler.jobs.logs_empty"), ColorGray))
		return
	}
	for _, r := range runs {
		printTrailRun(r)
	}
}

// botTail prints the last steps of a bot (or of every bot) and then each
// new one as it is written, until Ctrl+C. Where there is no terminal to
// hold it prints what there is and returns.
func (cli *ChatCLI) botTail(ctx context.Context, a *schedulerPluginAdapter, f botObserveFlags) {
	ids := func() []scheduler.JobID { return a.botTailIDs(ctx, f.name) }
	first := ids()
	if f.name != "" && len(first) == 0 {
		fmt.Println(colorize("  ❌ "+i18n.T("bot.trail.unknown_bot", f.name), ColorRed))
		return
	}
	store := cli.botTrails()
	many := f.name == ""
	cursors := map[scheduler.JobID]int64{}
	var backlog []scheduler.TrailEntry
	for _, id := range first {
		entries, next, err := store.Read(id)
		if err != nil {
			continue
		}
		cursors[id] = next
		backlog = append(backlog, entries...)
	}
	sort.SliceStable(backlog, func(i, j int) bool { return backlog[i].Time.Before(backlog[j].Time) })
	if f.lines < len(backlog) {
		backlog = backlog[len(backlog)-f.lines:]
	}
	for _, e := range backlog {
		fmt.Println(trailLine(e, many))
	}
	if f.noFollow || cli.schedulerHeadless() {
		return
	}
	stopCtx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	stopCtx, release := cli.beginInterruptible(stopCtx)
	defer release()
	fmt.Println(colorize("  "+i18n.T("bot.tail.following"), ColorGray))
	store.Follow(stopCtx, cursors, ids, botTailPoll, func(e scheduler.TrailEntry) {
		fmt.Println(trailLine(e, many))
	})
	fmt.Println(colorize("  "+i18n.T("bot.tail.stopped"), ColorGray))
}

// botTailIDs resolves what to follow: one bot, or every live bot. It is
// asked again on every pass, so a bot created meanwhile joins in.
func (a *schedulerPluginAdapter) botTailIDs(ctx context.Context, name string) []scheduler.JobID {
	lookup, cancel := context.WithTimeout(context.WithoutCancel(ctx), botCommandTimeout)
	defer cancel()
	if name != "" {
		job, err := a.botJob(lookup, name)
		if err != nil {
			return nil
		}
		return []scheduler.JobID{job.ID}
	}
	bots, err := a.botList(lookup, false)
	if err != nil {
		return nil
	}
	ids := make([]scheduler.JobID, 0, len(bots))
	for _, b := range bots {
		ids = append(ids, scheduler.JobID(b.ID))
	}
	return ids
}

// ─── Rendering ─────────────────────────────────────────────────

const trailClock = "15:04:05.000"

// fmtMS writes a duration in milliseconds the way a person reads it.
func fmtMS(ms int64) string {
	switch {
	case ms < 1000:
		return strconv.FormatInt(ms, 10) + "ms"
	case ms < 60_000:
		return strconv.FormatFloat(float64(ms)/1000, 'f', 1, 64) + "s"
	}
	return fmt.Sprintf("%dm%02ds", ms/60_000, (ms%60_000)/1000)
}

func trailStatusColor(status string) string {
	switch status {
	case scheduler.TrailOK, scheduler.TrailSent, string(scheduler.OutcomeSuccess):
		return ColorGreen
	case scheduler.TrailBlocked, scheduler.TrailCancelled:
		return ColorYellow
	case "":
		return ColorGray
	}
	return ColorRed
}

// trailStep is the text of one step after its time: what happened, how
// it went, how long it took, and a line of what it produced.
func trailStep(e scheduler.TrailEntry) string {
	label := i18n.T("bot.trail.kind." + strings.ReplaceAll(string(e.Kind), ".", "_"))
	parts := []string{label}
	switch e.Kind {
	case scheduler.TrailRunStarted:
		parts = append(parts, e.Detail)
	case scheduler.TrailModel, scheduler.TrailModelRefused:
		parts = append(parts, e.Model)
	case scheduler.TrailTool:
		parts = append(parts, e.Tool, colorize(e.Status, trailStatusColor(e.Status)), fmtMS(e.DurationMS))
	case scheduler.TrailDelivery:
		parts = append(parts, e.Detail, colorize(e.Status, trailStatusColor(e.Status)))
	case scheduler.TrailRunEnded:
		parts = append(parts, colorize(e.Status, trailStatusColor(e.Status)), fmtMS(e.DurationMS))
		if e.Reason != "" {
			parts = append(parts, "("+i18n.T("bot.reason."+e.Reason)+")")
		}
	}
	line := strings.Join(parts, " ")
	extra := e.Text
	if e.Kind == scheduler.TrailTool && e.Detail != "" {
		extra = e.Detail
	}
	if extra = oneLine(extra, 160); extra != "" {
		line += colorize(" — "+extra, ColorGray)
	}
	return line
}

// trailLine is one step as a line of a tail: its time, the bot when
// several are followed, and the step.
func trailLine(e scheduler.TrailEntry, withName bool) string {
	head := "  " + colorize(e.Time.Local().Format(trailClock), ColorGray)
	if withName && e.Name != "" {
		head += " " + colorize(e.Name, ColorCyan)
	}
	return head + " " + trailStep(e)
}

// printTrailRun prints one run: a header, then its steps.
func printTrailRun(r scheduler.TrailRun) {
	state := string(r.Outcome)
	if !r.Finished() {
		state = i18n.T("bot.trail.running")
	}
	head := r.Started.Local().Format("2006-01-02 15:04:05") + " · " + colorize(state, trailStatusColor(string(r.Outcome)))
	if r.Model != "" {
		head += " · " + r.Model
	}
	if r.Finished() {
		head += " · " + fmtMS(r.DurationMS)
	}
	fmt.Println("  " + colorize("▸ ", ColorCyan) + head)
	for _, e := range r.Steps {
		fmt.Println("  " + trailLine(e, false))
	}
}

// sparkline draws one bar per value, scaled to the largest.
func sparkline(values []int) string {
	bars := []rune("▁▂▃▄▅▆▇█")
	top := 0
	for _, v := range values {
		if v > top {
			top = v
		}
	}
	var b strings.Builder
	for _, v := range values {
		switch {
		case v == 0:
			b.WriteRune('·')
		case top == 0:
			b.WriteRune(bars[0])
		default:
			b.WriteRune(bars[(v*(len(bars)-1))/top])
		}
	}
	return b.String()
}

// countsLine writes a count map as "key ×n", most frequent first.
func countsLine(m map[string]int, label func(string) string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if m[keys[i]] != m[keys[j]] {
			return m[keys[i]] > m[keys[j]]
		}
		return keys[i] < keys[j]
	})
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s ×%d", label(k), m[k]))
	}
	return strings.Join(parts, " · ")
}

func printBotStats(all []BotStats) {
	if len(all) == 0 {
		fmt.Println(colorize("  "+i18n.T("bot.none"), ColorGray))
		return
	}
	for _, b := range all {
		printOneBotStats(b)
	}
}

func printOneBotStats(b BotStats) {
	name := b.Name
	if name == botStatsTotal {
		name = i18n.T("bot.stats.total")
	}
	window := i18n.T("bot.stats.all_time")
	if b.Days > 0 {
		window = i18n.T("bot.stats.last_days", b.Days)
	}
	fmt.Println("  " + colorize(name, ColorCyan+ColorBold) + colorize(" · "+window, ColorGray))
	st := b.Stats
	if st.Runs == 0 {
		fmt.Println(colorize("    "+i18n.T("bot.stats.no_runs"), ColorGray))
		return
	}
	row := func(key, value string) { fmt.Printf("    %s %s\n", colorize(i18n.T(key), ColorGray), value) }
	row("bot.stats.runs", i18n.T("bot.stats.runs_value", st.Runs, st.Succeeded, int(st.SuccessRate*100+0.5), st.Failed))
	row("bot.stats.duration", i18n.T("bot.stats.duration_value", fmtMS(st.AvgMS), fmtMS(st.P50MS), fmtMS(st.P95MS), fmtMS(st.MaxMS)))
	if len(st.Reasons) > 0 {
		row("bot.stats.reasons", countsLine(st.Reasons, func(k string) string { return i18n.T("bot.reason." + k) }))
	}
	if st.FailureStreak > 0 {
		row("bot.stats.streak", colorize(strconv.Itoa(st.FailureStreak), ColorRed))
	}
	if len(st.Models) > 0 {
		row("bot.stats.models", countsLine(st.Models, func(k string) string { return k }))
	}
	if st.Refusals > 0 {
		row("bot.stats.refusals", strconv.Itoa(st.Refusals))
	}
	if st.Sent+st.NotSent > 0 {
		row("bot.stats.deliveries", i18n.T("bot.stats.deliveries_value", st.Sent, st.NotSent))
	}
	if st.Tokens > 0 || st.Cost > 0 {
		row("bot.stats.cost", i18n.T("bot.stats.cost_value", st.Tokens, st.Cost))
	}
	for i, t := range st.Tools {
		key := "bot.stats.tools"
		if i > 0 {
			key = "bot.stats.tools_more"
		}
		row(key, i18n.T("bot.stats.tool_value", t.Tool, t.Calls, fmtMS(t.AvgMS), t.Errors, t.Blocked))
	}
	if len(st.Days) > 1 {
		runs := make([]int, len(st.Days))
		for i, d := range st.Days {
			runs[i] = d.Runs
		}
		row("bot.stats.per_day", sparkline(runs)+colorize("  "+st.Days[0].Day+" → "+st.Days[len(st.Days)-1].Day, ColorGray))
	}
	if st.Unfinished > 0 {
		row("bot.stats.unfinished", strconv.Itoa(st.Unfinished))
	}
}

// botTrailReply is what @bot answers to trail and stats.
func (a *schedulerPluginAdapter) botTrailReply(ctx context.Context, verb, ref string, runs, days int, daysSet bool) (string, error) {
	out := map[string]any{"ok": true}
	switch verb {
	case "trail":
		view, list, err := a.botTrail(ctx, ref, runs)
		if err != nil {
			return "", err
		}
		out["bot"], out["runs"] = view.Name, list
	default:
		if !daysSet {
			days = botStatsDefaultDays
		}
		stats, err := a.botStats(ctx, ref, days)
		if err != nil {
			return "", err
		}
		out["stats"] = stats
	}
	raw, err := json.MarshalIndent(out, "", "  ")
	return string(raw), err
}

// botTailReply is what @bot answers to tail: the latest steps and a
// cursor. Sent back, the cursor returns only the steps written since,
// which is how a model follows a run while it is going.
func (a *schedulerPluginAdapter) botTailReply(ctx context.Context, ref string, lines int, cursor string) (string, error) {
	ids := a.botTailIDs(ctx, ref)
	if ref != "" && len(ids) == 0 {
		return "", errors.New(i18n.T("bot.trail.unknown_bot", ref))
	}
	from, err := decodeTailCursor(cursor)
	if err != nil {
		return "", err
	}
	if lines <= 0 {
		lines = botTailDefaultLines
	}
	steps, next := a.cli.botTrails().Since(ids, from)
	sort.SliceStable(steps, func(i, j int) bool { return steps[i].Time.Before(steps[j].Time) })
	if from == nil && len(steps) > lines {
		steps = steps[len(steps)-lines:]
	}
	if steps == nil {
		steps = []scheduler.TrailEntry{}
	}
	raw, err := json.MarshalIndent(map[string]any{"ok": true, "steps": steps, "cursor": encodeTailCursor(next)}, "", "  ")
	return string(raw), err
}

func encodeTailCursor(c map[scheduler.JobID]int64) string {
	raw, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(raw)
}

// decodeTailCursor reads a cursor a reply handed out; nil for none.
func decodeTailCursor(s string) (map[scheduler.JobID]int64, error) {
	if s = strings.TrimSpace(s); s == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	var c map[scheduler.JobID]int64
	if err == nil {
		err = json.Unmarshal(raw, &c)
	}
	if err != nil || c == nil {
		return nil, errors.New("bot tail: the cursor is not one a previous reply returned; call tail without it to start over")
	}
	return c, nil
}

// JobTrail implements plugins.SchedulerTrailReader: the trail of any job
// the caller can see.
func (a *schedulerPluginAdapter) JobTrail(ctx context.Context, owner plugins.SchedulerOwner, inputJSON string) (string, error) {
	var in struct {
		ID   string   `json:"id"`
		Name string   `json:"name"`
		Runs looseInt `json:"runs"`
	}
	if strings.TrimSpace(inputJSON) != "" {
		if err := json.Unmarshal([]byte(inputJSON), &in); err != nil {
			return "", fmt.Errorf("scheduler trail: %w", err)
		}
	}
	ref := firstNonEmptyString(in.ID, in.Name)
	if ref == "" {
		return "", errors.New("scheduler trail: id is required (the job id, its name, or the start of its id)")
	}
	out, err := botReply(a.QueryJob(ctx, owner, jobRef(ref)))
	if err != nil {
		return "", err
	}
	if out.Job == nil {
		return "", fmt.Errorf("scheduler trail: no job matches %q", ref)
	}
	runs := int(in.Runs)
	if runs <= 0 {
		runs = botTrailDefaultRuns
	}
	entries, _, err := a.cli.botTrails().Read(out.Job.ID)
	if err != nil {
		return "", err
	}
	list := scheduler.LastRuns(scheduler.GroupTrail(entries), runs)
	if list == nil {
		list = []scheduler.TrailRun{}
	}
	raw, err := json.MarshalIndent(map[string]any{"ok": true, "job_id": out.Job.ID, "name": out.Job.Name, "runs": list}, "", "  ")
	return string(raw), err
}
