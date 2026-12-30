/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * acp_complete.go
 *
 * Completion for ACP clients. The protocol's own command list
 * (available_commands_update) stops at the command name; this answers the
 * rest of the line from the REPL's live completer: subcommands, flags and
 * values of the commands ACP runs, and the "@" context commands with their
 * arguments. A command ACP refuses is never completed, and neither is an
 * "@" command that does nothing over ACP.
 */
package cli

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	prompt "github.com/c-bata/go-prompt"
	"github.com/diillson/chatcli/cli/palette"
	"github.com/diillson/chatcli/i18n"
	"go.uber.org/zap"
)

// acpCompletionMax bounds one completion list, as the web page's does.
const acpCompletionMax = webCompletionMax

// acpAtCommandKeys are the "@" context commands an ACP prompt expands, with
// the key of their description. "@command" is separate: it only works as
// the first word of the prompt.
var acpAtCommandKeys = []struct{ name, key string }{
	{"@file", "help.command.file"},
	{"@git", "help.command.git"},
	{"@env", "help.command.env"},
	{"@history", "help.command.history"},
}

// acpSlashModeTokens are the slash tokens the ACP layer handles itself as
// session mode switches; what follows them is the task, free text.
var acpSlashModeTokens = map[string]bool{"/coder": true, "/chat": true, "/agent": true, "/run": true}

// ACPCompleteRPC completes the end of a prompt line typed in an ACP client.
// line is the text up to the cursor. word is the trailing fragment of line
// that a chosen item replaces (empty right after a space); items is capped
// at acpCompletionMax. It never fails: a line with nothing to offer, or a
// suggester that panics on a partial line, yields no items.
func (cli *ChatCLI) ACPCompleteRPC(line string) (word string, items []CompletionRPC) {
	word = acpTrailingWord(line)
	defer func() {
		if rec := recover(); rec != nil {
			items = nil
			if cli.logger != nil {
				cli.logger.Debug("acp completion suggester panicked", zap.Any("panic", rec))
			}
		}
	}()
	items = cli.acpComplete(line, word)
	if len(items) > acpCompletionMax {
		items = items[:acpCompletionMax]
	}
	return word, items
}

// acpTrailingWord returns what follows the last blank of line.
func acpTrailingWord(line string) string {
	if i := strings.LastIndexAny(line, " \t\r\n"); i >= 0 {
		return line[i+1:]
	}
	return line
}

func (cli *ChatCLI) acpComplete(line, word string) []CompletionRPC {
	if !strings.HasPrefix(line, "/") {
		return cli.acpCompleteAt(line, word, true)
	}
	end := strings.IndexAny(line, " \t\r\n")
	if end < 0 {
		return cli.acpCompleteRoot(line)
	}
	root, rest := line[:end], line[end+1:]
	if acpSlashModeTokens[root] || cli.acpIsSlashTemplate(root) {
		// A mode switch or a template: the rest is prompt text, where the
		// "@" context commands work as anywhere else. "@command" is the
		// first word of the task after a mode switch, never of a template's
		// arguments.
		return cli.acpCompleteAt(rest, word, acpSlashModeTokens[root])
	}
	canonical := palette.Canonical(root)
	if !acpCommandAllow[canonical] {
		return nil // ACP refuses this command: nothing to complete
	}
	// The completer routes on the command name, so an alias is completed as
	// the command it stands for, the way the prompt handler runs it.
	return acpSuggestItems(cli.paletteSuggest(canonical + line[end:]))
}

// acpIsSlashTemplate reports whether token names a slash-command template.
func (cli *ChatCLI) acpIsSlashTemplate(token string) bool {
	cat := cli.slashCommandCatalog()
	if cat == nil {
		return false
	}
	name := strings.TrimPrefix(token, "/")
	for _, cmd := range cat.List() {
		if cmd.InvocationName() == name {
			return true
		}
	}
	return false
}

// acpCompleteRoot completes the command name itself from what ACP
// advertises: the mode switches, the headless commands and the templates.
func (cli *ChatCLI) acpCompleteRoot(partial string) []CompletionRPC {
	var out []CompletionRPC
	for _, c := range cli.ListACPCommands() {
		text := "/" + c.Name
		if acpHasPrefixFold(text, partial) {
			out = append(out, CompletionRPC{Text: text, Description: c.Description})
		}
	}
	return out
}

// acpCompleteAt completes the "@" context commands of prompt text.
// commandAllowed says whether text starts where "@command" may: at the
// beginning of the prompt.
func (cli *ChatCLI) acpCompleteAt(text, word string, commandAllowed bool) []CompletionRPC {
	fields := strings.Fields(text)
	before := fields
	if word != "" && len(before) > 0 {
		before = before[:len(before)-1] // the last field is the word being typed
	}

	direct := commandAllowed && len(before) > 0 && strings.EqualFold(before[0], "@command")
	if direct {
		return cli.acpCompleteDirectCommand(before[1:], word)
	}
	if strings.HasPrefix(word, "@") {
		return cli.acpCompleteAtName(word, commandAllowed && len(before) == 0)
	}
	return cli.acpCompleteFileArgs(before, word)
}

