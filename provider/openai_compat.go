package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/yologdev/yoagent/types"
)

// OpenAICompatProvider implements StreamProvider for OpenAI-compatible APIs
type OpenAICompatProvider struct {
	BaseURL    string
	Headers    map[string]string
	Path       string
	APIVersion string
	AuthHeader string
	AuthPrefix string
	Provider   string
}

func NewOpenAICompatProvider(baseURL string) *OpenAICompatProvider {
	return &OpenAICompatProvider{
		BaseURL:    baseURL,
		Headers:    make(map[string]string),
		Path:       "/v1/chat/completions",
		APIVersion: "2024-01-01",
		AuthHeader: "Authorization",
		AuthPrefix: "Bearer ",
		Provider:   "openai-compat",
	}
}

func (p *OpenAICompatProvider) WithHeader(key, value string) *OpenAICompatProvider {
	p.Headers[key] = value
	return p
}

func (p *OpenAICompatProvider) WithPath(path string) *OpenAICompatProvider {
	p.Path = path
	return p
}

func (p *OpenAICompatProvider) WithAuthHeader(header, prefix string) *OpenAICompatProvider {
	p.AuthHeader = header
	p.AuthPrefix = prefix
	return p
}

func (p *OpenAICompatProvider) WithProvider(name string) *OpenAICompatProvider {
	p.Provider = name
	return p
}

type OpenAIMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
	Name    string          `json:"name,omitempty"`
}

type OpenAIToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
}

type OpenAIRequest struct {
	Model       string            `json:"model"`
	Messages    []OpenAIMessage   `json:"messages"`
	Tools       []json.RawMessage `json:"tools,omitempty"`
	Stream      bool              `json:"stream"`
	MaxTokens   *int              `json:"max_tokens,omitempty"`
	Temperature *float32          `json:"temperature,omitempty"`
	Thinking    *struct {
		Type string `json:"type"`
	} `json:"thinking,omitempty"`
}

type OpenAIDelta struct {
	Content      string           `json:"content"`
	Thinking     string           `json:"thinking,omitempty"`
	ToolCalls    []OpenAIToolCall `json:"tool_calls,omitempty"`
	Refusal      string           `json:"refusal,omitempty"`
	FinishReason string           `json:"finish_reason,omitempty"`
}

type OpenAIChoice struct {
	Index        int         `json:"index"`
	Delta        OpenAIDelta `json:"delta"`
	Message      OpenAIDelta `json:"message"`
	FinishReason string      `json:"finish_reason"`
}

type OpenAIResponse struct {
	ID                string         `json:"id"`
	Object            string         `json:"object"`
	Created           int64          `json:"created"`
	Model             string         `json:"model"`
	Choices           []OpenAIChoice `json:"choices"`
	Usage             types.Usage    `json:"usage"`
	SystemFingerprint string         `json:"system_fingerprint,omitempty"`
}

