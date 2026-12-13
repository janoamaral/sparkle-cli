package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
)

type Client struct {
	baseURL   string
	model     string
	apiKey    string
	mode      string
	provider  string
	providers map[string]ProviderConfig
	http      *http.Client
}

var defaultRequestOptions = requestOptions{
	Temperature: 1.0,
	TopP:        0.95,
	TopK:        64,
}

func NewClient(baseURL, model string, apiKeys ...string) *Client {
	apiKey := ""
	if len(apiKeys) > 0 {
		apiKey = apiKeys[0]
	}
	return &Client{
		baseURL:  strings.TrimRight(baseURL, "/"),
		model:    model,
		apiKey:   strings.TrimSpace(apiKey),
		mode:     "ollama",
		provider: "ollama",
		providers: map[string]ProviderConfig{
			"ollama": {Name: "ollama", Label: "Ollama", Base: strings.TrimRight(baseURL, "/"), Mode: "ollama", APIKey: strings.TrimSpace(apiKey), Models: []string{model}},
		},
		http: &http.Client{},
	}
}

func NewMultiClient(providerConfigs map[string]ProviderConfig, defaultModel string) *Client {
	providers := make(map[string]ProviderConfig, len(providerConfigs))
	for name, provider := range providerConfigs {
		provider.Name = name
		if strings.TrimSpace(provider.Label) == "" {
			provider.Label = strings.ToUpper(name[:1]) + name[1:]
		}
		if strings.TrimSpace(provider.Mode) == "" {
			provider.Mode = "ollama"
		}
		provider.Base = strings.TrimRight(strings.TrimSpace(provider.Base), "/")
		providers[name] = provider
	}
	defaultProvider := "ollama"
	if _, ok := providers[defaultProvider]; !ok {
		names := make([]string, 0, len(providers))
		for name := range providers {
			names = append(names, name)
		}
		sort.Strings(names)
		if len(names) > 0 {
			defaultProvider = names[0]
		}
	}
	client := &Client{
		model:     defaultModel,
		provider:  defaultProvider,
		providers: providers,
		http:      &http.Client{},
	}
	if provider, ok := providers[defaultProvider]; ok {
		client.baseURL = provider.Base
		client.apiKey = strings.TrimSpace(provider.APIKey)
		client.mode = strings.ToLower(strings.TrimSpace(provider.Mode))
	}
	return client
}

func (c *Client) providerClient(model string) (*Client, string, string, error) {
	providerName := c.provider
	modelName := strings.TrimSpace(model)
	if parts := strings.SplitN(modelName, "/", 2); len(parts) == 2 {
		if _, ok := c.providers[parts[0]]; ok {
			providerName = strings.TrimSpace(parts[0])
			modelName = strings.TrimSpace(parts[1])
		}
	}
	provider, ok := c.providers[providerName]
	if !ok {
		return nil, "", "", fmt.Errorf("unknown provider %q", providerName)
	}
	if modelName == "" {
		modelName = strings.TrimSpace(c.model)
		if parts := strings.SplitN(modelName, "/", 2); len(parts) == 2 {
			modelName = strings.TrimSpace(parts[1])
		}
	}
	resolved := *c
	resolved.provider = providerName
	resolved.baseURL = strings.TrimRight(provider.Base, "/")
	resolved.apiKey = strings.TrimSpace(provider.APIKey)
	resolved.mode = strings.ToLower(strings.TrimSpace(provider.Mode))
	resolved.model = modelName
	return &resolved, providerName, modelName, nil
}

func (c *Client) ProviderNames() []string {
	names := make([]string, 0, len(c.providers))
	for name := range c.providers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (c *Client) ProviderLabel(name string) string {
	if provider, ok := c.providers[name]; ok && strings.TrimSpace(provider.Label) != "" {
		return provider.Label
	}
	return name
}

func (c *Client) ConfiguredModels(name string) []string {
	provider, ok := c.providers[name]
	if !ok {
		return nil
	}
	return append([]string(nil), provider.Models...)
}

func (c *Client) newRequest(ctx context.Context, method, endpoint string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, err
	}
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	return req, nil
}

