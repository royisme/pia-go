package provider

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	anthropic "github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
	"github.com/anthropics/anthropic-sdk-go/packages/param"
	"github.com/yologdev/yoagent/types"
)

const defaultAnthropicMaxTokens = 4096

// AnthropicProvider implements StreamProvider for Anthropic's native Messages API.
type AnthropicProvider struct {
	BaseURL    string
	Headers    map[string]string
	HTTPClient *http.Client
	Provider   string
}

func NewAnthropicProvider(baseURL string) *AnthropicProvider {
	trimmed := strings.TrimRight(baseURL, "/")
	if trimmed == "" {
		trimmed = "https://api.anthropic.com"
	}
	return &AnthropicProvider{
		BaseURL:  trimmed,
		Headers:  make(map[string]string),
		Provider: "anthropic",
	}
}

func (p *AnthropicProvider) WithHeader(key, value string) *AnthropicProvider {
	p.Headers[key] = value
	return p
}

func (p *AnthropicProvider) WithHTTPClient(client *http.Client) *AnthropicProvider {
	p.HTTPClient = client
	return p
}

func (p *AnthropicProvider) WithProvider(name string) *AnthropicProvider {
	p.Provider = name
	return p
}

func (p *AnthropicProvider) Stream(ctx context.Context, config StreamConfig, events chan<- StreamEvent) error {
	params, err := p.buildParams(config)
	if err != nil {
		return err
	}

	client := anthropic.NewClient(p.requestOptions(config)...)
	stream := client.Messages.NewStreaming(ctx, params)

	var (
		message     anthropic.Message
		latestUsage types.Usage
		started     bool
		messageOK   bool
	)

	emitStart := func() {
		if started {
			return
		}
		started = true
		events <- StreamEvent{Type: StreamEventStart}
	}

	for stream.Next() {
		select {
		case <-ctx.Done():
			return &ProviderError{Cancelled: true}
		default:
		}

		event := stream.Current()
		if err := (&message).Accumulate(event); err != nil {
			return &ProviderError{Other: err.Error()}
		}
		messageOK = true

		switch ev := event.AsAny().(type) {
		case anthropic.MessageStartEvent:
			emitStart()
		case anthropic.ContentBlockStartEvent:
			emitStart()
			switch block := ev.ContentBlock.AsAny().(type) {
			case anthropic.TextBlock:
				if block.Text != "" {
					events <- StreamEvent{Type: StreamEventTextDelta, ContentIndex: int(ev.Index), Delta: block.Text}
				}
			case anthropic.ThinkingBlock:
				if block.Thinking != "" {
					events <- StreamEvent{Type: StreamEventThinkingDelta, ContentIndex: int(ev.Index), Delta: block.Thinking}
				}
			case anthropic.ToolUseBlock:
				events <- StreamEvent{Type: StreamEventToolCallStart, ContentIndex: int(ev.Index), ID: block.ID, Name: block.Name}
				if input := strings.TrimSpace(string(block.Input)); input != "" && input != "{}" {
					events <- StreamEvent{Type: StreamEventToolCallDelta, ContentIndex: int(ev.Index), ID: block.ID, Name: block.Name, Delta: input}
				}
			}
		case anthropic.ContentBlockDeltaEvent:
			emitStart()
			switch delta := ev.Delta.AsAny().(type) {
			case anthropic.TextDelta:
				if delta.Text != "" {
					events <- StreamEvent{Type: StreamEventTextDelta, ContentIndex: int(ev.Index), Delta: delta.Text}
				}
			case anthropic.ThinkingDelta:
				if delta.Thinking != "" {
					events <- StreamEvent{Type: StreamEventThinkingDelta, ContentIndex: int(ev.Index), Delta: delta.Thinking}
				}
			case anthropic.InputJSONDelta:
				if delta.PartialJSON == "" {
					continue
				}
				if block := anthropicContentBlockAt(message, int(ev.Index)); block != nil && block.Type == "tool_use" {
					events <- StreamEvent{Type: StreamEventToolCallDelta, ContentIndex: int(ev.Index), ID: block.ID, Name: block.Name, Delta: delta.PartialJSON}
				}
			}
		case anthropic.ContentBlockStopEvent:
			if block := anthropicContentBlockAt(message, int(ev.Index)); block != nil && block.Type == "tool_use" {
				events <- StreamEvent{Type: StreamEventToolCallEnd, ContentIndex: int(ev.Index), ID: block.ID, Name: block.Name}
			}
		case anthropic.MessageDeltaEvent:
			latestUsage = anthropicDeltaUsage(ev.Usage)
		}
	}

	if err := stream.Err(); err != nil {
		if ctx.Err() != nil {
			return &ProviderError{Cancelled: true}
		}
		return p.classifyError(err)
	}
	if !messageOK {
		return &ProviderError{Other: "stream ended unexpectedly"}
	}

	emitStart()
	final := anthropicToTypesMessage(message, config.Model, p.providerName(config))
	final.Usage = anthropicMergeUsage(final.Usage, latestUsage)
	events <- StreamEvent{Type: StreamEventDone, Message: &final}
	return nil
}

