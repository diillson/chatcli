/*
 * ChatCLI - Scheduler: /jobs edit and /jobs run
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

// jobEditTimeout bounds an edit or a run-now round trip to the scheduler.
const jobEditTimeout = 10 * time.Second

// parseJobPatchArgs reads the flags of /jobs edit into a patch. Only the
// flags given change the job.
//
//	--when DSL | --cron EXPR | --every D   new schedule
//	--do ACTION                            new action
//	--description TEXT
//	--tools NAME[,NAME] | none             repeatable
//	--skill NAME | none                    repeatable
//	--deliver TARGET | none                repeatable
//	--deliver-on MODE
//	--timeout D, --max-retries N
//	--i-know / --no-i-know, --notify / --no-notify
//	--keep-going / --no-keep-going         survive a failed run, or not
func parseJobPatchArgs(args []string) (scheduler.JobPatch, error) {
	var p scheduler.JobPatch
	str := func(s string) *string { return &s }
	flag := func(b bool) *bool { return &b }
	appendTo := func(dst **scheduler.FlexStrings, v string) {
		if *dst == nil {
			*dst = &scheduler.FlexStrings{}
		}
		**dst = append(**dst, v)
	}
	for i := 0; i < len(args); i++ {
		name := args[i]
		switch name {
		case "--i-know":
			p.IKnow = flag(true)
			continue
		case "--no-i-know":
			p.IKnow = flag(false)
			continue
		case "--notify":
			p.Notify = flag(true)
			continue
		case "--no-notify":
			p.Notify = flag(false)
			continue
		case "--keep-going":
			p.KeepGoing = flag(true)
			continue
		case "--no-keep-going":
			p.KeepGoing = flag(false)
			continue
		}
		if !jobEditValueFlags[name] {
			return p, fmt.Errorf("%s", i18n.T("scheduler.jobs.edit_unknown_flag", name))
		}
		if i+1 >= len(args) {
			return p, fmt.Errorf("%s", i18n.T("scheduler.jobs.edit_flag_value", name))
		}
		i++
		val := args[i]
		switch name {
		case "--when":
			p.When = str(val)
		case "--cron":
			p.When = str(val)
		case "--every":
			p.When = str("every " + val)
		case "--do":
			p.Do = str(val)
		case "--description":
			p.Description = str(val)
		case "--tools":
			appendTo(&p.Tools, val)
		case "--skill":
			appendTo(&p.Skills, val)
		case "--deliver":
			appendTo(&p.Deliver, val)
		case "--deliver-on":
			p.DeliverOn = str(val)
		case "--timeout":
			p.Timeout = str(val)
		case "--max-retries":
			n, err := strconv.Atoi(val)
			if err != nil || n < 0 {
				return p, fmt.Errorf("%s", i18n.T("scheduler.jobs.edit_whole_number", name, val))
			}
			p.MaxRetries = &n
		}
	}
	return p, nil
}

// jobEditValueFlags are the /jobs edit flags that take a value.
var jobEditValueFlags = map[string]bool{
	"--when": true, "--cron": true, "--every": true, "--do": true, "--description": true,
	"--tools": true, "--skill": true, "--deliver": true, "--deliver-on": true,
	"--timeout": true, "--max-retries": true,
}

// jobsEdit implements /jobs edit <id> [flags].
func (cli *ChatCLI) jobsEdit(ctx context.Context, args []string) {
	if len(args) < 2 {
		fmt.Println(colorize("  "+i18n.T("scheduler.jobs.edit_usage"), ColorYellow))
		return
	}
	id, refMsg := cli.resolveJobRef(ctx, args[0])
	if refMsg != "" {
		fmt.Println(colorize("  "+refMsg, ColorYellow))
		return
	}
	patch, err := parseJobPatchArgs(args[1:])
	if err != nil {
		fmt.Println(colorize("  ❌ "+err.Error(), ColorRed))
		return
	}
	patch.ID = string(id)
	ctx, cancel := context.WithTimeout(ctx, jobEditTimeout)
	defer cancel()
	var job *scheduler.Job
	if cli.schedulerRemote != nil {
		job, err = cli.schedulerRemote.Update(ctx, cli.currentSchedulerOwner(), patch)
	} else {
		job, err = cli.scheduler.Update(id, patch, cli.currentSchedulerOwner())
	}
	if err != nil {
		fmt.Println(colorize("  ❌ "+err.Error(), ColorRed))
		return
	}
	fmt.Println(colorize("  ✔ "+i18n.T("scheduler.jobs.edited", job.Name), ColorGreen))
	fmt.Print(indent("  ", strings.TrimRight(scheduler.RenderShow(job), "\n")) + "\n")
}

// jobsRun implements /jobs run <id>: fire a queued job now.
func (cli *ChatCLI) jobsRun(ctx context.Context, args []string) {
	if len(args) == 0 {
		fmt.Println(colorize("  "+i18n.T("scheduler.jobs.run_usage"), ColorYellow))
		return
	}
	id, refMsg := cli.resolveJobRef(ctx, args[0])
	if refMsg != "" {
		fmt.Println(colorize("  "+refMsg, ColorYellow))
		return
	}
	ctx, cancel := context.WithTimeout(ctx, jobEditTimeout)
	defer cancel()
	var (
		job *scheduler.Job
		err error
	)
	if cli.schedulerRemote != nil {
		job, err = cli.schedulerRemote.RunNow(ctx, cli.currentSchedulerOwner(), id)
	} else {
		job, err = cli.scheduler.RunNow(id, cli.currentSchedulerOwner())
	}
	if err != nil {
		fmt.Println(colorize("  ❌ "+err.Error(), ColorRed))
		return
	}
	fmt.Println(colorize("  ✔ "+i18n.T("scheduler.jobs.run_now", job.Name, string(job.ID)), ColorGreen))
}