func (p *OpenAICompatProvider) Stream(ctx context.Context, config StreamConfig, events chan<- StreamEvent) error {
	httpReq, err := p.buildRequest(ctx, config)
	if err != nil {
		return err
	}

	client := &http.Client{}
	resp, err := client.Do(httpReq)
	if err != nil {
		return &ProviderError{Network: err.Error()}
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return ClassifyError(resp.StatusCode, string(bodyBytes))
	}

	decoder := json.NewDecoder(resp.Body)

	// State for streaming
	var contentIndex int
	partialContent := ""
	toolCalls := make(map[int]*OpenAIToolCall)
	toolCallIndices := make(map[string]int)
	usage := types.Usage{}

	events <- StreamEvent{Type: StreamEventStart}

	for decoder.More() {
		select {
		case <-ctx.Done():
			return &ProviderError{Cancelled: true}
		default:
		}

		var line struct {
			Choices []struct {
				Delta        OpenAIDelta `json:"delta"`
				FinishReason string      `json:"finish_reason"`
				Index        int         `json:"index"`
			} `json:"choices"`
			Usage types.Usage `json:"usage"`
		}

		if err := decoder.Decode(&line); err != nil {
			if err == io.EOF {
				break
			}
			continue
		}

		// Update usage
		if line.Usage.Input > 0 || line.Usage.Output > 0 {
			usage = line.Usage
		}

		for _, choice := range line.Choices {
			// Text delta
			if choice.Delta.Content != "" {
				events <- StreamEvent{
					Type:         StreamEventTextDelta,
					ContentIndex: contentIndex,
					Delta:        choice.Delta.Content,
				}
				partialContent += choice.Delta.Content
			}

			// Thinking/reasoning delta
			if choice.Delta.Thinking != "" {
				events <- StreamEvent{
					Type:         StreamEventThinkingDelta,
					ContentIndex: contentIndex,
					Delta:        choice.Delta.Thinking,
				}
			}

			// Tool calls
			for _, tc := range choice.Delta.ToolCalls {
				idx, exists := toolCallIndices[tc.ID]
				if !exists {
					idx = len(toolCalls)
					toolCallIndices[tc.ID] = idx
					toolCalls[idx] = &OpenAIToolCall{
						ID:   tc.ID,
						Type: "function",
					}
					events <- StreamEvent{
						Type:         StreamEventToolCallStart,
						ContentIndex: contentIndex,
						ID:           tc.ID,
						Name:         tc.Function.Name,
					}
				}
				if tc.Function.Name != "" {
					toolCalls[idx].Function.Name = tc.Function.Name
				}
				if len(tc.Function.Arguments) > 0 {
					argStr := string(tc.Function.Arguments)
					events <- StreamEvent{
						Type:         StreamEventToolCallDelta,
						ContentIndex: contentIndex,
						Delta:        argStr,
					}
					toolCalls[idx].Function.Arguments = append(toolCalls[idx].Function.Arguments, tc.Function.Arguments...)
				}
			}

			// Handle finish
			if choice.FinishReason != "" && choice.FinishReason != "null" {
				// End any open tool calls
				for idx := range toolCalls {
					tc := toolCalls[idx]
					events <- StreamEvent{
						Type:         StreamEventToolCallEnd,
						ContentIndex: contentIndex,
						ID:           tc.ID,
						Name:         tc.Function.Name,
					}
					delete(toolCalls, idx)
				}

				// Build final message
				stopReason := types.StopReasonStop
				switch choice.FinishReason {
				case "length":
					stopReason = types.StopReasonLength
				case "tool_calls":
					stopReason = types.StopReasonToolUse
				case "content_filter":
					stopReason = types.StopReasonError
				}

				msg := types.NewAssistantMessage([]types.Content{
					types.TextContent(partialContent),
				}, stopReason)
				msg.Model = config.Model
				msg.Provider = p.providerName(config)
				msg.Usage = usage

				events <- StreamEvent{
					Type:    StreamEventDone,
					Message: &msg,
				}
				return nil
			}
		}
	}

	// If we get here without finishing, return an error
	return &ProviderError{Other: "stream ended unexpectedly"}
}

