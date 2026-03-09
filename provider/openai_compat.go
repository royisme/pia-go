package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sort"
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
	trimmed := strings.TrimRight(baseURL, "/")
	if trimmed == "" {
		trimmed = defaultOpenAICompatBaseURL
	}
	return &OpenAICompatProvider{
		BaseURL:    trimmed,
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
	Role       string           `json:"role"`
	Content    any              `json:"content,omitempty"`
	Name       string           `json:"name,omitempty"`
	ToolCalls  []OpenAIToolCall `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
}

type OpenAIToolCall struct {
	Index    int    `json:"index,omitempty"`
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments any    `json:"arguments"`
	} `json:"function"`
}

type OpenAIRequest struct {
	Model               string               `json:"model"`
	Messages            []OpenAIMessage      `json:"messages"`
	Tools               []json.RawMessage    `json:"tools,omitempty"`
	Stream              bool                 `json:"stream"`
	StreamOptions       *OpenAIStreamOptions `json:"stream_options,omitempty"`
	MaxTokens           *int                 `json:"max_tokens,omitempty"`
	MaxCompletionTokens *int                 `json:"max_completion_tokens,omitempty"`
	Temperature         *float32             `json:"temperature,omitempty"`
	ReasoningEffort     string               `json:"reasoning_effort,omitempty"`
}

type OpenAIStreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type OpenAIDelta struct {
	Content          string           `json:"content"`
	Thinking         string           `json:"thinking,omitempty"`
	Reasoning        string           `json:"reasoning,omitempty"`
	ReasoningContent string           `json:"reasoning_content,omitempty"`
	ToolCalls        []OpenAIToolCall `json:"tool_calls,omitempty"`
	Refusal          string           `json:"refusal,omitempty"`
	FinishReason     string           `json:"finish_reason,omitempty"`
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

var errOpenAIStreamDone = errors.New("openai-compatible stream done")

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
	defer resp.Body.Close() //nolint:errcheck // standard defer close pattern

	if resp.StatusCode != 200 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return ClassifyError(resp.StatusCode, string(bodyBytes))
	}

	contentIndex := 0
	contentKinds := make([]types.ContentType, 0, 2)
	partialContent := ""
	partialThinking := ""
	toolCalls := make(map[int]*OpenAIToolCall)
	usage := types.Usage{}
	compat := effectiveOpenAICompat(config)

	events <- StreamEvent{Type: StreamEventStart}

	if err := p.consumeStream(ctx, resp.Body, func(rawLine []byte) error {
		select {
		case <-ctx.Done():
			return &ProviderError{Cancelled: true}
		default:
		}

		var chunk struct {
			Choices []struct {
				Delta        OpenAIDelta `json:"delta"`
				FinishReason string      `json:"finish_reason"`
				Index        int         `json:"index"`
			} `json:"choices"`
			Usage  types.Usage `json:"usage"`
			Error  any         `json:"error"`
			Detail string      `json:"detail"`
		}

		if err := json.Unmarshal(rawLine, &chunk); err != nil {
			return nil //nolint:nilerr // skip malformed SSE lines (e.g. "data: [DONE]")
		}
		if len(chunk.Choices) == 0 {
			if chunk.Detail != "" {
				return &ProviderError{Api: chunk.Detail}
			}
			if chunk.Error != nil {
				return &ProviderError{Api: stringifyOpenAIError(chunk.Error)}
			}
			return nil
		}

		// Update usage
		if chunk.Usage.Input > 0 || chunk.Usage.Output > 0 {
			usage = chunk.Usage
		}

		for _, choice := range chunk.Choices {
			// Thinking/reasoning delta
			if delta := openAIReasoningDelta(compat, choice.Delta); delta != "" {
				contentIndex = ensureOpenAICompatContentIndex(&contentKinds, types.ContentTypeThinking)
				events <- StreamEvent{
					Type:         StreamEventThinkingDelta,
					ContentIndex: contentIndex,
					Delta:        delta,
				}
				partialThinking += delta
			}

			// Text delta
			if choice.Delta.Content != "" {
				contentIndex = ensureOpenAICompatContentIndex(&contentKinds, types.ContentTypeText)
				events <- StreamEvent{
					Type:         StreamEventTextDelta,
					ContentIndex: contentIndex,
					Delta:        choice.Delta.Content,
				}
				partialContent += choice.Delta.Content
			}

			// Tool calls
			for _, tc := range choice.Delta.ToolCalls {
				idx := tc.Index
				current, exists := toolCalls[idx]
				if !exists {
					current = &OpenAIToolCall{Index: idx, Type: "function"}
					toolCalls[idx] = current
					events <- StreamEvent{
						Type:         StreamEventToolCallStart,
						ContentIndex: contentIndex,
						ID:           tc.ID,
						Name:         tc.Function.Name,
					}
				}
				if tc.ID != "" {
					current.ID = tc.ID
				}
				if tc.Type != "" {
					current.Type = tc.Type
				}
				if tc.Function.Name != "" {
					current.Function.Name = tc.Function.Name
				}
				if argStr := normalizeToolArguments(tc.Function.Arguments); argStr != "" {
					events <- StreamEvent{
						Type:         StreamEventToolCallDelta,
						ContentIndex: contentIndex,
						ID:           current.ID,
						Name:         current.Function.Name,
						Delta:        argStr,
					}
					current.Function.Arguments = normalizeToolArguments(current.Function.Arguments) + argStr
				}
			}

			// Handle finish
			if choice.FinishReason != "" && choice.FinishReason != "null" {
				// End any open tool calls
				for _, idx := range orderedToolCallIndices(toolCalls) {
					tc := toolCalls[idx]
					events <- StreamEvent{
						Type:         StreamEventToolCallEnd,
						ContentIndex: contentIndex,
						ID:           tc.ID,
						Name:         tc.Function.Name,
					}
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

				msg := types.NewAssistantMessage(buildFinalContent(contentKinds, partialContent, partialThinking, toolCalls), stopReason)
				msg.Model = config.Model
				msg.Provider = p.providerName(config)
				msg.Usage = usage

				events <- StreamEvent{
					Type:    StreamEventDone,
					Message: &msg,
				}
				return errOpenAIStreamDone
			}
		}
		return nil
	}); err != nil {
		if errors.Is(err, errOpenAIStreamDone) {
			return nil
		}
		return err
	}

	// If we get here without finishing, return an error
	return &ProviderError{Other: "stream ended unexpectedly"}
}

func (p *OpenAICompatProvider) buildRequest(ctx context.Context, config StreamConfig) (*http.Request, error) {
	compat := effectiveOpenAICompat(config)

	// Build messages
	messages := make([]OpenAIMessage, 0, len(config.Messages)+1)
	if prompt := strings.TrimSpace(config.SystemPrompt); prompt != "" {
		role := "system"
		if compat.SupportsDeveloperRole {
			role = "developer"
		}
		messages = append(messages, OpenAIMessage{Role: role, Content: prompt})
	}
	for _, msg := range config.Messages {
		messages = append(messages, openAICompatMessage(msg, compat))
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
		Temperature: config.Temperature,
	}
	if compat.SupportsUsageInStreaming {
		req.StreamOptions = &OpenAIStreamOptions{IncludeUsage: true}
	}
	if maxTokens := effectiveOpenAICompatMaxTokens(config); maxTokens != nil {
		if compat.MaxTokensField == "max_completion_tokens" {
			req.MaxCompletionTokens = maxTokens
		} else {
			req.MaxTokens = maxTokens
		}
	}

	if effort := openAIReasoningEffort(config.ThinkingLevel, compat); effort != "" {
		req.ReasoningEffort = effort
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

func (p *OpenAICompatProvider) consumeStream(ctx context.Context, body io.Reader, handle func([]byte) error) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return &ProviderError{Cancelled: true}
		default:
		}

		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "data:") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		}
		if line == "" {
			continue
		}
		if line == "[DONE]" {
			return nil
		}
		if err := handle([]byte(line)); err != nil {
			return err
		}
	}
	if err := scanner.Err(); err != nil {
		return &ProviderError{Network: err.Error()}
	}
	return nil
}

func openAICompatMessage(msg types.Message, compat OpenAICompat) OpenAIMessage {
	result := OpenAIMessage{Role: string(msg.Role)}

	texts := make([]string, 0, len(msg.Content))
	toolCalls := make([]OpenAIToolCall, 0)
	for _, c := range msg.Content {
		switch c.Type {
		case types.ContentTypeText:
			texts = append(texts, c.Text)
		case types.ContentTypeToolCall:
			toolCall := OpenAIToolCall{ID: c.ID, Type: "function"}
			toolCall.Function.Name = c.Name
			toolCall.Function.Arguments = toolCallRequestArguments(c.Arguments)
			toolCalls = append(toolCalls, toolCall)
		}
	}

	textContent := strings.Join(texts, "\n")
	switch msg.Role {
	case types.RoleToolResult:
		result.Role = "tool"
		result.ToolCallID = msg.ToolCallID
		if compat.RequiresToolResultName {
			result.Name = msg.ToolName
		}
		result.Content = textContent
	case types.RoleAssistant:
		if len(toolCalls) > 0 {
			result.ToolCalls = toolCalls
			if textContent == "" {
				result.Content = nil
			} else {
				result.Content = textContent
			}
		} else {
			result.Content = textContent
		}
	default:
		result.Content = textContent
	}

	return result
}

func orderedToolCallIndices(toolCalls map[int]*OpenAIToolCall) []int {
	indices := make([]int, 0, len(toolCalls))
	for idx := range toolCalls {
		indices = append(indices, idx)
	}
	sort.Ints(indices)
	return indices
}

func buildFinalContent(contentKinds []types.ContentType, text, thinking string, toolCalls map[int]*OpenAIToolCall) []types.Content {
	content := make([]types.Content, 0, len(contentKinds)+len(toolCalls))
	for _, kind := range contentKinds {
		switch kind {
		case types.ContentTypeText:
			if text != "" {
				content = append(content, types.TextContent(text))
			}
		case types.ContentTypeThinking:
			if thinking != "" {
				content = append(content, types.ThinkingContent(thinking))
			}
		}
	}
	for _, idx := range orderedToolCallIndices(toolCalls) {
		tc := toolCalls[idx]
		args := toolCallFinalArguments(tc.Function.Arguments)
		content = append(content, types.ToolCallContent(tc.ID, tc.Function.Name, args))
	}
	if len(content) == 0 {
		content = append(content, types.TextContent(""))
	}
	return content
}

func normalizeToolArguments(raw any) string {
	switch v := raw.(type) {
	case nil:
		return ""
	case string:
		return v
	case json.RawMessage:
		trimmed := strings.TrimSpace(string(v))
		if trimmed == "" || trimmed == "null" {
			return ""
		}
		var s string
		if err := json.Unmarshal(v, &s); err == nil {
			return s
		}
		return trimmed
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return ""
		}
		return string(b)
	}
}

func effectiveOpenAICompat(config StreamConfig) OpenAICompat {
	if config.ModelConfig != nil && config.ModelConfig.Compat != nil {
		return *config.ModelConfig.Compat
	}
	return DefaultOpenAICompat()
}

func effectiveOpenAICompatMaxTokens(config StreamConfig) *int {
	if config.MaxTokens != nil {
		return config.MaxTokens
	}
	if config.ModelConfig == nil || config.ModelConfig.MaxTokens <= 0 {
		return nil
	}
	maxTokens := config.ModelConfig.MaxTokens
	return &maxTokens
}

func openAIReasoningEffort(level types.ThinkingLevel, compat OpenAICompat) string {
	if level == types.ThinkingOff || !compat.SupportsReasoningEffort {
		return ""
	}
	switch level {
	case types.ThinkingMinimal, types.ThinkingLow:
		return "low"
	case types.ThinkingMedium:
		return "medium"
	case types.ThinkingHigh:
		return "high"
	default:
		return ""
	}
}

func openAIReasoningDelta(compat OpenAICompat, delta OpenAIDelta) string {
	switch compat.ThinkingFormat {
	case "xai":
		if delta.Reasoning != "" {
			return delta.Reasoning
		}
		if delta.ReasoningContent != "" {
			return delta.ReasoningContent
		}
	default:
		if delta.ReasoningContent != "" {
			return delta.ReasoningContent
		}
		if delta.Reasoning != "" {
			return delta.Reasoning
		}
	}
	return delta.Thinking
}

func ensureOpenAICompatContentIndex(contentKinds *[]types.ContentType, kind types.ContentType) int {
	for idx, existing := range *contentKinds {
		if existing == kind {
			return idx
		}
	}
	*contentKinds = append(*contentKinds, kind)
	return len(*contentKinds) - 1
}

func toolCallRequestArguments(args json.RawMessage) string {
	trimmed := strings.TrimSpace(string(args))
	if trimmed == "" {
		return "{}"
	}
	var s string
	if err := json.Unmarshal(args, &s); err == nil {
		return s
	}
	return trimmed
}

func toolCallFinalArguments(raw any) json.RawMessage {
	text := strings.TrimSpace(normalizeToolArguments(raw))
	if text == "" {
		return json.RawMessage(`{}`)
	}
	if json.Valid([]byte(text)) {
		return json.RawMessage(text)
	}
	b, _ := json.Marshal(text)
	return b
}

func stringifyOpenAIError(errValue any) string {
	b, err := json.Marshal(errValue)
	if err != nil {
		return "openai-compatible error"
	}
	return string(b)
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
