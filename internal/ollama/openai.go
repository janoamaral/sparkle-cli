package ollama

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func (c *Client) streamOpenAI(ctx context.Context, model string, messages []ChatMessage, thinking bool, onChunk func(string) error) (StreamStats, error) {
	reasoningEffort := "none"
	if thinking {
		reasoningEffort = "high"
	}
	body, err := json.Marshal(openAIChatRequest{
		Model:           model,
		Messages:        messages,
		Stream:          true,
		ReasoningEffort: reasoningEffort,
	})
	if err != nil {
		return StreamStats{}, fmt.Errorf("encode openai request: %w", err)
	}
	req, err := c.newRequest(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return StreamStats{}, fmt.Errorf("create openai request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return StreamStats{}, fmt.Errorf("request openai: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return StreamStats{}, c.openAIResponseError(resp, "openai chat")
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	reasoningOpen := false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			return StreamStats{}, nil
		}
		var chunk openAIChatChunk
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			return StreamStats{}, fmt.Errorf("decode openai stream: %w", err)
		}
		if strings.TrimSpace(chunk.Error) != "" {
			return StreamStats{}, errors.New(c.sanitizeMessage(chunk.Error))
		}
		for _, choice := range chunk.Choices {
			if choice.Delta.ReasoningContent != "" {
				if !reasoningOpen {
					if err := onChunk("<|channel|>thought\n"); err != nil {
						return StreamStats{}, err
					}
					reasoningOpen = true
				}
				if err := onChunk(choice.Delta.ReasoningContent); err != nil {
					return StreamStats{}, err
				}
			}
			if choice.Delta.Content != "" {
				if reasoningOpen {
					if err := onChunk("<channel|>"); err != nil {
						return StreamStats{}, err
					}
					reasoningOpen = false
				}
				if err := onChunk(choice.Delta.Content); err != nil {
					return StreamStats{}, err
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return StreamStats{}, fmt.Errorf("read openai stream: %w", err)
	}
	if reasoningOpen {
		if err := onChunk("<channel|>"); err != nil {
			return StreamStats{}, err
		}
	}
	return StreamStats{}, nil
}

func (c *Client) embedOpenAI(ctx context.Context, model string, input []string) ([][]float32, error) {
	trimmed := normalizeEmbedInputs(input)
	if len(trimmed) == 0 {
		return nil, nil
	}
	var value any = trimmed
	if len(trimmed) == 1 {
		value = trimmed[0]
	}
	body, err := json.Marshal(struct {
		Model string `json:"model"`
		Input any    `json:"input"`
	}{Model: model, Input: value})
	if err != nil {
		return nil, fmt.Errorf("encode openai embeddings request: %w", err)
	}
	req, err := c.newRequest(ctx, http.MethodPost, c.baseURL+"/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create openai embeddings request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request openai embeddings: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, c.openAIResponseError(resp, "openai embeddings")
	}
	var decoded openAIEmbedResponse
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return nil, fmt.Errorf("decode openai embeddings response: %w", err)
	}
	vectors := make([][]float32, 0, len(decoded.Data))
	for _, entry := range decoded.Data {
		vectors = append(vectors, entry.Embedding)
	}
	if len(vectors) != len(trimmed) {
		return nil, fmt.Errorf("openai embeddings response returned %d vectors, want %d", len(vectors), len(trimmed))
	}
	return vectors, nil
}

func (c *Client) listOpenAIModels(ctx context.Context) ([]Model, error) {
	req, err := c.newRequest(ctx, http.MethodGet, c.baseURL+"/models", nil)
	if err != nil {
		return nil, fmt.Errorf("create openai models request: %w", err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request openai models: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, c.openAIResponseError(resp, "openai models")
	}
	var decoded openAIModelsResponse
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return nil, fmt.Errorf("decode openai models response: %w", err)
	}
	models := make([]Model, 0, len(decoded.Data))
	for _, entry := range decoded.Data {
		if name := strings.TrimSpace(entry.ID); name != "" {
			models = append(models, Model{Name: name})
		}
	}
	return models, nil
}

func (c *Client) openAIResponseError(resp *http.Response, prefix string) error {
	payload, readErr := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if readErr != nil {
		return fmt.Errorf("%s status %d", prefix, resp.StatusCode)
	}
	message := strings.TrimSpace(string(payload))
	if message == "" {
		message = http.StatusText(resp.StatusCode)
	}
	return fmt.Errorf("%s status %d: %s", prefix, resp.StatusCode, c.sanitizeMessage(message))
}