func (p *AnthropicProvider) buildParams(config StreamConfig) (anthropic.MessageNewParams, error) {
	messages, err := p.buildMessages(config.Messages)
	if err != nil {
		return anthropic.MessageNewParams{}, err
	}
	tools, err := p.buildTools(config.Tools)
	if err != nil {
		return anthropic.MessageNewParams{}, err
	}

	params := anthropic.MessageNewParams{
		Model:     anthropic.Model(config.Model),
		MaxTokens: int64(anthropicMaxTokens(config)),
		Messages:  messages,
		Tools:     tools,
	}
	if config.SystemPrompt != "" {
		params.System = []anthropic.TextBlockParam{{Text: config.SystemPrompt}}
	}
	if config.Temperature != nil {
		params.Temperature = param.NewOpt(float64(*config.Temperature))
	}
	if thinking := anthropicThinkingConfig(config); thinking != nil {
		params.Thinking = *thinking
	}
	return params, nil
}

func (p *AnthropicProvider) buildMessages(messages []types.Message) ([]anthropic.MessageParam, error) {
	result := make([]anthropic.MessageParam, 0, len(messages))
	for _, message := range messages {
		var (
			blocks []anthropic.ContentBlockParamUnion
			err    error
		)
		switch message.Role {
		case types.RoleUser:
			blocks, err = anthropicUserBlocks(message.Content)
			if err != nil {
				return nil, err
			}
			if len(blocks) > 0 {
				result = append(result, anthropic.NewUserMessage(blocks...))
			}
		case types.RoleAssistant:
			blocks, err = anthropicAssistantBlocks(message.Content)
			if err != nil {
				return nil, err
			}
			if len(blocks) > 0 {
				result = append(result, anthropic.NewAssistantMessage(blocks...))
			}
		case types.RoleToolResult:
			block, err := anthropicToolResultBlock(message)
			if err != nil {
				return nil, err
			}
			result = append(result, anthropic.NewUserMessage(block))
		}
	}
	return result, nil
}

func (p *AnthropicProvider) buildTools(tools []types.ToolDefinition) ([]anthropic.ToolUnionParam, error) {
	result := make([]anthropic.ToolUnionParam, 0, len(tools))
	for _, tool := range tools {
		schema, err := anthropicToolSchema(tool.Parameters)
		if err != nil {
			return nil, err
		}
		toolParam := anthropic.ToolParam{
			Name:        tool.Name,
			Description: param.NewOpt(tool.Description),
			InputSchema: schema,
		}
		result = append(result, anthropic.ToolUnionParam{OfTool: &toolParam})
	}
	return result, nil
}

func (p *AnthropicProvider) requestOptions(config StreamConfig) []option.RequestOption {
	opts := []option.RequestOption{option.WithBaseURL(p.effectiveBaseURL(config))}
	if config.APIKey != "" {
		opts = append(opts, option.WithAPIKey(config.APIKey))
	}
	if p.HTTPClient != nil {
		opts = append(opts, option.WithHTTPClient(p.HTTPClient))
	}
	for key, value := range p.requestHeaders(config) {
		opts = append(opts, option.WithHeader(key, value))
	}
	return opts
}

func (p *AnthropicProvider) effectiveBaseURL(config StreamConfig) string {
	if config.ModelConfig != nil && strings.TrimSpace(config.ModelConfig.BaseURL) != "" {
		return strings.TrimRight(config.ModelConfig.BaseURL, "/")
	}
	return strings.TrimRight(p.BaseURL, "/")
}

