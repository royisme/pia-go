package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yologdev/yoagent/types"
)

func TestDefaultRegistry(t *testing.T) {
	registry := DefaultRegistry()
	if !registry.Has(APIOpenAICompletions) {
		t.Fatalf("expected OpenAI completions provider to be registered")
	}
	if !registry.Has(APIAnthropicMessages) {
		t.Fatalf("expected Anthropic provider to be registered")
	}
	if !registry.Has(APIAzureOpenAIResponses) {
		t.Fatalf("expected Azure OpenAI provider to be registered")
	}
	if len(registry.Protocols()) == 0 {
		t.Fatalf("expected non-empty protocol list")
	}
	provider, ok := registry.Get(APIOpenAICompletions)
	if !ok {
		t.Fatalf("expected OpenAI completions provider")
	}
	compat, ok := provider.(*OpenAICompatProvider)
	if !ok {
		t.Fatalf("expected OpenAI compat provider, got %T", provider)
	}
	if compat.BaseURL != defaultOpenAICompatBaseURL {
		t.Fatalf("unexpected default base URL: %s", compat.BaseURL)
	}
	if compat.Provider != "openai" {
		t.Fatalf("unexpected default provider name: %s", compat.Provider)
	}
}

func TestOpenAICompatProviderDefaultsToOpenAIBaseURL(t *testing.T) {
	p := NewOpenAICompatProvider("")
	req, err := p.buildRequest(context.Background(), StreamConfig{Model: "gpt-4o-mini", APIKey: "test-key"})
	if err != nil {
		t.Fatalf("build request failed: %v", err)
	}
	if got := req.URL.String(); got != "https://api.openai.com/v1/chat/completions" {
		t.Fatalf("unexpected URL: %s", got)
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

func TestLiteLLMProxyModelUsesOpenAICompatDefaults(t *testing.T) {
	config := LiteLLMProxyModel("http://litellm.local:4000/v1", "gpt-4o-mini")
	if config.API != APIOpenAICompletions {
		t.Fatalf("unexpected API: %s", config.API)
	}
	if config.Provider != "litellm" {
		t.Fatalf("unexpected provider: %s", config.Provider)
	}
	if config.BaseURL != "http://litellm.local:4000/v1" {
		t.Fatalf("unexpected base URL: %s", config.BaseURL)
	}
	if config.ContextWindow != 128000 {
		t.Fatalf("unexpected context window: %d", config.ContextWindow)
	}
	if config.MaxTokens != 4096 {
		t.Fatalf("unexpected max tokens: %d", config.MaxTokens)
	}
	if config.Compat == nil || config.Compat.ThinkingFormat != "openai" {
		t.Fatalf("unexpected compat config: %+v", config.Compat)
	}
}

func TestOpenAICompatBuildRequestUsesCompatReasoningEffort(t *testing.T) {
	p := NewOpenAICompatProvider("https://api.openai.com")
	config := StreamConfig{
		Model:         "gpt-4o-mini",
		APIKey:        "test-key",
		SystemPrompt:  "Be precise.",
		ThinkingLevel: types.ThinkingMedium,
		ModelConfig:   &ModelConfig{Provider: "openai", BaseURL: defaultOpenAICompatBaseURL, MaxTokens: 4096, Compat: ptrCompat(OpenAICompatOpenAI())},
	}

	req, err := p.buildRequest(context.Background(), config)
	if err != nil {
		t.Fatalf("build request failed: %v", err)
	}

	var payload OpenAIRequest
	if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
		t.Fatalf("decode request failed: %v", err)
	}
	if payload.ReasoningEffort != "medium" {
		t.Fatalf("unexpected reasoning effort: %q", payload.ReasoningEffort)
	}
	if payload.MaxCompletionTokens == nil || *payload.MaxCompletionTokens != 4096 {
		t.Fatalf("unexpected max_completion_tokens: %#v", payload.MaxCompletionTokens)
	}
	if payload.MaxTokens != nil {
		t.Fatalf("did not expect max_tokens when compat requests max_completion_tokens")
	}
	if payload.StreamOptions == nil || !payload.StreamOptions.IncludeUsage {
		t.Fatalf("expected stream usage options, got %+v", payload.StreamOptions)
	}
	if len(payload.Messages) != 1 || payload.Messages[0].Role != "developer" || payload.Messages[0].Content != "Be precise." {
		t.Fatalf("unexpected system/developer message payload: %+v", payload.Messages)
	}
}

func TestOpenAICompatBuildRequestSkipsUnsupportedReasoningEffort(t *testing.T) {
	p := NewOpenAICompatProvider("https://example.com")
	config := StreamConfig{
		Model:         "proxy-model",
		APIKey:        "test-key",
		SystemPrompt:  "Fallback to system.",
		ThinkingLevel: types.ThinkingHigh,
		ModelConfig:   &ModelConfig{Provider: "litellm", BaseURL: "https://example.com/v1", MaxTokens: 2048, Compat: ptrCompat(DefaultOpenAICompat())},
	}

	req, err := p.buildRequest(context.Background(), config)
	if err != nil {
		t.Fatalf("build request failed: %v", err)
	}

	var payload OpenAIRequest
	if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
		t.Fatalf("decode request failed: %v", err)
	}
	if payload.ReasoningEffort != "" {
		t.Fatalf("did not expect reasoning_effort, got %q", payload.ReasoningEffort)
	}
	if payload.MaxTokens == nil || *payload.MaxTokens != 2048 {
		t.Fatalf("unexpected max_tokens: %#v", payload.MaxTokens)
	}
	if len(payload.Messages) != 1 || payload.Messages[0].Role != "system" {
		t.Fatalf("expected system role fallback, got %+v", payload.Messages)
	}
}