// acpCompleteAtName completes an "@" word: a context command, or a path
// mention ("@src/main.go"), which the prompt reads as "@file src/main.go".
func (cli *ChatCLI) acpCompleteAtName(word string, commandAllowed bool) []CompletionRPC {
	if cut := strings.LastIndexAny(word, `/\`); cut >= 0 {
		// Keep the directory as typed ("@./", "@~/"): the mention is only
		// read as a path in the spelling the user chose.
		typedDir := word[:cut+1]
		paths := cli.completeFilePath(word[1:])
		out := make([]CompletionRPC, 0, len(paths))
		for _, p := range paths {
			sep := ""
			if strings.HasSuffix(p, string(os.PathSeparator)) {
				sep = string(os.PathSeparator)
			}
			out = append(out, CompletionRPC{Text: typedDir + filepath.Base(p) + sep})
		}
		return out
	}
	var out []CompletionRPC
	for _, c := range acpAtCommandKeys {
		if acpHasPrefixFold(c.name, word) {
			out = append(out, CompletionRPC{Text: c.name, Description: i18n.T(c.key)})
		}
	}
	if commandAllowed && acpHasPrefixFold("@command", word) {
		out = append(out, CompletionRPC{Text: "@command", Description: i18n.T("help.command.command")})
	}
	return out
}

// acpCompleteFileArgs completes what follows the nearest "@file": its
// --mode flag, the flag's values and the path.
func (cli *ChatCLI) acpCompleteFileArgs(before []string, word string) []CompletionRPC {
	// "@file [--flag [value]]… <path>": walk back over the flags to see
	// whether the word still belongs to an "@file".
	i := len(before) - 1
	for i >= 0 && !strings.EqualFold(before[i], "@file") {
		if strings.HasPrefix(before[i], "@") {
			return nil // another context command sits in between
		}
		i--
	}
	if i < 0 {
		return nil
	}
	args := before[i+1:]
	// Flags come first; the first argument that is neither a flag nor a
	// flag's value is the path, and it ends the command.
	expectValue := false
	for _, a := range args {
		switch {
		case expectValue:
			expectValue = false
		case strings.HasPrefix(a, "--"):
			expectValue = !strings.Contains(a, "=")
		default:
			return nil // the path was already given
		}
	}
	flags := CommandFlags["@file"]
	if expectValue {
		if values := flags[args[len(args)-1]]; len(values) > 0 {
			var out []CompletionRPC
			for _, v := range values {
				if acpHasPrefixFold(v.Text, word) {
					out = append(out, CompletionRPC{Text: v.Text, Description: i18n.T("complete.context.mode_" + v.Text)})
				}
			}
			return out
		}
	}
	if strings.HasPrefix(word, "-") {
		names := make([]string, 0, len(flags))
		for name := range flags {
			names = append(names, name)
		}
		sort.Strings(names)
		var out []CompletionRPC
		for _, name := range names {
			if acpHasPrefixFold(name, word) {
				out = append(out, CompletionRPC{Text: name, Description: describeFlag("@file", name, flags[name])})
			}
		}
		return out
	}
	return acpPathItems(cli.completeFilePath(word))
}

// acpCompleteDirectCommand completes an "@command" line: args are the
// words after "@command" that are already complete.
func (cli *ChatCLI) acpCompleteDirectCommand(args []string, word string) []CompletionRPC {
	leading := true // still among the flags that precede the command
	for _, a := range args {
		if a == ">" {
			return nil // what follows is the question for the model
		}
		if leading && !acpDirectCommandFlag(a) {
			leading = false
		}
	}
	if leading {
		if strings.HasPrefix(word, "-") {
			// -i hands the terminal to the command; over ACP there is none,
			// and the prompt handler refuses it.
			if acpHasPrefixFold("--ai", word) {
				return []CompletionRPC{{Text: "--ai", Description: i18n.T("complete.generic.flag_ai")}}
			}
			return nil
		}
		// The command itself: programs on PATH, then paths.
		var out []CompletionRPC
		if word != "" && !strings.ContainsAny(word, `/\`) {
			names := cli.completeSystemCommands(word)
			sort.Strings(names)
			for _, n := range names {
				out = append(out, CompletionRPC{Text: n})
			}
		}
		return append(out, acpPathItems(cli.completeFilePath(word))...)
	}
	if strings.HasPrefix(word, "-") {
		return nil // the command's own flags are not ours to know
	}
	return acpPathItems(cli.completeFilePath(word))
}

// acpDirectCommandFlag reports whether a is one of the flags "@command"
// reads before the command (parseDirectCommand).
func acpDirectCommandFlag(a string) bool {
	switch a {
	case "-i", "--interactive", "--ai", "-ai":
		return true
	}
	return false
}

// acpPathItems turns completed paths into items. Paths are relative to the
// process working directory, the one "@file" reads from.
func acpPathItems(paths []string) []CompletionRPC {
	out := make([]CompletionRPC, 0, len(paths))
	for _, p := range paths {
		out = append(out, CompletionRPC{Text: p})
	}
	return out
}

// acpSuggestItems converts the completer's suggestions, dropping empties.
func acpSuggestItems(suggestions []palette.Suggestion) []CompletionRPC {
	var out []CompletionRPC
	for _, s := range suggestions {
		t := strings.TrimSpace(s.Text)
		if t == "" {
			continue
		}
		out = append(out, CompletionRPC{Text: t, Description: s.Desc})
	}
	return out
}

// acpHasPrefixFold is the completer's own matching rule: a case-insensitive
// prefix.
func acpHasPrefixFold(text, prefix string) bool {
	return len(prompt.FilterHasPrefix([]prompt.Suggest{{Text: text}}, prefix, true)) == 1
}