func (p *AnthropicProvider) requestHeaders(config StreamConfig) map[string]string {
	headers := make(map[string]string, len(p.Headers)+len(modelHeaders(config)))
	for key, value := range p.Headers {
		headers[key] = value
	}
	for key, value := range modelHeaders(config) {
		headers[key] = value
	}
	return headers
}

func (p *AnthropicProvider) providerName(config StreamConfig) string {
	if config.ModelConfig != nil && strings.TrimSpace(config.ModelConfig.Provider) != "" {
		return config.ModelConfig.Provider
	}
	if p.Provider != "" {
		return p.Provider
	}
	return "anthropic"
}

func (p *AnthropicProvider) classifyError(err error) error {
	var apiErr *anthropic.Error
	if errors.As(err, &apiErr) {
		classified := ClassifyError(apiErr.StatusCode, apiErr.RawJSON())
		if retryAfter := anthropicRetryAfter(apiErr.Response); retryAfter != nil {
			classified.RetryAfterMs = retryAfter
		}
		return classified
	}
	return &ProviderError{Network: err.Error()}
}

func anthropicToTypesMessage(message anthropic.Message, model, providerName string) types.Message {
	content := make([]types.Content, 0, len(message.Content))
	for _, block := range message.Content {
		switch block.Type {
		case "text":
			if block.Text != "" {
				content = append(content, types.TextContent(block.Text))
			}
		case "thinking":
			if block.Thinking != "" || block.Signature != "" {
				content = append(content, types.Content{Type: types.ContentTypeThinking, Thinking: block.Thinking, Signature: block.Signature})
			}
		case "redacted_thinking":
			content = append(content, types.Content{Type: types.ContentTypeThinking, Thinking: block.Data, Signature: "redacted"})
		case "tool_use":
			content = append(content, types.ToolCallContent(block.ID, block.Name, block.Input))
		}
	}
	if len(content) == 0 {
		content = append(content, types.TextContent(""))
	}
	msg := types.NewAssistantMessage(content, anthropicStopReason(message.StopReason, hasAnthropicToolUse(message.Content)))
	msg.Model = model
	msg.Provider = providerName
	msg.Usage = anthropicUsage(message.Usage)
	if msg.StopReason == types.StopReasonError && message.StopReason != "" {
		errText := "anthropic stop reason: " + string(message.StopReason)
		msg.ErrorMessage = &errText
	}
	return msg
}

func anthropicMergeUsage(base, delta types.Usage) types.Usage {
	merged := types.Usage{
		Input:      maxUint64(base.Input, delta.Input),
		Output:     maxUint64(base.Output, delta.Output),
		CacheRead:  maxUint64(base.CacheRead, delta.CacheRead),
		CacheWrite: maxUint64(base.CacheWrite, delta.CacheWrite),
	}
	merged.TotalTokens = merged.Input + merged.Output + merged.CacheRead + merged.CacheWrite
	return merged
}

func anthropicUsage(usage anthropic.Usage) types.Usage {
	mapped := types.Usage{
		Input:      uint64(maxInt64(usage.InputTokens)),
		Output:     uint64(maxInt64(usage.OutputTokens)),
		CacheRead:  uint64(maxInt64(usage.CacheReadInputTokens)),
		CacheWrite: uint64(maxInt64(usage.CacheCreationInputTokens)),
	}
	mapped.TotalTokens = mapped.Input + mapped.Output + mapped.CacheRead + mapped.CacheWrite
	return mapped
}

func anthropicDeltaUsage(usage anthropic.MessageDeltaUsage) types.Usage {
	mapped := types.Usage{
		Input:      uint64(maxInt64(usage.InputTokens)),
		Output:     uint64(maxInt64(usage.OutputTokens)),
		CacheRead:  uint64(maxInt64(usage.CacheReadInputTokens)),
		CacheWrite: uint64(maxInt64(usage.CacheCreationInputTokens)),
	}
	mapped.TotalTokens = mapped.Input + mapped.Output + mapped.CacheRead + mapped.CacheWrite
	return mapped
}

func anthropicStopReason(reason anthropic.StopReason, hasToolUse bool) types.StopReason {
	switch string(reason) {
	case "tool_use":
		return types.StopReasonToolUse
	case "max_tokens":
		return types.StopReasonLength
	case "model_context_window_exceeded":
		return types.StopReasonLength
	case "pause_turn":
		if hasToolUse {
			return types.StopReasonToolUse
		}
		return types.StopReasonStop
	case "end_turn", "stop_sequence", "":
		if hasToolUse {
			return types.StopReasonToolUse
		}
		return types.StopReasonStop
	default:
		return types.StopReasonError
	}
}

