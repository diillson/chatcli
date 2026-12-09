/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/diillson/chatcli/pkg/providerproto"
	"github.com/diillson/chatcli/pkg/providersdk"
)

const goodKey = "good-key"

// backend fakes the slice of the Mistral API the plugin calls: GET
// /models, answering as status says once the key is right.
func backend(t *testing.T, status int, retryAfter string) *mistral {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+goodKey {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"detail":"Invalid API Key"}`))
			return
		}
		if status != http.StatusOK {
			if retryAfter != "" {
				w.Header().Set("Retry-After", retryAfter)
			}
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"message":"try later"}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[
			{"id":"mistral-small-latest","name":"mistral-small-2506","max_context_length":131072,"capabilities":{"completion_chat":true,"function_calling":true,"vision":true}},
			{"id":"codestral-latest","name":"codestral-latest","max_context_length":256000,"capabilities":{"completion_chat":true,"function_calling":true}},
			{"id":"mistral-embed","max_context_length":8192,"capabilities":{"completion_chat":false}},
			{"id":"mistral-small-latest","capabilities":{"completion_chat":true}},
			{"id":""}
		]}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv(envBaseURL, srv.URL+"/v1/")
	t.Setenv(envAPIKey, "")
	return newMistral()
}

func code(err error) int {
	var perr *providerproto.Error
	if errors.As(err, &perr) {
		return perr.Code
	}
	return 0
}

func TestPluginContract(t *testing.T) {
	m := backend(t, http.StatusOK, "")
	if err := providersdk.Validate(m); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if d := m.Dialect(); d.API != providerproto.DialectOpenAIChat || d.BaseURL == "" || d.BaseURL[len(d.BaseURL)-1] == '/' {
		t.Fatalf("Dialect = %+v, want openai-chat on the base URL without a trailing slash", d)
	}
	t.Setenv(envBaseURL, "")
	if got := newMistral().Dialect().BaseURL; got != defaultBaseURL {
		t.Fatalf("default base URL = %q, want %q", got, defaultBaseURL)
	}
	if env := m.AuthEnv(); len(env) != 2 || env[0] != envAPIKey {
		t.Fatalf("AuthEnv = %v", env)
	}
}

func TestLoginValidatesTheKey(t *testing.T) {
	m := backend(t, http.StatusOK, "")
	ctx := context.Background()

	step, err := m.Login(ctx, providerproto.AuthLoginParams{})
	if err != nil || step.Kind != providerproto.StepPrompt || len(step.Fields) != 1 || !step.Fields[0].Secret {
		t.Fatalf("Login without inputs = %+v, %v; want one secret prompt field", step, err)
	}
	done, err := m.Continue(ctx, providerproto.AuthContinueParams{Session: step.Session, Inputs: map[string]string{credAPIKey: " " + goodKey + " "}})
	if err != nil || done.Kind != providerproto.StepDone || done.Credential[credAPIKey] != goodKey {
		t.Fatalf("Continue with a good key = %+v, %v", done, err)
	}
	// Inputs on auth/login finish in one step (unattended hosts).
	if one, err := m.Login(ctx, providerproto.AuthLoginParams{Inputs: map[string]string{credAPIKey: goodKey}}); err != nil || one.Kind != providerproto.StepDone {
		t.Fatalf("Login with inputs = %+v, %v; want done", one, err)
	}

	if _, err := m.Continue(ctx, providerproto.AuthContinueParams{Session: step.Session, Inputs: map[string]string{credAPIKey: "wrong"}}); code(err) != providerproto.ErrCodeAuthRequired {
		t.Fatalf("a key the backend refuses = %v, want auth required", err)
	}
	if _, err := m.Continue(ctx, providerproto.AuthContinueParams{Session: step.Session}); code(err) != providerproto.ErrCodeAuthRequired {
		t.Fatalf("an empty key = %v, want auth required", err)
	}
	if _, err := m.Continue(ctx, providerproto.AuthContinueParams{Session: "other"}); code(err) != providerproto.ErrCodeInvalidParams {
		t.Fatalf("an unknown session = %v, want invalid params", err)
	}
}

// A backend that is down does not block the login: the key is checked
// again on first use.
func TestLoginSurvivesAnUnreachableBackend(t *testing.T) {
	m := backend(t, http.StatusServiceUnavailable, "")
	step, err := m.Login(context.Background(), providerproto.AuthLoginParams{Inputs: map[string]string{credAPIKey: goodKey}})
	if err != nil || step.Kind != providerproto.StepDone {
		t.Fatalf("Login with the backend down = %+v, %v; want done", step, err)
	}
}

func TestStatusAndTokenUseTheStoredKeyOrTheEnvironment(t *testing.T) {
	m := backend(t, http.StatusOK, "")
	ctx := context.Background()

	if st, _ := m.AuthStatus(ctx, nil); st.State != providerproto.AuthLoggedOut {
		t.Fatalf("status with no credential = %q, want logged_out", st.State)
	}
	if _, err := m.Token(ctx, nil); code(err) != providerproto.ErrCodeAuthRequired {
		t.Fatalf("token with no credential = %v, want auth required", err)
	}
	if _, err := m.ListModels(ctx, nil); code(err) != providerproto.ErrCodeAuthRequired {
		t.Fatalf("models with no credential = %v, want auth required", err)
	}

	stored := providerproto.Credential{credAPIKey: goodKey}
	if st, _ := m.AuthStatus(ctx, stored); st.State != providerproto.AuthLoggedIn {
		t.Fatalf("status with a stored key = %q", st.State)
	}
	if tok, err := m.Token(ctx, stored); err != nil || tok.Headers["Authorization"] != "Bearer "+goodKey {
		t.Fatalf("token = %+v, %v", tok, err)
	}

	// With nothing stored, the declared environment is the credential.
	t.Setenv(envAPIKey, goodKey)
	if st, _ := m.AuthStatus(ctx, nil); st.State != providerproto.AuthLoggedIn {
		t.Fatalf("status with the key in the environment = %q, want logged_in", st.State)
	}
	if models, err := m.ListModels(ctx, nil); err != nil || len(models) != 2 {
		t.Fatalf("models on the environment key = %v, %v", models, err)
	}
}

func TestListModelsKeepsChatModels(t *testing.T) {
	m := backend(t, http.StatusOK, "")
	models, err := m.ListModels(context.Background(), providerproto.Credential{credAPIKey: goodKey})
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 2 || models[0].ID != "codestral-latest" || models[1].ID != "mistral-small-latest" {
		t.Fatalf("models = %+v, want the two chat models, sorted, without duplicates", models)
	}
	small := models[1]
	if small.ContextWindow != 131072 || small.DisplayName != "mistral-small-2506" || len(small.Capabilities) != 2 {
		t.Fatalf("mistral-small-latest = %+v", small)
	}
	if models[0].DisplayName != "" {
		t.Fatalf("a name equal to the id is not a display name: %+v", models[0])
	}
}

func TestUpstreamStatusBecomesAProtocolCode(t *testing.T) {
	stored := providerproto.Credential{credAPIKey: goodKey}
	for name, tc := range map[string]struct {
		status     int
		retryAfter string
		want       int
		retryMs    int
	}{
		"rate limited": {http.StatusTooManyRequests, "7", providerproto.ErrCodeRateLimited, 7000},
		"unavailable":  {http.StatusBadGateway, "", providerproto.ErrCodeUnavailable, 0},
		"bad request":  {http.StatusBadRequest, "", providerproto.ErrCodeBadRequest, 0},
		"forbidden":    {http.StatusForbidden, "", providerproto.ErrCodeAuthRequired, 0},
	} {
		t.Run(name, func(t *testing.T) {
			m := backend(t, tc.status, tc.retryAfter)
			_, err := m.ListModels(context.Background(), stored)
			var perr *providerproto.Error
			if !errors.As(err, &perr) || perr.Code != tc.want || perr.Data == nil || perr.Data.HTTPStatus != tc.status || perr.Data.RetryAfterMs != tc.retryMs {
				t.Fatalf("error = %+v, want code %d with status %d and retry %dms", perr, tc.want, tc.status, tc.retryMs)
			}
		})
	}

	t.Setenv(envBaseURL, "http://127.0.0.1:1/v1")
	if _, err := newMistral().ListModels(context.Background(), stored); code(err) != providerproto.ErrCodeUnavailable {
		t.Fatalf("an unreachable backend = %v, want unavailable", err)
	}
}

func TestUpstreamMessage(t *testing.T) {
	for body, want := range map[string]string{
		`{"message":"m"}`: "m",
		`{"detail":"d"}`:  "d",
		` plain text `:    "plain text",
	} {
		if got := upstreamMessage([]byte(body)); got != want {
			t.Errorf("upstreamMessage(%q) = %q, want %q", body, got, want)
		}
	}
	long := make([]byte, 500)
	for i := range long {
		long[i] = 'x'
	}
	if got := upstreamMessage(long); len(got) != 200 {
		t.Errorf("a long body is cut to 200 bytes, got %d", len(got))
	}
}
