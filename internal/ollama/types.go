package ollama

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type requestOptions struct {
	Temperature float64 `json:"temperature"`
	TopP        float64 `json:"top_p"`
	TopK        int     `json:"top_k"`
}

type chatRequest struct {
	Model    string         `json:"model"`
	Messages []ChatMessage  `json:"messages"`
	Options  requestOptions `json:"options"`
	Think    bool           `json:"think"`
	Stream   bool           `json:"stream"`
}

type chatChunk struct {
	Message struct {
		Role     string `json:"role"`
		Content  string `json:"content"`
		Thinking string `json:"thinking"`
	} `json:"message"`
	Done            bool   `json:"done"`
	Error           string `json:"error"`
	PromptEvalCount int    `json:"prompt_eval_count"`
	EvalCount       int    `json:"eval_count"`
}

type StreamStats struct {
	PromptEvalCount int
	EvalCount       int
}

type embedRequest struct {
	Model     string `json:"model"`
	Input     any    `json:"input,omitempty"`
	Prompt    string `json:"prompt,omitempty"`
	KeepAlive string `json:"keep_alive,omitempty"`
}

type embedResponse struct {
	Embeddings [][]float32 `json:"embeddings"`
	Embedding  []float32   `json:"embedding"`
	Error      string      `json:"error"`
}

type modelOnlyRequest struct {
	Model string `json:"model"`
}

type Model struct {
	Name string
	Size string
}

type tagsResponse struct {
	Models []tagsModel `json:"models"`
}

type tagsModel struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}
