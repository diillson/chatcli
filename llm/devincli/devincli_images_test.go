/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package devincli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diillson/chatcli/llm/catalog"
	"github.com/diillson/chatcli/llm/internal/visionwire"
	"github.com/diillson/chatcli/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func pngOf(body string) models.ImageContent {
	return models.ImageContent{MediaType: "image/png", Data: []byte("\x89PNG\r\n\x1a\n" + body), FileName: "login\nscreen.png"}
}

// The images of the turn are on disk, at the paths the prompt names, while
// the CLI runs, and gone afterwards.
func TestSendPrompt_ImagesReachTheCLIAsFiles(t *testing.T) {
	record := filepath.Join(t.TempDir(), "rec")
	require.NoError(t, os.Mkdir(record, 0o700))
	bin := fakeDevin(t, `
pwd -P > `+record+`/cwd
cp prompt.txt image-* `+record+`/
echo "seen"
`)
	old, now := pngOf("old"), pngOf("now")
	history := []models.Message{
		{Role: "user", Content: "first", Images: []models.ImageContent{old}},
		{Role: "assistant", Content: "ok"},
		{Role: "user", Content: "what is this?", Images: []models.ImageContent{now, now}},
	}
	c := NewClient(bin, "claude-sonnet-5.5", zap.NewNop(), 1, 0)
	got, err := c.SendPrompt(context.Background(), "what is this?", history, 0)
	require.NoError(t, err)
	assert.Equal(t, "seen", got)

	cwdRaw, err := os.ReadFile(filepath.Join(record, "cwd"))
	require.NoError(t, err)
	cwd := strings.TrimSpace(string(cwdRaw))
	promptRaw, err := os.ReadFile(filepath.Join(record, "prompt.txt"))
	require.NoError(t, err)
	prompt := string(promptRaw)

	for _, img := range []models.ImageContent{old, now} {
		data, err := os.ReadFile(filepath.Join(record, visionwire.ImageFileName(img)))
		require.NoError(t, err)
		assert.Equal(t, img.Data, data)
		assert.Equal(t, 1, strings.Count(prompt, "- "+filepath.Join(cwd, visionwire.ImageFileName(img))), prompt)
	}
	nowAt, earlyAt := strings.Index(prompt, imagesNowHeader), strings.Index(prompt, imagesEarlyHeader)
	require.True(t, nowAt > 0 && earlyAt > nowAt, prompt)
	assert.Contains(t, prompt[nowAt:earlyAt], visionwire.ImageFileName(now))
	assert.Contains(t, prompt[earlyAt:], visionwire.ImageFileName(old))
	assert.Contains(t, prompt, "what is this?\n[Attached image: "+visionwire.ImageFileName(now)+" (login screen.png)]")
	assert.Equal(t, 1, strings.Count(prompt, "User: what is this?"))
	assert.NoDirExists(t, cwd, "the workdir and its images must not outlive the turn")
}

func TestSendPrompt_WithoutImagesThePromptIsUnchanged(t *testing.T) {
	history := []models.Message{{Role: "user", Content: "hi"}}
	assert.Empty(t, visionwire.ImageFiles(history))
	assert.Empty(t, imageInstructions("/w", nil))
	assert.NotContains(t, buildConversation(history, "hi"), "Attached image")
}

func TestImagePlaceholders_LinkAndUnusable(t *testing.T) {
	m := models.Message{Images: []models.ImageContent{
		{URL: "https://example.test/a.png"}, {MediaType: "text/plain", Data: []byte("nope")},
	}}
	assert.Equal(t, "\n[Attached image by link: https://example.test/a.png]", visionwire.ImagePlaceholders(m))
	assert.Empty(t, visionwire.ImageFiles([]models.Message{m}))
	sniffed := pngOf("x")
	sniffed.MediaType = ""
	assert.True(t, strings.HasSuffix(visionwire.ImageFileName(sniffed), ".png"))
}

func TestUnopenedImages(t *testing.T) {
	images := []visionwire.ImageFile{{Name: "image-a.png", Current: true}, {Name: "image-b.png", Current: true}, {Name: "image-c.png"}}
	doc := `{"steps":[{"source":"user","message":"image-a.png image-b.png image-c.png"},
		{"source":"agent","tool_calls":[{"function_name":"read","arguments":{"file_path":"/w/image-a.png"}}]}]}`
	assert.Equal(t, []string{"image-b.png"}, unopenedImages([]byte(doc), images))
	assert.Nil(t, unopenedImages([]byte(`{"steps":[{"source":"user"}]}`), images), "no agent step proves nothing")
	assert.Nil(t, unopenedImages([]byte("not json"), images))
}

func TestSendPrompt_UnopenedImageDoesNotFailTheTurn(t *testing.T) {
	bin := fakeDevin(t, `echo '{"steps":[{"source":"agent"}]}' > trajectory.json; echo answer`)
	c := NewClient(bin, "claude-sonnet-5.5", zap.NewNop(), 1, 0)
	got, err := c.SendPrompt(context.Background(), "x", []models.Message{{Role: "user", Content: "x", Images: []models.ImageContent{pngOf("a")}}}, 0)
	require.NoError(t, err)
	assert.Equal(t, "answer", got)
}

// A listed variant sees when its family does; anything the catalog cannot
// place is asked, never assumed blind.
func TestRegisterDevinModel_Vision(t *testing.T) {
	cases := map[string]struct{ sees, unknown bool }{
		"claude-sonnet-5-5-test-high": {true, false},
		"gpt-6-1-sol-test-low":        {true, false},
		"glm-5-3-test-flash":          {false, true},
		"swe-2-test-high":             {false, true},
		"adaptive-test":               {false, true},
	}
	for id, want := range cases {
		registerDevinModel(id, id, nil, 0, 0)
		registerDevinModel(id, id, nil, 1000, 0) // a second listing keeps the verdict
		meta, ok := exactDevinMeta(id)
		require.True(t, ok, id)
		assert.Equal(t, want.sees, assert.ObjectsAreEqual([]string{"tools", "vision"}, meta.Capabilities), id)
		assert.Equal(t, want.unknown, meta.CapabilitiesUnknown, id)
	}
	blind, ok := catalog.ResolveExact(catalog.ProviderDevin, "glm-5.3")
	require.True(t, ok)
	assert.Equal(t, []string{"tools"}, blind.Capabilities)
	assert.False(t, blind.CapabilitiesUnknown)
}