type captureProvider struct {
	config StreamConfig
	err    error
}

func (p *captureProvider) Stream(_ context.Context, config StreamConfig, _ chan<- StreamEvent) error {
	p.config = config
	return p.err
}

func TestProviderRegistryStreamDefaultsModelFromModelConfig(t *testing.T) {
	registry := NewProviderRegistry()
	capture := &captureProvider{}
	registry.Register(APIOpenAICompletions, capture)

	model := LiteLLMProxyModel("http://litellm.local:4000/v1", "gpt-4o-mini")
	err := registry.Stream(context.Background(), model, StreamConfig{APIKey: "proxy-key"}, make(chan StreamEvent))
	if err != nil {
		t.Fatalf("stream failed: %v", err)
	}
	if capture.config.Model != "gpt-4o-mini" {
		t.Fatalf("expected model to default from model config, got %q", capture.config.Model)
	}
	if capture.config.ModelConfig == nil {
		t.Fatalf("expected model config to be injected")
	}
	if capture.config.ModelConfig.Provider != "litellm" {
		t.Fatalf("unexpected injected provider: %s", capture.config.ModelConfig.Provider)
	}
}

func TestProviderRegistryStreamPropagatesProviderErrors(t *testing.T) {
	registry := NewProviderRegistry()
	wantErr := errors.New("boom")
	registry.Register(APIOpenAICompletions, &captureProvider{err: wantErr})

	err := registry.Stream(context.Background(), OpenAIModel("gpt-4o-mini"), StreamConfig{}, make(chan StreamEvent))
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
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

func TestOpenAICompatProviderStreamParsesSSEText(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"choices":[{"index":0,"delta":{"content":"VALID"}}]}`)
		fmt.Fprintln(w, `data: {"choices":[{"index":0,"delta":{"content":"ATION_OK"}}]}`)
		fmt.Fprintln(w, `data: {"choices":[{"index":0,"finish_reason":"stop"}],"usage":{"input":3,"output":2}}`)
		fmt.Fprintln(w, `data: [DONE]`)
	}))
	defer server.Close()

	p := NewOpenAICompatProvider(server.URL)
	events := make(chan StreamEvent, 16)
	err := p.Stream(context.Background(), StreamConfig{Model: "gpt-test", APIKey: "test", Messages: []types.Message{types.UserTextMessage("hi")}}, events)
	close(events)
	if err != nil {
		t.Fatalf("stream failed: %v", err)
	}

	var final *types.Message
	for event := range events {
		if event.Type == StreamEventDone {
			final = event.Message
		}
	}
	if final == nil {
		t.Fatalf("expected final message")
	}
	if got := final.Content[0].Text; got != "VALIDATION_OK" {
		t.Fatalf("unexpected final text: %q", got)
	}
	if final.StopReason != types.StopReasonStop {
		t.Fatalf("unexpected stop reason: %s", final.StopReason)
	}
	if final.Usage.Input != 3 || final.Usage.Output != 2 {
		t.Fatalf("unexpected usage: %+v", final.Usage)
	}
}

func TestOpenAICompatProviderStreamParsesReasoningContent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"choices":[{"index":0,"delta":{"reasoning_content":"step ","content":"answer "}}]}`)
		fmt.Fprintln(w, `data: {"choices":[{"index":0,"delta":{"reasoning_content":"two","content":"done"},"finish_reason":"stop"}]}`)
		fmt.Fprintln(w, `data: [DONE]`)
	}))
	defer server.Close()

	p := NewOpenAICompatProvider(server.URL)
	events := make(chan StreamEvent, 16)
	err := p.Stream(context.Background(), StreamConfig{Model: "gpt-test", APIKey: "test", Messages: []types.Message{types.UserTextMessage("hi")}}, events)
	close(events)
	if err != nil {
		t.Fatalf("stream failed: %v", err)
	}

	var sawThinking bool
	var final *types.Message
	for event := range events {
		if event.Type == StreamEventThinkingDelta && event.Delta == "step " {
			sawThinking = true
		}
		if event.Type == StreamEventDone {
			final = event.Message
		}
	}
	if !sawThinking {
		t.Fatalf("expected reasoning delta event")
	}
	if final == nil || len(final.Content) < 2 {
		t.Fatalf("expected final text + thinking content, got %#v", final)
	}
	if final.Content[0].Type != types.ContentTypeThinking || final.Content[0].Thinking != "step two" {
		t.Fatalf("unexpected final thinking: %#v", final.Content)
	}
	if final.Content[1].Type != types.ContentTypeText || final.Content[1].Text != "answer done" {
		t.Fatalf("unexpected final text: %#v", final.Content)
	}
}

