/*
 * ChatCLI - Embedding provider factory.
 *
 * Selects a provider based on either the explicit name or the
 * CHATCLI_EMBED_PROVIDER env. Falls back to NewNull when no provider
 * is configured. The factory keeps env reading centralized so the
 * memory package never imports os/env.
 */
package embedding

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/diillson/chatcli/llm/bedrock"
)

// NewByName returns a provider by short name. Supported names: "voyage",
// "openai", "google", "nvidia", "bedrock", "ollama" (keyless, local), "null", ""
// (== "null"). Unknown names return ErrUnknownProvider.
//
// Required env vars per provider:
//   - voyage: VOYAGE_API_KEY (model: CHATCLI_EMBED_MODEL or "voyage-4")
//   - openai: OPENAI_API_KEY (model: CHATCLI_EMBED_MODEL or
//     "text-embedding-3-small"; dim: CHATCLI_EMBED_DIMENSIONS)
//   - google: GEMINI_API_KEY / GOOGLEAI_API_KEY / GOOGLE_API_KEY (model:
//     CHATCLI_EMBED_MODEL or "gemini-embedding-2"; dim:
//     CHATCLI_EMBED_DIMENSIONS, 128–3072 via Matryoshka, default 3072)
//   - nvidia: NVIDIA_API_KEY (model: CHATCLI_EMBED_MODEL or
//     "nvidia/nemotron-3.5-embed-1b"; dim: CHATCLI_EMBED_DIMENSIONS,
//     128–2048 on the default model, native 2048 when unset)
//   - ollama: no key; OLLAMA_HOST (default http://localhost:11434), model:
//     CHATCLI_EMBED_MODEL or "nomic-embed-text"; dimension learned on first use.
//   - bedrock: AWS credential chain (AWS_PROFILE / AWS_ACCESS_KEY_ID /
//     IAM role); model: CHATCLI_EMBED_MODEL or "amazon.titan-embed-text-v2:0";
//     dim: CHATCLI_EMBED_DIMENSIONS (Titan v2: 256/512/1024; Nova MME:
//     256/384/1024/3072); region: BEDROCK_REGION or AWS_REGION;
//     profile: AWS_PROFILE.
func NewByName(name string) (Provider, error) {
	switch NormalizeName(name) {
	case "", "null", "off":
		return NewNull(), nil
	case "voyage":
		return NewVoyage(os.Getenv("VOYAGE_API_KEY"), os.Getenv("CHATCLI_EMBED_MODEL"))
	case "openai":
		dim := 0
		if v := os.Getenv("CHATCLI_EMBED_DIMENSIONS"); v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				dim = n
			}
		}
		return NewOpenAI(os.Getenv("OPENAI_API_KEY"), os.Getenv("CHATCLI_EMBED_MODEL"), dim)
	case "google", "gemini":
		dim := 0
		if v := os.Getenv("CHATCLI_EMBED_DIMENSIONS"); v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				dim = n
			}
		}
		key := firstNonEmpty(os.Getenv("GEMINI_API_KEY"), os.Getenv("GOOGLEAI_API_KEY"), os.Getenv("GOOGLE_API_KEY"))
		return NewGoogle(key, os.Getenv("CHATCLI_EMBED_MODEL"), dim)
	case "nvidia", "nim":
		dim := 0
		if v := os.Getenv("CHATCLI_EMBED_DIMENSIONS"); v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				dim = n
			}
		}
		return NewNvidia(os.Getenv("NVIDIA_API_KEY"), os.Getenv("CHATCLI_EMBED_MODEL"), dim)
	case "ollama", "local":
		dim := 0
		if v := os.Getenv("CHATCLI_EMBED_DIMENSIONS"); v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				dim = n
			}
		}
		return NewOllama(ollamaHostFromEnv(), os.Getenv("CHATCLI_EMBED_MODEL"), dim)
	case "bedrock":
		dim := 0
		if v := os.Getenv("CHATCLI_EMBED_DIMENSIONS"); v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				dim = n
			}
		}
		// Shared resolution: BEDROCK_PROFILE/BEDROCK_REGION first, then the
		// AWS_* pair, then the loaded .env — embeddings must land on the same
		// account as chat.
		region, _ := bedrock.ResolveRegion()
		profile, _ := bedrock.ResolveProfile()
		return NewBedrock(os.Getenv("CHATCLI_EMBED_MODEL"), region, profile, dim, nil)
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnknownProvider, name)
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// NewFromEnv reads CHATCLI_EMBED_PROVIDER and dispatches via NewByName.
// Empty env yields the null provider so callers always get a valid
// (non-nil) Provider back.
func NewFromEnv() (Provider, error) {
	return NewByName(strings.TrimSpace(os.Getenv("CHATCLI_EMBED_PROVIDER")))
}

// IsNull reports whether p is the null no-op provider. Used by callers
// (HyDE, vector store) to decide whether to take the keyword-only fast
// path without calling Embed and getting an error back.
func IsNull(p Provider) bool {
	if p == nil {
		return true
	}
	_, ok := p.(*Null)
	return ok
}
