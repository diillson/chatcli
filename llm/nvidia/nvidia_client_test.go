package nvidia

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/diillson/chatcli/auth"
	"github.com/diillson/chatcli/llm/catalog"
	"github.com/diillson/chatcli/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func testProvider(key string) auth.TokenProvider {
	return auth.NewStaticTokenProvider(key, auth.AuthModeAPIKey, "")
}

func newTestClient(url string) *NvidiaClient {
	logger, _ := zap.NewDevelopment()
	c := NewNvidiaClient(testProvider("nvapi-test-key"), "nvidia/nemotron-3-ultra-550b-a55b", logger, 1, 0)
	c.apiURL = url
	return c
}

func TestNvidiaClient_SendPrompt_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer nvapi-test-key", r.Header.Get("Authorization"))
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

		var payload map[string]interface{}
		err := json.NewDecoder(r.Body).Decode(&payload)
		require.NoError(t, err)
		assert.Equal(t, "nvidia/nemotron-3-ultra-550b-a55b", payload["model"])

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"choices": [{"message": {"role": "assistant", "content": "Hello from Nemotron!"}, "finish_reason": "stop"}],
			"usage": {"prompt_tokens": 3, "completion_tokens": 4, "total_tokens": 7}
		}`))
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	resp, err := c.SendPrompt(context.Background(), "Hi", []models.Message{{Role: "user", Content: "Hi"}}, 0)

	assert.NoError(t, err)
	assert.Equal(t, "Hello from Nemotron!", resp)
	assert.Equal(t, "stop", c.LastStopReason())
	require.NotNil(t, c.LastUsage())
	assert.Equal(t, 7, c.LastUsage().TotalTokens)
}

func TestNvidiaClient_SendPrompt_RetryOnTemporaryError(t *testing.T) {
	attempt := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempt++
		if attempt == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error": {"message": "Rate limit"}}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"choices": [{"message": {"content": "ok"}}]}`))
	}))
	defer server.Close()

	logger, _ := zap.NewDevelopment()
	c := NewNvidiaClient(testProvider("nvapi-test-key"), "nvidia/nemotron-3-ultra-550b-a55b", logger, 2, 10*time.Millisecond)
	c.apiURL = server.URL

	resp, err := c.SendPrompt(context.Background(), "Test", []models.Message{{Role: "user", Content: "Test"}}, 0)

	assert.NoError(t, err)
	assert.Equal(t, "ok", resp)
	assert.Equal(t, 2, attempt)
}

func TestNvidiaClient_SendPrompt_APIErrorInPayload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"error": {"message": "Invalid model"}, "choices": []}`))
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	_, err := c.SendPrompt(context.Background(), "T", []models.Message{{Role: "user", Content: "T"}}, 0)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "Invalid model")
}

func TestNvidiaClient_SendPrompt_EmptyChoices(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"choices": []}`))
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	_, err := c.SendPrompt(context.Background(), "T", []models.Message{{Role: "user", Content: "T"}}, 0)

	assert.Error(t, err)
}

func TestNvidiaClient_SendPrompt_EmptyContentWithLengthReason(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"choices": [{"message": {"content": ""}, "finish_reason": "length"}]}`))
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	_, err := c.SendPrompt(context.Background(), "T", []models.Message{{Role: "user", Content: "T"}}, 0)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "max_tokens")
}

func TestNvidiaClient_SendPrompt_HTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error": {"message": "Invalid API key"}}`))
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	_, err := c.SendPrompt(context.Background(), "T", []models.Message{{Role: "user", Content: "T"}}, 0)

	assert.Error(t, err)
}

