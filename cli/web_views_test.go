/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/diillson/chatcli/cli/taskgraph"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/pkg/pulse"
)

func viewByID(t *testing.T, c *ChatCLI, id string) WebViewRPC {
	t.Helper()
	for _, v := range c.WebViewsRPC() {
		if v.ID == id {
			return v
		}
	}
	t.Fatalf("no view %q", id)
	return WebViewRPC{}
}

func TestLiveViewsAreOffUntilTurnedOn(t *testing.T) {
	c := newDashCLI(t)
	ctx := context.Background()
	pulse.ReleaseLease(c.pulse.Root())
	for _, id := range []string{WebViewDash, WebViewMind} {
		v := viewByID(t, c, id)
		assert.Equal(t, WebViewOff, v.State)
		assert.True(t, v.Switch)
		assert.Equal(t, "/"+id, v.Command, "the card shows the command that does the same")
	}

	require.NoError(t, c.SwitchWebViewRPC(ctx, WebViewMind, true))
	assert.Equal(t, WebViewOn, viewByID(t, c, WebViewDash).State, "both read one recording")
	require.Eventually(t, c.pulse.Recording, 3*time.Second, 10*time.Millisecond)

	require.NoError(t, c.SwitchWebViewRPC(ctx, WebViewDash, false))
	assert.Equal(t, WebViewOff, viewByID(t, c, WebViewMind).State)
	assert.False(t, pulse.LeaseActive(c.pulse.Root(), time.Now()))
	require.NoError(t, c.SwitchWebViewRPC(ctx, WebViewDash, false), "off twice is off")
	assert.ErrorIs(t, c.SwitchWebViewRPC(ctx, WebViewTasks, true), errWebView)
}

func TestLiveViewsFollowAnotherProcess(t *testing.T) {
	c := newDashCLI(t)
	root := c.pulse.Root()
	require.NoError(t, pulse.RenewLease(root, "other", time.Minute))
	t.Cleanup(func() { pulse.ReleaseLease(root) })
	v := viewByID(t, c, WebViewDash)
	assert.Equal(t, WebViewOn, v.State)
	assert.False(t, v.Switch, "what another process turned on is not ours to stop")
}

// Typing the command in the page turns the view on and says where it is.
func TestDashCommandInThePagePointsAtTheView(t *testing.T) {
	c := newDashCLI(t)
	c.commandHandler = NewCommandHandler(c)
	out, err := c.RunWebCommandRPC(context.Background(), "/dash url")
	require.NoError(t, err)
	assert.Regexp(t, dashURLPattern, out)
	assert.Contains(t, out, webViewText("", "web.command.views.here"))
	assert.Equal(t, WebViewOn, viewByID(t, c, WebViewDash).State)
	out, err = c.RunWebCommandRPC(context.Background(), "/dash off")
	require.NoError(t, err)
	assert.NotContains(t, out, webViewText("", "web.command.views.here"))
}

func TestTaskViewFillsWithTheFirstRun(t *testing.T) {
	c := &ChatCLI{logger: zap.NewNop()}
	assert.Equal(t, WebViewUnavailable, viewByID(t, c, WebViewTasks).State)
	assert.Equal(t, WebViewUnavailable, viewByID(t, c, WebViewDash).State)
	assert.Error(t, c.SwitchWebViewRPC(context.Background(), WebViewDash, true), "there is nothing to record into")

	base := t.TempDir()
	c.taskGraphAdapter = newTaskGraphAdapter(c, c.logger)
	c.taskGraphAdapter.baseDirFn = func() (string, error) { return base, nil }
	assert.Equal(t, WebViewEmpty, viewByID(t, c, WebViewTasks).State)
	_, err := taskgraph.CreateRun(base, &taskgraph.Graph{Name: "r", Tasks: []*taskgraph.Task{{ID: "T1", Prompt: "p"}}})
	require.NoError(t, err)
	assert.Equal(t, WebViewOn, viewByID(t, c, WebViewTasks).State)
}

func TestWebViewHandlerServesThePagesBehindTheToken(t *testing.T) {
	c := newDashCLI(t)
	base := t.TempDir()
	c.taskGraphAdapter = newTaskGraphAdapter(c, c.logger)
	c.taskGraphAdapter.baseDirFn = func() (string, error) { return base, nil }
	const host, token = "127.0.0.1:4242", "web-token"
	h := c.WebViewHandler(WebViewMount{Base: "/view", Host: host, Token: token, History: func(session string) []models.Message {
		if session != "web" {
			return nil
		}
		return []models.Message{{Role: "user", Content: "draw </script> this"}, {Role: "assistant", Content: "done"}}
	}})
	get := func(method, path, as string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+host+path, nil)
		r.Host = as
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	conv := "/graph/?source=conversation&session=web&lang=pt-BR"
	for _, x := range []struct {
		method, path, host string
		want               int
	}{
		{http.MethodGet, "/pulse/", host, http.StatusOK},
		{http.MethodGet, "/pulse/mind?lang=pt-BR", host, http.StatusOK},
		{http.MethodGet, "/tasks/?t=" + token, host, http.StatusOK},
		{http.MethodGet, "/tasks/", host, http.StatusForbidden},
		{http.MethodGet, conv, host, http.StatusForbidden},
		{http.MethodGet, conv + "&t=wrong", host, http.StatusForbidden},
		{http.MethodGet, conv + "&t=" + token, "evil.test", http.StatusForbidden},
		{http.MethodPost, conv + "&t=" + token, host, http.StatusNotFound},
		{http.MethodGet, "/graph/?source=other&t=" + token, host, http.StatusNotFound},
		{http.MethodGet, "/graph/?source=memory&t=" + token, host, http.StatusOK},
	} {
		assert.Equal(t, x.want, get(x.method, x.path, x.host).Code, "%s %s as %s", x.method, x.path, x.host)
	}

	w := get(http.MethodGet, conv+"&t="+token, host)
	body := w.Body.String()
	assert.Contains(t, body, "Grafo da conversa", "the page speaks the language it was asked in")
	assert.Contains(t, body, `draw \u003c/script\u003e this`, "what a person wrote cannot close the script")
	assert.Contains(t, body, `"hosted":true`)
	assert.NotContains(t, body, token)
	assert.Contains(t, w.Header().Get("Content-Security-Policy"), "frame-ancestors 'self'")

	hostile := get(http.MethodGet, "/graph/?source=conversation&session=web&lang=%3C/script%3Eevil&t="+token, host).Body.String()
	assert.NotContains(t, hostile, "evil", "the page must not repeat what the request said")

	empty := get(http.MethodGet, "/graph/?source=conversation&session=other&t="+token, host).Body.String()
	assert.Contains(t, empty, webViewText("", "web.ui.views.conversation.empty"))
	assert.False(t, strings.Contains(empty, "draw "), "one conversation never shows another's")
}
