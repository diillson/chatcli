/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cli

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/c-bata/go-prompt"
	"github.com/diillson/chatcli/cli/pulsedash"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/pkg/atrest"
	"github.com/diillson/chatcli/pkg/pulse"
	"golang.org/x/term"
)

// /mind shows, decision by decision, why a running agent did what it did:
// which skills, knowledge and memory reached the model and which stayed
// out, why it worked alone or handed work to other agents, which model
// answered. It is a second page of the dashboard server, over the same
// spool, so opening it never moves the session anywhere: the agent keeps
// running in the terminal and the page watches it.

// handleMindCommand routes /mind [open|url|thoughts on|off|status|off].
func (cli *ChatCLI) handleMindCommand(ctx context.Context, userInput string) {
	args := strings.Fields(strings.TrimSpace(userInput))
	sub := "open"
	if len(args) >= 2 {
		sub = strings.ToLower(args[1])
	}
	switch sub {
	case "open", "on", "start", "ui":
		cli.mindOpen(true)
	case "url", "link":
		cli.mindOpen(false)
	case "thoughts", "thought", "reasoning":
		cli.mindThoughts(args[2:])
	case "status", "st":
		cli.mindStatus()
	case "off", "stop", "close":
		cli.dashStop(ctx)
	default:
		fmt.Println(colorize("  "+i18n.T("mind.usage.title"), ColorCyan))
		fmt.Println(colorize("  "+i18n.T("mind.usage.body"), ColorGray))
	}
}

// mindServer starts the shared server, reporting why it could not.
func (cli *ChatCLI) mindServer() (*pulsedash.Server, bool) {
	srv, err := cli.dashEnsureServer()
	if errors.Is(err, errDashUnavailable) {
		fmt.Println(colorize("  "+i18n.T("dash.unavailable"), ColorYellow))
		return nil, false
	}
	if err != nil {
		fmt.Println(colorize("  "+i18n.T("dash.start_failed", err), ColorYellow))
		return nil, false
	}
	return srv, true
}

// mindOpen prints the address of the decisions page and, from an
// interactive terminal, opens it.
func (cli *ChatCLI) mindOpen(launch bool) {
	srv, ok := cli.mindServer()
	if !ok {
		return
	}
	fmt.Println(colorize("  "+i18n.T("mind.serving", srv.MindURL()), ColorCyan))
	if srv.ContentShared() {
		fmt.Println(colorize("  "+i18n.T("mind.thoughts.state_on"), ColorYellow))
	} else {
		fmt.Println(colorize("  "+i18n.T("mind.serving_hint"), ColorGray))
	}
	if launch && term.IsTerminal(int(os.Stdout.Fd())) {
		_ = dashBrowserLauncher(srv.MindURL())
	}
}

// mindThoughts turns the model's reasoning text on or off. It is the only
// place content is ever asked for, and it is typed by the user at the
// terminal: no page, tool or environment variable can turn it on, and
// neither can a surface that runs commands on someone's behalf (the web
// page, an IDE over ACP, a scheduled job). Turning it off works anywhere.
func (cli *ChatCLI) mindThoughts(args []string) {
	if len(args) == 0 {
		fmt.Println(colorize("  "+i18n.T("mind.thoughts.usage"), ColorCyan))
		return
	}
	var on bool
	switch strings.ToLower(args[0]) {
	case "on", "show", "yes":
		on = true
	case "off", "hide", "no":
	default:
		fmt.Println(colorize("  "+i18n.T("mind.thoughts.usage"), ColorCyan))
		return
	}
	if !on {
		// Nothing to turn off without a server: do not start one for it.
		cli.dash.mu.Lock()
		srv := cli.dash.srv
		cli.dash.mu.Unlock()
		if srv != nil {
			srv.ShareContent(false)
		}
		fmt.Println(colorize("  "+i18n.T("mind.thoughts.off", int(pulse.DefaultLeaseTTL/time.Second)), ColorCyan))
		return
	}
	if !cli.replActive || cli.unattended {
		fmt.Println(colorize("  "+i18n.T("mind.thoughts.terminal_only"), ColorYellow))
		return
	}
	srv, ok := cli.mindServer()
	if !ok {
		return
	}
	srv.ShareContent(true)
	// The content deadline was just written: record it now.
	cli.pulse.Wake()
	fmt.Println(colorize("  "+i18n.T("mind.thoughts.on"), ColorYellow))
	fmt.Println(colorize("  "+i18n.T("mind.serving", srv.MindURL()), ColorCyan))
}

