/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package stackspotai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/llm/internal/visionwire"
	"github.com/diillson/chatcli/utils"
)

// The agent API takes images by reference
// (ai.stackspot.com/docs/agents/agent-api/upload-files): ask for an upload
// form, post the file to the storage URL it names, and pass the upload's id
// in the chat request's upload_ids.

const (
	uploadFormPath    = "/file-upload/form"
	uploadTimeout     = 2 * time.Minute
	uploadExpiration  = 60 // the value the StackSpot docs use
	maxUploadFormSize = 1 << 20
)

// newUploadClient is the HTTP client for uploads. It has no request logging
// (the form carries temporary storage credentials) and follows no redirect
// with them.
func newUploadClient() *http.Client {
	return &http.Client{
		Transport:     utils.NewDefaultTransport(),
		Timeout:       uploadTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

type uploadForm struct {
	ID   string            `json:"id"`
	URL  string            `json:"url"`
	Form map[string]string `json:"form"`
}

// uploadImages uploads every image and returns the ids in order.
func (c *StackSpotClient) uploadImages(ctx context.Context, images []visionwire.ImageFile) ([]string, error) {
	ids := make([]string, 0, len(images))
	for _, img := range images {
		id, err := utils.Retry(ctx, c.logger, c.maxAttempts, c.backoff, func(ctx context.Context) (string, error) {
			return c.executeWithTokenRetry(ctx, func(token string) (string, error) {
				return c.uploadImage(ctx, token, img)
			})
		})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", i18n.T("llm.stackspot.upload_image"), err)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (c *StackSpotClient) uploadImage(ctx context.Context, token string, img visionwire.ImageFile) (string, error) {
	form, err := c.requestUploadForm(ctx, token, img.Name)
	if err != nil {
		return "", err
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range form.Form {
		if err := w.WriteField(k, v); err != nil {
			return "", err
		}
	}
	// The storage service ignores every field after the file.
	part, err := w.CreateFormFile("file", img.Name)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(img.Data); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, form.URL, &body)
	if err != nil {
		return "", errors.New("invalid upload URL")
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	if _, err := c.doUpload(req); err != nil {
		return "", err
	}
	return form.ID, nil
}

func (c *StackSpotClient) requestUploadForm(ctx context.Context, token, fileName string) (uploadForm, error) {
	payload, err := json.Marshal(map[string]interface{}{
		"file_name": fileName, "target_type": "CONTEXT", "expiration": uploadExpiration,
	})
	if err != nil {
		return uploadForm{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.uploadURL+uploadFormPath, bytes.NewReader(payload))
	if err != nil {
		return uploadForm{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	raw, err := c.doUpload(req)
	if err != nil {
		return uploadForm{}, err
	}
	var form uploadForm
	if err := json.Unmarshal(raw, &form); err != nil {
		return uploadForm{}, fmt.Errorf("decoding the upload form: %w", err)
	}
	// The image only travels encrypted, whatever address the form names;
	// plain HTTP is accepted when the service itself was configured so.
	target, err := url.Parse(form.URL)
	if err != nil || form.ID == "" || target.Host == "" ||
		(target.Scheme != "https" && !strings.HasPrefix(c.uploadURL, "http://")) {
		return uploadForm{}, errors.New("the upload form has no id or no usable URL")
	}
	return form, nil
}

// doUpload sends one upload request and returns the body of a 2xx answer.
func (c *StackSpotClient) doUpload(req *http.Request) ([]byte, error) {
	resp, err := c.uploadClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxUploadFormSize))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, &utils.APIError{StatusCode: resp.StatusCode, Message: utils.SanitizeSensitiveText(string(raw))}
	}
	return raw, nil
}
