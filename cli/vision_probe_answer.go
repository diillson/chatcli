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
	"image"
	"image/color"
	"image/png"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/diillson/chatcli/llm/catalog"
	"github.com/diillson/chatcli/models"
	"go.uber.org/zap"
)

// visionReferenceProbeTimeout is longer than visionProbeTimeout: the image is
// uploaded or written to a file first, and the model may spend a step opening it.
const visionReferenceProbeTimeout = 2 * time.Minute

const visionProbePrompt = "The attached image has three vertical color bands. Reply with their colors from left to right and nothing else, choosing from: red, green, blue, yellow, black, white. If you cannot see the image, reply: none."

type probeColor struct {
	name string
	rgba color.RGBA
}

var probePalette = []probeColor{
	{"red", color.RGBA{R: 0xff, A: 0xff}},
	{"green", color.RGBA{G: 0xa0, A: 0xff}},
	{"blue", color.RGBA{B: 0xff, A: 0xff}},
	{"yellow", color.RGBA{R: 0xff, G: 0xff, A: 0xff}},
	{"black", color.RGBA{A: 0xff}},
	{"white", color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}},
}

var probeColorWord = regexp.MustCompile(`\b(?:red|green|blue|yellow|black|white)\b`)

// colorBandsProbe draws three distinct random bands and returns the PNG with
// the color names from left to right: 120 combinations, so a model that
// answers without looking almost never passes.
func colorBandsProbe() ([]byte, []string) {
	const band, height = 64, 96
	order := rand.Perm(len(probePalette))[:3] // #nosec G404 -- a test pattern, not a secret
	img := image.NewRGBA(image.Rect(0, 0, 3*band, height))
	names := make([]string, 3)
	for i, at := range order {
		c := probePalette[at]
		names[i] = c.name
		for x := i * band; x < (i+1)*band; x++ {
			for y := 0; y < height; y++ {
				img.SetRGBA(x, y, c.rgba)
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes(), names
}

// errVisionProbeInconclusive marks a probe that proved nothing.
var errVisionProbeInconclusive = errors.New("vision probe inconclusive")

// probeVision asks the model itself whether it takes image input.
func (cli *ChatCLI) probeVision(ctx context.Context, provider, model string) (bool, error) {
	if cli.manager == nil {
		return false, errVisionProbeInconclusive
	}
	client, err := cli.manager.GetClient(provider, model)
	if err != nil || client == nil {
		return false, errVisionProbeInconclusive
	}
	byReference := catalog.ProviderImagesByReference(provider)
	timeout := visionProbeTimeout
	if byReference {
		timeout = visionReferenceProbeTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	data, want := colorBandsProbe()
	msg := models.Message{
		Role:    "user",
		Content: visionProbePrompt,
		Images:  []models.ImageContent{{MediaType: "image/png", Data: data, FileName: "probe.png"}},
	}
	reply, err := client.SendPrompt(ctx, msg.Content, []models.Message{msg}, visionProbeMaxTokens)
	switch {
	case err == nil:
		return probeReplySees(reply, want, byReference), nil
	case isImageInputRejected(err):
		return false, nil
	default:
		cli.logger.Debug("vision probe inconclusive", zap.String("provider", provider),
			zap.String("model", model), zap.Error(err))
		return false, errVisionProbeInconclusive
	}
}

// probeReplySees judges the answer to the probe. Where images travel beside
// the request, only the right colors prove the model looked. Where they are
// part of the request, the provider accepting it is already strong evidence,
// so a small model that misnames a color still sees, and so does one whose
// reasoning left no room for an answer; a reply that names no color at all
// comes from a gateway that dropped the image on the way.
func probeReplySees(reply string, want []string, byReference bool) bool {
	got := probeColorWord.FindAllString(strings.ToLower(reply), -1)
	if byReference {
		return slices.Equal(got, want)
	}
	return len(got) > 0 || strings.TrimSpace(reply) == ""
}
