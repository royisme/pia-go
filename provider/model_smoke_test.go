package provider

import (
	"context"
	"testing"
)

func TestOpenAIModelUsesApprovedDefaults(t *testing.T) {
	model := OpenAIModel("gpt-4o-mini")
	if model.API != APIOpenAICompletions {
		t.Fatalf("unexpected API: %s", model.API)
	}
	if model.Provider != "openai" {
		t.Fatalf("unexpected provider: %s", model.Provider)
	}
	if model.BaseURL != defaultOpenAICompatBaseURL {
		t.Fatalf("unexpected base URL: %s", model.BaseURL)
	}
	if model.Reasoning {
		t.Fatalf("expected conservative reasoning default")
	}
	if model.ContextWindow != 128000 {
		t.Fatalf("unexpected context window: %d", model.ContextWindow)
	}
	if model.MaxTokens != 4096 {
		t.Fatalf("unexpected max tokens: %d", model.MaxTokens)
	}
	if model.Compat == nil || model.Compat.MaxTokensField != "max_completion_tokens" {
		t.Fatalf("unexpected compat config: %+v", model.Compat)
	}
}

func TestAnthropicModelUsesApprovedDefaults(t *testing.T) {
	model := AnthropicModel("claude-3-5-haiku-latest")
	if model.API != APIAnthropicMessages {
		t.Fatalf("unexpected API: %s", model.API)
	}
	if model.Provider != "anthropic" {
		t.Fatalf("unexpected provider: %s", model.Provider)
	}
	if model.BaseURL != "https://api.anthropic.com" {
		t.Fatalf("unexpected base URL: %s", model.BaseURL)
	}
	if !model.Reasoning {
		t.Fatalf("expected reasoning to be enabled")
	}
}

func TestProviderRegistryStreamDefaultsAnthropicModelFromModelConfig(t *testing.T) {
	registry := NewProviderRegistry()
	capture := &captureProvider{}
	registry.Register(APIAnthropicMessages, capture)

	model := AnthropicModel("claude-3-5-haiku-latest")
	err := registry.Stream(context.Background(), model, StreamConfig{APIKey: "anthropic-key"}, make(chan StreamEvent))
	if err != nil {
		t.Fatalf("stream failed: %v", err)
	}
	if capture.config.Model != "claude-3-5-haiku-latest" {
		t.Fatalf("expected model to default from model config, got %q", capture.config.Model)
	}
	if capture.config.ModelConfig == nil {
		t.Fatalf("expected model config to be injected")
	}
	if capture.config.ModelConfig.Provider != "anthropic" {
		t.Fatalf("unexpected injected provider: %s", capture.config.ModelConfig.Provider)
	}
	if capture.config.ModelConfig.BaseURL != "https://api.anthropic.com" {
		t.Fatalf("unexpected injected base URL: %s", capture.config.ModelConfig.BaseURL)
	}
}
