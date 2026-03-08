package provider

import (
	"context"
	"encoding/json"

	"github.com/yologdev/yoagent/types"
)

// ---------------------------------------------------------------------------
// Stream events and config
// ---------------------------------------------------------------------------

type StreamEventType string

const (
	StreamEventStart         StreamEventType = "start"
	StreamEventTextDelta     StreamEventType = "textDelta"
	StreamEventThinkingDelta StreamEventType = "thinkingDelta"
	StreamEventToolCallStart StreamEventType = "toolCallStart"
	StreamEventToolCallDelta StreamEventType = "toolCallDelta"
	StreamEventToolCallEnd   StreamEventType = "toolCallEnd"
	StreamEventDone          StreamEventType = "done"
	StreamEventError         StreamEventType = "error"
)

// StreamEvent represents an event during LLM streaming
type StreamEvent struct {
	Type         StreamEventType
	ContentIndex int
	Delta        string
	ID           string
	Name         string
	Message      *types.Message
}

// StreamConfig configuration for a streaming LLM call
type StreamConfig struct {
	Model         string
	SystemPrompt  string
	Messages      []types.Message
	Tools         []types.ToolDefinition
	ThinkingLevel types.ThinkingLevel
	APIKey        string
	MaxTokens     *int
	Temperature   *float32
	ModelConfig   *ModelConfig
	CacheConfig   types.CacheConfig
}

// ---------------------------------------------------------------------------
// Provider interface
// ---------------------------------------------------------------------------

// StreamProvider is the core provider trait
type StreamProvider interface {
	Stream(ctx context.Context, config StreamConfig, events chan<- StreamEvent) error
}

// ProviderError provider error types
type ProviderError struct {
	Api             string
	Network         string
	Auth            string
	RateLimited     bool
	RetryAfterMs    *uint64
	ContextOverflow bool
	Message         string
	Cancelled       bool
	Other           string
}

func (e *ProviderError) Error() string {
	if e.Api != "" {
		return "API error: " + e.Api
	}
	if e.Network != "" {
		return "Network error: " + e.Network
	}
	if e.Auth != "" {
		return "Auth error: " + e.Auth
	}
	if e.RateLimited {
		return "Rate limited"
	}
	if e.ContextOverflow {
		return "Context overflow: " + e.Message
	}
	if e.Cancelled {
		return "Cancelled"
	}
	if e.Other != "" {
		return e.Other
	}
	return "Unknown error"
}

func (e *ProviderError) IsRetryable() bool {
	return e.Network != "" || e.RateLimited
}

func (e *ProviderError) RetryAfter() *uint64 {
	return e.RetryAfterMs
}

// ClassifyError classify HTTP error into ProviderError
func ClassifyError(status int, message string) *ProviderError {
	if IsContextOverflow(status, message) {
		return &ProviderError{ContextOverflow: true, Message: message}
	}
	if status == 429 {
		return &ProviderError{RateLimited: true}
	}
	if status == 401 || status == 403 {
		return &ProviderError{Auth: message}
	}
	if status >= 500 {
		return &ProviderError{Network: message}
	}
	return &ProviderError{Api: message}
}

func IsContextOverflow(status int, message string) bool {
	// Some providers return 400/413 with empty body on overflow
	if (status == 400 || status == 413) && message == "" {
		return true
	}
	return types.IsContextOverflowMessage(message)
}

// ---------------------------------------------------------------------------
// Tool interface
// ---------------------------------------------------------------------------

// ToolCallback is the function type for tool execution
type ToolCallback func(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error)

// AgentTool interface for tools
type AgentTool interface {
	Name() string
	Label() string
	Description() string
	ParametersSchema() json.RawMessage
	Execute(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error)
}

// BaseTool provides common functionality for tools
type BaseTool struct {
	NameVal        string
	LabelVal       string
	DescriptionVal string
	Parameters     json.RawMessage
	Func           ToolCallback
}

func (t *BaseTool) Name() string                      { return t.NameVal }
func (t *BaseTool) Label() string                     { return t.LabelVal }
func (t *BaseTool) Description() string               { return t.DescriptionVal }
func (t *BaseTool) ParametersSchema() json.RawMessage { return t.Parameters }
func (t *BaseTool) Execute(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error) {
	return t.Func(params, ctx)
}

// NewTool creates a new tool
func NewTool(name, label, description string, params json.RawMessage, fn ToolCallback) AgentTool {
	return &BaseTool{
		NameVal:        name,
		LabelVal:       label,
		DescriptionVal: description,
		Parameters:     params,
		Func:           fn,
	}
}
