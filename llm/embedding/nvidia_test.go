/*
 * ChatCLI - NVIDIA embeddings tests.
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 *
 * Network-free: a local httptest server plays /v1/embeddings, pinning the
 * request shape (input_type, truncate, the optional dimensions knob) and
 * how the response is read.
 */
package embedding

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func nvidiaTestServer(t *testing.T, status int, reply string) (*httptest.Server, *map[string]interface{}, *http.Header) {
	t.Helper()
	body := map[string]interface{}{}
	hdr := http.Header{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for k := range body {
			delete(body, k)
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		for k, v := range r.Header {
			hdr[k] = v
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(srv.Close)
	return srv, &body, &hdr
}

func TestNewNvidia_Defaults(t *testing.T) {
	if _, err := NewNvidia("  ", "", 0); err == nil {
		t.Fatal("a missing key must be refused")
	}
	n, err := NewNvidia(" k ", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if n.Name() != "nvidia:nvidia/nemotron-3.5-embed-1b" || n.Dimension() != 2048 {
		t.Fatalf("defaults = %q / %d", n.Name(), n.Dimension())
	}
	n, _ = NewNvidia("k", " nvidia/nemotron-3.5-embed-8b ", 512)
	if n.Name() != "nvidia:nvidia/nemotron-3.5-embed-8b" || n.Dimension() != 512 {
		t.Fatalf("override = %q / %d", n.Name(), n.Dimension())
	}
}

func TestNvidiaEmbed_RequestShapeAndOrder(t *testing.T) {
	// Vectors out of order: the index decides where each one goes.
	srv, body, hdr := nvidiaTestServer(t, 200, `{"object":"list","data":[
		{"object":"embedding","index":1,"embedding":[0.5,0.25,0.125]},
		{"object":"embedding","index":0,"embedding":[1,2,3]}],"usage":{"prompt_tokens":4,"total_tokens":4}}`)
	n, _ := NewNvidia("nvapi-k", "", 0)
	n.endpoint = srv.URL
	out, err := n.Embed(context.Background(), []string{"first", "second"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0][0] != 1 || out[1][0] != 0.5 {
		t.Fatalf("vectors = %v", out)
	}
	// The native size is learned from the first response.
	if n.Dimension() != 3 {
		t.Fatalf("dimension = %d, want 3", n.Dimension())
	}
	b := *body
	if b["model"] != "nvidia/nemotron-3.5-embed-1b" || b["input_type"] != "passage" || b["truncate"] != "END" {
		t.Fatalf("body = %v", b)
	}
	if _, sent := b["dimensions"]; sent {
		t.Fatalf("dimensions must not be sent unless asked for: %v", b)
	}
	if in, _ := b["input"].([]interface{}); len(in) != 2 || in[0] != "first" {
		t.Fatalf("input = %v", b["input"])
	}
	if got := hdr.Get("Authorization"); got != "Bearer nvapi-k" {
		t.Fatalf("authorization = %q", got)
	}

	if out, err := n.Embed(context.Background(), nil); out != nil || err != nil {
		t.Fatalf("an empty batch must be a no-op, got %v, %v", out, err)
	}
}

func TestNvidiaEmbed_SendsRequestedDimensions(t *testing.T) {
	srv, body, _ := nvidiaTestServer(t, 200, `{"data":[{"index":0,"embedding":[1,2]}]}`)
	n, _ := NewNvidia("k", "", 256)
	n.endpoint = srv.URL
	if _, err := n.Embed(context.Background(), []string{"x"}); err != nil {
		t.Fatal(err)
	}
	if (*body)["dimensions"] != float64(256) {
		t.Fatalf("dimensions = %v", (*body)["dimensions"])
	}
}

func TestNvidiaEmbed_ErrorSurface(t *testing.T) {
	cases := []struct {
		name   string
		status int
		reply  string
		want   string
	}{
		{"http error", 403, `{"status":403,"title":"Forbidden","detail":"Authorization failed nvapi-Ab3dEf6hIj9kLm2nOp5qRs8tUv1w"}`, "HTTP 403"},
		{"bad json", 200, `nope`, "decode"},
		{"count mismatch", 200, `{"data":[{"index":0,"embedding":[1]}]}`, "1 vectors for 2 inputs"},
		{"bad index", 200, `{"data":[{"index":0,"embedding":[1]},{"index":7,"embedding":[1]}]}`, "out-of-range"},
		{"empty vector", 200, `{"data":[{"index":0,"embedding":[1]},{"index":1,"embedding":[]}]}`, "empty vector"},
	}
	for _, c := range cases {
		srv, _, _ := nvidiaTestServer(t, c.status, c.reply)
		n, _ := NewNvidia("k", "", 0)
		n.endpoint = srv.URL
		_, err := n.Embed(context.Background(), []string{"a", "b"})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to contain %q", c.name, err, c.want)
		}
		if err != nil && strings.Contains(err.Error(), "nvapi-Ab3d") {
			t.Errorf("%s: the error leaks a key: %v", c.name, err)
		}
	}
	n, _ := NewNvidia("k", "", 0)
	n.endpoint = "http://127.0.0.1:1"
	if _, err := n.Embed(context.Background(), []string{"a"}); err == nil || !strings.Contains(err.Error(), "nvidia request") {
		t.Fatalf("unreachable host: %v", err)
	}
}

func TestNewByName_Nvidia(t *testing.T) {
	t.Setenv("NVIDIA_API_KEY", "")
	t.Setenv("CHATCLI_EMBED_MODEL", "")
	t.Setenv("CHATCLI_EMBED_DIMENSIONS", "")
	if _, err := NewByName("nvidia"); err == nil {
		t.Fatal("nvidia must error without NVIDIA_API_KEY")
	}
	t.Setenv("NVIDIA_API_KEY", "k")
	p, err := NewByName("NVIDIA")
	if err != nil || p.Name() != "nvidia:nvidia/nemotron-3.5-embed-1b" || p.Dimension() != 2048 {
		t.Fatalf("NewByName = %v, %v", p, err)
	}
	t.Setenv("CHATCLI_EMBED_MODEL", "nvidia/nemotron-3.5-embed-8b")
	t.Setenv("CHATCLI_EMBED_DIMENSIONS", "1024")
	p, err = NewByName("nim")
	if err != nil || p.Name() != "nvidia:nvidia/nemotron-3.5-embed-8b" || p.Dimension() != 1024 {
		t.Fatalf("NewByName with overrides = %v, %v", p, err)
	}
}