func anthropicThinkingConfig(config StreamConfig) *anthropic.ThinkingConfigParamUnion {
	if config.ThinkingLevel == types.ThinkingOff {
		return nil
	}
	maxTokens := anthropicMaxTokens(config)
	budget := 1024
	if maxTokens <= 1024 {
		return nil
	}
	switch config.ThinkingLevel {
	case types.ThinkingMedium:
		budget = 2048
	case types.ThinkingHigh:
		budget = 4096
	}
	if budget >= maxTokens {
		budget = maxTokens - 1
	}
	if budget < 1024 {
		return nil
	}
	thinking := anthropic.ThinkingConfigParamOfEnabled(int64(budget))
	return &thinking
}

func anthropicMaxTokens(config StreamConfig) int {
	if config.MaxTokens != nil && *config.MaxTokens > 0 {
		return *config.MaxTokens
	}
	if config.ModelConfig != nil && config.ModelConfig.MaxTokens > 0 {
		return config.ModelConfig.MaxTokens
	}
	return defaultAnthropicMaxTokens
}

func anthropicUserBlocks(content []types.Content) ([]anthropic.ContentBlockParamUnion, error) {
	blocks := make([]anthropic.ContentBlockParamUnion, 0, len(content))
	for _, item := range content {
		switch item.Type {
		case types.ContentTypeText:
			blocks = append(blocks, anthropic.ContentBlockParamUnion{OfText: &anthropic.TextBlockParam{Text: item.Text}})
		case types.ContentTypeImage:
			image, err := anthropicImageBlock(item)
			if err != nil {
				return nil, err
			}
			blocks = append(blocks, anthropic.ContentBlockParamUnion{OfImage: image})
		default:
			return nil, anthropicUnsupportedContentError(types.RoleUser, item.Type)
		}
	}
	return blocks, nil
}

func anthropicAssistantBlocks(content []types.Content) ([]anthropic.ContentBlockParamUnion, error) {
	blocks := make([]anthropic.ContentBlockParamUnion, 0, len(content))
	for _, item := range content {
		switch item.Type {
		case types.ContentTypeText:
			blocks = append(blocks, anthropic.ContentBlockParamUnion{OfText: &anthropic.TextBlockParam{Text: item.Text}})
		case types.ContentTypeThinking:
			blocks = append(blocks, anthropic.ContentBlockParamUnion{OfThinking: &anthropic.ThinkingBlockParam{Thinking: item.Thinking, Signature: item.Signature}})
		case types.ContentTypeToolCall:
			input, err := anthropicDecodeJSONObject(item.Arguments)
			if err != nil {
				return nil, err
			}
			blocks = append(blocks, anthropic.ContentBlockParamUnion{OfToolUse: &anthropic.ToolUseBlockParam{ID: item.ID, Name: item.Name, Input: input}})
		default:
			return nil, anthropicUnsupportedContentError(types.RoleAssistant, item.Type)
		}
	}
	return blocks, nil
}

func anthropicToolResultBlock(message types.Message) (anthropic.ContentBlockParamUnion, error) {
	if strings.TrimSpace(message.ToolCallID) == "" {
		return anthropic.ContentBlockParamUnion{}, &ProviderError{Other: "anthropic tool result requires tool call id"}
	}
	content := make([]anthropic.ToolResultBlockParamContentUnion, 0, len(message.Content))
	for _, item := range message.Content {
		switch item.Type {
		case types.ContentTypeText:
			content = append(content, anthropic.ToolResultBlockParamContentUnion{OfText: &anthropic.TextBlockParam{Text: item.Text}})
		case types.ContentTypeImage:
			image, err := anthropicImageBlock(item)
			if err != nil {
				return anthropic.ContentBlockParamUnion{}, err
			}
			content = append(content, anthropic.ToolResultBlockParamContentUnion{OfImage: image})
		default:
			return anthropic.ContentBlockParamUnion{}, anthropicUnsupportedContentError(types.RoleToolResult, item.Type)
		}
	}
	block := anthropic.ToolResultBlockParam{ToolUseID: message.ToolCallID, Content: content}
	if message.IsError {
		block.IsError = param.NewOpt(true)
	}
	return anthropic.ContentBlockParamUnion{OfToolResult: &block}, nil
}

