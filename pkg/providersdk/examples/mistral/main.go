/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

// Command mistral is a provider plugin for Mistral AI (La Plateforme): a
// complete, working example of a dialect-mode plugin for a real backend.
//
// The plugin owns three things — the login, the request headers and the
// model list — and chatcli talks to the backend with its built-in chat
// completions client, so streaming, native tools and usage come for free.
//
// Build it, check it and use it:
//
//	go build -o mistral-provider ./pkg/providersdk/examples/mistral
//	chatcli provider test --input api_key=$MISTRAL_API_KEY ./mistral-provider
//	chatcli provider install ./mistral-provider   # signed, see the docs
//	chatcli provider login mistral                # or export MISTRAL_API_KEY
//	chatcli --provider MISTRAL -p "Hello"
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/diillson/chatcli/pkg/providerproto"
	"github.com/diillson/chatcli/pkg/providersdk"
)

const (
	defaultBaseURL = "https://api.mistral.ai/v1"
	envAPIKey      = "MISTRAL_API_KEY"
	envBaseURL     = "MISTRAL_BASE_URL"
	credAPIKey     = "api_key"
	loginSession   = "api-key"
)

type mistral struct {
	baseURL string
	http    *http.Client
}

func newMistral() *mistral {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv(envBaseURL)), "/")
	if base == "" {
		base = defaultBaseURL
	}
	return &mistral{baseURL: base, http: &http.Client{Timeout: 20 * time.Second}}
}

func (*mistral) Info() providerproto.ProviderInfo {
	return providerproto.ProviderInfo{
		Name:        "MISTRAL",
		DisplayName: map[string]string{"en": "Mistral AI", "pt-BR": "Mistral AI"},
		Version:     "0.1.0",
		Description: map[string]string{
			"en":    "Mistral AI models through La Plateforme (api.mistral.ai)",
			"pt-BR": "Modelos da Mistral AI pela La Plateforme (api.mistral.ai)",
		},
	}
}

func (*mistral) Mode() providerproto.Mode { return providerproto.ModeDialect }

func (m *mistral) Dialect() providerproto.Dialect {
	return providerproto.Dialect{API: providerproto.DialectOpenAIChat, BaseURL: m.baseURL}
}

// AuthEnv: the key for unattended hosts (servers, pods) and the endpoint
// override for regional or self-hosted deployments.
func (*mistral) AuthEnv() []string { return []string{envAPIKey, envBaseURL} }

// apiKey prefers the stored credential and falls back to the environment.
func apiKey(c providerproto.Credential) string {
	if k := strings.TrimSpace(c[credAPIKey]); k != "" {
		return k
	}
	return strings.TrimSpace(os.Getenv(envAPIKey))
}

func (*mistral) AuthStatus(_ context.Context, c providerproto.Credential) (providerproto.AuthStatusResult, error) {
	if apiKey(c) == "" {
		return providerproto.AuthStatusResult{State: providerproto.AuthLoggedOut}, nil
	}
	return providerproto.AuthStatusResult{State: providerproto.AuthLoggedIn}, nil
}

func (m *mistral) Login(ctx context.Context, p providerproto.AuthLoginParams) (providerproto.AuthStep, error) {
	if key := strings.TrimSpace(p.Inputs[credAPIKey]); key != "" {
		return m.finishLogin(ctx, key)
	}
	return providerproto.AuthStep{
		Kind:    providerproto.StepPrompt,
		Session: loginSession,
		Message: map[string]string{
			"en":    "Create an API key at https://console.mistral.ai/api-keys",
			"pt-BR": "Crie uma chave de API em https://console.mistral.ai/api-keys",
		},
		Fields: []providerproto.PromptField{{
			ID:     credAPIKey,
			Label:  map[string]string{"en": "Mistral API key", "pt-BR": "Chave de API da Mistral"},
			Secret: true,
		}},
	}, nil
}

func (m *mistral) Continue(ctx context.Context, p providerproto.AuthContinueParams) (providerproto.AuthStep, error) {
	if p.Session != loginSession {
		return providerproto.AuthStep{}, providerproto.NewError(providerproto.ErrCodeInvalidParams, "unknown login session")
	}
	key := strings.TrimSpace(p.Inputs[credAPIKey])
	if key == "" {
		return providerproto.AuthStep{}, providerproto.NewError(providerproto.ErrCodeAuthRequired, "an API key is required")
	}
	return m.finishLogin(ctx, key)
}

