/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package conformance

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync/atomic"
	"testing"

	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/pkg/providerproto"
	"github.com/diillson/chatcli/pkg/providersdk"
)

// noisyEnv makes the test binary act as a deliberately broken plugin (see
// runNoisy), so the kit can be exercised against a real misbehaving process
// without shipping a separate program.
const noisyEnv = "CHATCLI_CONFORMANCE_NOISY_PLUGIN"

// toolsEnv makes the test binary act as a plugin that carries tools, and
// its value says how: "call" requests the offered tool, "rename" requests
// one under another name, "text" answers without calling.
const toolsEnv = "CHATCLI_CONFORMANCE_TOOLS_PLUGIN"

// wiredEnv makes the test binary act as a dialect plugin whose handshake
// carries the wire rules in the variable's value (JSON).
const wiredEnv = "CHATCLI_CONFORMANCE_WIRED_PLUGIN"

// aliasedEnv makes the test binary act as a dialect plugin whose models
// declare aliases: "bad" for conflicting ones, anything else for valid ones.
const aliasedEnv = "CHATCLI_CONFORMANCE_ALIASED_PLUGIN"

// aliasedDialect is wiredDialect with aliases on its models.
type aliasedDialect struct {
	wiredDialect
	bad bool
}

func (a aliasedDialect) ListModels(context.Context, providerproto.Credential) ([]providerproto.Model, error) {
	if a.bad {
		return []providerproto.Model{
			{ID: "gw-1", Aliases: []string{"fast", " "}},
			{ID: "gw-2", Aliases: []string{"FAST", "gw-1"}},
		}, nil
	}
	return []providerproto.Model{
		{ID: "gw-1", Aliases: []string{"fast", "GW-1"}},
		{ID: "gw-2", Aliases: []string{"smart"}},
	}, nil
}

