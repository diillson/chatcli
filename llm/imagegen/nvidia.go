/*
 * ChatCLI - NVIDIA image generation provider.
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 *
 * The NVIDIA API catalog (build.nvidia.com) serves its visual models at
 * ai.api.nvidia.com, one endpoint per model and none of them OpenAI-shaped:
 *
 *   - FLUX (black-forest-labs/*): POST /v1/genai/<owner>/<model> with a
 *     prompt and explicit width/height; the answer is
 *     {"artifacts":[{"base64","finishReason","seed"}]}, one JPEG per call.
 *   - Cosmos 3 Nano (nvidia/cosmos3-nano): POST /v1/cosmos/nvidia/cosmos3-nano
 *     with model_mode "text2image"; the answer is {"b64_image"}.
 *
 * Each request schema is closed to fields it does not declare and has
 * model-specific ranges (FLUX.1 schnell and FLUX.2 klein require cfg_scale
 * 0, FLUX.1 dev forbids it), so only the prompt and the size are sent and
 * every other parameter stays at the model's own default.
 *
 * The hosted endpoints edit only a predefined set of example images, not
 * the caller's, so the backend is generate-only. Credentials reuse the
 * NVIDIA_API_KEY of the chat provider. Sources: the request schemas at
 * docs.api.nvidia.com/nim/reference/black-forest-labs-<model>-infer and
 * build.nvidia.com/<owner>/<model>/apireference (Dec 2026).
 */
package imagegen

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"

	"github.com/diillson/chatcli/utils"
	"go.uber.org/zap"
)

// nvidiaImageBaseURL is the visual models host. A variable so tests can
// point the backend at a local server.
var nvidiaImageBaseURL = "https://ai.api.nvidia.com/v1"

const (
	// defaultNvidiaImageModel: FLUX.2 klein, a 4-step model with a
	// published request schema.
	defaultNvidiaImageModel = "black-forest-labs/flux.2-klein-4b"
	nvidiaCosmosNano        = "nvidia/cosmos3-nano"
	nvidiaFlux3Klein        = "black-forest-labs/flux-3-image-klein"

	// FLUX.3 klein caps the pixel count of one image.
	nvidiaFlux3MaxPixels = 1062400
)

// Nvidia generates images through the NVIDIA API catalog.
type Nvidia struct {
	baseURL string
	apiKey  string
	model   string
	client  *http.Client
}

// NewNvidia builds the provider. apiKey is required; model falls back to
// FLUX.2 klein.
func NewNvidia(baseURL, apiKey, model string, logger *zap.Logger) (*Nvidia, error) {
	if logger == nil {
		logger = zap.NewNop()
	}
	if strings.TrimSpace(apiKey) == "" {
		return nil, fmt.Errorf("imagegen: NVIDIA requires NVIDIA_API_KEY")
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = nvidiaImageBaseURL
	}
	if strings.TrimSpace(model) == "" {
		model = defaultNvidiaImageModel
	}
	return &Nvidia{
		baseURL: baseURL,
		apiKey:  strings.TrimSpace(apiKey),
		model:   strings.TrimSpace(model),
		client:  utils.NewHTTPClientH1(logger, imageGenTimeout),
	}, nil
}

// Name returns "nvidia".
func (*Nvidia) Name() string { return "nvidia" }

// Model returns the image model. The backend implements no Edit, so
// AsEditor reports it generate-only.
func (n *Nvidia) Model() string { return n.model }

// Generate requests opts.N images, one call each: the endpoints return a
// single image per request.
func (n *Nvidia) Generate(ctx context.Context, prompt string, opts Options) ([]Image, error) {
	if strings.TrimSpace(prompt) == "" {
		return nil, fmt.Errorf("imagegen: empty prompt")
	}
	count := opts.N
	if count <= 0 {
		count = 1
	}
	url, payload := n.request(prompt, opts)
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	images := make([]Image, 0, count)
	for i := 0; i < count; i++ {
		img, err := n.generateOne(ctx, url, body)
		if err != nil {
			if len(images) > 0 {
				// Keep what was already paid for; the caller sees fewer
				// images than it asked for.
				break
			}
			return nil, err
		}
		images = append(images, img)
	}
	return images, nil
}

