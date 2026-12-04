/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package bedrock

import (
	"crypto/tls"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/diillson/chatcli/pkg/pqtls"
	"go.uber.org/zap"
)

func TestBuildCorporateHTTPClientUnset(t *testing.T) {
	t.Setenv("CHATCLI_BEDROCK_INSECURE_SKIP_VERIFY", "")
	t.Setenv("CHATCLI_BEDROCK_CA_BUNDLE", "")
	t.Setenv("CHATCLI_TLS_INSECURE_SKIP_VERIFY", "")
	t.Setenv("CHATCLI_CA_BUNDLE", "")
	t.Setenv("CHATCLI_TLS_PQ", "")
	client, note := buildCorporateHTTPClient(zap.NewNop())
	if client != nil || note != "" {
		t.Fatalf("expected SDK default client when no override is set, got %v / %q", client, note)
	}
	// Modes that cover only ChatCLI's own links leave the SDK client too.
	for _, mode := range []string{"require", "cnsa"} {
		t.Setenv("CHATCLI_TLS_PQ", mode)
		if client, _ := buildCorporateHTTPClient(zap.NewNop()); client != nil {
			t.Fatalf("CHATCLI_TLS_PQ=%s replaced the SDK client", mode)
		}
	}
}

// Under the modes that constrain outbound connections, Bedrock gets a
// client whose transport refuses a classical key exchange, with or without
// a trust override.
func TestBuildCorporateHTTPClientPostQuantumPolicy(t *testing.T) {
	t.Setenv("CHATCLI_BEDROCK_INSECURE_SKIP_VERIFY", "")
	t.Setenv("CHATCLI_BEDROCK_CA_BUNDLE", "")
	t.Setenv("CHATCLI_TLS_INSECURE_SKIP_VERIFY", "")
	t.Setenv("CHATCLI_CA_BUNDLE", "")
	hybridOnly := func(client aws.HTTPClient) bool {
		bc, ok := client.(*awshttp.BuildableClient)
		if !ok {
			return false
		}
		cfg := bc.GetTransport().TLSClientConfig
		if cfg == nil || len(cfg.CurvePreferences) == 0 || cfg.MinVersion != tls.VersionTLS13 {
			return false
		}
		for _, g := range cfg.CurvePreferences {
			if !pqtls.IsPostQuantum(g) {
				return false
			}
		}
		return true
	}
	for _, mode := range []string{"require-all", "cnsa-all"} {
		t.Setenv("CHATCLI_TLS_PQ", mode)
		client, note := buildCorporateHTTPClient(zap.NewNop())
		if !hybridOnly(client) || note != "" {
			t.Fatalf("%s without a trust override: client=%T note=%q", mode, client, note)
		}
	}
	t.Setenv("CHATCLI_TLS_INSECURE_SKIP_VERIFY", "true")
	if client, _ := buildCorporateHTTPClient(zap.NewNop()); !hybridOnly(client) {
		t.Fatal("the policy was lost when a trust override is set")
	}
}

func TestBuildCorporateHTTPClientGlobalInsecureFallback(t *testing.T) {
	t.Setenv("CHATCLI_BEDROCK_INSECURE_SKIP_VERIFY", "")
	t.Setenv("CHATCLI_BEDROCK_CA_BUNDLE", "")
	t.Setenv("CHATCLI_TLS_INSECURE_SKIP_VERIFY", "true")
	t.Setenv("CHATCLI_CA_BUNDLE", "")
	client, note := buildCorporateHTTPClient(zap.NewNop())
	if client == nil {
		t.Fatal("expected a custom client when the global insecure override is set")
	}
	if note == "" {
		t.Fatal("expected the insecure warning note")
	}
}

func TestBuildCorporateHTTPClientBedrockBundleKeepsPrecedence(t *testing.T) {
	// A Bedrock-specific bundle pointing to a missing file must fail open
	// (nil client), even when the global bundle var also points somewhere —
	// proving the Bedrock-specific var is the one being read.
	t.Setenv("CHATCLI_BEDROCK_INSECURE_SKIP_VERIFY", "")
	t.Setenv("CHATCLI_TLS_INSECURE_SKIP_VERIFY", "")
	t.Setenv("CHATCLI_BEDROCK_CA_BUNDLE", t.TempDir()+"/missing-bedrock.pem")
	t.Setenv("CHATCLI_CA_BUNDLE", t.TempDir()+"/missing-global.pem")
	client, _ := buildCorporateHTTPClient(zap.NewNop())
	if client != nil {
		t.Fatal("unreadable bundle must fall back to the SDK default client")
	}
}
