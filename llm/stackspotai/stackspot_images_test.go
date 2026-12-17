/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package stackspotai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/diillson/chatcli/llm/token"
	"github.com/diillson/chatcli/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// stackspotServer plays the three services: upload form, storage and agent.
type stackspotServer struct {
	*httptest.Server
	formStatus int
	stored     map[string][]byte
	chat       map[string]interface{}
}

func newStackspotServer(t *testing.T) (*stackspotServer, *StackSpotClient) {
	t.Helper()
	s := &stackspotServer{stored: map[string][]byte{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/file-upload/form", func(w http.ResponseWriter, r *http.Request) {
		if s.formStatus != 0 {
			w.WriteHeader(s.formStatus)
			return
		}
		assert.Equal(t, "Bearer fake-token", r.Header.Get("Authorization"))
		var in map[string]interface{}
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&in))
		assert.Equal(t, "CONTEXT", in["target_type"])
		_, _ = fmt.Fprintf(w, `{"id":"id-%s","url":"%s/storage","form":{"key":"k/%s","policy":"p"}}`, in["file_name"], s.URL, in["file_name"])
	})
	mux.HandleFunc("/storage", func(w http.ResponseWriter, r *http.Request) {
		assert.Empty(t, r.Header.Get("Authorization"), "the token must not reach the storage service")
		f, _, err := r.FormFile("file")
		if !assert.NoError(t, err) {
			return
		}
		data, _ := io.ReadAll(f)
		assert.Equal(t, "p", r.FormValue("policy"))
		s.stored[r.FormValue("key")] = data
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/v1/agent/a/chat", func(w http.ResponseWriter, r *http.Request) {
		s.chat = nil
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&s.chat))
		_, _ = fmt.Fprint(w, `{"message":"a login form"}`)
	})
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	tm := new(token.MockTokenManager)
	tm.On("GetAccessToken", mock.Anything).Return("fake-token", nil)
	tm.On("RefreshToken", mock.Anything).Return("fake-token", nil)
	c := NewStackSpotClient(tm, "a", zap.NewNop(), 1, 0)
	c.baseURL, c.uploadURL = s.URL+"/v1", s.URL+"/v2"
	return s, c
}

var testPNG = models.ImageContent{MediaType: "image/png", Data: []byte("\x89PNG\r\n\x1a\nbody"), FileName: "shot.png"}

func TestSendPrompt_UploadsImagesAndReferencesThem(t *testing.T) {
	s, c := newStackspotServer(t)
	reply, err := c.SendPrompt(context.Background(), "what is this?", []models.Message{{Role: "user", Content: "what is this?", Images: []models.ImageContent{testPNG, testPNG}}}, 0)
	require.NoError(t, err)
	assert.Equal(t, "a login form", reply)
	require.Len(t, s.stored, 1, "a repeated image is uploaded once")
	for key, data := range s.stored {
		assert.Equal(t, testPNG.Data, data)
		name := key[len("k/"):]
		assert.Equal(t, []interface{}{"id-" + name}, s.chat["upload_ids"])
		assert.Contains(t, s.chat["user_prompt"], "[Attached image: "+name+" (shot.png)]")
	}

	_, err = c.SendPrompt(context.Background(), "hi", nil, 0)
	require.NoError(t, err)
	assert.NotContains(t, s.chat, "upload_ids")
}

func TestSendPrompt_UploadFailureIsReported(t *testing.T) {
	s, c := newStackspotServer(t)
	history := []models.Message{{Role: "user", Content: "x", Images: []models.ImageContent{testPNG}}}
	s.formStatus = http.StatusForbidden // an account without the upload permission
	_, err := c.SendPrompt(context.Background(), "x", history, 0)
	require.Error(t, err)
	assert.Nil(t, s.chat, "the agent must not answer about an image it never got")

	// A plain-HTTP storage address is refused when the service is HTTPS.
	s.formStatus = 0
	c.uploadURL = "https://example.invalid/v2"
	c.uploadClient.Transport = rewriteTo(s.URL)
	_, err = c.SendPrompt(context.Background(), "x", history, 0)
	require.ErrorContains(t, err, "no usable URL")
	assert.Empty(t, s.stored)
}

// rewriteTo sends every request to base.
type rewriteTo string

func (b rewriteTo) RoundTrip(r *http.Request) (*http.Response, error) {
	u, err := http.NewRequest(r.Method, string(b)+r.URL.Path, r.Body)
	if err != nil {
		return nil, err
	}
	u.Header = r.Header
	return http.DefaultTransport.RoundTrip(u)
}
