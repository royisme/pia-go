package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	anthropic "github.com/anthropics/anthropic-sdk-go"
	"github.com/yologdev/yoagent/types"
)

func TestAnthropicProviderBuildParamsTranslatesMessagesAndTools(t *testing.T) {
	provider := NewAnthropicProvider("https://api.anthropic.com")
	args := json.RawMessage(`{"path":"test.txt"}`)

	params, err := provider.buildParams(StreamConfig{
		Model:        "claude-3-5-haiku-latest",
		SystemPrompt: "You are helpful.",
		Messages: []types.Message{
			types.UserTextMessage("read the file"),
			types.NewAssistantMessage([]types.Content{
				types.TextContent("I will call a tool."),
				types.ToolCallContent("toolu_1", "read_file", args),
			}, types.StopReasonToolUse),
			types.NewToolResultMessage("toolu_1", "read_file", []types.Content{types.TextContent("hello from tool")}, false),
		},
		Tools: []types.ToolDefinition{{
			Name:        "read_file",
			Description: "Read a file",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}`),
		}},
	})
	if err != nil {
		t.Fatalf("build params failed: %v", err)
	}
	if params.Model != anthropic.Model("claude-3-5-haiku-latest") {
		t.Fatalf("unexpected model: %s", params.Model)
	}
	if params.MaxTokens != defaultAnthropicMaxTokens {
		t.Fatalf("unexpected max tokens: %d", params.MaxTokens)
	}
	if len(params.System) != 1 || params.System[0].Text != "You are helpful." {
		t.Fatalf("unexpected system prompt: %#v", params.System)
	}
	if len(params.Messages) != 3 {
		t.Fatalf("expected 3 messages, got %d", len(params.Messages))
	}
	if params.Messages[0].Role != anthropic.MessageParamRoleUser {
		t.Fatalf("expected first message to be user")
	}
	if got := params.Messages[0].Content[0].OfText.Text; got != "read the file" {
		t.Fatalf("unexpected first text block: %q", got)
	}
	if params.Messages[1].Role != anthropic.MessageParamRoleAssistant {
		t.Fatalf("expected second message to be assistant")
	}
	if len(params.Messages[1].Content) != 2 {
		t.Fatalf("expected assistant text + tool blocks, got %d", len(params.Messages[1].Content))
	}
	if got := params.Messages[1].Content[1].OfToolUse.Name; got != "read_file" {
		t.Fatalf("unexpected tool name: %q", got)
	}
	if got := params.Messages[2].Content[0].OfToolResult.ToolUseID; got != "toolu_1" {
		t.Fatalf("unexpected tool result ID: %q", got)
	}
	if got := params.Messages[2].Content[0].OfToolResult.Content[0].OfText.Text; got != "hello from tool" {
		t.Fatalf("unexpected tool result content: %q", got)
	}
	if len(params.Tools) != 1 || params.Tools[0].OfTool == nil {
		t.Fatalf("expected one tool definition")
	}
	if got := params.Tools[0].OfTool.InputSchema.Required; len(got) != 1 || got[0] != "path" {
		t.Fatalf("unexpected required schema fields: %#v", got)
	}
}

func TestAnthropicProviderBuildParamsSupportsImagesThinkingAndErrorToolResults(t *testing.T) {
	provider := NewAnthropicProvider("https://api.anthropic.com")
	params, err := provider.buildParams(StreamConfig{
		Model: "claude-3-5-haiku-latest",
		Messages: []types.Message{
			types.NewUserMessage([]types.Content{
				types.TextContent("inspect this"),
				types.ImageContent("ZmFrZS1pbWFnZQ==", "image/png"),
			}),
			types.NewAssistantMessage([]types.Content{{
				Type:      types.ContentTypeThinking,
				Thinking:  "reasoning",
				Signature: "sig_123",
			}}, types.StopReasonStop),
			types.NewToolResultMessage("toolu_2", "view_image", []types.Content{
				types.TextContent("looks good"),
				types.ImageContent("dG9vbC1pbWFnZQ==", "image/webp"),
			}, true),
		},
	})
	if err != nil {
		t.Fatalf("build params failed: %v", err)
	}
	if len(params.Messages) != 3 {
		t.Fatalf("expected 3 messages, got %d", len(params.Messages))
	}
	if len(params.Messages[0].Content) != 2 || params.Messages[0].Content[1].OfImage == nil {
		t.Fatalf("expected user text + image blocks, got %#v", params.Messages[0].Content)
	}
	if got := string(params.Messages[1].Content[0].OfThinking.Signature); got != "sig_123" {
		t.Fatalf("unexpected thinking signature: %q", got)
	}
	toolResult := params.Messages[2].Content[0].OfToolResult
	if toolResult == nil || !toolResult.IsError.Value {
		t.Fatalf("expected error tool result block, got %#v", params.Messages[2].Content[0])
	}
	if len(toolResult.Content) != 2 || toolResult.Content[1].OfImage == nil {
		t.Fatalf("expected tool result text + image blocks, got %#v", toolResult.Content)
	}
}

func TestAnthropicProviderBuildParamsRejectsNonObjectToolArguments(t *testing.T) {
	provider := NewAnthropicProvider("https://api.anthropic.com")
	_, err := provider.buildParams(StreamConfig{
		Model: "claude-3-5-haiku-latest",
		Messages: []types.Message{
			types.NewAssistantMessage([]types.Content{
				types.ToolCallContent("toolu_1", "read_file", json.RawMessage(`[]`)),
			}, types.StopReasonToolUse),
		},
	})
	if err == nil || !strings.Contains(err.Error(), "expected JSON object") {
		t.Fatalf("expected JSON object error, got %v", err)
	}
}

func TestAnthropicProviderBuildParamsRejectsUnsupportedRoleContent(t *testing.T) {
	provider := NewAnthropicProvider("https://api.anthropic.com")
	tests := []struct {
		name     string
		messages []types.Message
		wantErr  string
	}{
		{
			name: "user thinking",
			messages: []types.Message{
				types.NewUserMessage([]types.Content{types.ThinkingContent("hidden")}),
			},
			wantErr: "unsupported anthropic user content type: thinking",
		},
		{
			name: "assistant image",
			messages: []types.Message{
				types.NewAssistantMessage([]types.Content{types.ImageContent("ZmFrZQ==", "image/png")}, types.StopReasonStop),
			},
			wantErr: "unsupported anthropic assistant content type: image",
		},
		{
			name: "tool result tool call",
			messages: []types.Message{
				types.NewToolResultMessage("toolu_1", "read_file", []types.Content{types.ToolCallContent("toolu_2", "nested", json.RawMessage(`{}`))}, false),
			},
			wantErr: "unsupported anthropic toolResult content type: toolCall",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := provider.buildParams(StreamConfig{
				Model:    "claude-3-5-haiku-latest",
				Messages: tt.messages,
			})
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("expected %q, got %v", tt.wantErr, err)
			}
		})
	}
}

func TestAnthropicProviderBuildParamsRejectsToolResultWithoutToolCallID(t *testing.T) {
	provider := NewAnthropicProvider("https://api.anthropic.com")
	_, err := provider.buildParams(StreamConfig{
		Model: "claude-3-5-haiku-latest",
		Messages: []types.Message{{
			Role:    types.RoleToolResult,
			Content: []types.Content{types.TextContent("missing id")},
		}},
	})
	if err == nil || !strings.Contains(err.Error(), "tool call id") {
		t.Fatalf("expected tool call id error, got %v", err)
	}
}

func TestAnthropicProviderStreamMapsUnifiedEvents(t *testing.T) {
	var capturedBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.Header.Get("X-Test"); got != "yes" {
			t.Fatalf("expected custom header, got %q", got)
		}
		if got := r.Header.Get("x-api-key"); got != "anthropic-key" {
			t.Fatalf("expected api key header, got %q", got)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read body failed: %v", err)
		}
		if err := json.Unmarshal(body, &capturedBody); err != nil {
			t.Fatalf("unmarshal request failed: %v", err)
		}

		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		for _, event := range []struct {
			name string
			data string
		}{
			{"message_start", `{"type":"message_start","message":{}}`},
			{"content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":"Hello "}}`},
			{"content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"world"}}`},
			{"content_block_stop", `{"type":"content_block_stop","index":0}`},
			{"content_block_start", `{"type":"content_block_start","index":1,"content_block":{"type":"thinking","thinking":"Need "}}`},
			{"content_block_delta", `{"type":"content_block_delta","index":1,"delta":{"type":"thinking_delta","thinking":"tool"}}`},
			{"content_block_stop", `{"type":"content_block_stop","index":1}`},
			{"content_block_start", `{"type":"content_block_start","index":2,"content_block":{"type":"tool_use","id":"toolu_1","name":"read_file","input":{}}}`},
			{"content_block_delta", `{"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"{\"path\":"}}`},
			{"content_block_delta", `{"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"\"test.txt\"}"}}`},
			{"content_block_stop", `{"type":"content_block_stop","index":2}`},
			{"message_delta", `{"type":"message_delta","delta":{"stop_reason":"tool_use","stop_sequence":""},"usage":{"input_tokens":12,"output_tokens":7,"cache_creation_input_tokens":0,"cache_read_input_tokens":0,"server_tool_use":{}}}`},
			{"message_stop", `{"type":"message_stop"}`},
		} {
			_, _ = io.WriteString(w, "event: "+event.name+"\n")
			_, _ = io.WriteString(w, "data: "+event.data+"\n\n")
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
	defer server.Close()

	provider := NewAnthropicProvider("https://api.anthropic.com")
	events := make(chan StreamEvent, 32)
	err := provider.Stream(context.Background(), StreamConfig{
		Model:        "claude-3-5-haiku-latest",
		SystemPrompt: "You are helpful.",
		APIKey:       "anthropic-key",
		Messages:     []types.Message{types.UserTextMessage("read the file")},
		Tools: []types.ToolDefinition{{
			Name:        "read_file",
			Description: "Read a file",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}`),
		}},
		ModelConfig: &ModelConfig{
			Provider: "anthropic",
			BaseURL:  server.URL,
			Headers:  map[string]string{"X-Test": "yes"},
		},
	}, events)
	close(events)
	if err != nil {
		t.Fatalf("stream failed: %v", err)
	}
	if capturedBody["model"] != "claude-3-5-haiku-latest" {
		t.Fatalf("unexpected request model: %#v", capturedBody["model"])
	}
	if capturedBody["stream"] != true {
		t.Fatalf("expected stream=true in request body")
	}
	var gotTypes []StreamEventType
	var final *types.Message
	var toolDelta strings.Builder
	for event := range events {
		gotTypes = append(gotTypes, event.Type)
		switch event.Type {
		case StreamEventToolCallDelta:
			toolDelta.WriteString(event.Delta)
		case StreamEventDone:
			final = event.Message
		}
	}
	wantTypes := []StreamEventType{
		StreamEventStart,
		StreamEventTextDelta,
		StreamEventTextDelta,
		StreamEventThinkingDelta,
		StreamEventThinkingDelta,
		StreamEventToolCallStart,
		StreamEventToolCallDelta,
		StreamEventToolCallDelta,
		StreamEventToolCallEnd,
		StreamEventDone,
	}
	if len(gotTypes) != len(wantTypes) {
		t.Fatalf("unexpected event count: got %v want %v", gotTypes, wantTypes)
	}
	for i := range wantTypes {
		if gotTypes[i] != wantTypes[i] {
			t.Fatalf("unexpected event at %d: got %s want %s", i, gotTypes[i], wantTypes[i])
		}
	}
	if toolDelta.String() != `{"path":"test.txt"}` {
		t.Fatalf("unexpected tool delta: %q", toolDelta.String())
	}
	if final == nil {
		t.Fatalf("expected final message")
	}
	if final.StopReason != types.StopReasonToolUse {
		t.Fatalf("unexpected stop reason: %s", final.StopReason)
	}
	if final.Provider != "anthropic" {
		t.Fatalf("unexpected provider: %s", final.Provider)
	}
	if final.Usage.Input != 12 || final.Usage.Output != 7 {
		t.Fatalf("unexpected usage: %+v", final.Usage)
	}
	if len(final.Content) != 3 {
		t.Fatalf("unexpected final content length: %d", len(final.Content))
	}
	if final.Content[0].Text != "Hello world" {
		t.Fatalf("unexpected final text: %q", final.Content[0].Text)
	}
	if final.Content[1].Thinking != "Need tool" {
		t.Fatalf("unexpected final thinking: %q", final.Content[1].Thinking)
	}
	if final.Content[2].Type != types.ContentTypeToolCall || final.Content[2].Name != "read_file" {
		t.Fatalf("unexpected tool call content: %#v", final.Content[2])
	}
}

func TestAnthropicProviderStreamMergesUsageAndNormalizesPauseTurn(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		for _, event := range []struct {
			name string
			data string
		}{
			{"message_start", `{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-3-5-haiku-latest","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":10,"output_tokens":0,"cache_creation_input_tokens":1,"cache_read_input_tokens":2,"server_tool_use":{},"cache_creation":{"ephemeral_5m_input_tokens":1},"service_tier":"standard","inference_geo":"us"}}}`},
			{"content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":"Need more time"}}`},
			{"content_block_stop", `{"type":"content_block_stop","index":0}`},
			{"message_delta", `{"type":"message_delta","delta":{"stop_reason":"pause_turn","stop_sequence":""},"usage":{"input_tokens":11,"output_tokens":4,"cache_creation_input_tokens":1,"cache_read_input_tokens":3,"server_tool_use":{}}}`},
			{"message_stop", `{"type":"message_stop"}`},
		} {
			_, _ = io.WriteString(w, "event: "+event.name+"\n")
			_, _ = io.WriteString(w, "data: "+event.data+"\n\n")
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
	defer server.Close()

	provider := NewAnthropicProvider(server.URL)
	events := make(chan StreamEvent, 8)
	err := provider.Stream(context.Background(), StreamConfig{
		Model:    "claude-3-5-haiku-latest",
		APIKey:   "anthropic-key",
		Messages: []types.Message{types.UserTextMessage("continue")},
	}, events)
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
		t.Fatal("expected final message")
	}
	if final.StopReason != types.StopReasonStop {
		t.Fatalf("unexpected stop reason: %s", final.StopReason)
	}
	if final.Usage.Input != 11 || final.Usage.Output != 4 || final.Usage.CacheRead != 3 || final.Usage.CacheWrite != 1 || final.Usage.TotalTokens != 19 {
		t.Fatalf("unexpected merged usage: %+v", final.Usage)
	}
}

func TestAnthropicToTypesMessageNormalizesRedactedThinkingAndRefusal(t *testing.T) {
	msg := anthropicToTypesMessage(anthropic.Message{
		StopReason: anthropic.StopReasonRefusal,
		Content: []anthropic.ContentBlockUnion{
			{Type: "thinking", Thinking: "step", Signature: "sig_1"},
			{Type: "redacted_thinking", Data: "hidden"},
			{Type: "text", Text: "cannot comply"},
		},
		Usage: anthropic.Usage{InputTokens: 3, OutputTokens: 5},
	}, "claude-3-5-haiku-latest", "anthropic")

	if msg.StopReason != types.StopReasonError {
		t.Fatalf("unexpected stop reason: %s", msg.StopReason)
	}
	if msg.ErrorMessage == nil || !strings.Contains(*msg.ErrorMessage, "refusal") {
		t.Fatalf("expected refusal error message, got %#v", msg.ErrorMessage)
	}
	if len(msg.Content) != 3 {
		t.Fatalf("unexpected content length: %d", len(msg.Content))
	}
	if msg.Content[0].Signature != "sig_1" {
		t.Fatalf("unexpected thinking signature: %#v", msg.Content[0])
	}
	if msg.Content[1].Thinking != "hidden" || msg.Content[1].Signature != "redacted" {
		t.Fatalf("unexpected redacted thinking normalization: %#v", msg.Content[1])
	}
	if msg.Usage.TotalTokens != 8 {
		t.Fatalf("unexpected usage total: %+v", msg.Usage)
	}
}

func TestAnthropicToTypesMessageMapsContextWindowExceededToLength(t *testing.T) {
	msg := anthropicToTypesMessage(anthropic.Message{
		StopReason: anthropic.StopReason("model_context_window_exceeded"),
		Content:    []anthropic.ContentBlockUnion{{Type: "text", Text: "trimmed"}},
	}, "claude-3-5-haiku-latest", "anthropic")

	if msg.StopReason != types.StopReasonLength {
		t.Fatalf("unexpected stop reason: %s", msg.StopReason)
	}
	if msg.ErrorMessage != nil {
		t.Fatalf("expected no error message, got %#v", msg.ErrorMessage)
	}
}
