/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package e2e

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/diillson/chatcli/auth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A batch whose first action fails must still run its read-only siblings
// and hand their output to the model. The model batches independent
// lookups; a failed one must not blank out the others.
func TestE2E_BatchReadOnlySiblingRunsAfterFailure(t *testing.T) {
	auth.InvalidateCache()
	const marker = "SIBLING_OUTPUT_7391"

	var mu sync.Mutex
	var followUps []string
	turn := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		content := "ok"
		if strings.Contains(string(body), "BATCH_SIBLING_CASE") {
			mu.Lock()
			turn++
			if turn == 1 {
				content = "<plan>\n1. fetch and read\n</plan>\n" +
					`<tool_call name="@webfetch" args='{"url":"ftp://unsupported.invalid/x"}' />` + "\n" +
					`<tool_call name="@coder" args='{"cmd":"read","args":{"file":"present.txt"}}' />`
			} else {
				followUps = append(followUps, string(body))
				content = "Done reading."
			}
			mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		b, _ := json.Marshal(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": content}}},
			"usage":   map[string]any{"prompt_tokens": 100, "completion_tokens": 20, "total_tokens": 120},
		})
		_, _ = w.Write(b)
	}))
	defer srv.Close()

	ws := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(ws, "present.txt"), []byte(marker+"\n"), 0o600))

	cmd := exec.Command(chatcliBinary, "-p", "/coder BATCH_SIBLING_CASE read the two files", "--raw", "--no-anim", "--timeout", "90s")
	cmd.Dir = ws
	cmd.Stdin = nil
	cmd.Env = append(os.Environ(),
		"OPENAI_API_KEY=test-key",
		"LLM_PROVIDER=OPENAI",
		"OPENAI_API_URL="+srv.URL+"/v1/chat/completions",
		"OPENAI_MODEL=candidate-model",
		"OPENAI_USE_RESPONSES=false",
		"CHATCLI_AUTH_DIR="+t.TempDir(),
		"CHATCLI_STATE_DIR="+t.TempDir(),
		"CHATCLI_LANG=en",
		"CHATCLI_POLICY_AUTOMODE=true",
		"CHATCLI_CODER_CHECKPOINTS=off",
		"CHATCLI_SESSION_AUTOSAVE=false",
		"CHATCLI_DISABLE_VERSION_CHECK=true",
	)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "output:\n%s", out)

	mu.Lock()
	defer mu.Unlock()
	require.NotEmpty(t, followUps, "the model never got the batch results; output:\n%s", out)
	results := followUps[0]
	// Booleans, not assert.Contains: a failure would print the whole prompt.
	assert.True(t, strings.Contains(results, "unsupported URL scheme"), "the failed fetch is reported to the model")
	assert.True(t, strings.Contains(results, marker), "the read-only sibling ran and its output reached the model")
}