func TestNvidiaClient_SendPrompt_HistoryRolesNormalized(t *testing.T) {
	var receivedPayload map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&receivedPayload)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"choices": [{"message": {"content": "ok"}}]}`))
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	history := []models.Message{
		{Role: "system", Content: "You are helpful."},
		{Role: "USER", Content: "Hello"},
		{Role: "ASSISTANT", Content: "Hi"},
		{Role: "unknown_role", Content: "Extra"},
	}

	_, err := c.SendPrompt(context.Background(), "Next", history, 100)
	require.NoError(t, err)

	msgs := receivedPayload["messages"].([]interface{})
	assert.Equal(t, "system", msgs[0].(map[string]interface{})["role"])
	assert.Equal(t, "user", msgs[1].(map[string]interface{})["role"])
	assert.Equal(t, "assistant", msgs[2].(map[string]interface{})["role"])
	assert.Equal(t, "user", msgs[3].(map[string]interface{})["role"])
}

func TestNvidiaClient_GetMaxTokens_EnvOverride(t *testing.T) {
	t.Setenv("NVIDIA_MAX_TOKENS", "12345")

	logger, _ := zap.NewDevelopment()
	c := NewNvidiaClient(testProvider("k"), "nvidia/nemotron-3-ultra-550b-a55b", logger, 1, 0)
	assert.Equal(t, 12345, c.getMaxTokens())
}

func TestNvidiaClient_GetMaxTokens_FromCatalog(t *testing.T) {
	t.Setenv("NVIDIA_MAX_TOKENS", "")

	logger, _ := zap.NewDevelopment()
	c := NewNvidiaClient(testProvider("k"), "nvidia/nemotron-3-ultra-550b-a55b", logger, 1, 0)
	tokens := c.getMaxTokens()
	assert.Greater(t, tokens, 0, "must fall back to catalog max")
}

func TestNvidiaClient_GetModelName(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	c := NewNvidiaClient(testProvider("k"), "nvidia/nemotron-3-ultra-550b-a55b", logger, 1, 0)
	assert.Equal(t, "Nemotron 3 Ultra", c.GetModelName())

	// A model the catalog has never seen still gets a readable name.
	c = NewNvidiaClient(testProvider("k"), "acme/Custom-NIM-7b", logger, 1, 0)
	assert.Equal(t, "Custom NIM 7B", c.GetModelName())
}

// The id reaches the wire as given: a self-hosted NIM may serve ids that
// are not lower case.
func TestNvidiaClient_KeepsModelIDCase(t *testing.T) {
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		got, _ = payload["model"].(string)
		_, _ = w.Write([]byte(`{"choices": [{"message": {"content": "ok"}}]}`))
	}))
	defer server.Close()

	logger, _ := zap.NewDevelopment()
	c := NewNvidiaClient(testProvider("k"), " acme/Custom-NIM-7b ", logger, 1, 0)
	c.apiURL = server.URL
	_, err := c.SendPrompt(context.Background(), "Hi", nil, 0)
	require.NoError(t, err)
	assert.Equal(t, "acme/Custom-NIM-7b", got)
}

// A catalog alias is a name people type; the API only knows the full id.
func TestNvidiaClient_AliasBecomesWireID(t *testing.T) {
	for alias, id := range map[string]string{
		"nemotron-ultra":                     "nvidia/nemotron-3-ultra-550b-a55b",
		"Nemotron-3.5-Lightning":             "nvidia/nemotron-3.5-lightning-30b-a3b",
		"nvidia/nemotron-3-ultra-550b-a55b":  "nvidia/nemotron-3-ultra-550b-a55b",
		"moonshotai/kimi-k3.1-pro":           "moonshotai/kimi-k3.1-pro",
		"nvidia/nemotron-3-ultra-550b-a55b2": "nvidia/nemotron-3-ultra-550b-a55b2",
	} {
		c := NewNvidiaClient(testProvider("k"), alias, zap.NewNop(), 1, 0)
		assert.Equal(t, id, c.model, alias)
	}
}

func TestDisplayName(t *testing.T) {
	for id, want := range map[string]string{
		"nvidia/nemotron-3.5-super-vl-120b-a12b":        "Nemotron 3.5 Super VL 120B A12B",
		"nvidia/nemotron-3.5-bolt-e4b":                  "Nemotron 3.5 Bolt E4B",
		"nvidia/nemotron-3-nano-omni-30b-a3b-reasoning": "Nemotron 3 Nano Omni 30B A3B Reasoning",
		"google/gemma-3-12b-it":                         "Gemma 3 12B IT",
		"z-ai/glm-5.3-flash":                            "GLM 5.3 Flash",
		"nvidia/riva-translate-4b-instruct-v2":          "Riva Translate 4B Instruct v2",
		"mistralai/mistral-large-4-1t-a52b":             "Mistral Large 4 1T A52B",
		"local_model":                                   "Local Model",
		"":                                              "",
	} {
		assert.Equal(t, want, DisplayName(id), id)
	}
}

func TestNvidiaClient_SupportsNativeTools(t *testing.T) {
	c := newTestClient("")
	assert.True(t, c.SupportsNativeTools())
}

func TestNvidiaClient_SendPromptWithTools_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&payload)

		tools, ok := payload["tools"].([]interface{})
		require.True(t, ok)
		assert.Len(t, tools, 1)

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"choices": [{
				"message": {
					"role": "assistant",
					"content": null,
					"tool_calls": [{
						"id": "call_42",
						"type": "function",
						"function": {
							"name": "get_weather",
							"arguments": "{\"city\": \"Beijing\"}"
						}
					}]
				},
				"finish_reason": "tool_calls"
			}],
			"usage": {"prompt_tokens": 50, "completion_tokens": 20, "total_tokens": 70}
		}`))
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	tools := []models.ToolDefinition{
		{
			Type: "function",
			Function: models.ToolFunctionDef{
				Name:        "get_weather",
				Description: "Get weather for a city",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"city": map[string]interface{}{"type": "string"},
					},
					"required": []string{"city"},
				},
			},
		},
	}

	resp, err := c.SendPromptWithTools(
		context.Background(),
		"What's the weather in Beijing?",
		[]models.Message{{Role: "user", Content: "What's the weather in Beijing?"}},
		tools,
		1000,
	)

	require.NoError(t, err)
	assert.Equal(t, "tool_calls", resp.StopReason)
	require.Len(t, resp.ToolCalls, 1)
	assert.Equal(t, "call_42", resp.ToolCalls[0].ID)
	assert.Equal(t, "get_weather", resp.ToolCalls[0].Name)
	assert.Equal(t, "Beijing", resp.ToolCalls[0].Arguments["city"])
	require.NotNil(t, resp.Usage)
	assert.Equal(t, 70, resp.Usage.TotalTokens)
}