// finishLogin rejects a key the backend refuses. A backend that cannot be
// reached does not block the login: the key is checked again on first use.
func (m *mistral) finishLogin(ctx context.Context, key string) (providerproto.AuthStep, error) {
	if _, err := m.fetchModels(ctx, key); err != nil {
		var perr *providerproto.Error
		if errors.As(err, &perr) && perr.Code == providerproto.ErrCodeAuthRequired {
			return providerproto.AuthStep{}, err
		}
		providersdk.Log(ctx, "warn", "could not verify the API key now: "+err.Error())
	}
	return providerproto.AuthStep{
		Kind:       providerproto.StepDone,
		Credential: providerproto.Credential{credAPIKey: key},
	}, nil
}

func (*mistral) Token(_ context.Context, c providerproto.Credential) (providerproto.AuthTokenResult, error) {
	key := apiKey(c)
	if key == "" {
		return providerproto.AuthTokenResult{}, providerproto.NewError(providerproto.ErrCodeAuthRequired, "not logged in to Mistral")
	}
	return providerproto.AuthTokenResult{Headers: map[string]string{"Authorization": "Bearer " + key}}, nil
}

func (m *mistral) ListModels(ctx context.Context, c providerproto.Credential) ([]providerproto.Model, error) {
	key := apiKey(c)
	if key == "" {
		return nil, providerproto.NewError(providerproto.ErrCodeAuthRequired, "not logged in to Mistral")
	}
	return m.fetchModels(ctx, key)
}

// apiModel is one entry of GET /v1/models.
type apiModel struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	MaxContextLength int    `json:"max_context_length"`
	Capabilities     *struct {
		CompletionChat  bool `json:"completion_chat"`
		FunctionCalling bool `json:"function_calling"`
		Vision          bool `json:"vision"`
	} `json:"capabilities"`
}

func (m *mistral) fetchModels(ctx context.Context, key string) ([]providerproto.Model, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.baseURL+"/models", nil)
	if err != nil {
		return nil, providerproto.NewError(providerproto.ErrCodeBadRequest, err.Error())
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")

	resp, err := m.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, providerproto.NewError(providerproto.ErrCodeCancelled, "cancelled")
		}
		return nil, providerproto.NewError(providerproto.ErrCodeUnavailable, "Mistral API unreachable: "+err.Error())
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, providerproto.NewError(providerproto.ErrCodeUnavailable, "reading the Mistral response: "+err.Error())
	}
	if resp.StatusCode != http.StatusOK {
		return nil, httpError(resp, body)
	}

	var payload struct {
		Data []apiModel `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, providerproto.NewError(providerproto.ErrCodeUnavailable, "unexpected Mistral response: "+err.Error())
	}

	seen := make(map[string]bool, len(payload.Data))
	models := make([]providerproto.Model, 0, len(payload.Data))
	for _, am := range payload.Data {
		// Embedding, moderation and OCR models share the listing; keep chat ones.
		if am.ID == "" || seen[am.ID] || (am.Capabilities != nil && !am.Capabilities.CompletionChat) {
			continue
		}
		seen[am.ID] = true
		model := providerproto.Model{ID: am.ID, ContextWindow: max(am.MaxContextLength, 0)}
		if am.Name != "" && am.Name != am.ID {
			model.DisplayName = am.Name
		}
		if am.Capabilities != nil {
			if am.Capabilities.FunctionCalling {
				model.Capabilities = append(model.Capabilities, "tools")
			}
			if am.Capabilities.Vision {
				model.Capabilities = append(model.Capabilities, "vision")
			}
		}
		models = append(models, model)
	}
	sort.Slice(models, func(i, j int) bool { return models[i].ID < models[j].ID })
	return models, nil
}

// httpError maps an upstream status to the protocol code that drives the
// host's reaction (re-login, backoff, failover).
func httpError(resp *http.Response, body []byte) *providerproto.Error {
	code := providerproto.ErrCodeBadRequest
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		code = providerproto.ErrCodeAuthRequired
	case resp.StatusCode == http.StatusTooManyRequests:
		code = providerproto.ErrCodeRateLimited
	case resp.StatusCode >= 500:
		code = providerproto.ErrCodeUnavailable
	}
	perr := providerproto.NewError(code, fmt.Sprintf("Mistral API returned %d: %s", resp.StatusCode, upstreamMessage(body)))
	perr.Data = &providerproto.ErrorData{HTTPStatus: resp.StatusCode}
	if secs, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && secs > 0 {
		perr.Data.RetryAfterMs = secs * 1000
	}
	return perr
}

func upstreamMessage(body []byte) string {
	var e struct {
		Message string `json:"message"`
		Detail  string `json:"detail"`
	}
	if json.Unmarshal(body, &e) == nil {
		if e.Message != "" {
			return e.Message
		}
		if e.Detail != "" {
			return e.Detail
		}
	}
	text := strings.TrimSpace(string(body))
	if len(text) > 200 {
		text = text[:200]
	}
	return text
}

func main() {
	if err := providersdk.Serve(context.Background(), newMistral()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