func anthropicUnsupportedContentError(role types.MessageRole, contentType types.ContentType) error {
	return &ProviderError{Other: "unsupported anthropic " + string(role) + " content type: " + string(contentType)}
}

func anthropicToolSchema(raw json.RawMessage) (anthropic.ToolInputSchemaParam, error) {
	schema := anthropic.ToolInputSchemaParam{}
	if len(raw) == 0 {
		return schema, nil
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return schema, &ProviderError{Other: "invalid tool schema: " + err.Error()}
	}
	if properties, ok := decoded["properties"]; ok {
		schema.Properties = properties
		delete(decoded, "properties")
	}
	if required, ok := decoded["required"]; ok {
		requiredList, err := anthropicStringSlice(required)
		if err != nil {
			return schema, &ProviderError{Other: "invalid tool schema required list: " + err.Error()}
		}
		schema.Required = requiredList
		delete(decoded, "required")
	}
	delete(decoded, "type")
	if len(decoded) > 0 {
		schema.ExtraFields = decoded
	}
	return schema, nil
}

func anthropicStringSlice(v any) ([]string, error) {
	items, ok := v.([]any)
	if !ok {
		return nil, errors.New("expected array")
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		text, ok := item.(string)
		if !ok {
			return nil, errors.New("expected string")
		}
		result = append(result, text)
	}
	return result, nil
}

func anthropicDecodeJSONObject(raw json.RawMessage) (any, error) {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return map[string]any{}, nil
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, &ProviderError{Other: "invalid tool arguments: " + err.Error()}
	}
	if decoded == nil {
		return map[string]any{}, nil
	}
	if _, ok := decoded.(map[string]any); !ok {
		return nil, &ProviderError{Other: "invalid tool arguments: expected JSON object"}
	}
	return decoded, nil
}

func anthropicImageBlock(item types.Content) (*anthropic.ImageBlockParam, error) {
	mediaType, err := anthropicImageMediaType(item.MimeType)
	if err != nil {
		return nil, err
	}
	return &anthropic.ImageBlockParam{
		Source: anthropic.ImageBlockParamSourceUnion{OfBase64: &anthropic.Base64ImageSourceParam{
			Data:      item.Data,
			MediaType: mediaType,
		}},
	}, nil
}

func anthropicImageMediaType(mimeType string) (anthropic.Base64ImageSourceMediaType, error) {
	switch strings.TrimSpace(strings.ToLower(mimeType)) {
	case "image/jpeg", "image/jpg":
		return anthropic.Base64ImageSourceMediaTypeImageJPEG, nil
	case "image/png":
		return anthropic.Base64ImageSourceMediaTypeImagePNG, nil
	case "image/gif":
		return anthropic.Base64ImageSourceMediaTypeImageGIF, nil
	case "image/webp":
		return anthropic.Base64ImageSourceMediaTypeImageWebP, nil
	default:
		return "", &ProviderError{Other: "unsupported anthropic image mime type: " + mimeType}
	}
}

func anthropicContentBlockAt(message anthropic.Message, index int) *anthropic.ContentBlockUnion {
	if index < 0 || index >= len(message.Content) {
		return nil
	}
	return &message.Content[index]
}

func anthropicRetryAfter(resp *http.Response) *uint64 {
	if resp == nil {
		return nil
	}
	for _, key := range []string{"retry-after-ms", "retry-after"} {
		value := strings.TrimSpace(resp.Header.Get(key))
		if value == "" {
			continue
		}
		parsed, err := strconv.ParseUint(value, 10, 64)
		if err != nil {
			continue
		}
		if key == "retry-after" {
			parsed *= 1000
		}
		return &parsed
	}
	return nil
}

func hasAnthropicToolUse(blocks []anthropic.ContentBlockUnion) bool {
	for _, block := range blocks {
		if block.Type == "tool_use" {
			return true
		}
	}
	return false
}

func modelHeaders(config StreamConfig) map[string]string {
	if config.ModelConfig == nil || len(config.ModelConfig.Headers) == 0 {
		return nil
	}
	result := make(map[string]string, len(config.ModelConfig.Headers))
	for key, value := range config.ModelConfig.Headers {
		result[key] = value
	}
	return result
}

func maxInt64(v int64) int64 {
	if v < 0 {
		return 0
	}
	return v
}

func maxUint64(a, b uint64) uint64 {
	if a > b {
		return a
	}
	return b
}
