/*
 * ChatCLI - NVIDIA embeddings provider (NVIDIA API catalog).
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 *
 * POST https://integrate.api.nvidia.com/v1/embeddings, the same host and
 * NVIDIA_API_KEY as the chat provider. The response is OpenAI-shaped; the
 * request adds two fields of NVIDIA's own:
 *
 *   - input_type ("query" | "passage"): the retrieval models are trained
 *     with it. The Provider interface embeds every text the same way, so
 *     "passage" is sent for all of them; texts compared with each other
 *     then live in one space.
 *   - truncate: "END" cuts an input over the model's token limit instead
 *     of failing the whole batch (the limit is 512 tokens on the embedqa
 *     models, 10240 on Nemotron 3.5 Embed).
 *
 * Default model is nvidia/nemotron-3.5-embed-1b (2048 dim; `dimensions`
 * 128-2048 via CHATCLI_EMBED_DIMENSIONS). Override via CHATCLI_EMBED_MODEL,
 * e.g. nvidia/nemotron-3.5-embed-8b (4096 dim). `dimensions` is sent only
 * when set: models without Matryoshka output reject the field. Source:
 * docs.api.nvidia.com/nim/reference/nvidia-nemotron-3_5-embed-1b-infer
 * (Dec 2026).
 */
package embedding

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/diillson/chatcli/utils"
)

const (
	nvidiaDefaultModel = "nvidia/nemotron-3.5-embed-1b"
	nvidiaDefaultDim   = 2048
	nvidiaEndpoint     = "https://integrate.api.nvidia.com/v1/embeddings"
)

// Nvidia is the NVIDIA API catalog embeddings provider.
type Nvidia struct {
	apiKey   string
	model    string
	endpoint string
	dim      int
	// requested is the `dimensions` value sent with each request; 0 sends
	// none and the model answers at its native size.
	requested int
	client    *http.Client
}

// NewNvidia constructs the provider. apiKey is required; dimensions <= 0
// keeps the model's native size.
func NewNvidia(apiKey, model string, dimensions int) (*Nvidia, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, fmt.Errorf("nvidia: API key is required (set NVIDIA_API_KEY)")
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = nvidiaDefaultModel
	}
	n := &Nvidia{
		apiKey:   apiKey,
		model:    model,
		endpoint: nvidiaEndpoint,
		dim:      nvidiaDefaultDim,
		client:   &http.Client{Timeout: 60 * time.Second, Transport: utils.MeterTransport(nil)},
	}
	if dimensions > 0 {
		n.requested, n.dim = dimensions, dimensions
	}
	return n, nil
}

// Name identifies the provider in /config quality output.
func (n *Nvidia) Name() string { return "nvidia:" + n.model }

// Dimension returns the vector dimensionality: the requested size, or the
// model's own once the first response has shown it.
func (n *Nvidia) Dimension() int { return n.dim }

type nvidiaRequest struct {
	Input      []string `json:"input"`
	Model      string   `json:"model"`
	InputType  string   `json:"input_type"`
	Truncate   string   `json:"truncate"`
	Dimensions int      `json:"dimensions,omitempty"`
}

type nvidiaResponse struct {
	Data []struct {
		Embedding []float32 `json:"embedding"`
		Index     int       `json:"index"`
	} `json:"data"`
}

// Embed sends the batch to the embeddings endpoint and returns the vectors
// in the order of the input.
func (n *Nvidia) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	payload, err := json.Marshal(nvidiaRequest{
		Input:      texts,
		Model:      n.model,
		InputType:  "passage",
		Truncate:   "END",
		Dimensions: n.requested,
	})
	if err != nil {
		return nil, fmt.Errorf("nvidia marshal: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+n.apiKey)

	resp, err := n.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("nvidia request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("nvidia HTTP %d: %s", resp.StatusCode, utils.SanitizeSensitiveText(truncateBytes(body, 200)))
	}
	var parsed nvidiaResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("nvidia decode: %w", err)
	}
	if len(parsed.Data) != len(texts) {
		return nil, fmt.Errorf("nvidia returned %d vectors for %d inputs", len(parsed.Data), len(texts))
	}
	out := make([][]float32, len(texts))
	for _, d := range parsed.Data {
		if d.Index < 0 || d.Index >= len(out) {
			return nil, fmt.Errorf("nvidia out-of-range index %d", d.Index)
		}
		if len(d.Embedding) == 0 {
			return nil, fmt.Errorf("nvidia returned an empty vector for input %d", d.Index)
		}
		out[d.Index] = d.Embedding
		n.dim = len(d.Embedding)
	}
	return out, nil
}
