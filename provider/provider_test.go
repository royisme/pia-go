package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/yologdev/yoagent/types"
)

func TestDefaultRegistry(t *testing.T) {
	registry := DefaultRegistry()
	if !registry.Has(APIOpenAICompletions) {
		t.Fatalf("expected OpenAI completions provider to be registered")
	}
	if !registry.Has(APIAzureOpenAIResponses) {
		t.Fatalf("expected Azure OpenAI provider to be registered")
	}
	if len(registry.Protocols()) == 0 {
		t.Fatalf("expected non-empty protocol list")
	}
}

func TestOpenAICompatBuildRequestUsesModelConfigOverrides(t *testing.T) {
	p := NewOpenAICompatProvider("https://api.openai.com").
		WithHeader("X-Provider", "provider")
	config := StreamConfig{
		Model:  "llama-3.3",
		APIKey: "test-key",
		ModelConfig: &ModelConfig{
			Provider: "groq",
			BaseURL:  "https://groq.example/v1",
			Headers:  map[string]string{"X-Model": "model"},
		},
	}

	req, err := p.buildRequest(context.Background(), config)
	if err != nil {
		t.Fatalf("build request failed: %v", err)
	}
	if got := req.URL.String(); got != "https://groq.example/v1/chat/completions" {
		t.Fatalf("unexpected URL: %s", got)
	}
	if got := req.Header.Get("Authorization"); got != "Bearer test-key" {
		t.Fatalf("unexpected auth header: %q", got)
	}
	if got := req.Header.Get("X-Provider"); got != "provider" {
		t.Fatalf("expected provider header, got %q", got)
	}
	if got := req.Header.Get("X-Model"); got != "model" {
		t.Fatalf("expected model header, got %q", got)
	}
	if got := p.providerName(config); got != "groq" {
		t.Fatalf("unexpected provider name: %q", got)
	}
}

func TestAzureOpenAIModelBuildsDeploymentBaseURL(t *testing.T) {
	config := AzureOpenAIModel("https://example.openai.azure.com", "gpt-4o-prod")
	if config.API != APIAzureOpenAIResponses {
		t.Fatalf("unexpected API: %s", config.API)
	}
	if got := config.BaseURL; got != "https://example.openai.azure.com/openai/deployments/gpt-4o-prod" {
		t.Fatalf("unexpected base URL: %s", got)
	}
	if config.Provider != "azure" {
		t.Fatalf("unexpected provider: %s", config.Provider)
	}
}

func TestAzureOpenAIProviderBuildRequestUsesAzureAuthAndPath(t *testing.T) {
	provider := NewAzureOpenAIProvider().WithAPIVersion("2025-01-01-preview")
	config := StreamConfig{
		Model:  "ignored-by-azure-path",
		APIKey: "azure-key",
		ModelConfig: &ModelConfig{
			Provider: "azure",
			BaseURL:  "https://example.openai.azure.com/openai/deployments/gpt-4o-prod",
			Headers:  map[string]string{"X-Test": "yes"},
		},
	}

	compat, err := provider.compatProvider(config)
	if err != nil {
		t.Fatalf("compat provider failed: %v", err)
	}
	req, err := compat.buildRequest(context.Background(), config)
	if err != nil {
		t.Fatalf("build request failed: %v", err)
	}
	if got := req.URL.String(); got != "https://example.openai.azure.com/openai/deployments/gpt-4o-prod/chat/completions?api-version=2025-01-01-preview" {
		t.Fatalf("unexpected URL: %s", got)
	}
	if got := req.Header.Get("api-key"); got != "azure-key" {
		t.Fatalf("unexpected azure auth header: %q", got)
	}
	if got := req.Header.Get("Authorization"); got != "" {
		t.Fatalf("did not expect bearer auth header, got %q", got)
	}
	if got := req.Header.Get("X-Test"); got != "yes" {
		t.Fatalf("expected merged model header, got %q", got)
	}
	if req.Method != http.MethodPost {
		t.Fatalf("unexpected method: %s", req.Method)
	}
}

func TestMockProviderText(t *testing.T) {
	provider := NewMockProvider(MockTextResponse("hello"))
	events := make(chan StreamEvent, 8)
	err := provider.Stream(context.Background(), StreamConfig{Model: "mock", Messages: []types.Message{types.UserTextMessage("hi")}}, events)
	close(events)
	if err != nil {
		t.Fatalf("stream failed: %v", err)
	}
	var gotDone bool
	for event := range events {
		if event.Type == StreamEventDone && event.Message != nil {
			gotDone = true
			if event.Message.Content[0].Text != "hello" {
				t.Fatalf("unexpected text: %q", event.Message.Content[0].Text)
			}
		}
	}
	if !gotDone {
		t.Fatalf("expected done event")
	}
}

func TestMockProviderToolCall(t *testing.T) {
	args, _ := json.Marshal(map[string]any{"path": "test.txt"})
	provider := NewMockProvider(MockToolCallResponse(MockToolCall{Name: "read_file", Arguments: args}))
	events := make(chan StreamEvent, 8)
	err := provider.Stream(context.Background(), StreamConfig{Model: "mock"}, events)
	close(events)
	if err != nil {
		t.Fatalf("stream failed: %v", err)
	}
	var found bool
	for event := range events {
		if event.Type == StreamEventDone && event.Message != nil {
			found = len(event.Message.Content) == 1 && event.Message.Content[0].Type == types.ContentTypeToolCall
		}
	}
	if !found {
		t.Fatalf("expected tool call in final message")
	}
}
