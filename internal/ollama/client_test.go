package ollama

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStreamChatWithModelIncludesDefaultOptions(t *testing.T) {
	t.Parallel()

	requestBody := make(chan chatRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Fatalf("request path = %q, want /api/chat", r.URL.Path)
		}

		defer func() { _ = r.Body.Close() }()

		var payload chatRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		requestBody <- payload

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{\"done\":true}\n"))
	}))
	defer server.Close()

	client := NewClient(server.URL, "gemma3")
	err := client.StreamChatWithModel(context.Background(), "", []ChatMessage{{Role: "user", Content: "hola"}}, func(string) error {
		return nil
	})
	if err != nil {
		t.Fatalf("StreamChatWithModel() error = %v", err)
	}

	payload := <-requestBody
	if payload.Model != "gemma3" {
		t.Fatalf("request model = %q, want gemma3", payload.Model)
	}
	if payload.Think {
		t.Fatalf("request think = %v, want false by default", payload.Think)
	}
	if !payload.Stream {
		t.Fatal("request stream = false, want true")
	}
	if payload.Options.Temperature != 1.0 {
		t.Fatalf("request temperature = %v, want 1.0", payload.Options.Temperature)
	}
	if payload.Options.TopP != 0.95 {
		t.Fatalf("request top_p = %v, want 0.95", payload.Options.TopP)
	}
	if payload.Options.TopK != 64 {
		t.Fatalf("request top_k = %d, want 64", payload.Options.TopK)
	}
	if len(payload.Messages) != 1 || payload.Messages[0].Content != "hola" {
		t.Fatalf("request messages = %+v, want single user message", payload.Messages)
	}
}

func TestStreamChatWithModelWithThinkingIncludesThinkFlag(t *testing.T) {
	t.Parallel()

	requestBody := make(chan chatRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Fatalf("request path = %q, want /api/chat", r.URL.Path)
		}

		defer func() { _ = r.Body.Close() }()

		var payload chatRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		requestBody <- payload

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{\"done\":true}\n"))
	}))
	defer server.Close()

	client := NewClient(server.URL, "qwen3")
	err := client.StreamChatWithModelWithThinking(context.Background(), "", []ChatMessage{{Role: "user", Content: "hola"}}, true, func(string) error {
		return nil
	})
	if err != nil {
		t.Fatalf("StreamChatWithModelWithThinking() error = %v", err)
	}

	payload := <-requestBody
	if payload.Model != "qwen3" {
		t.Fatalf("request model = %q, want qwen3", payload.Model)
	}
	if !payload.Think {
		t.Fatalf("request think = %#v, want true", payload.Think)
	}
}

func TestListModelsParsesTagsResponse(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" || r.Method != http.MethodGet {
			t.Fatalf("request = %s %s, want GET /api/tags", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[{"name":"llama3:latest","size":4023738152},{"name":"qwen2.5"}]}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, "gemma3")
	got, err := client.ListModels(context.Background())
	if err != nil {
		t.Fatalf("ListModels() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("ListModels() = %v, want 2 models", got)
	}
	if got[0].Name != "llama3:latest" {
		t.Fatalf("got[0].Name = %q, want llama3:latest", got[0].Name)
	}
	if got[0].Size == "" {
		t.Fatalf("got[0].Size empty, want humanized size")
	}
	if got[1].Name != "qwen2.5" || got[1].Size != "" {
		t.Fatalf("got[1] = %+v, want {qwen2.5 }", got[1])
	}
}

