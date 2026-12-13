/*
 * ChatCLI - Bots: the desk the web page works at
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"context"
	"errors"
	"strings"

	"github.com/diillson/chatcli/i18n"
)

// botDeskVerbs are the operations of the bots page. They are the verbs of
// the @bot tool, one for one: what a person does on the page a model does
// with the tool, through the same code.
var botDeskVerbs = map[string]bool{
	"list": true, "show": true, "logs": true, "trail": true, "tail": true, "stats": true,
	"create": true, "edit": true, "pause": true, "resume": true, "run": true, "delete": true,
}

// HasBotDesk reports whether this process can manage bots.
func (cli *ChatCLI) HasBotDesk() bool {
	return cli.schedulerEnabled()
}

// BotDeskRPC runs one bot operation for the web page and returns the JSON
// the @bot tool answers with. The person at the page is the approval: no
// policy prompt stands between a click and the operation, as in /bot.
func (cli *ChatCLI) BotDeskRPC(ctx context.Context, verb, argsJSON string) (string, error) {
	verb = strings.ToLower(strings.TrimSpace(verb))
	if !botDeskVerbs[verb] {
		return "", errors.New(i18n.T("bot.desk.unknown_verb", verb))
	}
	return (&schedulerPluginAdapter{cli: cli}).BotCommand(ctx, verb, argsJSON)
}
