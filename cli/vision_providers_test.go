/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diillson/chatcli/llm/catalog"
	"github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/pkg/atrest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// bandsClient answers the probe by decoding it (a model that sees), with a
// fixed reply, or with an error.
type bandsClient struct {
	reply string
	err   error
	calls int
}

func (c *bandsClient) GetModelName() string { return "adaptive" }
func (c *bandsClient) SendPrompt(_ context.Context, _ string, hist []models.Message, _ int) (string, error) {
	c.calls++
	if c.err != nil || c.reply != "" {
		return c.reply, c.err
	}
	img, err := png.Decode(bytes.NewReader(hist[0].Images[0].Data))
	if err != nil {
		return "", err
	}
	var names []string
	for i := 0; i < 3; i++ {
		r, g, b, _ := img.At(img.Bounds().Dx()/6*(2*i+1), 10).RGBA()
		for _, p := range probePalette {
			if pr, pg, pb, _ := p.rgba.RGBA(); pr == r && pg == g && pb == b {
				names = append(names, p.name)
			}
		}
	}
	return "The bands are **" + strings.ToUpper(strings.Join(names, ", ")) + "**.", nil
}

type bandsManager struct {
	*minimalManager
	c *bandsClient
}

func (m *bandsManager) GetClient(string, string) (client.LLMClient, error) { return m.c, nil }

// Sonnet 5.5 through Devin gets the image itself, without a probe.
func TestDevinVisionModel_GetsTheImageNatively(t *testing.T) {
	c, m := visionTestCLI(t, catalog.ProviderDevin)
	for _, model := range []string{"claude-sonnet-5.5", "claude-sonnet-5-5-high"} {
		c.Provider, c.Model = catalog.ProviderDevin, model
		images, desc := c.gateImagesForModel(context.Background(), []models.ImageContent{{MediaType: "image/png", Data: tinyPNG}})
		assert.Len(t, images, 1, model)
		assert.Empty(t, desc)
	}
	assert.Empty(t, m.calls)
}

// A Devin model the catalog cannot place ("adaptive") must name what is in
// the image: a reply by itself is not proof.
func TestDevinUnknownModel_ProbeChecksTheAnswer(t *testing.T) {
	cases := map[string]struct {
		c       *bandsClient
		want    visionMode
		learned bool
	}{
		"sees":         {&bandsClient{}, visionNative, true},
		"blind":        {&bandsClient{reply: "none"}, visionDescribe, true},
		"pretends":     {&bandsClient{reply: "ok"}, visionDescribe, true},
		"rejected":     {&bandsClient{err: errors.New("model does not support image input")}, visionDescribe, true},
		"inconclusive": {&bandsClient{err: errors.New("timeout")}, visionDescribe, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			c, _ := visionTestCLI(t)
			c.manager = &bandsManager{minimalManager: &minimalManager{}, c: tc.c}
			c.Provider, c.Model = catalog.ProviderDevin, "adaptive"
			assert.Equal(t, tc.want, c.resolveVisionModeCtx(context.Background(), c.Provider, c.Model, true))
			_, known := learnedVision.lookup(c.stateRoot, c.Provider, c.Model)
			assert.Equal(t, tc.learned, known)
			if tc.learned {
				c.resolveVisionModeCtx(context.Background(), c.Provider, c.Model, true)
				assert.Equal(t, 1, tc.c.calls, "probed once")
			}
		})
	}
}

// Every provider: what a probe reply proves depends on how its images travel.
func TestProbeReplySees(t *testing.T) {
	want := []string{"red", "blue", "white"}
	for _, tc := range []struct {
		reply     string
		ref, sees bool
	}{
		{"Red, blue, white.", true, true}, {"red, white, blue", true, false}, {"", true, false}, {"none", true, false},
		{"Red, blue, white.", false, true}, {"red, blue, yellow", false, true}, {"", false, true},
		{"none", false, false}, {"I can't see any image.", false, false},
	} {
		assert.Equal(t, tc.sees, probeReplySees(tc.reply, want, tc.ref), "%q by reference %v", tc.reply, tc.ref)
	}
}

// Every provider the registry ships either carries images or is a known
// text-only transport, and one that carries them is never refused by the gate.
func TestEveryProvider_ForcedNativeReachesTheModel(t *testing.T) {
	c, _ := visionTestCLI(t)
	t.Setenv("CHATCLI_VISION_INPUT", "native")
	for _, p := range catalog.Providers() {
		images, _ := c.gateImagesForRoute(context.Background(), p.Name, "any-model", []models.ImageContent{{MediaType: "image/png", Data: tinyPNG}})
		want := 1
		if p.Name == catalog.ProviderOpenAIAssistant { // the API was shut down on Aug 26 2026
			want = 0
		}
		assert.Len(t, images, want, p.Name)
	}
}

func TestExportAttachment(t *testing.T) {
	t.Setenv(atrest.EnvKey, "a-test-only-encryption-secret")
	scratch := t.TempDir()
	t.Setenv("CHATCLI_AGENT_TMPDIR", scratch)
	c := minimalCLI(t)
	c.stateRoot = t.TempDir()
	note := c.saveTurnAttachments([]models.ImageContent{{MediaType: "image/png", Data: tinyPNG, FileName: "a.png"}})
	assert.Contains(t, note, "@view export")
	sealed := notedPaths(note)[0]
	a := &viewToolAdapter{cli: c}

	out, err := a.ExportAttachment(context.Background(), sealed)
	require.NoError(t, err)
	copied := filepath.Join(scratch, filepath.Base(sealed))
	assert.Contains(t, out, copied)
	data, err := os.ReadFile(copied)
	require.NoError(t, err)
	assert.Equal(t, tinyPNG, data)

	// A plain file needs no copy.
	out, err = a.ExportAttachment(context.Background(), copied)
	require.NoError(t, err)
	assert.Contains(t, out, "not encrypted")

	// Nothing else is ever decrypted: not another store, nor a sealed file
	// in the attachments store that is neither an image nor a PDF.
	for _, dir := range []string{"sessions", attachmentsDirName} {
		p := filepath.Join(c.stateRoot, dir, "s.json")
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o700))
		body, err := atrest.SealAt(p, []byte(`{"secret":1}`))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(p, body, 0o600))
		_, err = a.ExportAttachment(context.Background(), p)
		require.Error(t, err, dir)
		assert.NoFileExists(t, filepath.Join(scratch, "s.json"))
	}
	_, err = a.ExportAttachment(context.Background(), filepath.Join(scratch, "missing.png"))
	require.Error(t, err)
}
