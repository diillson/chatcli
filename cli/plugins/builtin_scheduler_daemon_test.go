/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package plugins

import (
	"context"
	"strings"
	"testing"
)

// fakeDaemonAdapter is fakeAdapter plus the SchedulerDaemonController
// capability.
type fakeDaemonAdapter struct {
	fakeAdapter
	actions []string
}

func (f *fakeDaemonAdapter) DaemonControl(_ context.Context, action string) (string, error) {
	f.actions = append(f.actions, action)
	return `{"ok":true,"daemon":{"running":true}}`, nil
}

func TestSchedulerDaemonControl(t *testing.T) {
	prev := currentSchedulerAdapter()
	f := &fakeDaemonAdapter{}
	SetSchedulerAdapter(f)
	t.Cleanup(func() { SetSchedulerAdapter(prev) })
	p := NewBuiltinSchedulerPlugin()
	ctx := context.Background()

	// Every shape a model writes the call in reaches the same action.
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{`{"cmd":"daemon","args":{"action":"start"}}`}, "start"},
		{[]string{`{"cmd":"daemon","action":"stop"}`}, "stop"},
		{[]string{`{"cmd":"daemon","args":{"op":"restart"}}`}, "restart"},
		{[]string{"daemon", "--action", "start"}, "start"},
		{[]string{`{"cmd":"daemon"}`}, "status"},
		{[]string{`{"cmd":"daemon","args":{"action":"explode"}}`}, "status"},
		{[]string{`{"cmd":"background","args":{"action":"start"}}`}, "start"},
	} {
		f.actions = nil
		out, err := p.Execute(ctx, tc.args)
		if err != nil || !strings.Contains(out, `"running":true`) {
			t.Fatalf("%v: %q %v", tc.args, out, err)
		}
		if len(f.actions) != 1 || f.actions[0] != tc.want {
			t.Errorf("%v ran %v, want %s", tc.args, f.actions, tc.want)
		}
		if got := p.IsReadOnly(tc.args); got != (tc.want == "status") {
			t.Errorf("%v read-only = %v", tc.args, got)
		}
		if d := p.DescribeCall(tc.args); !strings.Contains(d, tc.want) {
			t.Errorf("describe %v = %q", tc.args, d)
		}
	}

	// Without the capability the verb says so.
	SetSchedulerAdapter(&fakeAdapter{})
	if _, err := p.Execute(ctx, []string{`{"cmd":"daemon","args":{"action":"start"}}`}); err == nil || !strings.Contains(err.Error(), "not available") {
		t.Fatalf("a session without daemon control must say so, got %v", err)
	}

	// The model is told the verb exists.
	if !strings.Contains(p.Usage(), "daemon") || !strings.Contains(p.Schema(), `"daemon"`) {
		t.Fatal("usage and schema must document the daemon verb")
	}
}

// fakeEditorAdapter is fakeAdapter plus the SchedulerEditor capability.
type fakeEditorAdapter struct {
	fakeAdapter
	calls []string
}

func (f *fakeEditorAdapter) EditJob(_ context.Context, _ SchedulerOwner, in string) (string, error) {
	f.calls = append(f.calls, "edit "+in)
	return `{"ok":true}`, nil
}

func (f *fakeEditorAdapter) RunJobNow(_ context.Context, _ SchedulerOwner, in string) (string, error) {
	f.calls = append(f.calls, "run "+in)
	return `{"ok":true}`, nil
}

func TestSchedulerEditAndRunVerbs(t *testing.T) {
	prev := currentSchedulerAdapter()
	f := &fakeEditorAdapter{}
	SetSchedulerAdapter(f)
	t.Cleanup(func() { SetSchedulerAdapter(prev) })
	p := NewBuiltinSchedulerPlugin()
	ctx := context.Background()

	for _, tc := range []struct {
		args []string
		want []string // substrings of the call the adapter must receive
	}{
		{[]string{`{"cmd":"edit","args":{"id":"digest","when":"+5m"}}`}, []string{"edit ", `"id":"digest"`, `"when":"+5m"`}},
		// The words a model reaches for.
		{[]string{`{"cmd":"update","args":{"name":"digest","every":"30m","then":"/run x","deliver-on":"change"}}`},
			[]string{"edit ", `"id":"digest"`, `"when":"every 30m"`, `"do":"/run x"`, `"deliver_on":"change"`}},
		{[]string{`{"cmd":"modify","args":{"job_id":"digest","send_to":"telegram"}}`}, []string{"edit ", `"id":"digest"`, `"deliver":"telegram"`}},
		{[]string{`{"cmd":"run","args":{"id":"digest"}}`}, []string{"run ", `"id":"digest"`}},
		{[]string{`{"cmd":"run_now","args":{"job_id":"digest"}}`}, []string{"run ", `"id":"digest"`}},
		{[]string{`{"cmd":"trigger","args":{"id":"digest"}}`}, []string{"run "}},
	} {
		f.calls = nil
		out, err := p.Execute(ctx, tc.args)
		if err != nil || !strings.Contains(out, `"ok":true`) {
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
		if p.IsReadOnly(tc.args) {
			t.Errorf("%v changes the scheduler and is not read-only", tc.args)
		}
		if d := p.DescribeCall(tc.args); strings.Contains(tc.args[0], `"id":"digest"`) && !strings.Contains(d, "digest") {
			t.Errorf("describe %v = %q", tc.args, d)
		}
	}

	// A session whose adapter cannot edit says so.
	SetSchedulerAdapter(&fakeAdapter{})
	if _, err := p.Execute(ctx, []string{`{"cmd":"edit","args":{"id":"digest","when":"+5m"}}`}); err == nil {
		t.Fatal("edit without the capability must be an error")
	}
}
