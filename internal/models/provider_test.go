package models

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/logico/sparkle-cli/internal/ollama"
)

func TestCatalogProviderLoadsModelsFromOllamaAndOpenAIEndpoints(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/ollama/api/tags":
			_, _ = w.Write([]byte(`{"models":[{"name":"gemma4b","size":100}]}`))
		case "/openai/models":
			_, _ = w.Write([]byte(`{"data":[{"id":"gpt-4o-mini"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := ollama.NewMultiClient(map[string]ollama.ProviderConfig{
		"ollama": {Base: server.URL + "/ollama", Mode: "ollama"},
		"strata": {Base: server.URL + "/openai", Mode: "openai"},
	}, "ollama/gemma4b")
	available, err := NewCatalogProvider(client).ListModels(context.Background())
	if err != nil {
		t.Fatalf("ListModels() error = %v", err)
	}
	if len(available) != 2 {
		t.Fatalf("models = %+v, want two providers", available)
	}
	if available[0].Provider != "ollama" || available[0].Name != "gemma4b" {
		t.Fatalf("first model = %+v, want ollama/gemma4b", available[0])
	}
	if available[1].Provider != "strata" || available[1].Name != "gpt-4o-mini" {
		t.Fatalf("second model = %+v, want strata/gpt-4o-mini", available[1])
	}
}