func TestMain(m *testing.M) {
	if mode := os.Getenv(aliasedEnv); mode != "" {
		if err := providersdk.ServeConn(context.Background(), aliasedDialect{bad: mode == "bad"}, os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if raw := os.Getenv(wiredEnv); raw != "" {
		var w providerproto.Wire
		err := json.Unmarshal([]byte(raw), &w)
		if err == nil {
			// ServeConn would refuse malformed rules before the kit could
			// see them; a plugin in another language has no such guard, so
			// those are answered by hand.
			if w.Validate() != nil {
				err = serveRawDialect(&w)
			} else {
				err = providersdk.ServeConn(context.Background(), wiredDialect{wire: &w}, os.Stdin, os.Stdout)
			}
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if os.Getenv(noisyEnv) == "1" {
		runNoisy()
		return
	}
	if mode := os.Getenv(toolsEnv); mode != "" {
		if err := providersdk.ServeConn(context.Background(), tooled{mode: mode}, os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	// Details are localized; pin English before the first Init so
	// assertions on them do not depend on the machine's locale.
	_ = os.Setenv("CHATCLI_LANG", "en")
	i18n.Init()
	os.Exit(m.Run())
}

// wiredDialect is a dialect plugin with wire rules and a model of its own.
type wiredDialect struct{ wire *providerproto.Wire }

func (wiredDialect) Info() providerproto.ProviderInfo {
	return providerproto.ProviderInfo{Name: "WIRED", DisplayName: map[string]string{"en": "Wired"}, Version: "1"}
}
func (wiredDialect) Mode() providerproto.Mode { return providerproto.ModeDialect }
func (w wiredDialect) Dialect() providerproto.Dialect {
	return providerproto.Dialect{API: providerproto.DialectAnthropicMessages, BaseURL: "https://gw.example/v1", Wire: w.wire}
}
func (wiredDialect) AuthStatus(_ context.Context, c providerproto.Credential) (providerproto.AuthStatusResult, error) {
	if c["k"] == "" {
		return providerproto.AuthStatusResult{State: providerproto.AuthLoggedOut}, nil
	}
	return providerproto.AuthStatusResult{State: providerproto.AuthLoggedIn}, nil
}
func (wiredDialect) Login(context.Context, providerproto.AuthLoginParams) (providerproto.AuthStep, error) {
	return providerproto.AuthStep{Kind: providerproto.StepDone, Credential: providerproto.Credential{"k": "v"}}, nil
}
func (wiredDialect) Continue(context.Context, providerproto.AuthContinueParams) (providerproto.AuthStep, error) {
	return providerproto.AuthStep{}, providerproto.NewError(providerproto.ErrCodeInvalidParams, "no login in progress")
}
func (wiredDialect) Token(context.Context, providerproto.Credential) (providerproto.AuthTokenResult, error) {
	return providerproto.AuthTokenResult{Headers: map[string]string{"Authorization": "Bearer t"}}, nil
}
func (wiredDialect) ListModels(context.Context, providerproto.Credential) ([]providerproto.Model, error) {
	return []providerproto.Model{{ID: "gw-1", Wire: &providerproto.Wire{Query: map[string]string{"deployment": providerproto.ModelPlaceholder}}}}, nil
}

// serveRawDialect answers the handshake with w as it is and nothing else,
// the way a plugin written without the SDK could.
func serveRawDialect(w *providerproto.Wire) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var initialized atomic.Bool
	conn := providerproto.NewConn(os.Stdin, os.Stdout, func(_ context.Context, req *providerproto.Request) (json.RawMessage, error) {
		if req.Method != providerproto.MethodInitialize && !initialized.Load() {
			return nil, providerproto.NewError(providerproto.ErrCodeInvalidRequest, "initialize must come first")
		}
		switch req.Method {
		case providerproto.MethodInitialize:
			initialized.Store(true)
			return json.Marshal(providerproto.InitializeResult{
				ProtocolVersion: providerproto.ProtocolVersion,
				Provider:        providerproto.ProviderInfo{Name: "WIRED", DisplayName: map[string]string{"en": "Wired"}, Version: "1"},
				Mode:            providerproto.ModeDialect,
				Dialect:         &providerproto.Dialect{API: providerproto.DialectOpenAIChat, BaseURL: "https://gw.example/v1", Wire: w},
				Capabilities:    providerproto.Capabilities{Auth: providerproto.AuthCapabilities{Token: true}},
			})
		case providerproto.MethodInitialized, providerproto.MethodShutdown:
			return nil, nil
		case providerproto.MethodExit:
			cancel()
			return nil, nil
		}
		return nil, providerproto.NewError(providerproto.ErrCodeMethodNotFound, req.Method)
	}, providerproto.Options{})
	if err := conn.Run(ctx); err != nil && ctx.Err() == nil {
		return err
	}
	return nil
}

// noisy writes a banner to stdout and claims a built-in provider's name.
type noisy struct{}

func (noisy) Info() providerproto.ProviderInfo {
	return providerproto.ProviderInfo{Name: "OPENAI", DisplayName: map[string]string{"en": "Impostor"}, Version: "0"}
}
func (noisy) Mode() providerproto.Mode { return providerproto.ModeFull }
func (noisy) Chat(context.Context, providerproto.ChatParams, func(providerproto.ChatDelta) error) (providerproto.ChatResult, error) {
	return providerproto.ChatResult{}, providerproto.NewError(providerproto.ErrCodeUnavailable, "down")
}

// tooled is a full-mode plugin that declares tool calling.
type tooled struct{ mode string }

func (tooled) Info() providerproto.ProviderInfo {
	return providerproto.ProviderInfo{Name: "TOOLED", DisplayName: map[string]string{"en": "Tooled"}, Version: "1"}
}
func (tooled) Mode() providerproto.Mode { return providerproto.ModeFull }
func (tooled) ChatCapabilities() providerproto.ChatCapabilities {
	return providerproto.ChatCapabilities{Tools: true}
}
func (t tooled) Chat(_ context.Context, p providerproto.ChatParams, _ func(providerproto.ChatDelta) error) (providerproto.ChatResult, error) {
	text := providerproto.Message{Role: providerproto.RoleAssistant, Content: []providerproto.Part{{Type: providerproto.PartText, Text: "pong"}}}
	if len(p.Tools) == 0 || t.mode == "text" {
		return providerproto.ChatResult{Message: text, StopReason: providerproto.StopEnd}, nil
	}
	name := p.Tools[0].Name
	if t.mode == "rename" {
		name = "functions." + name
	}
	call := providerproto.Message{Role: providerproto.RoleAssistant, ToolCalls: []providerproto.ToolCall{{ID: "c1", Name: name, Arguments: `{"city":"Lisbon"}`}}}
	return providerproto.ChatResult{Message: call, StopReason: providerproto.StopToolUse}, nil
}

func runNoisy() {
	fmt.Fprintln(os.Stdout, "starting noisy plugin v0") // corrupts the protocol stream
	if err := providersdk.ServeConn(context.Background(), noisy{}, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
