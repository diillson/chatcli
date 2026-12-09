/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package providersdk

import (
	"context"
	"strings"
	"testing"

	"github.com/diillson/chatcli/pkg/providerproto"
)

// wired is a dialect plugin whose backend needs wire rules, in the
// handshake and (optionally) in one model.
type wired struct {
	wire      *providerproto.Wire
	modelWire *providerproto.Wire
}

func (wired) Info() providerproto.ProviderInfo {
	return providerproto.ProviderInfo{Name: "WIRED", DisplayName: map[string]string{"en": "Wired"}, Version: "0"}
}
func (wired) Mode() providerproto.Mode { return providerproto.ModeDialect }
func (w wired) Dialect() providerproto.Dialect {
	return providerproto.Dialect{API: providerproto.DialectOpenAIChat, BaseURL: "https://gw.example/v1", Wire: w.wire}
}
func (w wired) ListModels(context.Context, providerproto.Credential) ([]providerproto.Model, error) {
	return []providerproto.Model{{ID: "plain"}, {ID: "special", Wire: w.modelWire}}, nil
}

func hyphenated() *providerproto.Wire {
	return &providerproto.Wire{Endpoints: map[providerproto.Endpoint]string{providerproto.EndpointChat: "/chat-completions"}}
}

func initializeAs(c *providerproto.Conn, caps providerproto.HostCapabilities) (providerproto.InitializeResult, error) {
	var res providerproto.InitializeResult
	err := c.Call(context.Background(), providerproto.MethodInitialize, providerproto.InitializeParams{
		ProtocolVersions: []string{providerproto.ProtocolVersion},
		Host:             providerproto.HostInfo{Name: "oldhost", Version: "1.0.0"},
		Capabilities:     caps,
	}, &res)
	return res, err
}

func TestValidateRefusesMalformedWire(t *testing.T) {
	err := Validate(wired{wire: &providerproto.Wire{Body: &providerproto.WireBody{Drop: []string{"stream"}}}})
	if err == nil || !strings.Contains(err.Error(), "stream") {
		t.Fatalf("Validate = %v, want an error naming the reserved field", err)
	}
	if err := Validate(wired{wire: hyphenated()}); err != nil {
		t.Fatalf("valid wire refused: %v", err)
	}
}

// A host that predates wire rules would ignore them and request paths the
// backend does not serve. The plugin refuses the session instead, naming
// the host, and stays uninitialized.
func TestWireNeedsAHostThatAppliesIt(t *testing.T) {
	c, _, _ := host(t, wired{wire: hyphenated()})
	_, err := initializeAs(c, providerproto.HostCapabilities{})
	if code(err) != providerproto.ErrCodeInvalidRequest || !strings.Contains(err.Error(), "oldhost 1.0.0") {
		t.Fatalf("initialize on an old host = %v, want invalid request naming the host", err)
	}
	if err := c.Call(context.Background(), providerproto.MethodModelsList, nil, nil); code(err) != providerproto.ErrCodeInvalidRequest {
		t.Fatalf("models/list after a refused initialize = %v, want invalid request", err)
	}

	res, err := initializeAs(c, providerproto.HostCapabilities{DialectWire: true})
	if err != nil {
		t.Fatalf("initialize on a host with dialectWire: %v", err)
	}
	if res.Dialect == nil || res.Dialect.Wire == nil || res.Dialect.Wire.Endpoints[providerproto.EndpointChat] != "/chat-completions" {
		t.Fatalf("dialect = %+v, want the wire rules announced", res.Dialect)
	}
}

// The same holds for rules that only one model carries: they arrive after
// the handshake, so models/list is where an old host is refused.
func TestModelWireNeedsAHostThatAppliesIt(t *testing.T) {
	c, _, _ := host(t, wired{modelWire: hyphenated()})
	if _, err := initializeAs(c, providerproto.HostCapabilities{}); err != nil {
		t.Fatalf("a plugin without handshake wire must initialize anywhere: %v", err)
	}
	err := c.Call(context.Background(), providerproto.MethodModelsList, nil, nil)
	if code(err) != providerproto.ErrCodeInvalidRequest || !strings.Contains(err.Error(), "special") {
		t.Fatalf("models/list on an old host = %v, want invalid request naming the model", err)
	}

	c, _, _ = host(t, wired{modelWire: hyphenated()})
	if _, err := initializeAs(c, providerproto.HostCapabilities{DialectWire: true}); err != nil {
		t.Fatal(err)
	}
	var res providerproto.ModelsListResult
	if err := c.Call(context.Background(), providerproto.MethodModelsList, nil, &res); err != nil || len(res.Models) != 2 || res.Models[1].Wire == nil {
		t.Fatalf("models/list = %+v, %v", res, err)
	}

	c, _, _ = host(t, wired{modelWire: &providerproto.Wire{Query: map[string]string{"": "x"}}})
	if _, err := initializeAs(c, providerproto.HostCapabilities{DialectWire: true}); err != nil {
		t.Fatal(err)
	}
	if err := c.Call(context.Background(), providerproto.MethodModelsList, nil, nil); code(err) != providerproto.ErrCodeInternal || !strings.Contains(err.Error(), "special") {
		t.Fatalf("models/list with malformed model wire = %v, want an internal error naming the model", err)
	}
}
