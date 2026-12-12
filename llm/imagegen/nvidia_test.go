/*
 * ChatCLI - NVIDIA image backend tests.
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package imagegen

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.uber.org/zap"
)

var (
	jpegBytes = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00}
	pngBytes  = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 0}
)

type nvidiaCall struct {
	path string
	auth string
	body map[string]interface{}
}

// fakeNvidia serves the two response shapes and records every request.
func fakeNvidia(t *testing.T, reply func(path string) (int, string)) (*httptest.Server, *[]nvidiaCall) {
	t.Helper()
	var calls []nvidiaCall
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		calls = append(calls, nvidiaCall{path: r.URL.Path, auth: r.Header.Get("Authorization"), body: body})
		status, payload := reply(r.URL.Path)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(payload))
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func fluxReply(data []byte) string {
	return `{"artifacts":[{"base64":"` + base64.StdEncoding.EncodeToString(data) + `","finishReason":"SUCCESS","seed":7}]}`
}

func TestNvidiaFluxRequestAndResponse(t *testing.T) {
	srv, calls := fakeNvidia(t, func(string) (int, string) { return 200, fluxReply(jpegBytes) })
	p, err := NewNvidia(srv.URL+"/v1/", " nvapi-k ", "", zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	if p.Name() != "nvidia" || p.Model() != defaultNvidiaImageModel {
		t.Fatalf("name/model = %q/%q", p.Name(), p.Model())
	}
	imgs, err := p.Generate(context.Background(), "a red fox", Options{Size: "1920x1080", N: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(imgs) != 2 || imgs[0].Mime != "image/jpeg" || imgs[0].Ext != "jpg" || string(imgs[0].Data) != string(jpegBytes) {
		t.Fatalf("images = %+v", imgs)
	}
	// One image per request, so N=2 is two calls.
	if len(*calls) != 2 {
		t.Fatalf("calls = %d, want 2", len(*calls))
	}
	c := (*calls)[0]
	if c.path != "/v1/genai/black-forest-labs/flux.2-klein-4b" || c.auth != "Bearer nvapi-k" {
		t.Fatalf("request = %+v", c)
	}
	// The schema is closed: only the prompt and a size on the model's grid.
	if len(c.body) != 3 || c.body["prompt"] != "a red fox" || c.body["width"] != float64(1344) || c.body["height"] != float64(1088) {
		t.Fatalf("body = %v", c.body)
	}
}

// The endpoints answer with JPEG today; the bytes decide the type, so a
// PNG would still be saved with the right extension.
func TestNvidiaImageTypeFollowsTheBytes(t *testing.T) {
	srv, _ := fakeNvidia(t, func(string) (int, string) { return 200, fluxReply(pngBytes) })
	p, _ := NewNvidia(srv.URL, "k", "", zap.NewNop())
	imgs, err := p.Generate(context.Background(), "x", Options{})
	if err != nil || len(imgs) != 1 || imgs[0].Mime != "image/png" || imgs[0].Ext != "png" {
		t.Fatalf("images = %+v, %v", imgs, err)
	}
}

func TestNvidiaErrors(t *testing.T) {
	if _, err := NewNvidia("", " ", "", nil); err == nil {
		t.Fatal("a missing key must be refused")
	}
	p, _ := NewNvidia("http://127.0.0.1:1/v1", "k", "", nil)
	if _, err := p.Generate(context.Background(), "  ", Options{}); err == nil {
		t.Fatal("an empty prompt must be refused")
	}
	if _, err := p.Generate(context.Background(), "x", Options{}); err == nil || !strings.Contains(err.Error(), "request failed") {
		t.Fatalf("unreachable host: %v", err)
	}

	cases := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"http error", 422, `{"detail":"width must be one of 768..1344 nvapi-Ab3dEf6hIj9kLm2nOp5qRs8tUv1w"}`, "returned 422"},
		{"filtered", 200, `{"artifacts":[{"base64":"","finishReason":"CONTENT_FILTERED"}]}`, "content_filtered"},
		{"no image", 200, `{"artifacts":[]}`, "no decodable image"},
		{"bad base64", 200, `{"artifacts":[{"base64":"***","finishReason":"SUCCESS"}]}`, "no decodable image"},
		{"bad json", 200, `not json`, "decode"},
	}
	for _, c := range cases {
		srv, _ := fakeNvidia(t, func(string) (int, string) { return c.status, c.body })
		p, _ := NewNvidia(srv.URL, "k", "black-forest-labs/flux-3-image-klein", zap.NewNop())
		_, err := p.Generate(context.Background(), "x", Options{})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to contain %q", c.name, err, c.want)
		}
		if err != nil && strings.Contains(err.Error(), "nvapi-Ab3d") {
			t.Errorf("%s: the error leaks a key: %v", c.name, err)
		}
	}
}

// A failure after the first image keeps what was already generated.
func TestNvidiaPartialBatch(t *testing.T) {
	n := 0
	srv, _ := fakeNvidia(t, func(string) (int, string) {
		n++
		if n == 1 {
			return 200, fluxReply(jpegBytes)
		}
		return 429, `{"detail":"rate limited"}`
	})
	p, _ := NewNvidia(srv.URL, "k", "", zap.NewNop())
	imgs, err := p.Generate(context.Background(), "x", Options{N: 3})
	if err != nil || len(imgs) != 1 {
		t.Fatalf("imgs = %d, err = %v; want the one image that succeeded", len(imgs), err)
	}
}

func TestNvidiaSizes(t *testing.T) {
	for in, want := range map[int]int{0: 768, 512: 768, 800: 832, 1024: 1024, 1055: 1024, 1056: 1088, 1344: 1344, 4096: 1344} {
		if got := nvidiaFluxSize(in); got != want {
			t.Errorf("nvidiaFluxSize(%d) = %d, want %d", in, got, want)
		}
	}
	cases := []struct{ w, h, ww, wh int }{
		{1024, 1024, 1024, 1024},
		{100, 100, 512, 512},
		{1000, 700, 1008, 704},
		{1920, 1080, 1232, 848}, // clamped to 1568x1088, then scaled under the pixel cap
		{4000, 4000, 1024, 1024},
	}
	for _, c := range cases {
		w, h := nvidiaFlux3Size(c.w, c.h)
		if w%16 != 0 || h%16 != 0 || w < 512 || h < 512 || w > 1568 || h > 1568 || w*h > nvidiaFlux3MaxPixels {
			t.Errorf("nvidiaFlux3Size(%d,%d) = %dx%d is outside the model's limits", c.w, c.h, w, h)
		}
		if w != c.ww || h != c.wh {
			t.Errorf("nvidiaFlux3Size(%d,%d) = %dx%d, want %dx%d", c.w, c.h, w, h, c.ww, c.wh)
		}
	}
	if w, h := nvidiaFlux3Size(1920, 1080); w <= h {
		t.Errorf("a landscape size must stay landscape, got %dx%d", w, h)
	}
}

func TestNvidiaFactoryAndSelection(t *testing.T) {
	for _, k := range []string{"CHATCLI_IMAGE_PROVIDER", "CHATCLI_IMAGE_MODEL", "CHATCLI_IMAGE_URL", "CHATCLI_IMAGE_EDIT_PROVIDER",
		"OPENAI_API_KEY", "GOOGLEAI_API_KEY", "GEMINI_API_KEY", "XAI_API_KEY", "ZAI_API_KEY", "MINIMAX_API_KEY", "NVIDIA_API_KEY"} {
		t.Setenv(k, "")
	}
	// Pinned without a key: disabled, never another account.
	t.Setenv("CHATCLI_IMAGE_PROVIDER", "nvidia")
	if p := NewFromEnv(nil); !IsNull(p) {
		t.Fatalf("pinned nvidia without a key built %q", p.Name())
	}
	t.Setenv("NVIDIA_API_KEY", "k")
	p := NewFromEnv(nil)
	if p.Name() != "nvidia" || ModelOf(p) != defaultNvidiaImageModel {
		t.Fatalf("pinned nvidia = %q / %q", p.Name(), ModelOf(p))
	}
	// Generate-only: an edit is refused up front, with no doomed request.
	if _, ok := AsEditor(p); ok {
		t.Fatal("the NVIDIA backend must not be reported as an editor")
	}
	if _, _, _, ok := ResolveEditor(context.Background(), p, nil); ok {
		t.Fatal("ResolveEditor found an editor for a generate-only backend")
	}
	t.Setenv("CHATCLI_IMAGE_EDIT_PROVIDER", "nvidia")
	if _, _, _, ok := ResolveEditor(context.Background(), p, nil); ok {
		t.Fatal("a pinned generate-only backend must not edit")
	}
	t.Setenv("CHATCLI_IMAGE_EDIT_PROVIDER", "")

	// Auto mode: the model picks the backend, and the key alone enables it.
	t.Setenv("CHATCLI_IMAGE_PROVIDER", "")
	if p := NewFromEnv(nil); p.Name() != "nvidia" {
		t.Fatalf("key chain picked %q", p.Name())
	}
	for _, model := range []string{"black-forest-labs/flux-3-image-klein", "black-forest-labs/flux-9-future"} {
		t.Setenv("CHATCLI_IMAGE_MODEL", model)
		if p := NewFromEnv(nil); p.Name() != "nvidia" || ModelOf(p) != model {
			t.Fatalf("model %s routed to %q / %q", model, p.Name(), ModelOf(p))
		}
		if got := BackendForModel(model); got != "nvidia" {
			t.Fatalf("BackendForModel(%s) = %q", model, got)
		}
	}

	if b, ok := LookupBackend("NIM"); !ok || b.Name != "nvidia" || !b.Configured || b.Requires != "NVIDIA_API_KEY" {
		t.Fatalf("backend = %+v, %v", b, ok)
	}
	if LiveListable("nvidia") {
		t.Fatal("NVIDIA has no image model listing")
	}
	sel, err := Select("nvidia", "", false)
	if err != nil || sel.Model != defaultNvidiaImageModel {
		t.Fatalf("Select = %+v, %v", sel, err)
	}
	if m, _, ok := LookupModel("black-forest-labs/flux.2-klein-4b"); !ok || m.Provider != "nvidia" || !m.Generate || m.Edit || !m.Default {
		t.Fatalf("catalog entry = %+v, %v", m, ok)
	}
	// The FLUX.1 endpoints were shut down: asking for one says so instead
	// of sending a request that can only fail.
	t.Setenv("CHATCLI_IMAGE_MODEL", "black-forest-labs/flux.1-dev")
	if _, err := NewFromEnv(nil).Generate(context.Background(), "x", Options{}); err == nil || !strings.Contains(err.Error(), "2026-12-06") {
		t.Fatalf("a retired model must be refused with its shutdown date, got %v", err)
	}
	t.Setenv("CHATCLI_IMAGE_MODEL", "")
	if got := DefaultModelFor("nvidia", ""); got != defaultNvidiaImageModel {
		t.Fatalf("catalog default = %q", got)
	}
}
