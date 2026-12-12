package models

import "context"

type Model struct {
	Provider      string
	ProviderLabel string
	Name          string
	Size          string
}

type Provider interface {
	Name() string
	ListModels(ctx context.Context) ([]Model, error)
}
