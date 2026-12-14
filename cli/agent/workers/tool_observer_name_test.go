/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package workers

import "testing"

// A record names the tool the same way whichever path ran it: the engine
// and the granted plugin both show "@coder exec".
func TestObservedToolNameAlwaysCarriesTheSubcommand(t *testing.T) {
	cases := []struct {
		name string
		rtc  resolvedToolCall
		want string
	}{
		{"engine", resolvedToolCall{Subcmd: "exec"}, "@coder exec"},
		{"engine without subcommand", resolvedToolCall{}, "@coder"},
		{"granted coder, text envelope", resolvedToolCall{pluginName: "@coder", RawArgs: `{"cmd":"exec","args":{"cmd":"gh pr list"}}`}, "@coder exec"},
		{"granted coder, native args", resolvedToolCall{pluginName: "@coder", NativeArgs: map[string]interface{}{"cmd": "read"}}, "@coder read"},
		{"other plugin", resolvedToolCall{pluginName: "@browser", RawArgs: ` {"cmd":"open","args":{"url":"x"}} `}, "@browser open"},
		{"plugin without subcommand", resolvedToolCall{pluginName: "@websearch", RawArgs: `{"query":"go"}`}, "@websearch"},
		{"mcp tool", resolvedToolCall{pluginName: "mcp_github_list_prs", RawArgs: `{"repo":"a/b"}`}, "mcp_github_list_prs"},
		{"a command line is not a subcommand", resolvedToolCall{pluginName: "@coder", RawArgs: `{"cmd":"gh pr list --limit 5"}`}, "@coder"},
		{"arguments that are not an envelope", resolvedToolCall{pluginName: "@coder", RawArgs: `exec --cmd ls`}, "@coder"},
	}
	for _, c := range cases {
		if got := observedToolName(c.rtc); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