// request returns the endpoint and body for the configured model.
func (n *Nvidia) request(prompt string, opts Options) (string, map[string]interface{}) {
	if strings.EqualFold(n.model, nvidiaCosmosNano) {
		// Cosmos takes a resolution preset, not pixels; its default
		// (720p, 1:1) is used.
		return n.baseURL + "/cosmos/" + n.model, map[string]interface{}{
			"model_mode": "text2image",
			"prompt":     prompt,
		}
	}
	w, h := parseSize(opts.Size)
	if strings.EqualFold(n.model, nvidiaFlux3Klein) {
		w, h = nvidiaFlux3Size(w, h)
	} else {
		w, h = nvidiaFluxSize(w), nvidiaFluxSize(h)
	}
	return n.baseURL + "/genai/" + n.model, map[string]interface{}{
		"prompt": prompt,
		"width":  w,
		"height": h,
	}
}

func (n *Nvidia) generateOne(ctx context.Context, url string, body []byte) (Image, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return Image{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+n.apiKey)

	resp, err := n.client.Do(req)
	if err != nil {
		return Image{}, fmt.Errorf("imagegen: NVIDIA request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrBody))
		return Image{}, fmt.Errorf("imagegen: NVIDIA returned %d for %s: %s", resp.StatusCode, n.model,
			utils.SanitizeSensitiveText(strings.TrimSpace(string(snippet))))
	}

	var out struct {
		Artifacts []struct {
			Base64       string `json:"base64"`
			FinishReason string `json:"finishReason"`
		} `json:"artifacts"`
		B64Image string `json:"b64_image"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return Image{}, fmt.Errorf("imagegen: NVIDIA decode: %w", err)
	}
	encoded := out.B64Image
	for _, a := range out.Artifacts {
		if reason := strings.ToUpper(a.FinishReason); reason == "CONTENT_FILTERED" || reason == "ERROR" {
			return Image{}, fmt.Errorf("imagegen: NVIDIA did not return an image (%s)", strings.ToLower(a.FinishReason))
		}
		if encoded == "" {
			encoded = a.Base64
		}
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) == 0 {
		return Image{}, fmt.Errorf("imagegen: NVIDIA returned no decodable image")
	}
	// The endpoints answer with JPEG; the bytes decide, in case one does not.
	if http.DetectContentType(data) == "image/png" {
		return Image{Data: data, Mime: "image/png", Ext: "png"}, nil
	}
	return Image{Data: data, Mime: "image/jpeg", Ext: "jpg"}, nil
}

// nvidiaFluxSize snaps one dimension to what FLUX.1 and FLUX.2 accept:
// 768 to 1344 in steps of 64.
func nvidiaFluxSize(v int) int {
	return clampInt((v+32)/64*64, 768, 1344)
}

// nvidiaFlux3Size snaps a size to what FLUX.3 klein accepts: each side
// 512 to 1568 in multiples of 16, and at most nvidiaFlux3MaxPixels in all.
// A size over the pixel cap is scaled down on both sides, which keeps its
// proportions.
func nvidiaFlux3Size(w, h int) (int, int) {
	w = clampInt((w+8)/16*16, 512, 1568)
	h = clampInt((h+8)/16*16, 512, 1568)
	if w*h > nvidiaFlux3MaxPixels {
		scale := math.Sqrt(float64(nvidiaFlux3MaxPixels) / float64(w*h))
		// Rounding down keeps the product under the cap; the 512 floor
		// cannot push it back over (1568x512 is under it).
		w = clampInt(int(float64(w)*scale)/16*16, 512, 1568)
		h = clampInt(int(float64(h)*scale)/16*16, 512, 1568)
	}
	return w, h
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
