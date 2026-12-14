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
//	--recall N (alias --memory)            previous results shown to the run
//	--i-know / --no-i-know, --notify / --no-notify
//	--keep-going / --no-keep-going         survive a failed run, or not
func parseJobPatchArgs(args []string) (scheduler.JobPatch, error) {
	return parseJobPatchFlags("/jobs edit", args)
}

// parseJobPatchFlags is parseJobPatchArgs for the command named cmd
// (/jobs edit, /bot create, /bot edit share the flags).
func parseJobPatchFlags(cmd string, args []string) (scheduler.JobPatch, error) {
	var p scheduler.JobPatch
	str := func(s string) *string { return &s }
	flag := func(b bool) *bool { return &b }
	appendTo := func(dst **scheduler.FlexStrings, v string) {
		if *dst == nil {
			*dst = &scheduler.FlexStrings{}
		}
		**dst = append(**dst, v)
	}
	provider := ""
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
			return p, fmt.Errorf("%s", i18n.T("scheduler.jobs.edit_unknown_flag", cmd, name))
		}
		if i+1 >= len(args) {
			return p, fmt.Errorf("%s", i18n.T("scheduler.jobs.edit_flag_value", cmd, name))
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
		case "--deliver-header":
			appendTo(&p.DeliverHeaders, val)
		case "--timeout":
			p.Timeout = str(val)
		case "--model", "--provider", "--fallback":
			provider = patchModelFlag(&p, provider, name, val)
		case "--until", "--ends":
			p.Ends = str(val)
		case "--max-retries", "--recall", "--memory", "--max-runs":
			n, err := strconv.Atoi(val)
			if err != nil || n < 0 {
				return p, fmt.Errorf("%s", i18n.T("scheduler.jobs.edit_whole_number", cmd, name, val))
			}
			switch name {
			case "--max-retries":
				p.MaxRetries = &n
			case "--max-runs":
				p.MaxRuns = &n
			default:
				p.Recall = &n
			}
		}
	}
	return p, qualifyPatchModel(cmd, &p, provider)
}

// patchModelFlag stores --model and --fallback on the patch and returns
// the provider named by --provider so far.
func patchModelFlag(p *scheduler.JobPatch, provider, name, val string) string {
	switch name {
	case "--model":
		p.Model = &val
	case "--provider":
		return strings.TrimSpace(val)
	case "--fallback":
		if p.Fallback == nil {
			p.Fallback = &scheduler.FlexStrings{}
		}
		*p.Fallback = append(*p.Fallback, val)
	}
	return provider
}

// qualifyPatchModel folds --provider into --model: "PROVIDER:model" is how
// a model is pinned to one provider everywhere else.
func qualifyPatchModel(cmd string, p *scheduler.JobPatch, provider string) error {
	if provider == "" {
		return nil
	}
	if p.Model == nil || strings.TrimSpace(*p.Model) == "" || strings.Contains(*p.Model, ":") {
		return fmt.Errorf("%s", i18n.T("scheduler.jobs.edit_provider_needs_model", cmd))
	}
	qualified := provider + ":" + strings.TrimSpace(*p.Model)
	p.Model = &qualified
	return nil
}

// jobEditValueFlags are the /jobs edit flags that take a value.
var jobEditValueFlags = map[string]bool{
	"--when": true, "--cron": true, "--every": true, "--do": true, "--description": true,
	"--tools": true, "--skill": true, "--deliver": true, "--deliver-on": true, "--deliver-header": true,
	"--timeout": true, "--max-retries": true, "--recall": true, "--memory": true,
	"--model": true, "--provider": true, "--fallback": true,
	"--until": true, "--ends": true, "--max-runs": true,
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
