/*
 * ChatCLI - One-shot: built-in slash commands on -p
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * `chatcli -p "/bot list"` runs the command, like the prompt does. It used
 * to send the line to the model as a question: only /agent, /run, /coder,
 * /moa and command templates were recognized on -p, so a script could not
 * list its bots or its jobs.
 *
 * Only the text of -p itself is ever read as a command. Piped stdin is
 * data: a file that happens to start with a slash must not run anything.
 * The commands are the ones already cleared for surfaces with no prompt
 * to come back to (the ACP allowlist): each prints and returns.
 */
package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/diillson/chatcli/i18n"
)

// oneShotBuiltin reports whether the -p text is a built-in slash command
// this surface runs, and returns the line to run.
func oneShotBuiltin(prompt string) (string, bool) {
	line := strings.TrimSpace(prompt)
	if !strings.HasPrefix(line, "/") {
		return "", false
	}
	token := strings.Fields(line)[0]
	// /moa has its own one-shot route, with the panel's exit codes.
	if token == "/moa" || !acpCommandAllow[token] {
		return "", false
	}
	// Bare /switch opens a picker that waits for a key; /provider prints
	// the same list.
	if line == "/switch" {
		line = "/provider"
	}
	return line, true
}

// runOneShotBuiltin runs one built-in slash command and returns when it
// has printed. The person who typed the command line is the operator for
// as long as the handler runs, as at the prompt.
func (cli *ChatCLI) runOneShotBuiltin(ctx context.Context, line string) (err error) {
	if cli.commandHandler == nil {
		return errors.New(i18n.T("oneshot.command.unavailable", line))
	}
	ctx, done := withLocalOperator(ctx)
	defer done()
	prevState := cli.interactionState
	defer func() { cli.interactionState = prevState }()
	defer func() {
		rec := recover()
		if rec == nil {
			return
		}
		recErr, _ := rec.(error)
		switch {
		case errors.Is(recErr, errExitRequest):
			// The command asked to leave: a one-shot run leaves anyway.
		case errors.Is(recErr, errAgentModeRequest), errors.Is(recErr, errCoderModeRequest):
			err = errors.New(i18n.T("oneshot.command.unavailable", line))
		default:
			err = fmt.Errorf("%s: %v", i18n.T("oneshot.command.unavailable", line), rec)
		}
	}()
	cli.commandHandler.HandleCommand(ctx, line)
	return nil
}
