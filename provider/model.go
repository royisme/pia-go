package provider

import (
	"net/url"
	"strings"
)

const defaultOpenAICompatBaseURL = "https://api.openai.com/v1"

type ApiProtocol string

const (
	APIAnthropicMessages    ApiProtocol = "anthropic_messages"
	APIOpenAICompletions    ApiProtocol = "openai_completions"
	APIOpenAIResponses      ApiProtocol = "openai_responses"
	APIAzureOpenAIResponses ApiProtocol = "azure_openai_responses"
	APIGoogleGenerativeAI   ApiProtocol = "google_generative_ai"
	APIGoogleVertex         ApiProtocol = "google_vertex"
	APIBedrockConverse      ApiProtocol = "bedrock_converse_stream"
)

type CostConfig struct {
	InputPerMillion      float64 `json:"inputPerMillion,omitempty"`
	OutputPerMillion     float64 `json:"outputPerMillion,omitempty"`
	CacheReadPerMillion  float64 `json:"cacheReadPerMillion,omitempty"`
	CacheWritePerMillion float64 `json:"cacheWritePerMillion,omitempty"`
}

type OpenAICompat struct {
	SupportsStore                    bool   `json:"supportsStore,omitempty"`
	SupportsDeveloperRole            bool   `json:"supportsDeveloperRole,omitempty"`
	SupportsReasoningEffort          bool   `json:"supportsReasoningEffort,omitempty"`
	SupportsUsageInStreaming         bool   `json:"supportsUsageInStreaming,omitempty"`
	MaxTokensField                   string `json:"maxTokensField,omitempty"`
	RequiresToolResultName           bool   `json:"requiresToolResultName,omitempty"`
	RequiresAssistantAfterToolResult bool   `json:"requiresAssistantAfterToolResult,omitempty"`
	ThinkingFormat                   string `json:"thinkingFormat,omitempty"`
}

func DefaultOpenAICompat() OpenAICompat {
	return OpenAICompat{SupportsUsageInStreaming: true, MaxTokensField: "max_tokens", ThinkingFormat: "openai"}
}

func OpenAICompatOpenAI() OpenAICompat {
	compat := DefaultOpenAICompat()
	compat.SupportsStore = true
	compat.SupportsDeveloperRole = true
	compat.SupportsReasoningEffort = true
	compat.MaxTokensField = "max_completion_tokens"
	return compat
}

type ModelConfig struct {
	ID            string            `json:"id"`
	Name          string            `json:"name,omitempty"`
	API           ApiProtocol       `json:"api,omitempty"`
	Provider      string            `json:"provider,omitempty"`
	BaseURL       string            `json:"baseUrl,omitempty"`
	Reasoning     bool              `json:"reasoning,omitempty"`
	ContextWindow int               `json:"contextWindow,omitempty"`
	MaxTokens     int               `json:"maxTokens,omitempty"`
	Cost          CostConfig        `json:"cost,omitempty"`
	Headers       map[string]string `json:"headers,omitempty"`
	Compat        *OpenAICompat     `json:"compat,omitempty"`
	CompatFlags   map[string]bool   `json:"compatFlags,omitempty"`
}

func OpenAIModel(id string) ModelConfig {
	return ModelConfig{ID: id, Name: id, API: APIOpenAICompletions, Provider: "openai", BaseURL: defaultOpenAICompatBaseURL, Reasoning: false, ContextWindow: 128000, MaxTokens: 4096, Compat: ptrCompat(OpenAICompatOpenAI())}
}

func OpenAICompatModel(providerName, id, baseURL string) ModelConfig {
	providerName = strings.TrimSpace(providerName)
	if providerName == "" {
		providerName = "openai-compat"
	}
	compat := DefaultOpenAICompat()
	return ModelConfig{ID: id, Name: id, API: APIOpenAICompletions, Provider: providerName, BaseURL: strings.TrimRight(baseURL, "/"), Reasoning: false, ContextWindow: 128000, MaxTokens: 4096, Compat: ptrCompat(compat)}
}

func LiteLLMProxyModel(baseURL, id string) ModelConfig {
	return OpenAICompatModel("litellm", id, baseURL)
}

func LocalOpenAICompatModel(baseURL, id string) ModelConfig {
	return OpenAICompatModel("local", id, baseURL)
}

func AzureOpenAIModel(baseURL, deployment string) ModelConfig {
	trimmed := strings.TrimRight(baseURL, "/")
	if !strings.Contains(trimmed, "/openai/deployments/") {
		trimmed += "/openai/deployments/" + url.PathEscape(strings.Trim(deployment, "/"))
	}
	compat := DefaultOpenAICompat()
	compat.ThinkingFormat = "azure"
	return ModelConfig{
		ID:        deployment,
		Name:      deployment,
		API:       APIAzureOpenAIResponses,
		Provider:  "azure",
		BaseURL:   trimmed,
		Reasoning: true,
		Compat:    ptrCompat(compat),
	}
}

func AnthropicModel(id string) ModelConfig {
	return ModelConfig{ID: id, Name: id, API: APIAnthropicMessages, Provider: "anthropic", BaseURL: "https://api.anthropic.com", Reasoning: true}
}

func GoogleModel(id string) ModelConfig {
	return ModelConfig{ID: id, Name: id, API: APIGoogleGenerativeAI, Provider: "google", BaseURL: "https://generativelanguage.googleapis.com", Reasoning: true}
}

func ptrCompat(v OpenAICompat) *OpenAICompat { return &v }
