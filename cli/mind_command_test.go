/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cli

import (
	"context"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/c-bata/go-prompt"
	"github.com/diillson/chatcli/cli/agent/runs"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/pkg/atrest"
	"github.com/diillson/chatcli/pkg/pulse"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var mindURLPattern = regexp.MustCompile(`http://127\.0\.0\.1:\d+/mind\?t=[0-9a-f]{32}`)

func TestMindOpensTheDecisionsPageOnTheSharedServer(t *testing.T) {
	c := newDashCLI(t)

	out := captureStdout(t, func() { c.handleMindCommand(context.Background(), "/mind") })
	url := mindURLPattern.FindString(out)
	require.NotEmpty(t, url, "output must carry the page address with its token: %q", out)
	assert.Contains(t, out, "/mind thoughts on", "the first open says reasoning text is off and how to turn it on")

	dash := captureStdout(t, func() { c.handleDashCommand(context.Background(), "/dash url") })
	assert.Equal(t, strings.Split(url, "/mind")[0], strings.Split(dashURLPattern.FindString(dash), "/?")[0], "one server serves both pages")
	require.Eventually(t, c.pulse.Recording, 3*time.Second, 10*time.Millisecond, "opening the page starts recording")

	resp, err := http.Get(strings.Split(url, "?")[0]) // #nosec G107 -- local test server
	require.NoError(t, err)
	page, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Contains(t, string(page), `"reason.cooldown":`, "the page receives the reason phrases")

	assert.Contains(t, captureStdout(t, func() { c.handleMindCommand(context.Background(), "/mind status") }), "reasoning text: off")
	assert.Contains(t, captureStdout(t, func() { c.handleMindCommand(context.Background(), "/mind bogus") }), "/mind [open|url|thoughts on|off|status|off]")

	stopped := captureStdout(t, func() { c.handleMindCommand(context.Background(), "/mind off") })
	assert.Contains(t, stopped, "stopped")
	assert.Contains(t, captureStdout(t, func() { c.handleMindCommand(context.Background(), "/mind status") }), "not running")
}

// Reasoning text is asked for by typing it, reaches the recorders through
// the lease, and stops being asked for the same way.
func TestMindThoughtsIsAnExplicitSwitch(t *testing.T) {
	c := newDashCLI(t)
	root := c.pulse.Root()

	assert.Contains(t, captureStdout(t, func() { c.handleMindCommand(context.Background(), "/mind thoughts") }), "/mind thoughts on|off")
	assert.Contains(t, captureStdout(t, func() { c.handleMindCommand(context.Background(), "/mind thoughts maybe") }), "/mind thoughts on|off")

	captureStdout(t, func() { c.handleMindCommand(context.Background(), "/mind thoughts off") })
	c.dash.mu.Lock()
	assert.Nil(t, c.dash.srv, "turning off what is not on starts nothing")
	c.dash.mu.Unlock()

	captureStdout(t, func() { c.handleMindCommand(context.Background(), "/mind url") })
	assert.False(t, pulse.LeaseContent(root, time.Now()), "opening the page asks for decisions only")

	// A surface that runs commands on the user's behalf cannot ask for it.
	headless := captureStdout(t, func() { c.handleMindCommand(context.Background(), "/mind thoughts on") })
	assert.Contains(t, headless, "terminal")
	assert.False(t, pulse.LeaseContent(root, time.Now()))
	c.replActive, c.unattended = true, true
	captureStdout(t, func() { c.handleMindCommand(context.Background(), "/mind thoughts on") })
	assert.False(t, pulse.LeaseContent(root, time.Now()), "an unattended run cannot ask either")
	c.unattended = false

	on := captureStdout(t, func() { c.handleMindCommand(context.Background(), "/mind thoughts on") })
	assert.Contains(t, on, "ON")
	assert.NotEmpty(t, mindURLPattern.FindString(on))
	assert.True(t, pulse.LeaseContent(root, time.Now()))
	require.Eventually(t, pulse.ContentShared, 3*time.Second, 10*time.Millisecond, "this process starts recording reasoning at once")
	assert.Contains(t, captureStdout(t, func() { c.handleMindCommand(context.Background(), "/mind status") }), "reasoning text: on")
	assert.Contains(t, captureStdout(t, func() { c.handleMindCommand(context.Background(), "/mind url") }), "reasoning text: on")

	off := captureStdout(t, func() { c.handleMindCommand(context.Background(), "/mind thoughts off") })
	assert.Contains(t, off, "OFF")
	assert.False(t, c.dash.srv.ContentShared())
}

// The agent's reasoning reaches the bus only through the content gate.
func TestEmitThoughtIsRecordedOnlyWhileContentIsShared(t *testing.T) {
	collect := pulseWatchFunc(t, "thought", func(ev pulse.Event) bool { return ev.Kind == pulse.KindDecision && ev.Name == pulse.AreaThought })
	_, run := runs.NewRegistry(4).Begin(context.Background(), runs.Info{Kind: runs.KindOrchestrator})
	a := &AgentMode{orchRun: run, runTurns: 3}

	a.emitThought("NOT-SHARED reasoning")
	a.emitThought("   ")
	pulse.Default().SetContentShared(true)
	t.Cleanup(func() { pulse.Default().SetContentShared(false) })
	a.emitThought("  shared reasoning  ")

	got := collect(1)
	require.Len(t, got, 1, "only the thought produced while content was shared")
	assert.Equal(t, run.ID(), got[0].Parent)
	assert.Equal(t, "3", got[0].Attrs["turn"])
	for _, ev := range pulse.Default().RecentDecisions(0) {
		assert.NotEqual(t, pulse.AreaThought, ev.Name, "reasoning is never kept for a later replay")
	}
}

func TestPulseContentIsSealedLikeEveryOtherStore(t *testing.T) {
	t.Setenv(atrest.EnvKey, "a test passphrase for sealing pulse content")
	stored, sealed, err := sealPulseContent("the model's reasoning")
	require.NoError(t, err)
	assert.True(t, sealed)
	assert.NotContains(t, stored, "reasoning")
	plain, err := openPulseContent(stored)
	require.NoError(t, err)
	assert.Equal(t, "the model's reasoning", plain)

	_, err = openPulseContent("not base64 !!")
	assert.Error(t, err)

	t.Setenv(atrest.EnvKey, "off")
	stored, sealed, err = sealPulseContent("in the clear by the user's choice")
	require.NoError(t, err)
	assert.False(t, sealed)
	assert.Equal(t, "in the clear by the user's choice", stored)
}

func TestMindCompleter(t *testing.T) {
	c := &ChatCLI{}
	at := func(text string) []string {
		buf := prompt.NewBuffer()
		buf.InsertText(text, false, true)
		var out []string
		for _, s := range c.getMindSuggestions(*buf.Document()) {
			out = append(out, s.Text)
		}
		return out
	}
	assert.Equal(t, []string{"open", "url", "thoughts", "status", "off"}, at("/mind "))
	assert.Equal(t, []string{"thoughts"}, at("/mind th"))
	assert.Equal(t, []string{"on", "off"}, at("/mind thoughts "))
	assert.Equal(t, []string{"on"}, at("/mind thoughts on"))
	assert.Empty(t, at("/mind thoughts on "))
	assert.Empty(t, at("/mind"))
}

var reasonTagPattern = regexp.MustCompile(`(?m)^\s*\w*[Rr]eason\w*\s*=\s*"([a-z_]+)"|^\s*skillWhy\w+\s*=\s*"([a-z_]+)"`)

// A reason tag is a contract with the page that translates it: every tag
// the engine can emit has a phrase in every language the page ships in.
func TestEveryReasonTagHasAPhraseInEveryLocale(t *testing.T) {
	tags := map[string]bool{}
	for _, file := range []string{"pulse_decisions.go", "agent/workers/pulse_decisions.go", "ctxmgr/pulse.go"} {
		src, err := os.ReadFile(file)
		require.NoError(t, err)
		for _, m := range reasonTagPattern.FindAllStringSubmatch(string(src), -1) {
			tags[m[1]+m[2]] = true
		}
	}
	require.Greater(t, len(tags), 80, "the scan must find the tags")
	for tag := range tags {
		for _, locale := range []string{"en", "en-US", "pt-BR"} {
			key := "mind.ui.reason." + tag
			phrase, ok := i18n.LookupIn(locale, key)
			assert.Truef(t, ok && phrase != "" && phrase != key, "%s has no phrase in %s", tag, locale)
		}
	}
	page := mindStrings()
	assert.NotEmpty(t, page["reason.cooldown"])
	assert.NotEmpty(t, page["area.skill"])
	assert.NotEmpty(t, page["verdict.blocked"])
	_, leaked := page["mind.ui.title"]
	assert.False(t, leaked, "keys reach the page without the catalog prefix")
}
