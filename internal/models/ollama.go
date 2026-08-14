package models

import (
	"context"

	"github.com/logico/sparkle-cli/internal/ollama"
)

type ollamaLister interface {
	ListModels(ctx context.Context) ([]ollama.Model, error)
}

type OllamaProvider struct {
	client ollamaLister
}

func NewOllamaProvider(client *ollama.Client) *OllamaProvider {
	return &OllamaProvider{client: client}
}

func (p *OllamaProvider) Name() string { return "ollama" }

func (p *OllamaProvider) ListModels(ctx context.Context) ([]Model, error) {
	entries, err := p.client.ListModels(ctx)
	if err != nil {
		return nil, err
	}
	models := make([]Model, 0, len(entries))
	for _, entry := range entries {
		models = append(models, Model{Name: entry.Name, Size: entry.Size})
	}
	return models, nil
}