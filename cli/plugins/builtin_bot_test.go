/*
 * ChatCLI - Builtin @bot tool tests
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package plugins

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// fakeBotAdapter is fakeAdapter plus the SchedulerBotManager capability.
type fakeBotAdapter struct {
	fakeAdapter
	calls []string
}

func (f *fakeBotAdapter) BotCommand(_ context.Context, verb, in string) (string, error) {
	f.calls = append(f.calls, verb+" "+in)
	return `{"ok":true}`, nil
}

func TestBotToolReachesTheSameOperationInEveryShape(t *testing.T) {
	prev := currentSchedulerAdapter()
	f := &fakeBotAdapter{}
	SetSchedulerAdapter(f)
	t.Cleanup(func() { SetSchedulerAdapter(prev) })
	p := NewBuiltinBotPlugin()
	ctx := context.Background()

	for _, tc := range []struct {
		args     []string
		want     []string // substrings of the call the adapter must receive
		readOnly bool
	}{
		{[]string{`{"cmd":"create","args":{"name":"pr-digest","when":"0 9 * * 1-5","instructions":"list the PRs","tools":["mcp:github"],"deliver":"telegram"}}`},
			[]string{"create ", `"name":"pr-digest"`, `"when":"0 9 * * 1-5"`, `"instructions":"list the PRs"`, `"tools":["mcp:github"]`}, false},
		// The words a model reaches for.
		{[]string{`{"action":"new","bot":"watch","every":"30m","task":"report the price","send_to":"slack:C1","deliver-on":"change","memory":5}`},
			[]string{"create ", `"name":"watch"`, `"when":"every 30m"`, `"instructions":"report the price"`, `"deliver":"slack:C1"`, `"deliver_on":"change"`, `"recall":5`}, false},
		{[]string{"create", "--name", "argv-bot", "--cron", "0 8 * * *", "--prompt", "say hi"},
			[]string{"create ", `"name":"argv-bot"`, `"when":"0 8 * * *"`, `"instructions":"say hi"`}, false},
		{[]string{`{"cmd":"update","args":{"id":"watch","schedule":"every 1h"}}`}, []string{"edit ", `"name":"watch"`, `"when":"every 1h"`}, false},
		{[]string{`{"cmd":"list"}`}, []string{"list "}, true},
		{[]string{`{"cmd":"status","args":{"name":"watch"}}`}, []string{"show ", `"name":"watch"`}, true},
		{[]string{`{"cmd":"history","args":{"name":"watch"}}`}, []string{"logs "}, true},
		{[]string{`{"cmd":"stop","args":{"name":"watch"}}`}, []string{"pause "}, false},
		{[]string{`{"cmd":"start","args":{"name":"watch"}}`}, []string{"resume "}, false},
		{[]string{`{"cmd":"test","args":{"name":"watch"}}`}, []string{"run "}, false},
		{[]string{`{"cmd":"remove","args":{"name":"watch"}}`}, []string{"delete "}, false},
	} {
		f.calls = nil
		out, err := p.Execute(ctx, tc.args)
		if err != nil || out != `{"ok":true}` {
			t.Fatalf("%v: %q %v", tc.args, out, err)
		}
		if len(f.calls) != 1 {
			t.Fatalf("%v reached the adapter %d times", tc.args, len(f.calls))
		}
		for _, want := range tc.want {
			if !strings.Contains(f.calls[0], want) {
				t.Errorf("%v: adapter got %q, want it to contain %q", tc.args, f.calls[0], want)
			}
		}
		if got := p.IsReadOnly(tc.args); got != tc.readOnly || p.IsConcurrencySafe(tc.args) != tc.readOnly {
			t.Errorf("%v read-only = %v, want %v", tc.args, got, tc.readOnly)
		}
		if p.DescribeCall(tc.args) == "" {
			t.Errorf("%v must describe itself for the approval prompt", tc.args)
		}
	}

	for _, bad := range [][]string{nil, {`{"cmd":"explode"}`}, {`{not json`}, {`{"cmd":"create","args":"text"}`}, {"create", "stray"}} {
		if _, err := p.Execute(ctx, bad); err == nil {
			t.Errorf("%v must be an error", bad)
		}
		if p.IsReadOnly(bad) {
			t.Errorf("%v cannot be read, so it is not read-only: it is gated", bad)
		}
	}

	// A session whose scheduler cannot manage bots says so.
	SetSchedulerAdapter(&fakeAdapter{})
	if _, err := p.Execute(ctx, []string{`{"cmd":"list"}`}); err == nil {
		t.Fatal("@bot without the capability must be an error")
	}
}

func TestBotToolDescribesItself(t *testing.T) {
	p := NewBuiltinBotPlugin()
	if p.Name() != "@bot" || p.Version() != "1.6.0" || p.Path() != "" || p.Description() == "" {
		t.Fatalf("unexpected identity: %s %s", p.Name(), p.Version())
	}
	var schema struct {
		Subcommands []struct {
			Name  string `json:"name"`
			Flags []struct {
				Name string `json:"name"`
			} `json:"flags"`
		} `json:"subcommands"`
	}
	if err := json.Unmarshal([]byte(p.Schema()), &schema); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range schema.Subcommands {
		names = append(names, s.Name)
		// Every verb the schema lists is one the tool runs, and Usage
		// tells the model about it.
		if canonicalBotVerb(s.Name) != s.Name || !strings.Contains(p.Usage(), s.Name) {
			t.Errorf("verb %q is in the schema but not runnable or not in the usage", s.Name)
		}
	}
	if strings.Join(names, " ") != "create list show logs trail tail stats edit pause resume run delete" {
		t.Fatalf("schema verbs = %v", names)
	}
	for _, must := range []string{"daemon_running", "mcp:<server>", "deliver_on", "RECURRING"} {
		if !strings.Contains(p.Usage(), must) {
			t.Errorf("the usage must tell the model about %q", must)
		}
	}
}

// A call the tool cannot read is still described: the approval prompt
// must never be blank.
func TestBotDescribeCallIsNeverEmpty(t *testing.T) {
	p := NewBuiltinBotPlugin()
	for _, args := range [][]string{nil, {`{not json`}, {`{"cmd":"list"}`}, {`{"cmd":"pause","args":{"name":"digest"}}`}} {
		if strings.TrimSpace(p.DescribeCall(args)) == "" {
			t.Errorf("DescribeCall(%v) is empty", args)
		}
	}
}

// The shapes a call arrived in during the first live run: the verb then a
// JSON object, and an argv call joined into one string.
func TestBotToolReadsVerbThenObjectAndJoinedArgv(t *testing.T) {
	for _, tc := range []struct {
		args []string
		verb string
		want []string
	}{
		{[]string{`create {"name":"pulse","when":"every 30m","instructions":"report, in three lines","model":"CLAUDEAI:claude-sonnet-5-5","fallback":["GOOGLEAI:gemini-3.8-flash"]}`},
			"create", []string{`"name":"pulse"`, `"instructions":"report, in three lines"`, `"model":"CLAUDEAI:claude-sonnet-5-5"`, `"fallback":["GOOGLEAI:gemini-3.8-flash"]`}},
		{[]string{"create", `{"name":"pulse","when":"every 30m","instructions":"x"}`}, "create", []string{`"name":"pulse"`}},
		{[]string{`edit {"args":{"name":"pulse","when":"every 1h"}}`}, "edit", []string{`"name":"pulse"`, `"when":"every 1h"`}},
		{[]string{"show --name pulse"}, "show", []string{`"name":"pulse"`}},
		{[]string{"logs", "--name", "pulse"}, "logs", []string{`"name":"pulse"`}},
	} {
		verb, inner, err := parseBotInvocation(tc.args)
		if err != nil || verb != tc.verb {
			t.Fatalf("%q: verb %q, err %v", tc.args, verb, err)
		}
		for _, want := range tc.want {
			if !strings.Contains(inner, want) {
				t.Errorf("%q: arguments %s must contain %s", tc.args, inner, want)
			}
		}
	}
	// A call it cannot read says how to write it, without echoing a whole
	// set of instructions back.
	long := strings.Repeat("a very long instruction ", 40)
	_, _, err := parseBotInvocation([]string{"create", long})
	if err == nil || len(err.Error()) > 400 || !strings.Contains(err.Error(), `{"cmd":"create"`) {
		t.Fatalf("got %v", err)
	}
	if _, _, err = parseBotInvocation([]string{`create {"name":`}); err == nil || !strings.Contains(err.Error(), "not a JSON object") {
		t.Fatalf("broken JSON after the verb must be named as such, got %v", err)
	}
}

// The end of a bot is read under the names a model reaches for.
func TestBotToolReadsTheEndUnderItsAliases(t *testing.T) {
	for _, raw := range []string{
		`{"cmd":"create","args":{"name":"x","every":"1h","task":"go","until":"7d","times":5}}`,
		`{"cmd":"create","args":{"name":"x","every":"1h","task":"go","end_at":"7d","max-runs":5}}`,
		`create --name x --every 1h --task go --until 7d --max-runs 5`,
	} {
		verb, inner, err := parseBotInvocation([]string{raw})
		if err != nil || verb != "create" || !strings.Contains(inner, `"ends":"7d"`) || !strings.Contains(inner, `"max_runs":5`) {
			t.Errorf("%s → %s %s, %v", raw, verb, inner, err)
		}
	}
}
