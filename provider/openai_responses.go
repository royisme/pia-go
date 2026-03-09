package provider

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/yologdev/yoagent/types"
)

// OpenAIResponsesProvider implements StreamProvider for OpenAI Responses API
type OpenAIResponsesProvider struct {
	BaseURL string
	Headers map[string]string
}

func NewOpenAIResponsesProvider() *OpenAIResponsesProvider {
	return &OpenAIResponsesProvider{
		BaseURL: "https://api.openai.com/v1",
		Headers: make(map[string]string),
	}
}

func (p *OpenAIResponsesProvider) WithBaseURL(url string) *OpenAIResponsesProvider {
	p.BaseURL = url
	return p
}

func (p *OpenAIResponsesProvider) WithHeader(key, value string) *OpenAIResponsesProvider {
	p.Headers[key] = value
	return p
}

// ---------------------------------------------------------------------------
// Request/Response Types
// ---------------------------------------------------------------------------

type OpenAIResponsesRequest struct {
	Model          string                 `json:"model"`
	Input          []OpenAIResponsesInput `json:"input,omitempty"`
	Messages       []OpenAIMessage        `json:"messages,omitempty"`
	Tools          []json.RawMessage      `json:"tools,omitempty"`
	Stream         bool                   `json:"stream"`
	MaxTokens      *int                   `json:"max_tokens,omitempty"`
	Temperature    *float32               `json:"temperature,omitempty"`
	ReasoningLevel string                 `json:"reasoning,omitempty"`
}

type OpenAIResponsesInput struct {
	Type    string          `json:"type"`
	Content []OpenAIContent `json:"content"`
}

type OpenAIContent struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	ImageURL string `json:"image_url,omitempty"`
}

// SSE Event types
type SSEMessage struct {
	Event string `json:"event"`
	Data  string `json:"data"`
}

type TextDeltaEvent struct {
	Delta string `json:"delta"`
}

type ReasoningDeltaEvent struct {
	Delta string `json:"delta"`
}

