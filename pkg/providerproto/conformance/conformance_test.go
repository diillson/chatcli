/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package conformance

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func build(t *testing.T, pkg string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "plugin")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	out, err := exec.Command("go", "build", "-o", bin, pkg).CombinedOutput()
	if err != nil {
		t.Fatalf("go build %s: %v\n%s", pkg, err, out)
	}
	return bin
}

func statuses(r *Report) map[string]Check {
	m := map[string]Check{}
	for _, c := range r.Checks {
		m[c.ID] = c
	}
	return m
}

func TestEchoPluginPassesEveryCheck(t *testing.T) {
	bin := build(t, "github.com/diillson/chatcli/pkg/providersdk/examples/echo")
	rep, err := Run(context.Background(), Options{
		Command: []string{bin},
		Inputs:  map[string]string{"token": "demo"},
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	got := statuses(rep)
	for _, id := range []string{
		"lifecycle.before_initialize", "initialize", "protocol.unknown_method",
		"auth.login", "auth.status", "auth.token", "auth.status_without_credential",
		"models.list", "chat.send", "chat.unknown_model", "chat.stream",
		"chat.cancel", "tokens.count", "lifecycle.exit", "protocol.stdout_clean",
	} {
		c, ok := got[id]
		if !ok {
			t.Errorf("check %s did not run", id)
			continue
		}
		if c.Status != Pass {
			t.Errorf("%s = %s (%s)", id, c.Status, c.Detail)
		}
	}
	if !rep.Passed() {
		t.Fatalf("report failed: %+v\nstderr: %s", rep.Checks, rep.Stderr)
	}
}

// A plugin started with the credential in its declared environment may
// report logged_in without a stored one; with nothing declared set, that
// answer stays a failure (see the echo run above).
func TestEnvCredentialIsNotALoginWithoutCredential(t *testing.T) {
	bin := build(t, "github.com/diillson/chatcli/pkg/providersdk/examples/echo")
	rep, err := Run(context.Background(), Options{
		Command: []string{bin},
		Env:     []string{"ECHO_TOKEN=from-env"},
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	c, ok := statuses(rep)["auth.status_without_credential"]
	if !ok || c.Status != Pass || !strings.Contains(c.Detail, "ECHO_TOKEN") {
		t.Fatalf("auth.status_without_credential = %+v, want a pass naming ECHO_TOKEN", c)
	}
	if !rep.Passed() {
		t.Fatalf("report failed: %+v\nstderr: %s", rep.Checks, rep.Stderr)
	}
}

// The Mistral example is a dialect plugin for a real backend: against a
// stand-in for that backend it passes every check that applies to it.
func TestMistralExamplePassesAgainstAFakeBackend(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer demo-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"mistral-small-latest","max_context_length":131072,"capabilities":{"completion_chat":true,"function_calling":true}}]}`))
	}))
	defer api.Close()

	bin := build(t, "github.com/diillson/chatcli/pkg/providersdk/examples/mistral")
	rep, err := Run(context.Background(), Options{
		Command: []string{bin},
		Inputs:  map[string]string{"api_key": "demo-key"},
		Env:     []string{"MISTRAL_BASE_URL=" + api.URL + "/v1", "MISTRAL_API_KEY="},
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	got := statuses(rep)
	for _, id := range []string{"initialize", "auth.login", "auth.status", "auth.token", "auth.status_without_credential", "models.list", "lifecycle.exit", "protocol.stdout_clean"} {
		if c, ok := got[id]; !ok || c.Status != Pass {
			t.Errorf("%s = %+v, want pass", id, c)
		}
	}
	if !rep.Passed() {
		t.Fatalf("report failed: %+v\nstderr: %s", rep.Checks, rep.Stderr)
	}
}

// Without login inputs the auth-dependent checks are skipped, never failed:
// a skip tells the author what to pass, a fail would blame the plugin.
func TestMissingInputsSkipInsteadOfFailing(t *testing.T) {
	bin := build(t, "github.com/diillson/chatcli/pkg/providersdk/examples/echo")
	rep, err := Run(context.Background(), Options{Command: []string{bin}, Timeout: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	got := statuses(rep)
	if c := got["auth.login"]; c.Status != Skip || !strings.Contains(c.Detail, "token") {
		t.Fatalf("auth.login = %+v, want a skip naming the token field", c)
	}
	if c := got["chat.send"]; c.Status != Skip {
		t.Fatalf("chat.send = %+v, want skip", c)
	}
	if !rep.Passed() {
		t.Fatalf("report failed: %+v", rep.Checks)
	}
}

func TestBrokenPluginIsReported(t *testing.T) {
	rep, err := Run(context.Background(), Options{
		Command: []string{os.Args[0], "-test.run=^$"},
		Env:     []string{noisyEnv + "=1"},
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Passed() {
		t.Fatal("a broken plugin passed")
	}
	got := statuses(rep)
	if c := got["initialize"]; c.Status != Fail || !strings.Contains(c.Detail, "built-in") {
		t.Errorf("initialize = %+v, want a fail for impersonating a built-in", c)
	}
	if c := got["protocol.stdout_clean"]; c.Status != Fail {
		t.Errorf("stdout_clean = %+v, want fail", c)
	}
}

func TestRunRejectsMissingBinary(t *testing.T) {
	if _, err := Run(context.Background(), Options{Command: []string{filepath.Join(t.TempDir(), "nope")}}); err == nil {
		t.Fatal("expected a start error")
	}
}

// chat.tools offers one function: a call to it or a text answer passes, a
// call under a name the host never offered fails, and a plugin that does
// not declare tools is skipped.
func TestToolCallingCheck(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for mode, want := range map[string]Status{"call": Pass, "text": Pass, "rename": Fail} {
		rep, err := Run(context.Background(), Options{
			Command: []string{self}, Env: []string{toolsEnv + "=" + mode}, Model: "m", Timeout: 10 * time.Second,
		})
		if err != nil {
			t.Fatal(err)
		}
		c, ok := statuses(rep)["chat.tools"]
		if !ok || c.Status != want {
			t.Errorf("mode %s: chat.tools = %+v, want %s", mode, c, want)
		}
		if mode == "rename" && !strings.Contains(c.Detail, "functions.get_weather") {
			t.Errorf("the failure must name the call that came back: %q", c.Detail)
		}
	}

	bin := build(t, "github.com/diillson/chatcli/pkg/providersdk/examples/echo")
	rep, err := Run(context.Background(), Options{Command: []string{bin}, Inputs: map[string]string{"token": "demo"}, Timeout: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if c := statuses(rep)["chat.tools"]; c.Status != Skip {
		t.Fatalf("echo declares no tools: chat.tools = %+v, want skip", c)
	}
}

// A dialect plugin with wire rules gets them resolved for the model under
// test: the report shows the URLs the host will request, the plugin's
// rules merged with the model's.
func TestDialectWireIsResolvedInTheReport(t *testing.T) {
	rep, err := Run(context.Background(), Options{
		Command: []string{os.Args[0]},
		Env:     []string{wiredEnv + `={"endpoints":{"chat":"/chat-completions","countTokens":"/tokens/{model}"},"query":{"api-version":"2"},"body":{"drop":["metadata"],"set":{"provider":"acme"}}}`},
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	c, ok := statuses(rep)["dialect.wire"]
	if !ok || c.Status != Pass {
		t.Fatalf("dialect.wire = %+v, want pass\nchecks: %+v\nstderr: %s", c, rep.Checks, rep.Stderr)
	}
	for _, want := range []string{
		"chat=https://gw.example/v1/chat-completions?api-version=2&deployment=gw-1",
		"countTokens=https://gw.example/v1/tokens/gw-1?api-version=2&deployment=gw-1",
		"2 body rule(s)",
	} {
		if !strings.Contains(c.Detail, want) {
			t.Errorf("detail %q lacks %q", c.Detail, want)
		}
	}
	if !rep.Passed() {
		t.Fatalf("report failed: %+v\nstderr: %s", rep.Checks, rep.Stderr)
	}
}

// Plugins without wire rules, or not in dialect mode, skip the check.
func TestDialectWireIsSkippedWithoutRules(t *testing.T) {
	bin := build(t, "github.com/diillson/chatcli/pkg/providersdk/examples/echo")
	rep, err := Run(context.Background(), Options{Command: []string{bin}, Inputs: map[string]string{"token": "demo"}, Timeout: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if c := statuses(rep)["dialect.wire"]; c.Status != Skip {
		t.Fatalf("dialect.wire on a full-mode plugin = %+v, want skip", c)
	}
}

// Malformed rules from a plugin that has no SDK to stop them fail the
// handshake check, with the rule named.
func TestMalformedDialectWireFailsInitialize(t *testing.T) {
	rep, err := Run(context.Background(), Options{
		Command: []string{os.Args[0]},
		Env:     []string{wiredEnv + `={"endpoints":{"chat":"chat-completions"}}`},
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	got := statuses(rep)
	if c := got["initialize"]; c.Status != Fail || !strings.Contains(c.Detail, "chat-completions") {
		t.Fatalf("initialize = %+v, want a failure naming the endpoint value", c)
	}
	if c := got["dialect.wire"]; c.Status != Fail {
		t.Fatalf("dialect.wire = %+v, want fail", c)
	}
}

// Aliases that would not say which model was meant fail models.list, each
// one named; valid aliases pass.
func TestModelAliasesAreChecked(t *testing.T) {
	rep, err := Run(context.Background(), Options{
		Command: []string{os.Args[0]},
		Env:     []string{aliasedEnv + "=bad"},
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	c := statuses(rep)["models.list"]
	if c.Status != Fail {
		t.Fatalf("models.list = %+v, want fail\nstderr: %s", c, rep.Stderr)
	}
	for _, want := range []string{
		"model gw-1 has an empty alias",
		`alias "FAST" of model gw-2 is already an alias of model gw-1`,
		`model gw-2: alias "gw-1" is the id of another model`,
	} {
		if !strings.Contains(c.Detail, want) {
			t.Errorf("detail %q lacks %q", c.Detail, want)
		}
	}

	rep, err = Run(context.Background(), Options{
		Command: []string{os.Args[0]},
		Env:     []string{aliasedEnv + "=ok"},
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if c := statuses(rep)["models.list"]; c.Status != Pass {
		t.Fatalf("models.list with valid aliases = %+v, want pass\nstderr: %s", c, rep.Stderr)
	}
}
