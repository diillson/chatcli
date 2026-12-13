/*
 * ChatCLI - Scheduler: the session tools and the chat delivery of a job
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * A scheduled agent run starts with the engine's own tools (files, search,
 * shell, git). A job can grant it more: builtin tools and the tools of the
 * MCP servers this process is connected to. The grant is a list of names
 * stored on the job; this file turns the names into the tools this process
 * really has, at the moment the job fires.
 *
 * A name that resolves to nothing fails the run before the model is
 * called: a job built around an MCP server that is not connected would
 * otherwise "succeed" with an answer made up without it.
 */
package cli

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/diillson/chatcli/cli/agent/workers"
	"github.com/diillson/chatcli/cli/scheduler"
)

// jobMCPTool is what resolving a grant needs to know about an MCP tool.
type jobMCPTool struct {
	Name   string // as the server names it
	Server string
}

// mcpProxyPrefix is how an MCP tool is exposed to a model.
const mcpProxyPrefix = "mcp_"

// resolveJobToolGrants turns the names a job grants into canonical tool
// grants this process can serve, in a stable order, and lists the names
// that resolve to nothing. Accepted names:
//
//	mcp, mcp:*            every MCP tool
//	mcp:<server>          every tool of one MCP server
//	mcp_<tool>            one MCP tool
//	@name, name           one builtin tool
func resolveJobToolGrants(names []string, mcpTools []jobMCPTool, hasBuiltin func(string) bool) (grants, missing []string) {
	seen := map[string]bool{}
	add := func(g string) {
		if !seen[g] {
			seen[g] = true
			grants = append(grants, g)
		}
	}
	byServer := func(server string) []string {
		var out []string
		for _, t := range mcpTools {
			if server == "" || strings.EqualFold(t.Server, server) {
				out = append(out, mcpProxyPrefix+t.Name)
			}
		}
		sort.Strings(out)
		return out
	}
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		lower := strings.ToLower(name)
		switch {
		case lower == "mcp" || lower == "mcp:*" || lower == "mcp_*":
			all := byServer("")
			if len(all) == 0 {
				missing = append(missing, name)
			}
			for _, g := range all {
				add(g)
			}
		case strings.HasPrefix(lower, "mcp:"):
			of := byServer(strings.TrimSpace(name[len("mcp:"):]))
			if len(of) == 0 {
				missing = append(missing, name)
			}
			for _, g := range of {
				add(g)
			}
		case strings.HasPrefix(lower, mcpProxyPrefix):
			found := false
			for _, t := range mcpTools {
				if strings.EqualFold(mcpProxyPrefix+t.Name, name) {
					add(mcpProxyPrefix + t.Name)
					found = true
				}
			}
			if !found {
				missing = append(missing, name)
			}
		default:
			// NormalizePluginGrant drops the tools a worker may never be
			// granted (they belong to the interactive loop).
			canon := workers.NormalizePluginGrant([]string{name})
			if len(canon) == 0 || !hasBuiltin(canon[0]) {
				missing = append(missing, name)
				continue
			}
			add(canon[0])
		}
	}
	return grants, missing
}

// jobToolGrants resolves the tools the job running under ctx grants to
// its agent run.
func (b *schedulerBridge) jobToolGrants(ctx context.Context) ([]string, error) {
	names := scheduler.JobToolsFrom(ctx)
	if len(names) == 0 {
		return nil, nil
	}
	var mcpTools []jobMCPTool
	if b.cli.mcpManager != nil {
		for _, t := range b.cli.mcpManager.VisibleTools() {
			mcpTools = append(mcpTools, jobMCPTool{Name: t.Name, Server: t.ServerName})
		}
	}
	hasBuiltin := func(name string) bool {
		if b.cli.pluginManager == nil {
			return false
		}
		_, ok := b.cli.pluginManager.GetPlugin(name)
		return ok
	}
	grants, missing := resolveJobToolGrants(names, mcpTools, hasBuiltin)
	if len(missing) > 0 {
		return nil, fmt.Errorf("scheduler: the job grants tools this process does not have: %s "+
			"(is the MCP server connected here? builtin tools are listed by /plugin list)",
			strings.Join(missing, ", "))
	}
	return grants, nil
}

// deliveryPromptHint tells a run whose answer is sent to a chat to write
// it as that message, and how to stay quiet.
func deliveryPromptHint(d *scheduler.Delivery) string {
	if d == nil || len(d.Targets) == 0 {
		return ""
	}
	return "## DELIVERY\nYour final answer is sent to the user as a chat message (" +
		strings.Join(d.Targets, ", ") + "). Write it as that message: the result first, plain text, " +
		"no preamble about what you are going to do. If there is nothing worth telling the user this time, " +
		"answer with exactly " + scheduler.SilentMarker + " and nothing is sent."
}

// recallPromptBlock shows a run the job's previous results, so a
// recurring job can tell what is new and need not repeat itself.
func recallPromptBlock(notes []scheduler.RecallNote) string {
	if len(notes) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## YOUR PREVIOUS RUNS\nThis task runs on a schedule. These are the results of your last runs, oldest first. " +
		"Use them to tell what changed since then and to avoid repeating what you already reported.\n")
	for _, n := range notes {
		fmt.Fprintf(&b, "\n### %s (%s)\n%s\n", n.At.Format("2006-01-02 15:04 MST"), n.Outcome, n.Text)
	}
	return b.String()
}

// DeliverMessage implements scheduler.Deliverer through the gateway's
// platform adapters, the same path the @send tool takes.
func (b *schedulerBridge) DeliverMessage(ctx context.Context, target, text string) error {
	_, err := (&sendPluginAdapter{cli: b.cli}).Send(ctx, target, text)
	return err
}