func TestRequestsIncludeAPIKey(t *testing.T) {
	const apiKey = "server-secret"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+apiKey {
			t.Errorf("%s %s Authorization = %q, want Bearer token", r.Method, r.URL.Path, got)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/chat":
			_, _ = w.Write([]byte("{\"done\":true}\n"))
		case "/api/embed":
			_, _ = w.Write([]byte(`{"embeddings":[[1]]}`))
		case "/api/tags":
			_, _ = w.Write([]byte(`{"models":[{"name":"gemma3"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := NewClient(server.URL, "gemma3", apiKey)
	if err := client.StreamChat(context.Background(), nil, func(string) error { return nil }); err != nil {
		t.Fatalf("StreamChat() error = %v", err)
	}
	if err := client.PreloadModel(context.Background(), "gemma3"); err != nil {
		t.Fatalf("PreloadModel() error = %v", err)
	}
	if _, err := client.EmbedWithModel(context.Background(), "gemma3", []string{"hello"}); err != nil {
		t.Fatalf("EmbedWithModel() error = %v", err)
	}
	if _, err := client.ListModels(context.Background()); err != nil {
		t.Fatalf("ListModels() error = %v", err)
	}
}

func TestRequestsWithoutAPIKeyDoNotSendAuthorization(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("Authorization = %q, want empty", got)
		}
		_, _ = w.Write([]byte(`{"models":[]}`))
	}))
	defer server.Close()

	if _, err := NewClient(server.URL, "gemma3").ListModels(context.Background()); err != nil {
		t.Fatalf("ListModels() error = %v", err)
	}
}

func TestRequestErrorsRedactAPIKey(t *testing.T) {
	const apiKey = "server-secret"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "invalid key: "+apiKey, http.StatusUnauthorized)
	}))
	defer server.Close()

	err := NewClient(server.URL, "gemma3", apiKey).StreamChat(context.Background(), nil, func(string) error {
		return nil
	})
	if err == nil {
		t.Fatal("StreamChat() error = nil, want unauthorized error")
	}
	if strings.Contains(err.Error(), apiKey) {
		t.Fatalf("error contains API key: %v", err)
	}
}

func TestOpenAIProviderSupportsChatEmbeddingsAndModels(t *testing.T) {
	const apiKey = "strata-secret"
	var chatOutput strings.Builder
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+apiKey {
			t.Errorf("%s Authorization = %q, want Bearer token", r.URL.Path, got)
		}
		switch r.URL.Path {
		case "/v1/chat/completions":
			var payload openAIChatRequest
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode chat request: %v", err)
			}
			if payload.Model != "gpt-4o-mini" || !payload.Stream {
				t.Errorf("chat payload = %+v, want model and stream", payload)
			}
			if payload.ReasoningEffort != "none" {
				t.Errorf("chat reasoning_effort = %q, want none", payload.ReasoningEffort)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"hola\"}}]}\n\n"))
			_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\" mundo\"}}]}\n\n"))
			_, _ = w.Write([]byte("data: [DONE]\n\n"))
		case "/v1/embeddings":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"embedding":[1,2]},{"embedding":[3,4]}]}`))
		case "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"id":"gpt-4o-mini"},{"id":"text-embedding-3-small"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := NewMultiClient(map[string]ProviderConfig{
		"strata": {
			Label:  "Strata",
			Base:   server.URL + "/v1",
			Mode:   "openai",
			APIKey: apiKey,
		},
	}, "strata/gpt-4o-mini")

	if err := client.StreamChatWithModelWithThinking(context.Background(), "strata/gpt-4o-mini", nil, false, func(chunk string) error {
		chatOutput.WriteString(chunk)
		return nil
	}); err != nil {
		t.Fatalf("StreamChatWithModel() error = %v", err)
	}
	if got := chatOutput.String(); got != "hola mundo" {
		t.Fatalf("chat output = %q, want %q", got, "hola mundo")
	}
	vectors, err := client.EmbedWithModel(context.Background(), "strata/text-embedding-3-small", []string{"one", "two"})
	if err != nil {
		t.Fatalf("EmbedWithModel() error = %v", err)
	}
	if len(vectors) != 2 || len(vectors[0]) != 2 || len(vectors[1]) != 2 {
		t.Fatalf("vectors = %#v, want two vectors", vectors)
	}
	available, err := client.ListModelsForProvider(context.Background(), "strata")
	if err != nil {
		t.Fatalf("ListModelsForProvider() error = %v", err)
	}
	if len(available) != 2 || available[0].Name != "gpt-4o-mini" {
		t.Fatalf("models = %+v, want OpenAI model ids", available)
	}
}

func TestOpenAIProviderDoesNotPreload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected preload request: %s %s", r.Method, r.URL.Path)
	}))
	defer server.Close()

	client := NewMultiClient(map[string]ProviderConfig{
		"strata": {Base: server.URL + "/v1", Mode: "openai"},
	}, "strata/gpt-4o-mini")
	if err := client.PreloadModel(context.Background(), "strata/gpt-4o-mini"); err != nil {
		t.Fatalf("PreloadModel() error = %v", err)
	}
}

func TestOpenAIReasoningModeEnablesReasoningAndPreservesItInOutput(t *testing.T) {
	const reasoning = "analizando"
	var request openAIChatRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(`data: {"choices":[{"delta":{"reasoning_content":"analizando"}}]}` + "\n\n"))
		_, _ = w.Write([]byte(`data: {"choices":[{"delta":{"content":"respuesta"}}]}` + "\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()

	client := NewMultiClient(map[string]ProviderConfig{
		"strata": {Base: server.URL + "/v1", Mode: "openai"},
	}, "strata/gpt-4o-mini")
	var output strings.Builder
	if err := client.StreamChatWithModelWithThinking(context.Background(), "strata/gpt-4o-mini", nil, true, func(chunk string) error {
		output.WriteString(chunk)
		return nil
	}); err != nil {
		t.Fatalf("StreamChatWithModelWithThinking() error = %v", err)
	}
	if request.ReasoningEffort != "high" {
		t.Fatalf("reasoning_effort = %q, want high", request.ReasoningEffort)
	}
	if got := output.String(); got != "<|channel|>thought\n"+reasoning+"<channel|>respuesta" {
		t.Fatalf("output = %q, want reasoning markers and answer", got)
	}
}
