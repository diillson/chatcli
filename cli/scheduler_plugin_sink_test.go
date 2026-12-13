/*
 * ChatCLI - Scheduler: delivering a result to a plugin
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/diillson/chatcli/cli/plugins"
	"github.com/diillson/chatcli/cli/scheduler"
)

// storePlugin stands for a plugin a person wrote to reach their own
// database.
type storePlugin struct {
	path string
	args [][]string
	fail bool
}

func (p *storePlugin) Name() string        { return "@store" }
func (p *storePlugin) Description() string { return "" }
func (p *storePlugin) Usage() string       { return "" }
func (p *storePlugin) Version() string     { return "1.0.0" }
func (p *storePlugin) Path() string        { return p.path }
func (p *storePlugin) Schema() string      { return "" }
func (p *storePlugin) Execute(_ context.Context, args []string) (string, error) {
	p.args = append(p.args, args)
	if p.fail {
		return "table  orders\nis locked", errors.New("exit status 3")
	}
	return "stored", nil
}
func (p *storePlugin) ExecuteWithStream(ctx context.Context, args []string, _ func(string)) (string, error) {
	return p.Execute(ctx, args)
}

func TestResultIsDeliveredToAPlugin(t *testing.T) {
	store := &storePlugin{path: "/plugins/store"}
	builtin := &storePlugin{path: plugins.NewBuiltinCoderPlugin().Path()}
	sink := pluginSink{lookup: func(name string) (plugins.Plugin, bool) {
		switch name {
		case "@store":
			return store, true
		case "@coder":
			return builtin, true
		case "@real":
			// The real builtin, as the plugin manager holds it.
			return plugins.NewBuiltinCoderPlugin(), true
		}
		return nil, false
	}}
	if got, err := sink.Check(" plugin:@store:postgres://reports/results "); err != nil || got != "plugin:store:postgres://reports/results" {
		t.Fatalf("a plugin with its argument: %q, %v", got, err)
	}
	if got, err := sink.Check("plugin:store"); err != nil || got != "plugin:store" {
		t.Fatalf("a plugin alone: %q, %v", got, err)
	}
	for target, why := range map[string]string{
		"plugin:":          "plugin:<name>",
		"plugin:../x":      "plugin:<name>",
		"plugin:missing":   "no plugin named @missing",
		"plugin:coder:run": "builtin tool",
		"plugin:real:exec": "builtin tool",
	} {
		if _, err := sink.Check(target); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s must be refused (%s), got %v", target, why, err)
		}
	}
	rec := scheduler.DeliveryRecord{Job: "digest", Run: "r1", Outcome: scheduler.OutcomeSuccess, Result: "3 open PRs", FinishedAt: time.Unix(1, 0)}
	ctx := context.Background()
	if err := sink.Deliver(ctx, "plugin:store:postgres://reports/results", nil, rec); err != nil {
		t.Fatal(err)
	}
	got := store.args[0]
	var sent scheduler.DeliveryRecord
	if len(got) != 5 || got[0] != "deliver" || got[1] != "--target" || got[2] != "postgres://reports/results" || got[3] != "--record" ||
		json.Unmarshal([]byte(got[4]), &sent) != nil || sent.Job != "digest" || sent.Result != "3 open PRs" {
		t.Fatalf("the plugin is called with the target and the record: %q", got)
	}
	store.fail = true
	err := sink.Deliver(ctx, "plugin:store", nil, rec)
	if err == nil || !strings.Contains(err.Error(), "@store refused the result: table orders is locked") {
		t.Errorf("what the plugin printed is the reason: %v", err)
	}
	if err := sink.Deliver(ctx, "plugin:coder", nil, rec); err == nil || len(builtin.args) != 0 {
		t.Errorf("a builtin tool is never run as a target: %v", err)
	}
	if err := sink.Deliver(ctx, "plugin:", nil, rec); err == nil {
		t.Error("a target with no name is refused when sending too")
	}

	// The session registers it: "plugin:" is a target like the others.
	c, _ := botSession(t)
	c.registerPluginSink()
	if !scheduler.IsSinkTarget("plugin:store") {
		t.Error("plugin: must be a registered sink")
	}
	if _, err := scheduler.NormalizeDelivery([]string{"plugin:not-installed"}, ""); err == nil {
		t.Error("a plugin that is not installed is refused when the job is created")
	}
}
