package models

import (
	"context"
	"sort"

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
		models = append(models, Model{Provider: "ollama", ProviderLabel: "Ollama", Name: entry.Name, Size: entry.Size})
	}
	return models, nil
}

type CatalogProvider struct {
	client *ollama.Client
}

func NewCatalogProvider(client *ollama.Client) *CatalogProvider {
	return &CatalogProvider{client: client}
}

func (p *CatalogProvider) Name() string { return "providers" }

func (p *CatalogProvider) ListModels(ctx context.Context) ([]Model, error) {
	var result []Model
	for _, providerName := range p.client.ProviderNames() {
		entries, err := p.client.ListModelsForProvider(ctx, providerName)
		if err != nil {
			return nil, err
		}
		label := p.client.ProviderLabel(providerName)
		for _, entry := range entries {
			result = append(result, Model{
				Provider:      providerName,
				ProviderLabel: label,
				Name:          entry.Name,
				Size:          entry.Size,
			})
		}
	}
	sort.Slice(result, func(i, j int) bool {
		left := result[i].Provider + "/" + result[i].Name
		right := result[j].Provider + "/" + result[j].Name
		return left < right
	})
	return result, nil
}