func TestNvidiaClient_SendPromptWithTools_TextResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"choices": [{"message": {"role": "assistant", "content": "I can help!"}, "finish_reason": "stop"}],
			"usage": {"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15}
		}`))
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	resp, err := c.SendPromptWithTools(
		context.Background(),
		"Hello",
		[]models.Message{{Role: "user", Content: "Hello"}},
		nil,
		1000,
	)

	require.NoError(t, err)
	assert.Equal(t, "I can help!", resp.Content)
	assert.Equal(t, "stop", resp.StopReason)
	assert.Empty(t, resp.ToolCalls)
}

func TestNvidiaClient_SendPromptWithTools_ToolResultHistory(t *testing.T) {
	var receivedPayload map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&receivedPayload)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"choices": [{"message": {"content": "sunny."}, "finish_reason": "stop"}]}`))
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	history := []models.Message{
		{Role: "user", Content: "Weather?"},
		{
			Role: "assistant",
			ToolCalls: []models.ToolCall{
				{ID: "c1", Name: "get_weather", Type: "function", Arguments: map[string]interface{}{"city": "Beijing"}},
			},
		},
		{Role: "tool", ToolCallID: "c1", Content: `{"temp": "25C"}`},
	}

	_, err := c.SendPromptWithTools(context.Background(), "", history, nil, 1000)
	require.NoError(t, err)

	msgs := receivedPayload["messages"].([]interface{})
	require.Len(t, msgs, 3)

	toolMsg := msgs[2].(map[string]interface{})
	assert.Equal(t, "tool", toolMsg["role"])
	assert.Equal(t, "c1", toolMsg["tool_call_id"])
}

func TestNvidiaClient_SendPromptWithTools_HTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error": {"message": "bad payload"}}`))
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	_, err := c.SendPromptWithTools(context.Background(), "T", []models.Message{{Role: "user", Content: "T"}}, nil, 100)
	assert.Error(t, err)
}

