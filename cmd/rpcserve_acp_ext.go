/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cmd

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/diillson/chatcli/cli"
	"github.com/diillson/chatcli/cli/palette"
	"github.com/diillson/chatcli/cli/rpcserve"
	"github.com/diillson/chatcli/config"
)

// The backend side of ChatCLI's ACP extensions (cli/rpcserve/acp_ext.go):
// completion of the prompt line and the environment file
// reported at initialize. Providers and models are served by ProvidersJSON.

// ACPComplete implements rpcserve.ACPCompletionBackend with the REPL's own
// completer, narrowed to what this surface runs.
func (b *rpcBackend) ACPComplete(_ context.Context, _ string, line string) (string, []rpcserve.CompletionItem) {
	if b.cli == nil {
		return "", nil
	}
	word, items := b.cli.ACPCompleteRPC(line)
	out := make([]rpcserve.CompletionItem, 0, len(items))
	for _, it := range filterSessionCompletions(line, items) {
		out = append(out, rpcserve.CompletionItem{Text: it.Text, Description: it.Description})
	}
	return word, out
}

// filterSessionCompletions narrows the completions of a /session line to
// the subcommands RunCommand serves per session (runSessionCommand). The
// REPL's /session has more of them; the ones this surface answers "unknown"
// to are not offered, and neither are their arguments.
func filterSessionCompletions(line string, items []cli.CompletionRPC) []cli.CompletionRPC {
	fields := strings.Fields(line)
	if len(fields) == 0 || palette.Canonical(fields[0]) != "/session" {
		return items
	}
	served := rpcSessionSubcommandNames
	typing := line != "" && !strings.ContainsAny(line[len(line)-1:], " \t\r\n")
	if len(fields) == 1 || (len(fields) == 2 && typing) {
		// The subcommand itself is being completed.
		if len(fields) == 1 && typing {
			return items // still the command name
		}
		kept := make([]cli.CompletionRPC, 0, len(items))
		for _, it := range items {
			if served[it.Text] {
				kept = append(kept, it)
			}
		}
		return kept
	}
	if !served[fields[1]] {
		return nil
	}
	return items
}

// acpDotenvInfo describes the environment file the process loaded for the
// ACP initialize result. bootDir is the working directory the process
// started in: a relative path (the "./.env" candidate, or a relative
// CHATCLI_DOTENV) was resolved against it, so that is what makes it
// absolute. With no file found the path is empty.
func acpDotenvInfo(res config.DotenvResolution, bootDir string) rpcserve.DotenvInfo {
	info := rpcserve.DotenvInfo{Origin: string(res.Origin)}
	if res.Origin == config.DotenvNotFound || res.Path == "" {
		info.Origin = string(config.DotenvNotFound)
		return info
	}
	path := res.Path
	if !filepath.IsAbs(path) {
		if bootDir != "" {
			path = filepath.Join(bootDir, path)
		} else if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
	}
	info.Path = filepath.Clean(path)
	return info
}