type FunctionCallStartEvent struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type FunctionCallDoneEvent struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ResponseCompletedEvent struct {
	Response struct {
		ID    string `json:"id"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
			TotalTokens  int `json:"total_tokens"`
		} `json:"usage"`
	} `json:"response"`
}

// ---------------------------------------------------------------------------
// Stream Implementation
// ---------------------------------------------------------------------------

func (p *OpenAIResponsesProvider) Stream(ctx context.Context, config StreamConfig, events chan<- StreamEvent) error {
	model := config.Model
	if model == "" {
		model = "gpt-4o"
	}

	// Build URL
	url := fmt.Sprintf("%s/responses", p.BaseURL)

	// Build request body
	body := buildOpenAIResponsesRequest(config, model)

	// Create HTTP request
	client := &http.Client{}
	bodyBytes, _ := json.Marshal(body)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(string(bodyBytes)))
	if err != nil {
		return &ProviderError{Network: err.Error()}
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+config.APIKey)
	for k, v := range p.Headers {
		httpReq.Header.Set(k, v)
	}

	// Send request
	resp, err := client.Do(httpReq)
	if err != nil {
		return &ProviderError{Network: err.Error()}
	}
	defer resp.Body.Close() //nolint:errcheck

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return ClassifyError(resp.StatusCode, string(body))
	}

	// Send start event
	events <- StreamEvent{Type: StreamEventStart}

	// Parse SSE stream
	scanner := bufio.NewScanner(resp.Body)
	var content []types.Content
	var usage types.Usage
	var stopReason types.StopReason

	// Track thinking content
	var hasThinking bool
	var thinkingText string

	// Track tool calls
	toolCallBuffers := make(map[int]*OpenAIToolCallBuffer)
	var currentToolCall *OpenAIToolCallBuffer
	var pendingEventType string

	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "event:") && !strings.HasPrefix(line, "data:") {
			continue
		}

		// Parse event and data
		var data string
		parts := strings.SplitN(line, ":", 2)
		if len(parts) == 2 {
			if strings.HasPrefix(parts[0], "event") {
				pendingEventType = strings.TrimSpace(parts[1])
				continue // wait for data line
			}
			if strings.HasPrefix(parts[0], "data") {
				data = strings.TrimSpace(parts[1])
			}
		}

		if data == "" || data == "[DONE]" {
			continue
		}

		// Handle different event types
		switch pendingEventType {
		case "response.output_text.delta":
			var evt TextDeltaEvent
			if err := json.Unmarshal([]byte(data), &evt); err != nil {
				continue
			}
			events <- StreamEvent{
				Type:         StreamEventTextDelta,
				ContentIndex: len(content),
				Delta:        evt.Delta,
			}
			content = append(content, types.TextContent(evt.Delta))

		case "response.reasoning.delta":
			var evt ReasoningDeltaEvent
			if err := json.Unmarshal([]byte(data), &evt); err != nil {
				continue
			}
			if !hasThinking {
				hasThinking = true
				events <- StreamEvent{
					Type:         StreamEventThinkingDelta,
					ContentIndex: len(content),
					Delta:        evt.Delta,
				}
				content = append(content, types.ThinkingContent(evt.Delta))
				thinkingText = evt.Delta
			} else {
				thinkingText += evt.Delta
				events <- StreamEvent{
					Type:         StreamEventThinkingDelta,
					ContentIndex: len(content) - 1,
					Delta:        evt.Delta,
				}
			}

		case "response.function_call_arguments.start":
			var evt FunctionCallStartEvent
			if err := json.Unmarshal([]byte(data), &evt); err != nil {
				continue
			}
			idx := len(content) + len(toolCallBuffers)
			currentToolCall = &OpenAIToolCallBuffer{
				Index: idx,
				ID:    evt.ID,
				Name:  evt.Name,
			}
			toolCallBuffers[idx] = currentToolCall

			events <- StreamEvent{
				Type:         StreamEventToolCallStart,
				ContentIndex: idx,
				ID:           evt.ID,
				Name:         evt.Name,
			}

		case "response.function_call_arguments.delta":
			var evt TextDeltaEvent
			if err := json.Unmarshal([]byte(data), &evt); err != nil {
				continue
			}
			if currentToolCall != nil {
				events <- StreamEvent{
					Type:         StreamEventToolCallDelta,
					ContentIndex: currentToolCall.Index,
					ID:           currentToolCall.ID,
					Name:         currentToolCall.Name,
					Delta:        evt.Delta,
				}
				currentToolCall.Arguments += evt.Delta
			}

		case "response.function_call_arguments.done":
			// Tool call complete, will send end event with completed

		case "response.completed":
			var evt ResponseCompletedEvent
			if err := json.Unmarshal([]byte(data), &evt); err != nil {
				continue
			}
			usage = types.Usage{
				Input:       uint64(evt.Response.Usage.InputTokens),
				Output:      uint64(evt.Response.Usage.OutputTokens),
				TotalTokens: uint64(evt.Response.Usage.TotalTokens),
			}
			stopReason = types.StopReasonStop
		}
	}

	// End any open tool calls
	for _, tc := range toolCallBuffers {
		events <- StreamEvent{
			Type: StreamEventToolCallEnd,
			ID:   tc.ID,
		}
		content = append(content, types.ToolCallContent(tc.ID, tc.Name, json.RawMessage(tc.Arguments)))
	}

	// Build final message
	msg := types.NewAssistantMessage(content, stopReason)
	msg.Model = model
	msg.Provider = "openai-responses"
	msg.Usage = usage

	events <- StreamEvent{
		Type:    StreamEventDone,
		Message: &msg,
	}

	return nil
}

// OpenAIToolCallBuffer buffers tool call arguments
type OpenAIToolCallBuffer struct {
	Index     int
	ID        string
	Name      string
	Arguments string
}

func buildOpenAIResponsesRequest(config StreamConfig, model string) OpenAIResponsesRequest {
	// Build messages from config
	messages := make([]OpenAIMessage, 0, len(config.Messages))
	for _, msg := range config.Messages {
		var content any
		if len(msg.Content) == 1 && msg.Content[0].Type == types.ContentTypeText {
			content = msg.Content[0].Text
		} else {
			parts := make([]map[string]string, 0, len(msg.Content))
			for _, c := range msg.Content {
				switch c.Type {
				case types.ContentTypeText:
					parts = append(parts, map[string]string{"type": "input_text", "text": c.Text})
				case types.ContentTypeImage:
					parts = append(parts, map[string]string{"type": "input_image", "image_url": c.Data})
				}
			}
			content = parts
		}

		messages = append(messages, OpenAIMessage{
			Role:    string(msg.Role),
			Content: content,
		})
	}

	// Tools
	var tools []json.RawMessage
	if len(config.Tools) > 0 {
		for _, t := range config.Tools {
			toolJSON, _ := json.Marshal(t)
			tools = append(tools, toolJSON)
		}
	}

	req := OpenAIResponsesRequest{
		Model:    model,
		Messages: messages,
		Tools:    tools,
		Stream:   true,
	}

	if config.MaxTokens != nil {
		req.MaxTokens = config.MaxTokens
	}
	if config.Temperature != nil {
		req.Temperature = config.Temperature
	}

	return req
}