const listing = `{"object":"list","data":[
	{"id":"z-ai/glm-5.3-flash"},
	{"id":"nvidia/nv-embedqa-mistral-7b-v2"},
	{"id":"nvidia/cosmos-reason2-8b"},
	{"id":"nvidia/nemotron-3.5-super-vl-120b-a12b"},
	{"id":"nvidia/nemotron-3-ultra-550b-a55b"},
	{"id":"nvidia/nemotron-3-ultra-550b-a55b"},
	{"id":"nvidia/future-chat-9b"},
	{"id":""}
]}`

func TestNvidiaClient_ListModels_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/v1/models", r.URL.Path)
		assert.Equal(t, "Bearer nvapi-test-key", r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(listing))
	}))
	defer server.Close()

	c := newTestClient(server.URL + "/v1/chat/completions")
	modelsList, err := c.ListModels(context.Background())
	require.NoError(t, err)

	// A custom endpoint (the httptest URL) is not filtered: the embedding
	// model stays. Duplicates and empty ids go, and the list is sorted.
	ids := make([]string, 0, len(modelsList))
	for _, m := range modelsList {
		ids = append(ids, m.ID)
	}
	assert.Equal(t, []string{
		"nvidia/cosmos-reason2-8b",
		"nvidia/future-chat-9b",
		"nvidia/nemotron-3-ultra-550b-a55b",
		"nvidia/nemotron-3.5-super-vl-120b-a12b",
		"nvidia/nv-embedqa-mistral-7b-v2",
		"z-ai/glm-5.3-flash",
	}, ids)
	assert.Equal(t, "Cosmos Reason2 8B", modelsList[0].DisplayName)
	assert.Equal(t, "Nemotron 3 Ultra", modelsList[2].DisplayName, "the catalog name wins over the derived one")

	// A model the catalog did not know is registered with a readable name
	// and no declared capabilities.
	meta, ok := catalog.Resolve(catalog.ProviderNvidia, "nvidia/future-chat-9b")
	require.True(t, ok)
	assert.Equal(t, "Future Chat 9B", meta.DisplayName)
	assert.True(t, meta.CapabilitiesUnknown)
}

func TestKeepModel_OfficialEndpointDropsNonConversational(t *testing.T) {
	for _, id := range []string{
		"nvidia/nemotron-3-ultra-550b-a55b", "nvidia/cosmos-reason2-8b",
		"moonshotai/kimi-k3.1-pro", "google/gemma-3-12b-it",
	} {
		assert.True(t, keepModel(id, false), id)
	}
	for _, id := range []string{
		"nvidia/nemotron-3.5-embed-8b", "nvidia/nv-embedqa-mistral-7b-v2", "snowflake/arctic-embed-l",
		"nvidia/nvclip", "nvidia/llama-3.1-nemoguard-8b-topic-control",
		"nvidia/nemotron-3.5-content-safety", "nvidia/ai-synthetic-video-detector", "fastino/gliner2-pii",
		"bigcode/starcoder2-15b", "perplexity-ai/pplx-decider-v1.3",
	} {
		assert.False(t, keepModel(id, false), id)
		assert.True(t, keepModel(id, true), "a custom endpoint keeps %s", id)
	}
}

func TestNvidiaClient_ListModels_HTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error": "forbidden"}`))
	}))
	defer server.Close()

	c := newTestClient(server.URL + "/chat/completions")
	_, err := c.ListModels(context.Background())
	assert.Error(t, err)
}

func TestBuildToolMessages_WithAllRoles(t *testing.T) {
	history := []models.Message{
		{Role: "system", Content: "You are helpful."},
		{Role: "user", Content: "Hello"},
		{Role: "assistant", Content: "Hi"},
		{Role: "user", Content: "Use tool"},
		{
			Role: "assistant",
			ToolCalls: []models.ToolCall{
				{ID: "t1", Name: "search", Type: "function", Arguments: map[string]interface{}{"q": "x"}},
			},
		},
		{Role: "tool", ToolCallID: "t1", Content: "result"},
	}

	msgs := buildToolMessages("", history, "")
	require.Len(t, msgs, 6)

	assert.Equal(t, "system", msgs[0].(map[string]interface{})["role"])
	assert.Equal(t, "user", msgs[1].(map[string]interface{})["role"])
	assert.Equal(t, "assistant", msgs[2].(map[string]interface{})["role"])
	// Content is a visionwire.Content value; a text-only turn must still
	// serialize to the bare JSON string (byte-identical to the legacy path).
	contentJSON, _ := json.Marshal(msgs[2].(map[string]interface{})["content"])
	assert.Equal(t, `"Hi"`, string(contentJSON))
	assert.Equal(t, "user", msgs[3].(map[string]interface{})["role"])

	assistantTC := msgs[4].(map[string]interface{})
	assert.Equal(t, "assistant", assistantTC["role"])
	assert.NotNil(t, assistantTC["tool_calls"])

	toolMsg := msgs[5].(map[string]interface{})
	assert.Equal(t, "tool", toolMsg["role"])
	assert.Equal(t, "t1", toolMsg["tool_call_id"])
}