func (p *OpenAICompatProvider) buildRequest(ctx context.Context, config StreamConfig) (*http.Request, error) {
	// Build messages
	messages := make([]OpenAIMessage, 0, len(config.Messages))
	for _, msg := range config.Messages {
		role := string(msg.Role)
		var content json.RawMessage
		if len(msg.Content) > 0 {
			// Handle tool calls vs regular content
			hasToolCall := false
			for _, c := range msg.Content {
				if c.Type == types.ContentTypeToolCall {
					hasToolCall = true
					break
				}
			}
			if hasToolCall {
				// For tool result messages
				tcs := make([]OpenAIToolCall, 0)
				for _, c := range msg.Content {
					if c.Type == types.ContentTypeToolCall {
						tcs = append(tcs, OpenAIToolCall{
							ID:   c.ID,
							Type: "function",
						})
					}
				}
				if len(tcs) > 0 {
					b, _ := json.Marshal(tcs)
					content = b
				}
			} else {
				// Regular text content
				texts := make([]string, 0)
				for _, c := range msg.Content {
					if c.Type == types.ContentTypeText {
						texts = append(texts, c.Text)
					}
				}
				if len(texts) > 0 {
					content, _ = json.Marshal(strings.Join(texts, "\n"))
				}
			}
		}
		messages = append(messages, OpenAIMessage{
			Role:    role,
			Content: content,
		})
	}

	// Convert tools
	tools := make([]json.RawMessage, 0, len(config.Tools))
	for _, t := range config.Tools {
		toolJSON, _ := json.Marshal(map[string]interface{}{
			"type": "function",
			"function": map[string]interface{}{
				"name":        t.Name,
				"description": t.Description,
				"parameters":  t.Parameters,
			},
		})
		tools = append(tools, toolJSON)
	}

	// Build request
	req := OpenAIRequest{
		Model:       config.Model,
		Messages:    messages,
		Tools:       tools,
		Stream:      true,
		MaxTokens:   config.MaxTokens,
		Temperature: config.Temperature,
	}

	// Handle thinking (reasoning) for compatible models
	if config.ThinkingLevel != types.ThinkingOff {
		req.Thinking = &struct {
			Type string `json:"type"`
		}{Type: "enabled"}
	}

	body, _ := json.Marshal(req)

	httpReq, err := http.NewRequestWithContext(ctx, "POST", joinProviderURL(p.effectiveBaseURL(config), p.Path), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	httpReq.Header.Set("Content-Type", "application/json")
	if p.AuthHeader != "" && config.APIKey != "" {
		httpReq.Header.Set(p.AuthHeader, p.AuthPrefix+config.APIKey)
	}
	for k, v := range p.requestHeaders(config) {
		httpReq.Header.Set(k, v)
	}
	return httpReq, nil
}

func (p *OpenAICompatProvider) effectiveBaseURL(config StreamConfig) string {
	if config.ModelConfig != nil && config.ModelConfig.BaseURL != "" {
		return strings.TrimRight(config.ModelConfig.BaseURL, "/")
	}
	return strings.TrimRight(p.BaseURL, "/")
}

func (p *OpenAICompatProvider) requestHeaders(config StreamConfig) map[string]string {
	headers := make(map[string]string, len(p.Headers))
	for k, v := range p.Headers {
		headers[k] = v
	}
	if config.ModelConfig != nil {
		for k, v := range config.ModelConfig.Headers {
			headers[k] = v
		}
	}
	return headers
}

func (p *OpenAICompatProvider) providerName(config StreamConfig) string {
	if config.ModelConfig != nil && config.ModelConfig.Provider != "" {
		return config.ModelConfig.Provider
	}
	if p.Provider != "" {
		return p.Provider
	}
	return "openai-compat"
}

func joinProviderURL(baseURL, path string) string {
	trimmedBase := strings.TrimRight(baseURL, "/")
	if trimmedBase == "" {
		return path
	}
	if path == "" {
		return trimmedBase
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if base, err := url.Parse(trimmedBase); err == nil {
		if strings.HasSuffix(base.Path, "/v1") && strings.HasPrefix(path, "/v1/") {
			return trimmedBase + strings.TrimPrefix(path, "/v1")
		}
	}
	return trimmedBase + path
}

// CreateToolDefinitions converts AgentTools to ToolDefinitions for LLM
func CreateToolDefinitions(tools []types.AgentTool) []types.ToolDefinition {
	result := make([]types.ToolDefinition, 0, len(tools))
	for _, t := range tools {
		result = append(result, types.ToolDefinition{
			Name:        t.Name(),
			Description: t.Description(),
			Parameters:  t.ParametersSchema(),
		})
	}
	return result
}