func (c *Client) sanitizeMessage(message string) string {
	if c.apiKey == "" {
		return message
	}
	return strings.ReplaceAll(message, c.apiKey, "[REDACTED]")
}

func (c *Client) StreamChat(ctx context.Context, messages []ChatMessage, onChunk func(string) error) error {
	return c.StreamChatWithModel(ctx, c.model, messages, onChunk)
}

func (c *Client) PreloadModel(ctx context.Context, model string) error {
	resolved, _, modelName, err := c.providerClient(model)
	if err != nil {
		return err
	}
	if resolved.mode == "openai" {
		return nil
	}
	return resolved.preloadOllama(ctx, modelName)
}

func (c *Client) preloadOllama(ctx context.Context, model string) error {
	trimmedModel := strings.TrimSpace(model)
	if trimmedModel == "" {
		trimmedModel = c.model
	}
	if strings.TrimSpace(trimmedModel) == "" {
		return nil
	}

	requestBody, err := marshalModelOnlyRequest(modelOnlyRequest{Model: trimmedModel})
	if err != nil {
		return err
	}

	if err := c.doModelOnlyRequest(ctx, c.baseURL+"/api/chat", requestBody); err == nil {
		return nil
	}

	return c.doModelOnlyRequest(ctx, c.baseURL+"/api/generate", requestBody)
}

func (c *Client) ChatWithModel(ctx context.Context, model string, messages []ChatMessage) (string, error) {
	var builder strings.Builder
	err := c.StreamChatWithModel(ctx, model, messages, func(chunk string) error {
		builder.WriteString(chunk)
		return nil
	})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(builder.String()), nil
}

func (c *Client) StreamChatWithModel(ctx context.Context, model string, messages []ChatMessage, onChunk func(string) error) error {
	return c.StreamChatWithModelWithThinking(ctx, model, messages, false, onChunk)
}

func (c *Client) StreamChatWithModelWithThinking(ctx context.Context, model string, messages []ChatMessage, thinking bool, onChunk func(string) error) error {
	_, err := c.StreamChatWithModelWithThinkingStats(ctx, model, messages, thinking, onChunk)
	return err
}

func (c *Client) StreamChatWithModelWithThinkingStats(ctx context.Context, model string, messages []ChatMessage, thinking bool, onChunk func(string) error) (StreamStats, error) {
	resolved, _, modelName, err := c.providerClient(model)
	if err != nil {
		return StreamStats{}, err
	}
	if resolved.mode == "openai" {
		return resolved.streamOpenAI(ctx, modelName, messages, thinking, onChunk)
	}
	return resolved.streamOllama(ctx, modelName, messages, thinking, onChunk)
}

