/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package channels

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A webhook with a secret carries the SHA-256 signature it always did and
// the SHA-512 signature of the same body beside it.
func TestWebhookSenderSignsWithSHA256AndSHA512(t *testing.T) {
	var body []byte
	var header http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		header = r.Header.Clone()
	}))
	defer srv.Close()

	const secret = "channel-secret"
	sender := &WebhookSender{config: map[string]string{"url": srv.URL, "secret": secret}}
	if err := sender.Send(context.Background(), &NotificationMessage{Title: "t", Body: "b"}); err != nil {
		t.Fatal(err)
	}
	mac256 := hmac.New(sha256.New, []byte(secret))
	mac256.Write(body)
	if got, want := header.Get("X-Signature-256"), "sha256="+hex.EncodeToString(mac256.Sum(nil)); got != want {
		t.Errorf("X-Signature-256 = %q, want %q", got, want)
	}
	mac512 := hmac.New(sha512.New, []byte(secret))
	mac512.Write(body)
	if got, want := header.Get("X-Signature-512"), "sha512="+hex.EncodeToString(mac512.Sum(nil)); got != want {
		t.Errorf("X-Signature-512 = %q, want %q", got, want)
	}

	// Without a secret neither header is sent.
	header = nil
	unsigned := &WebhookSender{config: map[string]string{"url": srv.URL}}
	if err := unsigned.Send(context.Background(), &NotificationMessage{Title: "t"}); err != nil {
		t.Fatal(err)
	}
	if header.Get("X-Signature-256") != "" || header.Get("X-Signature-512") != "" {
		t.Error("an unsigned webhook carried a signature header")
	}
}
