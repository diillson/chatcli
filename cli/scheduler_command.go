/*
 * ChatCLI - scheduler_command.go
 *
 * Top-level command handlers for /schedule, /wait, /jobs and the agent
 * tool adapters. Routes to either the in-process scheduler or the
 * remote daemon, transparently.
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

// handleScheduleCommand implements /schedule …
func (cli *ChatCLI) handleScheduleCommand(ctx context.Context, input string) {
	if !cli.schedulerEnabled() {
		fmt.Println(colorize("  "+i18n.T("scheduler.disabled"), ColorYellow))
		return
	}
	args, err := tokenizeSchedulerInput(strings.TrimPrefix(input, "/schedule"))
	if err != nil {
		fmt.Println(colorize("  ❌ "+err.Error(), ColorRed))
		return
	}
	if len(args) == 0 {
		cli.printScheduleUsage()
		return
	}
	if args[0] == "help" {
		cli.printScheduleUsage()
		return
	}
	in, err := parseScheduleArgs(args)
	if err != nil {
		fmt.Println(colorize("  ❌ "+err.Error(), ColorRed))
		cli.printScheduleUsage()
		return
	}
	owner := cli.currentSchedulerOwner()
	ctx = withProcOwnerJobTag(ctx)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if cli.schedulerRemote != nil {
		out, err := cli.schedulerRemote.Enqueue(ctx, owner, in)
		if err != nil {
			fmt.Println(colorize("  ❌ "+err.Error(), ColorRed))
			return
		}
		if !out.OK {
			fmt.Println(colorize("  ❌ "+out.Error, ColorRed))
			return
		}
		cli.jobNotices.own(out.JobID)
		fmt.Println(colorize("  ✔ "+i18n.T("scheduler.created", out.JobID, in.Name), ColorGreen))
		return
	}

	adapter := scheduler.NewToolAdapter(cli.scheduler)
	raw := mustJSON(in)
	res, _ := adapter.ScheduleJob(ctx, owner, raw)
	var out scheduler.ToolOutput
	_ = jsonDecode(res, &out)
	if !out.OK {
		fmt.Println(colorize("  ❌ "+out.Error, ColorRed))
		return
	}
	cli.jobNotices.own(out.JobID)
	fmt.Println(colorize("  ✔ "+i18n.T("scheduler.created", out.JobID, in.Name), ColorGreen))
}

// handleJobsCommand implements /jobs …
func (cli *ChatCLI) handleJobsCommand(ctx context.Context, input string) {
	if !cli.schedulerEnabled() {
		fmt.Println(colorize("  "+i18n.T("scheduler.disabled"), ColorYellow))
		return
	}
	args, err := tokenizeSchedulerInput(strings.TrimPrefix(input, "/jobs"))
	if err != nil {
		fmt.Println(colorize("  ❌ "+err.Error(), ColorRed))
		return
	}
	if len(args) == 0 {
		args = []string{"list"}
	}
	switch args[0] {
	case "help":
		cli.printJobsUsage()
	case "list":
		cli.jobsList(ctx, args[1:])
	case "show":
		cli.jobsShow(ctx, args[1:])
	case "tree":
		cli.jobsTree(ctx, args[1:])
	case "cancel":
		cli.jobsCancel(ctx, args[1:])
	case "pause":
		cli.jobsPause(ctx, args[1:])
	case "resume":
		cli.jobsResume(ctx, args[1:])
	case "logs":
		cli.jobsLogs(ctx, args[1:])
	case "trail":
		cli.jobsTrail(ctx, args[1:])
	case "edit", "update", "set":
		cli.jobsEdit(ctx, args[1:])
	case "run", "run-now", "fire":
		cli.jobsRun(ctx, args[1:])
	case "wait", "follow", "attach":
		cli.jobsWait(ctx, args[1:])
	case "history":
		cli.jobsList(ctx, []string{"--all"})
	case "daemon":
		cli.jobsDaemon(ctx, args[1:])
	case "gc":
		cli.jobsGC(ctx)
	case "clear", "clean", "prune":
		cli.jobsClear(ctx, args[1:])
	default:
		fmt.Println(colorize("  "+i18n.T("scheduler.jobs.unknown", args[0]), ColorYellow))
		cli.printJobsUsage()
	}
}

// ─── /jobs subcommands ────────────────────────────────────────

func (cli *ChatCLI) jobsList(ctx context.Context, args []string) {
	filter := scheduler.ListFilter{}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--all":
			filter.IncludeTerminal = true
		case "--status":
			if i+1 < len(args) {
				filter.Statuses = append(filter.Statuses, scheduler.JobStatus(args[i+1]))
				i++
			}
		case "--owner":
			if i+1 < len(args) {
				owner := scheduler.Owner{Kind: scheduler.OwnerKind(args[i+1])}
				if owner.Kind == "me" {
					owner = cli.currentSchedulerOwner()
				}
				filter.Owner = &owner
				i++
			}
		case "--tag":
			if i+1 < len(args) {
				filter.Tag = args[i+1]
				i++
			}
		case "--name":
			if i+1 < len(args) {
				filter.NameSubstr = args[i+1]
				i++
			}
		}
	}
	summaries := cli.schedulerList(ctx, filter)
	fmt.Println(scheduler.RenderList(summaries))
}

func (cli *ChatCLI) jobsShow(ctx context.Context, args []string) {
	if len(args) == 0 {
		fmt.Println(colorize("  "+i18n.T("scheduler.jobs.show_usage"), ColorYellow))
		return
	}
	id, refMsg := cli.resolveJobRef(ctx, args[0])
	if refMsg != "" {
		fmt.Println(colorize("  "+refMsg, ColorYellow))
		return
	}
	j := cli.schedulerQuery(ctx, id)
	if j == nil {
		fmt.Println(colorize("  "+i18n.T("scheduler.jobs.not_found", id), ColorYellow))
		return
	}
	fmt.Println(scheduler.RenderShow(j))
}

func (cli *ChatCLI) jobsTree(ctx context.Context, _ []string) {
	summaries := cli.schedulerList(ctx, scheduler.ListFilter{IncludeTerminal: true})
	jobs := make([]*scheduler.Job, 0, len(summaries))
	for _, s := range summaries {
		if j := cli.schedulerQuery(ctx, s.ID); j != nil {
			jobs = append(jobs, j)
		}
	}
	out := scheduler.RenderTree(jobs)
	if out == "" {
		fmt.Println(colorize("  "+i18n.T("scheduler.jobs.empty"), ColorGray))
		return
	}
	fmt.Println(out)
}

func (cli *ChatCLI) jobsCancel(ctx context.Context, args []string) {
	if len(args) == 0 {
		fmt.Println(colorize("  "+i18n.T("scheduler.jobs.cancel_usage"), ColorYellow))
		return
	}
	id, refMsg := cli.resolveJobRef(ctx, args[0])
	if refMsg != "" {
		fmt.Println(colorize("  "+refMsg, ColorYellow))
		return
	}
	reason := "user-cancelled"
	if len(args) > 1 {
		reason = strings.Join(args[1:], " ")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var err error
	if cli.schedulerRemote != nil {
		err = cli.schedulerRemote.Cancel(ctx, cli.currentSchedulerOwner(), id, reason)
	} else {
		err = cli.scheduler.Cancel(id, reason, cli.currentSchedulerOwner())
	}
	if err != nil {
		fmt.Println(colorize("  ❌ "+err.Error(), ColorRed))
		return
	}
	fmt.Println(colorize("  ✔ "+i18n.T("scheduler.jobs.cancelled", id), ColorGreen))
}

func (cli *ChatCLI) jobsPause(ctx context.Context, args []string) {
	if len(args) == 0 {
		fmt.Println(colorize("  "+i18n.T("scheduler.jobs.pause_usage"), ColorYellow))
		return
	}
	id, refMsg := cli.resolveJobRef(ctx, args[0])
	if refMsg != "" {
		fmt.Println(colorize("  "+refMsg, ColorYellow))
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var err error
	if cli.schedulerRemote != nil {
		err = cli.schedulerRemote.Pause(ctx, cli.currentSchedulerOwner(), id, "user-paused")
	} else {
		err = cli.scheduler.Pause(id, "user-paused", cli.currentSchedulerOwner())
	}
	if err != nil {
		fmt.Println(colorize("  ❌ "+err.Error(), ColorRed))
		return
	}
	fmt.Println(colorize("  ✔ "+i18n.T("scheduler.jobs.paused", id), ColorGreen))
}

func (cli *ChatCLI) jobsResume(ctx context.Context, args []string) {
	if len(args) == 0 {
		fmt.Println(colorize("  "+i18n.T("scheduler.jobs.resume_usage"), ColorYellow))
		return
	}
	id, refMsg := cli.resolveJobRef(ctx, args[0])
	if refMsg != "" {
		fmt.Println(colorize("  "+refMsg, ColorYellow))
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var err error
	if cli.schedulerRemote != nil {
		err = cli.schedulerRemote.Resume(ctx, cli.currentSchedulerOwner(), id)
	} else {
		err = cli.scheduler.Resume(id, cli.currentSchedulerOwner())
	}
	if err != nil {
		fmt.Println(colorize("  ❌ "+err.Error(), ColorRed))
		return
	}
	fmt.Println(colorize("  ✔ "+i18n.T("scheduler.jobs.resumed", id), ColorGreen))
}

func (cli *ChatCLI) jobsLogs(ctx context.Context, args []string) {
	if len(args) == 0 {
		fmt.Println(colorize("  "+i18n.T("scheduler.jobs.logs_usage"), ColorYellow))
		return
	}
	id, refMsg := cli.resolveJobRef(ctx, args[0])
	if refMsg != "" {
		fmt.Println(colorize("  "+refMsg, ColorYellow))
		return
	}
	j := cli.schedulerQuery(ctx, id)
	if j == nil {
		fmt.Println(colorize("  "+i18n.T("scheduler.jobs.not_found", id), ColorYellow))
		return
	}
	if len(j.History) == 0 {
		fmt.Println(colorize("  "+i18n.T("scheduler.jobs.logs_empty"), ColorGray))
		return
	}
	// Render history with a cycle separator so recurring jobs don't
	// look like one big blur. Cycle 0 = non-recurring (no separator).
	// Within a cycle, attempts (retries) print indented under the
	// cycle header so the relation is obvious.
	prevCycle := -1
	for _, h := range j.History {
		if h.CycleNum > 0 && h.CycleNum != prevCycle {
			fmt.Println(colorize("  "+i18n.T("scheduler.jobs.cycle_header", h.CycleNum), ColorCyan))
			prevCycle = h.CycleNum
		}
		header := fmt.Sprintf("  #%d %s %s (%s)", h.AttemptNum, h.StartedAt.Format(time.RFC3339), h.Outcome, h.Duration)
		if h.CycleNum > 0 {
			// Indent attempts under their cycle header.
			header = "    #" + strconv.Itoa(h.AttemptNum) + " " + h.StartedAt.Format(time.RFC3339) + " " + string(h.Outcome) + " (" + h.Duration.String() + ")"
		}
		fmt.Println(header)
		pref := "      "
		if h.CycleNum == 0 {
			pref = "    "
		}
		if h.Model != "" {
			fmt.Println(colorize(indent(pref, i18n.T("scheduler.jobs.model_prefix")+h.Model), ColorGray))
		}
		if h.Transcript != "" {
			fmt.Println(colorize(indent(pref, i18n.T("bot.logs.transcript")), ColorGray))
			fmt.Println(colorize(indent(pref+"  ", h.Transcript), ColorGray))
			fmt.Println(colorize(indent(pref, i18n.T("bot.logs.answer")), ColorGray))
		}
		if h.Output != "" {
			fmt.Println(colorize(indent(pref, h.Output), ColorGray))
		}
		if h.Error != "" {
			fmt.Println(colorize(indent(pref, i18n.T("scheduler.jobs.err_prefix")+h.Error), ColorRed))
		}
		if h.ConditionDetails != "" {
			fmt.Println(colorize(indent(pref, i18n.T("scheduler.jobs.cond_prefix")+h.ConditionDetails), ColorGray))
		}
		if h.Delivery != "" {
			fmt.Println(colorize(indent(pref, i18n.T("scheduler.jobs.delivery_prefix")+h.Delivery), ColorGray))
		}
	}
}

func (cli *ChatCLI) jobsDaemon(ctx context.Context, args []string) {
	sub := "status"
	if len(args) > 0 {
		sub = strings.ToLower(args[0])
	}
	report := func(msg string, err error) {
		if err != nil {
			fmt.Println(colorize("  ❌ "+err.Error(), ColorRed))
			return
		}
		fmt.Println("  " + msg)
	}
	switch sub {
	case "status":
		fmt.Println(renderSchedulerDaemonStatus(cli.schedulerDaemonState(ctx)))
	case "start":
		report(cli.startSchedulerDaemon(ctx))
	case "stop":
		report(cli.stopSchedulerDaemon(ctx))
	case "restart":
		if _, err := cli.stopSchedulerDaemon(ctx); err != nil {
			report("", err)
			return
		}
		report(cli.startSchedulerDaemon(ctx))
	default:
		fmt.Println(colorize("  "+i18n.T("scheduler.daemon.unknown", sub), ColorYellow))
	}
}

// renderSchedulerDaemonStatus is the text of `/jobs daemon`.
func renderSchedulerDaemonStatus(st SchedulerDaemonStatus) string {
	switch {
	case st.Running && st.Stats != nil:
		model := i18n.T("scheduler.daemon.no_model")
		if st.Stats.Model != "" {
			model = st.Stats.Provider + " / " + st.Stats.Model
		}
		body := "  " + i18n.T("scheduler.daemon.status_header") + "\n" +
			i18n.T("scheduler.daemon.status_body", st.Socket, st.Stats.Uptime, st.Stats.JobsActive,
				st.Stats.QueueDepth, st.Stats.Connections, model)
		if st.Stats.WantedModel != "" {
			key := "scheduler.daemon.wanted_build_failed"
			if st.Stats.WantedWhy == scheduler.ModelDriftProviderMissing {
				key = "scheduler.daemon.wanted_provider_missing"
			}
			body += "\n" + colorize("  "+i18n.T(key, st.Stats.WantedProvider, st.Stats.WantedModel), ColorYellow)
		}
		return body
	case st.Running:
		return "  " + i18n.T("scheduler.daemon.status_header") + " " + st.Socket
	case st.InProcess:
		return "  " + i18n.T("scheduler.daemon.local")
	}
	return colorize("  "+i18n.T("scheduler.daemon.none"), ColorGray)
}

// jobsClear removes terminal jobs from the in-memory store and the WAL
// so /jobs history stops growing forever. Default scope: every terminal
// status. Filter flags narrow the scope:
//
//	--failed        — only failed jobs
//	--succeeded     — only succeeded jobs
//	--cancelled     — only cancelled jobs
//	--timed-out     — only timed-out jobs
//	--status <S>    — repeatable; explicit status list
//	--older-than <D> — only jobs whose UpdatedAt is older than D
//	--name <substr> — only names containing substr (case-insensitive)
//	--mine          — only jobs owned by the current session
//	--yes / -y      — skip the confirmation prompt
//
// Active jobs (pending/running/waiting/paused) are NEVER pruned — use
// /jobs cancel <id> to stop them first.
func (cli *ChatCLI) jobsClear(ctx context.Context, args []string) {
	if cli.scheduler == nil && cli.schedulerRemote == nil {
		fmt.Println(colorize("  "+i18n.T("scheduler.disabled"), ColorYellow))
		return
	}

	var (
		statuses    []scheduler.JobStatus
		olderThan   time.Duration
		nameSubstr  string
		ownerFilter *scheduler.Owner
		skipConfirm bool
	)
	addStatus := func(s scheduler.JobStatus) {
		for _, existing := range statuses {
			if existing == s {
				return
			}
		}
		statuses = append(statuses, s)
	}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--failed":
			addStatus(scheduler.StatusFailed)
		case "--succeeded", "--success", "--completed":
			addStatus(scheduler.StatusCompleted)
		case "--cancelled", "--canceled":
			addStatus(scheduler.StatusCancelled)
		case "--timed-out", "--timedout":
			addStatus(scheduler.StatusTimedOut)
		case "--status":
			if i+1 < len(args) {
				addStatus(scheduler.JobStatus(args[i+1]))
				i++
			}
		case "--older-than":
			if i+1 < len(args) {
				d, err := scheduler.ParseLooseDuration(args[i+1])
				if err != nil {
					fmt.Println(colorize("  ❌ --older-than: "+err.Error(), ColorRed))
					return
				}
				olderThan = d
				i++
			}
		case "--name":
			if i+1 < len(args) {
				nameSubstr = args[i+1]
				i++
			}
		case "--mine":
			o := cli.currentSchedulerOwner()
			ownerFilter = &o
		case "--yes", "-y":
			skipConfirm = true
		default:
			fmt.Println(colorize("  ❌ "+i18n.T("scheduler.jobs.unknown_flag", args[i]), ColorRed))
			return
		}
	}

	// Two-step destructive UX: first call shows what would be removed
	// and instructs the user to re-run with --yes. Second call (with
	// --yes) actually deletes. We do NOT prompt mid-executor for stdin
	// confirmation because go-prompt holds the terminal in raw mode
	// during executor execution — fmt.Scanln / bufio readers there
	// either lock up the terminal or silently swallow keystrokes
	// (reported by user 2026-04-24). The two-step pattern mirrors
	// kubectl/terraform, dodges the stdin race entirely, and stays
	// scriptable (the agent can schedule cleanup with --yes inline).
	previewFilter := scheduler.ListFilter{
		IncludeTerminal: true,
		Statuses:        statuses,
		Owner:           ownerFilter,
		NameSubstr:      nameSubstr,
	}
	preview := cli.schedulerList(ctx, previewFilter)
	preview = filterTerminal(preview, olderThan)
	if len(preview) == 0 {
		fmt.Println(colorize("  "+i18n.T("scheduler.jobs.clear.none"), ColorGray))
		return
	}

	if !skipConfirm {
		desc := jobsClearDescription(statuses, olderThan, nameSubstr, ownerFilter)
		fmt.Println(colorize("  "+i18n.T("scheduler.jobs.clear.preview", len(preview), desc), ColorYellow))
		maxN := 10
		if len(preview) < maxN {
			maxN = len(preview)
		}
		for i := 0; i < maxN; i++ {
			s := preview[i]
			fmt.Printf("    %s  %s  %s\n",
				colorize(string(s.Status), ColorGray),
				colorize(string(s.ID), ColorGray),
				s.Name)
		}
		if len(preview) > maxN {
			fmt.Println(colorize("    "+i18n.T("scheduler.jobs.clear.more", len(preview)-maxN), ColorGray))
		}
		fmt.Println(colorize("  "+i18n.T("scheduler.jobs.clear.rerun"), ColorYellow))
		return
	}

	pruneFilter := scheduler.PruneFilter{
		Statuses:   statuses,
		Owner:      ownerFilter,
		OlderThan:  olderThan,
		NameSubstr: nameSubstr,
	}
	var (
		removed []scheduler.JobID
		err     error
	)
	if cli.schedulerRemote != nil {
		pruneCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		removed, err = cli.schedulerRemote.Prune(pruneCtx, cli.currentSchedulerOwner(), pruneFilter)
	} else {
		removed, err = cli.scheduler.Prune(pruneFilter)
	}
	if err != nil {
		fmt.Println(colorize("  ❌ "+err.Error(), ColorRed))
		return
	}
	fmt.Println(colorize("  ✔ "+i18n.T("scheduler.jobs.clear.removed", len(removed)), ColorGreen))
}

// filterTerminal narrows a List preview to terminal entries that also
// satisfy an OlderThan duration. List() already enforces Statuses /
// Owner / NameSubstr; this is the post-filter for OlderThan since
// PruneFilter handles it but ListFilter doesn't.
func filterTerminal(in []scheduler.JobSummary, olderThan time.Duration) []scheduler.JobSummary {
	out := make([]scheduler.JobSummary, 0, len(in))
	now := time.Now()
	for _, s := range in {
		if !s.Status.IsTerminal() {
			continue
		}
		if olderThan > 0 && now.Sub(s.UpdatedAt) < olderThan {
			continue
		}
		out = append(out, s)
	}
	return out
}

// jobsClearDescription renders a short human-readable filter summary
// for the confirmation prompt.
func jobsClearDescription(statuses []scheduler.JobStatus, olderThan time.Duration, nameSubstr string, owner *scheduler.Owner) string {
	parts := []string{}
	if len(statuses) == 0 {
		parts = append(parts, "all terminal statuses")
	} else {
		labels := make([]string, len(statuses))
		for i, s := range statuses {
			labels[i] = string(s)
		}
		parts = append(parts, "status="+strings.Join(labels, "|"))
	}
	if owner != nil {
		parts = append(parts, fmt.Sprintf("owner=%s:%s", owner.Kind, owner.ID))
	}
	if olderThan > 0 {
		parts = append(parts, "older-than="+olderThan.String())
	}
	if nameSubstr != "" {
		parts = append(parts, "name~="+nameSubstr)
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

func (cli *ChatCLI) jobsGC(ctx context.Context) {
	if cli.schedulerRemote != nil {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		_ = cli.schedulerRemote.Snapshot(ctx)
	} else if cli.scheduler != nil {
		_ = cli.scheduler.Snapshot()
	}
	fmt.Println(colorize("  ✔ "+i18n.T("scheduler.jobs.gc_done"), ColorGreen))
}

// ─── Helpers ──────────────────────────────────────────────────

// Snapshot exposes writeSnapshotNow for the CLI command. Public method
// belongs on *Scheduler; see scheduler.go.
// (The exported wrapper is added for completeness.)

func (cli *ChatCLI) schedulerList(ctx context.Context, filter scheduler.ListFilter) []scheduler.JobSummary {
	if cli.schedulerRemote != nil {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		list, _ := cli.schedulerRemote.List(ctx, filter)
		return list
	}
	if cli.scheduler != nil {
		return cli.scheduler.List(filter)
	}
	return nil
}

func (cli *ChatCLI) schedulerQuery(ctx context.Context, id scheduler.JobID) *scheduler.Job {
	if cli.schedulerRemote != nil {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		j, err := cli.schedulerRemote.Query(ctx, id)
		if err != nil {
			return nil
		}
		return j
	}
	if cli.scheduler != nil {
		j, err := cli.scheduler.Query(id)
		if err != nil {
			return nil
		}
		return j
	}
	return nil
}

// ─── Argument parsers ─────────────────────────────────────────

// scheduleValueFlags are the /schedule flags that take one value and
// store it as is.
var scheduleValueFlags = map[string]func(*scheduler.ToolInput) *string{
	"--when":         func(in *scheduler.ToolInput) *string { return &in.When },
	"--do":           func(in *scheduler.ToolInput) *string { return &in.Do },
	"--wait":         func(in *scheduler.ToolInput) *string { return &in.Until },
	"--until":        func(in *scheduler.ToolInput) *string { return &in.Until },
	"--timeout":      func(in *scheduler.ToolInput) *string { return &in.Timeout },
	"--wait-timeout": func(in *scheduler.ToolInput) *string { return &in.WaitTimeout },
	"--poll":         func(in *scheduler.ToolInput) *string { return &in.PollInterval },
	"--ttl":          func(in *scheduler.ToolInput) *string { return &in.TTL },
	"--description":  func(in *scheduler.ToolInput) *string { return &in.Description },
	"--on-timeout":   func(in *scheduler.ToolInput) *string { return &in.OnTimeout },
}

// parseScheduleArgs reads /schedule CLI flags into a ToolInput. The
// first positional argument is the job name.
func parseScheduleArgs(args []string) (scheduler.ToolInput, error) {
	in := scheduler.ToolInput{Tags: map[string]string{}}
	if len(args) == 0 {
		return in, fmt.Errorf("schedule: missing job name")
	}
	// If the first token is not a flag, take it as the name.
	if !strings.HasPrefix(args[0], "--") {
		in.Name = args[0]
		args = args[1:]
	}
	for i := 0; i < len(args); i++ {
		if target, ok := scheduleValueFlags[args[i]]; ok {
			*target(&in), i = takeString(args, i)
			continue
		}
		ni, handled, err := parseSharedJobFlag("schedule", &in, args, i)
		if err != nil {
			return in, err
		}
		if handled {
			i = ni
			continue
		}
		switch args[i] {
		case "--cron":
			val, ni := takeString(args, i)
			in.When = "cron:" + val
			i = ni
		case "--every":
			val, ni := takeString(args, i)
			in.When = "every " + val
			i = ni
		case "--triggers":
			val, ni := takeString(args, i)
			in.Triggers = append(in.Triggers, val)
			i = ni
		case "--async":
			in.Async = true
		case "--notify":
			// Announce in the terminal when the job (or each cycle of a
			// recurring one) ends. /wait does this by default.
			in.Tags[notifyTag] = "on"
		case "--quiet", "--no-notify":
			in.Tags[notifyTag] = "off"
		default:
			if strings.HasPrefix(args[i], "--") {
				return in, fmt.Errorf("schedule: unknown flag %s", args[i])
			}
			// Bare positional after the name is almost always a quoting
			// mistake (e.g. --do /run X Y instead of --do "/run X Y").
			// Surfacing the offending token lets the user fix it instead
			// of silently dropping it and getting a downstream parse
			// error like "action: cannot parse".
			return in, fmt.Errorf("schedule: unexpected positional %q (did you forget to quote a multi-word value?)", args[i])
		}
	}
	if in.When == "" {
		return in, fmt.Errorf("schedule: --when is required (got %q)", strings.Join(args, " "))
	}
	if in.Do == "" {
		return in, fmt.Errorf("schedule: --do is required")
	}
	return in, nil
}

// parseSharedJobFlag handles the flags /schedule and /wait read the same
// way. handled is false when args[i] is not one of them; ni is the index
// of the last token consumed.
//
//	--max-polls N / --max-retries N   whole, non-negative numbers
//	--depends-on ID                   repeatable
//	--skill NAME                      repeatable: persona skills the headless
//	                                  agent_task run re-resolves at fire time
//	--tag k=v                         repeatable
//	--tools NAME[,NAME]               repeatable: session tools the agent
//	                                  run may call (@websearch, mcp_x,
//	                                  mcp:<server>, mcp)
//	--deliver TARGET                  repeatable: send the result to a chat
//	                                  ("telegram", "slack:C123")
//	--deliver-on MODE                 always | success | failure | change
//	--recall N                        an agent run is shown the job's
//	                                  last N results
//	--keep-going                      a recurring job survives a failed
//	                                  run and fires again at its next time
//	--i-know                          pre-authorize a shell command that
//	                                  would otherwise ask (never a denied one)
func parseSharedJobFlag(cmd string, in *scheduler.ToolInput, args []string, i int) (ni int, handled bool, err error) {
	flag := args[i]
	if flag == "--i-know" {
		in.IKnow = true
		return i, true, nil
	}
	if flag == "--keep-going" {
		in.KeepGoing = true
		return i, true, nil
	}
	switch flag {
	case "--max-polls", "--max-retries", "--depends-on", "--skill", "--tag",
		"--tools", "--deliver", "--deliver-on", "--deliver-header", "--recall", "--model", "--provider", "--fallback",
		"--ends", "--max-runs":
	default:
		return i, false, nil
	}
	if i+1 >= len(args) {
		return i, true, fmt.Errorf("%s: %s needs a value", cmd, flag)
	}
	val := args[i+1]
	switch flag {
	case "--ends":
		in.Ends = val
	case "--max-polls", "--max-retries", "--recall", "--max-runs":
		n, convErr := strconv.Atoi(val)
		if convErr != nil || n < 0 {
			return i, true, fmt.Errorf("%s: %s needs a whole number, got %q", cmd, flag, val)
		}
		switch flag {
		case "--max-polls":
			in.MaxPolls = n
		case "--max-retries":
			in.MaxRetries = n
		case "--max-runs":
			in.MaxRuns = n
		default:
			in.Recall = n
		}
	case "--depends-on":
		in.DependsOn = append(in.DependsOn, val)
	case "--skill":
		if val != "" {
			in.Skills = append(in.Skills, val)
		}
	case "--tag":
		k, v, _ := strings.Cut(val, "=")
		in.Tags[k] = v
	case "--tools":
		in.Tools = append(in.Tools, val)
	case "--deliver":
		in.Deliver = append(in.Deliver, val)
	case "--deliver-on":
		in.DeliverOn = val
	case "--deliver-header":
		in.DeliverHeaders = append(in.DeliverHeaders, val)
	case "--fallback":
		in.Fallback = append(in.Fallback, val)
	case "--model", "--provider":
		in.Model = joinProviderModel(in.Model, flag, val)
	}
	return i + 1, true, nil
}

// joinProviderModel folds --provider and --model, in either order, into
// the one "PROVIDER:model" value a job stores. A provider left without a
// model ("PROVIDER:") is refused when the job is built.
func joinProviderModel(current, flag, val string) string {
	val = strings.TrimSpace(val)
	provider, model, qualified := strings.Cut(current, ":")
	if !qualified {
		provider, model = "", current
	}
	if flag == "--provider" {
		provider = val
	} else {
		model = val
	}
	if provider == "" {
		return model
	}
	return provider + ":" + model
}

func takeString(args []string, i int) (string, int) {
	if i+1 >= len(args) {
		return "", i
	}
	return args[i+1], i + 1
}

// tokenizeSchedulerInput splits a /schedule, /wait, or /jobs argument
// string into tokens while respecting single- and double-quoted spans
// so that flag values like --do "/run X Y" or --tag 'k=v with space'
// arrive as a single token. Backslash escapes the next character inside
// a quoted span; outside quotes it is taken literally.
//
// strings.Fields cannot do this because it splits on every whitespace
// run, which truncates --do "/run X Y" to --do "/run and leaks the
// rest as bare positionals — silently dropping them and producing a
// confusing "action: cannot parse" error downstream.
//
// Returns an error only when a quote is left unterminated, so callers
// can surface a precise message to the user.
func tokenizeSchedulerInput(input string) ([]string, error) {
	var (
		out     []string
		buf     strings.Builder
		inQuote rune // 0 = none, '"' or '\''
		escaped bool
		hasTok  bool
	)
	flush := func() {
		if hasTok {
			out = append(out, buf.String())
			buf.Reset()
			hasTok = false
		}
	}
	for _, r := range input {
		if escaped {
			buf.WriteRune(r)
			hasTok = true
			escaped = false
			continue
		}
		if inQuote != 0 {
			if r == '\\' && inQuote == '"' {
				// Backslash only escapes within double quotes; inside
				// single quotes it is literal (POSIX-ish).
				escaped = true
				continue
			}
			if r == inQuote {
				inQuote = 0
				// An empty "" or '' still counts as a token.
				hasTok = true
				continue
			}
			buf.WriteRune(r)
			hasTok = true
			continue
		}
		switch r {
		case '"', '\'':
			inQuote = r
			hasTok = true
		case '\\':
			escaped = true
		case ' ', '\t', '\n', '\r':
			flush()
		default:
			buf.WriteRune(r)
			hasTok = true
		}
	}
	if inQuote != 0 {
		return nil, fmt.Errorf("unterminated %c-quoted argument", inQuote)
	}
	if escaped {
		return nil, fmt.Errorf("trailing backslash with nothing to escape")
	}
	flush()
	return out, nil
}

func indent(pref, s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for k := range lines {
		lines[k] = pref + lines[k]
	}
	return strings.Join(lines, "\n")
}

// ─── Usage banners ────────────────────────────────────────────

func (cli *ChatCLI) printScheduleUsage() {
	fmt.Println(colorize(i18n.T("scheduler.schedule.usage_header"), ColorCyan+ColorBold))
	fmt.Println("  " + i18n.T("scheduler.schedule.usage_example_1"))
	fmt.Println("  " + i18n.T("scheduler.schedule.usage_example_2"))
	fmt.Println("  " + i18n.T("scheduler.schedule.usage_example_3"))
	fmt.Println("  " + i18n.T("scheduler.schedule.usage_flags"))
	fmt.Println("  " + i18n.T("scheduler.usage_agent_flags"))
	fmt.Println("  " + i18n.T("scheduler.usage_recall_flag"))
}

func (cli *ChatCLI) printWaitUsage() {
	fmt.Println(colorize(i18n.T("scheduler.wait.usage_header"), ColorCyan+ColorBold))
	fmt.Println("  " + i18n.T("scheduler.wait.usage_example_1"))
	fmt.Println("  " + i18n.T("scheduler.wait.usage_example_2"))
	fmt.Println("  " + i18n.T("scheduler.wait.usage_example_3"))
	fmt.Println("  " + i18n.T("scheduler.wait.usage_flags"))
	fmt.Println("  " + i18n.T("scheduler.usage_agent_flags"))
	fmt.Println("  " + i18n.T("scheduler.wait.usage_background"))
}

func (cli *ChatCLI) printJobsUsage() {
	fmt.Println(colorize(i18n.T("scheduler.jobs.usage_header"), ColorCyan+ColorBold))
	fmt.Println("  /jobs list [--all | --status X | --owner Y | --tag k=v | --name N]")
	fmt.Println("  /jobs show <id>")
	fmt.Println("  /jobs tree")
	fmt.Println("  /jobs cancel <id> [reason...]")
	fmt.Println("  /jobs pause <id>")
	fmt.Println("  /jobs resume <id>")
	fmt.Println("  /jobs edit <id> [--when W | --cron C | --every D] [--do A] [--description T] [--tools T | none]")
	fmt.Println("             [--skill S | none] [--deliver TARGET | none] [--deliver-on M] [--deliver-header H | none] [--timeout D] [--max-retries N]")
	fmt.Println("             [--i-know | --no-i-know] [--notify | --no-notify] [--keep-going | --no-keep-going]")
	fmt.Println("  /jobs run <id>")
	fmt.Println("  /jobs logs <id>")
	fmt.Println("  /jobs trail <id> [--runs N]")
	fmt.Println("  /jobs wait <id> [--timeout D]")
	fmt.Println("  /jobs history")
	fmt.Println("  /jobs clear [--failed | --succeeded | --cancelled | --timed-out | --status S | --older-than D | --name N | --mine | --yes]")
	fmt.Println("              (aliases: clean, prune)")
	fmt.Println("  /jobs daemon {status|start|stop|restart}")
	fmt.Println("  /jobs gc")
}

// mustJSON / jsonDecode are tiny wrappers around encoding/json.
func mustJSON(v any) string {
	b, err := marshalJSON(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// marshalJSON is the real marshaller; kept distinct so mustJSON above
// can be unit-tested without importing encoding/json directly here.
var marshalJSON = func(v any) ([]byte, error) {
	return marshalJSONImpl(v)
}

// jsonDecode mirrors marshalJSON for symmetry.
func jsonDecode(raw string, dst any) error {
	return jsonDecodeImpl(raw, dst)
}
