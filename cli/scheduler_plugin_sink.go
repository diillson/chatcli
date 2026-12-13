/*
 * ChatCLI - Scheduler: delivering a result to a plugin
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * The built-in sinks cover files, HTTP and a few databases. For anything
 * else — another database, a queue, a ticket system — the result can go
 * to a plugin: "plugin:<name>" or "plugin:<name>:<argument>".
 *
 * The contract is one call per result:
 *
 *   <plugin> deliver --target <argument> --record <the record as JSON>
 *
 * The plugin stores the record however it likes and exits 0. Anything
 * else is a failed delivery, and what the plugin printed is the reason.
 *
 * Only an installed executable plugin can be a sink. A builtin tool or
 * an MCP tool cannot: those act on the session, and a delivery target
 * must not be a way to call them with nobody watching.
 */
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/diillson/chatcli/cli/plugins"
	"github.com/diillson/chatcli/cli/scheduler"
)

// pluginSink is the scheduler.Sink that hands a result to a plugin.
type pluginSink struct {
	// lookup finds a plugin by its name with the @.
	lookup func(name string) (plugins.Plugin, bool)
}

// registerPluginSink makes "plugin:" targets available to the scheduler
// of this process.
func (cli *ChatCLI) registerPluginSink() {
	scheduler.RegisterSink(pluginSink{lookup: func(name string) (plugins.Plugin, bool) {
		if cli.pluginManager == nil {
			return nil, false
		}
		return cli.pluginManager.GetPlugin(name)
	}})
}

// Schemes implements scheduler.Sink.
func (pluginSink) Schemes() []string { return []string{"plugin"} }

var pluginSinkName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// pluginSinkParts splits "plugin:<name>[:<argument>]".
func pluginSinkParts(target string) (name, arg string, err error) {
	rest := strings.TrimPrefix(strings.TrimSpace(target), "plugin:")
	name, arg, _ = strings.Cut(rest, ":")
	name = strings.TrimPrefix(strings.TrimSpace(name), "@")
	if !pluginSinkName.MatchString(name) {
		return "", "", errors.New(`a plugin target is "plugin:<name>" or "plugin:<name>:<argument>"`)
	}
	return name, arg, nil
}

// find returns the executable plugin called name.
func (s pluginSink) find(name string) (plugins.Plugin, error) {
	p, ok := s.lookup("@" + name)
	if !ok || p == nil {
		return nil, fmt.Errorf("no plugin named @%s is installed (see /plugin list)", name)
	}
	// An installed plugin is a file on disk. Builtin tools and tools of
	// other origins name no file, and are never a target.
	if !filepath.IsAbs(p.Path()) {
		return nil, fmt.Errorf("@%s is a builtin tool, not an installed plugin: it cannot be a delivery target", name)
	}
	return p, nil
}

// Check implements scheduler.Sink.
func (s pluginSink) Check(target string) (string, error) {
	name, arg, err := pluginSinkParts(target)
	if err != nil {
		return "", err
	}
	if _, err := s.find(name); err != nil {
		return "", err
	}
	if arg == "" {
		return "plugin:" + name, nil
	}
	return "plugin:" + name + ":" + arg, nil
}

// Deliver implements scheduler.Sink.
func (s pluginSink) Deliver(ctx context.Context, target string, _ []string, rec scheduler.DeliveryRecord) error {
	name, arg, err := pluginSinkParts(target)
	if err != nil {
		return err
	}
	p, err := s.find(name)
	if err != nil {
		return err
	}
	record, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	out, err := p.Execute(ctx, []string{"deliver", "--target", arg, "--record", string(record)})
	if err != nil {
		reason := oneLine(out, 200)
		if reason == "" {
			reason = oneLine(err.Error(), 200)
		}
		return fmt.Errorf("@%s refused the result: %s", name, reason)
	}
	return nil
}
