/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	prompt "github.com/c-bata/go-prompt"
	"github.com/diillson/chatcli/cli/palette"
)

func acpTexts(items []CompletionRPC) map[string]string {
	out := make(map[string]string, len(items))
	for _, it := range items {
		out[it.Text] = it.Description
	}
	return out
}

// acpCompletionDir moves the test into a directory with a known layout, so
// path completion is deterministic.
func acpCompletionDir(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, f := range []string{"main.go", "make.sh", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "src", "pkg"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "app.go"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
}

// The command name completes from what ACP advertises, with the slash.
func TestACPCompleteRPC_RootCommands(t *testing.T) {
	c := webControlsCLI(t)

	word, items := c.ACPCompleteRPC("/se")
	if word != "/se" {
		t.Fatalf("word = %q, want /se", word)
	}
	got := acpTexts(items)
	if got["/session"] == "" {
		t.Fatalf("/se must offer /session with its description, got %+v", items)
	}
	for text := range got {
		if !strings.HasPrefix(text, "/se") {
			t.Errorf("/se offered %q", text)
		}
	}

	// Every advertised command, and nothing else, is reachable from "/".
	_, all := c.ACPCompleteRPC("/")
	advertised := map[string]bool{}
	for _, cmd := range c.ListACPCommands() {
		advertised["/"+cmd.Name] = true
	}
	if len(advertised) > acpCompletionMax && len(all) != acpCompletionMax {
		t.Fatalf("a long list must be capped at %d, got %d", acpCompletionMax, len(all))
	}
	for _, it := range all {
		if !advertised[it.Text] {
			t.Errorf("/ offered %q, which ACP does not advertise", it.Text)
		}
	}
	for _, mode := range []string{"/coder", "/chat", "/agent"} {
		if _, items := c.ACPCompleteRPC(mode); acpTexts(items)[mode] == "" {
			t.Errorf("%s must complete as a mode switch, got %+v", mode, items)
		}
	}
}

// Subcommands, flags and values come from the live completer.
func TestACPCompleteRPC_CommandArguments(t *testing.T) {
	c := webControlsCLI(t)

	word, items := c.ACPCompleteRPC("/session ")
	if word != "" {
		t.Fatalf("word after a space = %q, want empty", word)
	}
	got := acpTexts(items)
	for _, want := range []string{"new", "save", "load", "list"} {
		if got[want] == "" {
			t.Errorf("/session lacks %q with a description; got %+v", want, items)
		}
	}

	word, items = c.ACPCompleteRPC("/session l")
	if word != "l" {
		t.Fatalf("word = %q, want l", word)
	}
	got = acpTexts(items)
	if got["load"] == "" || got["list"] == "" || len(got) != 2 {
		t.Fatalf("/session l must offer exactly load and list, got %+v", items)
	}

	word, items = c.ACPCompleteRPC("/switch --")
	if word != "--" {
		t.Fatalf("word = %q, want --", word)
	}
	got = acpTexts(items)
	if got["--model"] == "" || got["--max-tokens"] == "" {
		t.Fatalf("/switch -- must offer its flags, got %+v", items)
	}

	if _, items := c.ACPCompleteRPC("/mcp st"); len(items) == 0 {
		t.Fatal("/mcp st should offer subcommands")
	} else {
		for _, it := range items {
			if !strings.HasPrefix(it.Text, "st") {
				t.Errorf("/mcp st offered %q", it.Text)
			}
		}
	}
}

// An alias completes as the command it stands for, like the prompt runs it.
func TestACPCompleteRPC_ResolvesAliases(t *testing.T) {
	c := webControlsCLI(t)
	if palette.Canonical("/settings") != "/config" {
		t.Skip("/settings is no longer an alias of /config")
	}
	_, alias := c.ACPCompleteRPC("/settings ")
	_, canonical := c.ACPCompleteRPC("/config ")
	if len(canonical) == 0 {
		t.Fatal("/config should offer its sections")
	}
	if len(alias) != len(canonical) {
		t.Fatalf("/settings offered %d items, /config %d", len(alias), len(canonical))
	}
}

// A command ACP refuses is never completed, whatever the completer knows.
func TestACPCompleteRPC_RefusedCommandsAreNeverSuggested(t *testing.T) {
	c := webControlsCLI(t)

	refused := []string{"/auth", "/update", "/watch", "/gateway", "/hooks", "/lsp", "/plan", "/worktree",
		"/connect", "/hub", "/rewind", "/exit", "/menu", "/web", "/graph", "/autocompact"}
	for _, name := range refused {
		if acpCommandAllow[name] {
			t.Fatalf("%s is allowed over ACP now: drop it from this list", name)
		}
		for _, line := range []string{name + " ", name + " s", name + " --"} {
			if _, items := c.ACPCompleteRPC(line); len(items) != 0 {
				t.Errorf("%q must get no completions over ACP, got %+v", line, items)
			}
		}
		// The name itself is not offered either.
		if _, items := c.ACPCompleteRPC(name); acpTexts(items)[name] != "" {
			t.Errorf("%s must not be offered as a command over ACP", name)
		}
	}

	// Every route the completer serves is either allowed over ACP or gets
	// nothing: no route can leak through.
	for _, r := range slashPrefixRoutes {
		root := strings.TrimSpace(r.prefix)
		if acpCommandAllow[palette.Canonical(root)] || acpSlashModeTokens[root] {
			continue
		}
		if _, items := c.ACPCompleteRPC(root + " "); len(items) != 0 {
			t.Errorf("route %s is refused over ACP but offered %+v", root, items)
		}
	}
}

// "@" commands complete anywhere in the line, only the ones ACP expands.
func TestACPCompleteRPC_AtCommands(t *testing.T) {
	acpCompletionDir(t)
	c := webControlsCLI(t)

	word, items := c.ACPCompleteRPC("hello @fi")
	if word != "@fi" {
		t.Fatalf("word = %q, want @fi", word)
	}
	if got := acpTexts(items); len(got) != 1 || got["@file"] == "" {
		t.Fatalf("hello @fi must offer exactly @file, got %+v", items)
	}

	_, items = c.ACPCompleteRPC("explain @")
	got := acpTexts(items)
	for _, want := range []string{"@file", "@git", "@env", "@history"} {
		if got[want] == "" {
			t.Errorf("@ lacks %q; got %+v", want, items)
		}
	}
	if _, ok := got["@command"]; ok {
		t.Error("@command only works as the first word: it must not be offered mid-line")
	}

	// At the start of the prompt (also after a mode switch) @command works.
	for _, line := range []string{"@", "@com", "/coder @c"} {
		if _, items := c.ACPCompleteRPC(line); acpTexts(items)["@command"] == "" {
			t.Errorf("%q must offer @command, got %+v", line, items)
		}
	}

	// Plain text gets nothing.
	for _, line := range []string{"", "hello", "hello ", "mail me at someone@example", "a > b "} {
		if _, items := c.ACPCompleteRPC(line); len(items) != 0 {
			t.Errorf("%q must get no completions, got %+v", line, items)
		}
	}
}

// "@" tools the agent calls (plugins) do nothing when the user types them in
// an ACP prompt, so they are not offered.
func TestACPCompleteRPC_DoesNotOfferPluginTools(t *testing.T) {
	c := webControlsCLI(t)
	repl := map[string]bool{}
	for _, s := range c.GetContextCommands() {
		repl[s.Text] = true
	}
	_, items := c.ACPCompleteRPC("@")
	for _, it := range items {
		if !repl[it.Text] {
			t.Errorf("%q is not an @ command of the prompt", it.Text)
		}
	}
	for _, it := range items {
		switch it.Text {
		case "@file", "@git", "@env", "@history", "@command":
		default:
			t.Errorf("%q is offered but does nothing over ACP", it.Text)
		}
	}
}

func TestACPCompleteRPC_FileArguments(t *testing.T) {
	acpCompletionDir(t)
	c := webControlsCLI(t)
	sep := string(os.PathSeparator)

	word, items := c.ACPCompleteRPC("@file ")
	if word != "" {
		t.Fatalf("word = %q, want empty", word)
	}
	got := acpTexts(items)
	for _, want := range []string{"main.go", "make.sh", "notes.txt", "src" + sep} {
		if _, ok := got[want]; !ok {
			t.Errorf("@file lacks %q; got %+v", want, items)
		}
	}

	_, items = c.ACPCompleteRPC("review @file ma")
	if got := acpTexts(items); len(got) != 2 {
		t.Fatalf("@file ma must offer main.go and make.sh, got %+v", items)
	}

	word, items = c.ACPCompleteRPC("@file src" + sep)
	if word != "src"+sep {
		t.Fatalf("word = %q", word)
	}
	got = acpTexts(items)
	if _, ok := got[filepath.Join("src", "app.go")]; !ok {
		t.Fatalf("a directory completes into its entries, got %+v", items)
	}

	_, items = c.ACPCompleteRPC("@file --")
	if got := acpTexts(items); len(got) != 1 || got["--mode"] == "" {
		t.Fatalf("@file -- must offer --mode, got %+v", items)
	}
	_, items = c.ACPCompleteRPC("@file --mode s")
	if got := acpTexts(items); len(got) != 2 || got["summary"] == "" || got["smart"] == "" {
		t.Fatalf("@file --mode s must offer summary and smart, got %+v", items)
	}
	// After the mode comes the path.
	_, items = c.ACPCompleteRPC("@file --mode summary sr")
	if _, ok := acpTexts(items)["src"+sep]; !ok {
		t.Fatalf("the path follows the mode, got %+v", items)
	}
	// Once the path is there the command is over.
	if _, items := c.ACPCompleteRPC("@file main.go "); len(items) != 0 {
		t.Fatalf("nothing to complete after the path, got %+v", items)
	}

	// A path mention keeps the directory as typed.
	word, items = c.ACPCompleteRPC("look at @src" + sep + "a")
	if word != "@src"+sep+"a" {
		t.Fatalf("word = %q", word)
	}
	if got := acpTexts(items); len(got) != 1 {
		t.Fatalf("path mention: got %+v", items)
	} else if _, ok := got["@src"+sep+"app.go"]; !ok {
		t.Fatalf("path mention: got %+v", items)
	}
	_, items = c.ACPCompleteRPC("@." + sep + "ma")
	if _, ok := acpTexts(items)["@."+sep+"main.go"]; !ok {
		t.Fatalf("@./ma must keep the ./ prefix, got %+v", items)
	}
}

func TestACPCompleteRPC_DirectCommand(t *testing.T) {
	acpCompletionDir(t)
	c := webControlsCLI(t)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "zzprobe-tool"), []byte("#!/bin/sh\n"), 0o700); err != nil { // #nosec G306 -- an executable fixture
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)

	_, items := c.ACPCompleteRPC("@command zzpro")
	if _, ok := acpTexts(items)["zzprobe-tool"]; !ok {
		t.Fatalf("@command completes programs on PATH, got %+v", items)
	}
	_, items = c.ACPCompleteRPC("@command cat ma")
	if got := acpTexts(items); len(got) != 2 {
		t.Fatalf("@command arguments complete as paths, got %+v", items)
	}

	// --ai is offered; -i needs a terminal and is refused over ACP.
	_, items = c.ACPCompleteRPC("@command -")
	got := acpTexts(items)
	if got["--ai"] == "" || len(got) != 1 {
		t.Fatalf("@command - must offer only --ai, got %+v", items)
	}
	// After the command its flags are its own.
	if _, items := c.ACPCompleteRPC("@command ls -"); len(items) != 0 {
		t.Fatalf("the command's own flags are not completed, got %+v", items)
	}
	// After the context operator comes the question.
	if _, items := c.ACPCompleteRPC("@command --ai ls > ma"); len(items) != 0 {
		t.Fatalf("the question is free text, got %+v", items)
	}
	// Mid-line it is not a command at all.
	if _, items := c.ACPCompleteRPC("please @command zzpro"); len(items) != 0 {
		t.Fatalf("@command mid-line does nothing, got %+v", items)
	}
}

// A suggester that panics on a partial line yields no items, never a crash.
func TestACPCompleteRPC_RecoversFromPanics(t *testing.T) {
	c := webControlsCLI(t)
	saved := slashPrefixRoutes
	t.Cleanup(func() { slashPrefixRoutes = saved })
	slashPrefixRoutes = []slashPrefixRoute{{"/mcp", func(*ChatCLI, prompt.Document) []prompt.Suggest {
		panic("boom")
	}}}
	word, items := c.ACPCompleteRPC("/mcp st")
	if word != "st" || len(items) != 0 {
		t.Fatalf("got word %q items %+v", word, items)
	}
}

// The web page's contract is untouched by the ACP variant.
func TestACPCompleteRPC_LeavesWebCompletionAlone(t *testing.T) {
	c := webControlsCLI(t)
	for _, line := range []string{"/mcp", "hello @fi", "@file "} {
		if got := c.WebCompleteRPC(line); len(got) != 0 {
			t.Errorf("web completion of %q changed: %+v", line, got)
		}
	}
}