func TestBuildToolMessages_UnknownRoleFallsBackToUser(t *testing.T) {
	history := []models.Message{
		{Role: "weird", Content: "fallback content"},
	}
	msgs := buildToolMessages("", history, "")
	require.Len(t, msgs, 1)
	assert.Equal(t, "user", msgs[0].(map[string]interface{})["role"])
}

func TestBuildToolMessages_AppendsTrailingPrompt(t *testing.T) {
	msgs := buildToolMessages("trailing q", []models.Message{{Role: "assistant", Content: "prior"}}, "")
	require.Len(t, msgs, 2)
	last := msgs[1].(map[string]interface{})
	assert.Equal(t, "user", last["role"])
	assert.Equal(t, "trailing q", last["content"])
}

func TestParseToolResponse_WithUsage(t *testing.T) {
	body := `{
		"choices": [{
			"message": {
				"role": "assistant",
				"content": "Done!",
				"tool_calls": [{
					"id": "call_abc",
					"type": "function",
					"function": {
						"name": "read_file",
						"arguments": "{\"path\": \"/tmp/x\"}"
					}
				}]
			},
			"finish_reason": "tool_calls"
		}],
		"usage": {"prompt_tokens": 100, "completion_tokens": 50, "total_tokens": 150}
	}`

	logger, _ := zap.NewDevelopment()
	resp, err := parseToolResponse(body, logger)

	require.NoError(t, err)
	assert.Equal(t, "Done!", resp.Content)
	assert.Equal(t, "tool_calls", resp.StopReason)
	require.Len(t, resp.ToolCalls, 1)
	assert.Equal(t, "call_abc", resp.ToolCalls[0].ID)
	assert.Equal(t, "read_file", resp.ToolCalls[0].Name)
	assert.Equal(t, "/tmp/x", resp.ToolCalls[0].Arguments["path"])
	require.NotNil(t, resp.Usage)
	assert.Equal(t, 100, resp.Usage.PromptTokens)
	assert.Equal(t, 50, resp.Usage.CompletionTokens)
	assert.Equal(t, 150, resp.Usage.TotalTokens)
}

func TestParseToolResponse_MalformedArgumentsKeepsRaw(t *testing.T) {
	body := `{
		"choices": [{
			"message": {
				"role": "assistant",
				"tool_calls": [{
					"id": "x",
					"type": "function",
					"function": {"name": "fn", "arguments": "not-json-at-all"}
				}]
			},
			"finish_reason": "tool_calls"
		}]
	}`
	logger, _ := zap.NewDevelopment()
	resp, err := parseToolResponse(body, logger)
	require.NoError(t, err)
	require.Len(t, resp.ToolCalls, 1)
	assert.Equal(t, "not-json-at-all", resp.ToolCalls[0].Arguments["raw"])
}

func TestParseToolResponse_InvalidJSON(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	_, err := parseToolResponse("not json", logger)
	assert.Error(t, err)
}

func TestParseToolResponse_NoChoices(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	_, err := parseToolResponse(`{"choices": []}`, logger)
	assert.Error(t, err)
}

func TestRegister_FactoryRegistered(t *testing.T) {
	// init() em register.go registra o provider; aqui validamos que a entry existe.
	// O registry é populado por init() de cada package importado.
	// Apenas instanciar via factory para garantir o caminho feliz.
	logger, _ := zap.NewDevelopment()
	c := NewNvidiaClient(testProvider("k"), "", logger, 1, 0) // model vazio dispara default via factory; aqui só validamos construtor
	assert.NotNil(t, c)
}
