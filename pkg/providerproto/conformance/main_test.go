/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package conformance

import (
	"context"
	"fmt"
	"os"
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

func TestMain(m *testing.M) {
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
