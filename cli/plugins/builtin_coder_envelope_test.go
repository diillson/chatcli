/*
 * ChatCLI - @coder called as a tool, by name
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package plugins

import (
	"context"
	"strings"
	"testing"
)

// A job or a bot that lists @coder in its tools calls it by name, with the
// JSON envelope every builtin takes. It used to be read as one unknown
// subcommand, so every such call failed.
func TestCoderRunsFromTheJSONEnvelope(t *testing.T) {
	p := NewBuiltinCoderPlugin()
	out, err := p.Execute(context.Background(), []string{`{"cmd": "exec", "args": {"cmd": "echo from-the-envelope"}}`})
	if err != nil || !strings.Contains(out, "from-the-envelope") {
		t.Fatalf("the envelope runs the command: %q, %v", out, err)
	}
	// The flag form keeps working.
	out, err = p.Execute(context.Background(), []string{"exec", "--cmd", "echo from-flags"})
	if err != nil || !strings.Contains(out, "from-flags") {
		t.Fatalf("flags: %q, %v", out, err)
	}
	cmd, flags, ok := coderEnvelope([]string{`{"cmd":" read ","args":{"file":"a.go","start":10,"end":2.5,"all":true,"none":null,"list":["x","y"]}}`})
	if !ok || cmd != "read" || strings.Join(flags, " ") != `--all true --end 2.5 --file a.go --list ["x","y"] --none  --start 10` {
		t.Fatalf("flags in a stable order, each value in its plain form: %q %q %v", cmd, flags, ok)
	}
	for _, args := range [][]string{
		{"exec", "--cmd", "ls"}, {`{"args":{"cmd":"ls"}}`}, {`{not json`}, {"read"}, {`{"cmd":"exec"}`, "extra"}, nil,
	} {
		if _, _, ok := coderEnvelope(args); ok {
			t.Errorf("%q is not an envelope", args)
		}
	}
	if _, err := p.Execute(context.Background(), []string{`{"cmd":"no-such-command","args":{}}`}); err == nil || !strings.Contains(err.Error(), "no-such-command") {
		t.Errorf("an unknown command is named, not the whole envelope: %v", err)
	}
}
