package config

type SlashCommand struct {
	Template string   `mapstructure:"template"`
	Prompt   string   `mapstructure:"prompt"`
	System   string   `mapstructure:"system"`
	Params   []string `mapstructure:"params"`
	Optional []string `mapstructure:"optional_params"`
	Model    string   `mapstructure:"model"`
	Kind     string   `mapstructure:"kind"`
	Desc     string   `mapstructure:"desc"`
}

type Theme struct {
	BGBase     string `yaml:"bg_base"`
	BGRaised   string `yaml:"bg_raised"`
	Border     string `yaml:"border"`
	Text       string `yaml:"text"`
	TextMuted  string `yaml:"text_muted"`
	TextSubtle string `yaml:"text_subtle"`
	Status     string `yaml:"status"`
	Accent     string `yaml:"accent"`
	AccentSoft string `yaml:"accent_soft"`
	Success    string `yaml:"success"`
	Error      string `yaml:"error"`
}

type ProviderConfig struct {
	Base   string   `mapstructure:"base"`
	Mode   string   `mapstructure:"mode"`
	APIKey string   `mapstructure:"api_key"`
	Label  string   `mapstructure:"label"`
	Models []string `mapstructure:"models"`
}

type Config struct {
	OllamaURL            string                    `mapstructure:"ollama_url"`
	APIKey               string                    `mapstructure:"api_key"`
	Providers            map[string]ProviderConfig `mapstructure:"providers"`
	SearchURL            string                    `mapstructure:"search_url"`
	SearchEmbeddingModel string                    `mapstructure:"search_embedding_model"`
	SearchQueryModel     string                    `mapstructure:"search_query_model"`
	Model                string                    `mapstructure:"model"`
	SystemPrompt         string                    `mapstructure:"system_prompt"`
	Timeout              int                       `mapstructure:"timeout"`
	SearchTimeout        int                       `mapstructure:"search_timeout"`
	LLMResolveTimeout    int                       `mapstructure:"llm_resolve_timeout"`
	LLMTimeout           int                       `mapstructure:"llm_timeout"`
	QdrantEnabled        bool                      `mapstructure:"qdrant_enabled"`
	QdrantHost           string                    `mapstructure:"qdrant_host"`
	QdrantPort           int                       `mapstructure:"qdrant_port"`
	QdrantAPIKey         string                    `mapstructure:"qdrant_api_key"`
	QdrantUseTLS         bool                      `mapstructure:"qdrant_use_tls"`
	QdrantCollection     string                    `mapstructure:"qdrant_collection"`
	QdrantScoreThreshold float64                   `mapstructure:"qdrant_score_threshold"`
	QdrantTTLHours       int                       `mapstructure:"qdrant_ttl_hours"`
	QdrantPoolSize       int                       `mapstructure:"qdrant_pool_size"`
	Theme                string                    `mapstructure:"theme"`
	Themes               map[string]Theme          `mapstructure:"-"`
	Logs                 bool                      `mapstructure:"logs"`
	Profiler             bool                      `mapstructure:"profiler"`
	Editor               string                    `mapstructure:"editor"`
	SlashCommandsFile    string                    `mapstructure:"slash_commands_file"`
	SlashCommandsDir     string                    `mapstructure:"slash_commands_dir"`
	Commands             map[string]SlashCommand   `mapstructure:"commands"`
}