func (c *Client) streamOllama(ctx context.Context, model string, messages []ChatMessage, thinking bool, onChunk func(string) error) (StreamStats, error) {
	if strings.TrimSpace(model) == "" {
		model = c.model
	}

	body, err := marshalRequest(chatRequest{
		Model:    model,
		Messages: messages,
		Options:  defaultRequestOptions,
		Think:    thinking,
		Stream:   true,
	})
	if err != nil {
		return StreamStats{}, err
	}

	req, err := c.newRequest(ctx, http.MethodPost, c.baseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return StreamStats{}, fmt.Errorf("create ollama request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return StreamStats{}, fmt.Errorf("request ollama: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		payload, readErr := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if readErr != nil {
			return StreamStats{}, fmt.Errorf("ollama status %d", resp.StatusCode)
		}
		message := strings.TrimSpace(string(payload))
		if message == "" {
			message = http.StatusText(resp.StatusCode)
		}
		return StreamStats{}, fmt.Errorf("ollama status %d: %s", resp.StatusCode, c.sanitizeMessage(message))
	}

	return ParseStreamWithStats(resp.Body, onChunk)
}

func marshalRequest(request chatRequest) ([]byte, error) {
	buffer := bytes.NewBuffer(nil)
	encoder := json.NewEncoder(buffer)
	if err := encoder.Encode(request); err != nil {
		return nil, fmt.Errorf("encode ollama request: %w", err)
	}
	return bytes.TrimSpace(buffer.Bytes()), nil
}

func marshalModelOnlyRequest(request modelOnlyRequest) ([]byte, error) {
	buffer := bytes.NewBuffer(nil)
	encoder := json.NewEncoder(buffer)
	if err := encoder.Encode(request); err != nil {
		return nil, fmt.Errorf("encode ollama preload request: %w", err)
	}
	return bytes.TrimSpace(buffer.Bytes()), nil
}

func (c *Client) doModelOnlyRequest(ctx context.Context, endpoint string, body []byte) error {
	req, err := c.newRequest(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create ollama preload request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("request ollama preload: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		payload, readErr := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if readErr != nil {
			return fmt.Errorf("ollama preload status %d", resp.StatusCode)
		}
		message := strings.TrimSpace(string(payload))
		if message == "" {
			message = http.StatusText(resp.StatusCode)
		}
		return fmt.Errorf("ollama preload status %d: %s", resp.StatusCode, c.sanitizeMessage(message))
	}

	return nil
}

func (c *Client) EmbedWithModel(ctx context.Context, model string, input []string) ([][]float32, error) {
	resolved, _, modelName, err := c.providerClient(model)
	if err != nil {
		return nil, err
	}
	if resolved.mode == "openai" {
		return resolved.embedOpenAI(ctx, modelName, input)
	}
	return resolved.embedOllama(ctx, modelName, input)
}

func (c *Client) embedOllama(ctx context.Context, model string, input []string) ([][]float32, error) {
	trimmedInputs := normalizeEmbedInputs(input)
	if len(trimmedInputs) == 0 {
		return nil, nil
	}
	if strings.TrimSpace(model) == "" {
		model = c.model
	}

	request := embedRequest{Model: model, KeepAlive: "5m"}
	if len(trimmedInputs) == 1 {
		request.Input = trimmedInputs[0]
	} else {
		request.Input = trimmedInputs
	}
	body, err := marshalEmbedRequest(request)
	if err != nil {
		return nil, err
	}

	response, statusCode, err := c.doEmbedRequest(ctx, c.baseURL+"/api/embed", body)
	if err == nil {
		return normalizeEmbedResponse(response, len(trimmedInputs))
	}
	if statusCode != http.StatusNotFound {
		return nil, err
	}
	return c.embedWithLegacyEndpoint(ctx, model, trimmedInputs)
}

func normalizeEmbedInputs(input []string) []string {
	trimmedInputs := make([]string, 0, len(input))
	for _, current := range input {
		trimmed := strings.TrimSpace(current)
		if trimmed != "" {
			trimmedInputs = append(trimmedInputs, trimmed)
		}
	}
	return trimmedInputs
}

func (c *Client) embedWithLegacyEndpoint(ctx context.Context, model string, input []string) ([][]float32, error) {
	embeddings := make([][]float32, 0, len(input))
	for _, current := range input {
		legacyBody, legacyErr := marshalEmbedRequest(embedRequest{Model: model, Prompt: current, KeepAlive: "5m"})
		if legacyErr != nil {
			return nil, legacyErr
		}
		legacyResponse, _, requestErr := c.doEmbedRequest(ctx, c.baseURL+"/api/embeddings", legacyBody)
		if requestErr != nil {
			return nil, requestErr
		}
		vectors, normalizeErr := normalizeEmbedResponse(legacyResponse, 1)
		if normalizeErr != nil {
			return nil, normalizeErr
		}
		embeddings = append(embeddings, vectors[0])
	}

	return embeddings, nil
}

func marshalEmbedRequest(request embedRequest) ([]byte, error) {
	buffer := bytes.NewBuffer(nil)
	encoder := json.NewEncoder(buffer)
	if err := encoder.Encode(request); err != nil {
		return nil, fmt.Errorf("encode ollama embed request: %w", err)
	}
	return bytes.TrimSpace(buffer.Bytes()), nil
}

func (c *Client) doEmbedRequest(ctx context.Context, endpoint string, body []byte) (embedResponse, int, error) {
	req, err := c.newRequest(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return embedResponse{}, 0, fmt.Errorf("create ollama embed request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return embedResponse{}, 0, fmt.Errorf("request ollama embeddings: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		payload, readErr := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if readErr != nil {
			return embedResponse{}, resp.StatusCode, fmt.Errorf("ollama embeddings status %d", resp.StatusCode)
		}
		message := strings.TrimSpace(string(payload))
		if message == "" {
			message = http.StatusText(resp.StatusCode)
		}
		return embedResponse{}, resp.StatusCode, fmt.Errorf("ollama embeddings status %d: %s", resp.StatusCode, c.sanitizeMessage(message))
	}

	var decoded embedResponse
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return embedResponse{}, resp.StatusCode, fmt.Errorf("decode ollama embeddings response: %w", err)
	}
	if strings.TrimSpace(decoded.Error) != "" {
		return embedResponse{}, resp.StatusCode, fmt.Errorf("ollama embeddings error: %s", c.sanitizeMessage(strings.TrimSpace(decoded.Error)))
	}

	return decoded, resp.StatusCode, nil
}

func normalizeEmbedResponse(response embedResponse, expected int) ([][]float32, error) {
	if len(response.Embeddings) > 0 {
		return response.Embeddings, nil
	}
	if len(response.Embedding) > 0 {
		return [][]float32{response.Embedding}, nil
	}
	if expected == 0 {
		return nil, nil
	}
	return nil, fmt.Errorf("ollama embeddings response did not contain vectors")
}

func (c *Client) ListModels(ctx context.Context) ([]Model, error) {
	names := c.ProviderNames()
	if len(names) == 0 {
		return nil, nil
	}
	var all []Model
	for _, name := range names {
		entries, err := c.ListModelsForProvider(ctx, name)
		if err != nil {
			return nil, err
		}
		all = append(all, entries...)
	}
	return all, nil
}

func (c *Client) ListModelsForProvider(ctx context.Context, name string) ([]Model, error) {
	resolved, _, _, err := c.providerClient(name + "/")
	if err != nil {
		return nil, err
	}
	if resolved.mode == "openai" {
		entries, listErr := resolved.listOpenAIModels(ctx)
		return resolved.withConfiguredFallback(name, entries, listErr)
	}
	entries, listErr := resolved.listOllamaModels(ctx)
	return resolved.withConfiguredFallback(name, entries, listErr)
}

func (c *Client) withConfiguredFallback(name string, entries []Model, err error) ([]Model, error) {
	configured := c.ConfiguredModels(name)
	if err == nil && len(entries) > 0 {
		return entries, nil
	}
	if len(configured) > 0 {
		fallback := make([]Model, 0, len(configured))
		for _, model := range configured {
			if trimmed := strings.TrimSpace(model); trimmed != "" {
				fallback = append(fallback, Model{Name: trimmed})
			}
		}
		if len(fallback) > 0 {
			return fallback, nil
		}
	}
	return entries, err
}

func (c *Client) listOllamaModels(ctx context.Context) ([]Model, error) {
	req, err := c.newRequest(ctx, http.MethodGet, c.baseURL+"/api/tags", nil)
	if err != nil {
		return nil, fmt.Errorf("create ollama tags request: %w", err)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request ollama tags: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		payload, readErr := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if readErr != nil {
			return nil, fmt.Errorf("ollama tags status %d", resp.StatusCode)
		}
		message := strings.TrimSpace(string(payload))
		if message == "" {
			message = http.StatusText(resp.StatusCode)
		}
		return nil, fmt.Errorf("ollama tags status %d: %s", resp.StatusCode, c.sanitizeMessage(message))
	}

	var decoded tagsResponse
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return nil, fmt.Errorf("decode ollama tags response: %w", err)
	}

	models := make([]Model, 0, len(decoded.Models))
	for _, entry := range decoded.Models {
		name := strings.TrimSpace(entry.Name)
		if name == "" {
			continue
		}
		models = append(models, Model{Name: name, Size: formatModelSize(entry.Size)})
	}
	return models, nil
}

func formatModelSize(bytes int64) string {
	const gigabyte = 1024 * 1024 * 1024
	if bytes <= 0 {
		return ""
	}
	return fmt.Sprintf("%.1f GB", float64(bytes)/float64(gigabyte))
}
