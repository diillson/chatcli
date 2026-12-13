/*
 * ChatCLI - Scheduler sinks: an HTTP API
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package sink

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/diillson/chatcli/cli/plugins"
	"github.com/diillson/chatcli/cli/scheduler"
)

// HTTP POSTs each result as a JSON document. That reaches an API of your
// own, an incoming webhook of a chat tool (the record carries "text"),
// and every database that takes documents over HTTP.
type HTTP struct{}

// Schemes implements scheduler.Sink.
func (HTTP) Schemes() []string { return []string{"http", "https"} }

// Check implements scheduler.Sink.
func (HTTP) Check(target string) (string, error) {
	target = strings.TrimSpace(target)
	u, err := url.Parse(scheduler.FillDeliveryVars(target, "x"))
	if err != nil {
		return "", fmt.Errorf("%q is not a URL", scheduler.RedactTarget(target))
	}
	if u.Host == "" {
		return "", fmt.Errorf("%q has no host", scheduler.RedactTarget(target))
	}
	return target, nil
}

const httpTimeout = 30 * time.Second

// Deliver implements scheduler.Sink.
func (HTTP) Deliver(ctx context.Context, target string, headers []string, rec scheduler.DeliveryRecord) error {
	body, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body)) // #nosec G107,G704 -- the guarded client refuses metadata and link-local addresses and re-checks redirects
	if err != nil {
		return errors.New("the address is not a valid URL")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "chatcli-scheduler/1.0")
	for _, h := range headers {
		name, value, _ := strings.Cut(h, ":")
		req.Header.Set(strings.TrimSpace(name), strings.TrimSpace(value))
	}
	resp, err := plugins.NewGuardedHTTPClient(httpTimeout, false).Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			// The error of the client quotes the URL, credentials included.
			return fmt.Errorf("request failed: %w", urlErr.Err)
		}
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	reply, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("status %d: %s", resp.StatusCode, strings.Join(strings.Fields(string(reply)), " "))
	}
	return nil
}