// mindStatus prints whether the page is up and what it shows.
func (cli *ChatCLI) mindStatus() {
	cli.dash.mu.Lock()
	srv := cli.dash.srv
	cli.dash.mu.Unlock()
	if srv == nil {
		fmt.Println(colorize("  "+i18n.T("dash.not_running"), ColorGray))
		return
	}
	fmt.Println(colorize("  "+i18n.T("mind.serving", srv.MindURL()), ColorCyan))
	state := "mind.thoughts.state_off"
	if srv.ContentShared() {
		state = "mind.thoughts.state_on"
	}
	fmt.Println("  " + i18n.T(state))
}

// RunMindForeground serves the decisions page until ctx is cancelled. It
// backs `chatcli mind`: a way to watch the agents of every chatcli process
// from a terminal of its own. thoughts asks for the model's reasoning text
// from the start.
func RunMindForeground(ctx context.Context, thoughts bool) error {
	root, err := pulse.DefaultRoot()
	if err != nil {
		return err
	}
	srv, err := pulsedash.Start(dashOptions(root, "chatcli-mind-"+strconv.Itoa(os.Getpid())))
	if err != nil {
		return err
	}
	srv.ShareContent(thoughts)
	fmt.Println(i18n.T("mind.cli.serving", srv.MindURL()))
	fmt.Println(i18n.T("mind.cli.hint"))
	if thoughts {
		fmt.Println(i18n.T("mind.thoughts.on"))
	}
	if term.IsTerminal(int(os.Stdout.Fd())) {
		_ = dashBrowserLauncher(srv.MindURL())
	}
	<-ctx.Done()
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	return srv.Shutdown(stopCtx)
}

// mindStrings is the decisions page's vocabulary: every catalog string
// under "mind.ui.", reason phrases included.
func mindStrings() map[string]string { return i18n.WithPrefix("mind.ui.") }

// sealPulseContent protects content before it is written to the spool, the
// way every other store under the state directory is protected. With
// encryption at rest turned off it is stored as it is, and says so.
func sealPulseContent(plain string) (stored string, sealed bool, err error) {
	if !atrest.Enabled() {
		return plain, false, nil
	}
	data, err := atrest.Seal([]byte(plain))
	if err != nil {
		return "", false, err
	}
	return base64.StdEncoding.EncodeToString(data), true, nil
}

// openPulseContent is the inverse of sealPulseContent.
func openPulseContent(stored string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(stored)
	if err != nil {
		return "", err
	}
	plain, err := atrest.Open(data)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// mindSubcommandSuggestions is built per call so i18n resolves with the
// active locale.
func mindSubcommandSuggestions() []prompt.Suggest {
	return []prompt.Suggest{
		{Text: "open", Description: i18n.T("complete.mind.open")},
		{Text: "url", Description: i18n.T("complete.mind.url")},
		{Text: "thoughts", Description: i18n.T("complete.mind.thoughts")},
		{Text: "status", Description: i18n.T("complete.mind.status")},
		{Text: "off", Description: i18n.T("complete.mind.off")},
	}
}

// getMindSuggestions completes /mind and /mind thoughts.
func (cli *ChatCLI) getMindSuggestions(d prompt.Document) []prompt.Suggest {
	args := strings.Fields(d.TextBeforeCursor())
	trailing := strings.HasSuffix(d.TextBeforeCursor(), " ")
	options := mindSubcommandSuggestions()
	if len(args) >= 2 && strings.EqualFold(args[1], "thoughts") && (len(args) > 2 || trailing) {
		options = []prompt.Suggest{
			{Text: "on", Description: i18n.T("complete.mind.thoughts.on")},
			{Text: "off", Description: i18n.T("complete.mind.thoughts.off")},
		}
		args = args[1:]
	}
	if len(args) == 1 && trailing {
		return options
	}
	if len(args) == 2 && !trailing {
		return prompt.FilterHasPrefix(options, d.GetWordBeforeCursor(), true)
	}
	return nil
}