func TestOpenAICompatProviderStreamParsesXAIReasoning(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"choices":[{"index":0,"delta":{"reasoning":"chain ","content":"ok"},"finish_reason":"stop"}]}`)
		fmt.Fprintln(w, `data: [DONE]`)
	}))
	defer server.Close()

	compat := DefaultOpenAICompat()
	compat.ThinkingFormat = "xai"
	p := NewOpenAICompatProvider(server.URL)
	events := make(chan StreamEvent, 16)
	err := p.Stream(context.Background(), StreamConfig{Model: "grok-test", APIKey: "test", ModelConfig: &ModelConfig{Provider: "xai", BaseURL: server.URL, Compat: ptrCompat(compat)}, Messages: []types.Message{types.UserTextMessage("hi")}}, events)
	close(events)
	if err != nil {
		t.Fatalf("stream failed: %v", err)
	}

	var final *types.Message
	for event := range events {
		if event.Type == StreamEventDone {
			final = event.Message
		}
	}
	if final == nil || len(final.Content) < 2 {
		t.Fatalf("expected final text + thinking content, got %#v", final)
	}
	if final.Content[0].Type != types.ContentTypeThinking || final.Content[0].Thinking != "chain " {
		t.Fatalf("unexpected xai reasoning content: %#v", final.Content)
	}
}

func TestOpenAICompatBuildRequestTranslatesToolLoopMessages(t *testing.T) {
	p := NewOpenAICompatProvider("https://example.com")
	requestArgs := json.RawMessage(`{"path":"go.mod"}`)
	req, err := p.buildRequest(context.Background(), StreamConfig{
		Model:  "gpt-test",
		APIKey: "test",
		Messages: []types.Message{
			types.UserTextMessage("read the file"),
			types.NewAssistantMessage([]types.Content{types.ToolCallContent("call_1", "read_file", requestArgs)}, types.StopReasonToolUse),
			types.NewToolResultMessage("call_1", "read_file", []types.Content{types.TextContent("hello from tool")}, false),
		},
	})
	if err != nil {
		t.Fatalf("build request failed: %v", err)
	}

	var payload OpenAIRequest
	if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
		t.Fatalf("decode request failed: %v", err)
	}
	if len(payload.Messages) != 3 {
		t.Fatalf("unexpected message count: %d", len(payload.Messages))
	}
	assistant := payload.Messages[1]
	if assistant.Role != "assistant" || len(assistant.ToolCalls) != 1 {
		t.Fatalf("unexpected assistant tool calls payload: %+v", assistant)
	}
	if got := assistant.ToolCalls[0].Function.Arguments; got != `{"path":"go.mod"}` {
		t.Fatalf("unexpected assistant tool args: %#v", got)
	}
	tool := payload.Messages[2]
	if tool.Role != "tool" {
		t.Fatalf("unexpected tool role: %s", tool.Role)
	}
	if tool.ToolCallID != "call_1" {
		t.Fatalf("unexpected tool_call_id: %s", tool.ToolCallID)
	}
	if tool.Content != "hello from tool" {
		t.Fatalf("unexpected tool content: %#v", tool.Content)
	}
}
