package types

import (
	"encoding/json"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Content types
// ---------------------------------------------------------------------------

type ContentType string

const (
	ContentTypeText     ContentType = "text"
	ContentTypeImage    ContentType = "image"
	ContentTypeThinking ContentType = "thinking"
	ContentTypeToolCall ContentType = "toolCall"
)

// Content represents the content of a message
type Content struct {
	Type ContentType `json:"type"`
	// For Text
	Text string `json:"text,omitempty"`
	// For Image
	Data     string `json:"data,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
	// For Thinking
	Thinking  string `json:"thinking,omitempty"`
	Signature string `json:"signature,omitempty"`
	// For ToolCall
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
}

func TextContent(text string) Content {
	return Content{Type: ContentTypeText, Text: text}
}

func ImageContent(data, mimeType string) Content {
	return Content{Type: ContentTypeImage, Data: data, MimeType: mimeType}
}

func ThinkingContent(thinking string) Content {
	return Content{Type: ContentTypeThinking, Thinking: thinking}
}

func ToolCallContent(id, name string, args json.RawMessage) Content {
	return Content{Type: ContentTypeToolCall, ID: id, Name: name, Arguments: args}
}

// ---------------------------------------------------------------------------
// Messages
// ---------------------------------------------------------------------------

type MessageRole string

const (
	RoleUser       MessageRole = "user"
	RoleAssistant  MessageRole = "assistant"
	RoleToolResult MessageRole = "toolResult"
)

// Message represents a conversation message
type Message struct {
	Role         MessageRole `json:"role"`
	Content      []Content   `json:"content"`
	StopReason   StopReason  `json:"stopReason,omitempty"`
	Model        string      `json:"model,omitempty"`
	Provider     string      `json:"provider,omitempty"`
	Usage        Usage       `json:"usage,omitempty"`
	Timestamp    int64       `json:"timestamp"`
	ErrorMessage *string     `json:"errorMessage,omitempty"`
	ToolCallID   string      `json:"toolCallId,omitempty"`
	ToolName     string      `json:"toolName,omitempty"`
	IsError      bool        `json:"isError,omitempty"`
}

func NewUserMessage(content []Content) Message {
	return Message{
		Role:      RoleUser,
		Content:   content,
		Timestamp: nowMillis(),
	}
}

func UserTextMessage(text string) Message {
	return NewUserMessage([]Content{TextContent(text)})
}

func NewAssistantMessage(content []Content, stopReason StopReason) Message {
	return Message{
		Role:       RoleAssistant,
		Content:    content,
		StopReason: stopReason,
		Timestamp:  nowMillis(),
	}
}

func NewToolResultMessage(toolCallID, toolName string, content []Content, isError bool) Message {
	return Message{
		Role:       RoleToolResult,
		Content:    content,
		ToolCallID: toolCallID,
		ToolName:   toolName,
		IsError:    isError,
		Timestamp:  nowMillis(),
	}
}

func (m *Message) RoleString() string {
	return string(m.Role)
}

// IsContextOverflow checks if this assistant message represents a context overflow error
func (m *Message) IsContextOverflow() bool {
	if m.Role != RoleAssistant {
		return false
	}
	if m.StopReason != StopReasonError {
		return false
	}
	if m.ErrorMessage == nil {
		return false
	}
	return IsContextOverflowMessage(*m.ErrorMessage)
}

// ---------------------------------------------------------------------------
// AgentMessage — LLM messages + extensible custom types
// ---------------------------------------------------------------------------

// ExtensionMessage represents a custom app-specific message
type ExtensionMessage struct {
	Role string          `json:"role"`
	Kind string          `json:"kind"`
	Data json.RawMessage `json:"data"`
}

func NewExtensionMessage(kind string, data interface{}) ExtensionMessage {
	dataBytes, _ := json.Marshal(data)
	return ExtensionMessage{
		Role: "extension",
		Kind: kind,
		Data: dataBytes,
	}
}

// AgentMessage wraps either an LLM message or an extension message
type AgentMessage struct {
	Llm       *Message
	Extension *ExtensionMessage
}

type legacyAgentMessage struct {
	Llm       *Message          `json:"Llm,omitempty"`
	Extension *ExtensionMessage `json:"Extension,omitempty"`
}

func (am AgentMessage) MarshalJSON() ([]byte, error) {
	if am.Llm != nil {
		return json.Marshal(am.Llm)
	}
	if am.Extension != nil {
		return json.Marshal(am.Extension)
	}
	return []byte("null"), nil
}

func (am *AgentMessage) UnmarshalJSON(data []byte) error {
	var legacy legacyAgentMessage
	if err := json.Unmarshal(data, &legacy); err == nil && (legacy.Llm != nil || legacy.Extension != nil) {
		am.Llm = legacy.Llm
		am.Extension = legacy.Extension
		return nil
	}

	var envelope struct {
		Role string `json:"role"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}

	switch envelope.Role {
	case "extension":
		var extension ExtensionMessage
		if err := json.Unmarshal(data, &extension); err != nil {
			return err
		}
		am.Llm = nil
		am.Extension = &extension
	default:
		var message Message
		if err := json.Unmarshal(data, &message); err != nil {
			return err
		}
		am.Llm = &message
		am.Extension = nil
	}

	return nil
}

func (am *AgentMessage) Role() string {
	if am.Llm != nil {
		return am.Llm.RoleString()
	}
	if am.Extension != nil {
		return am.Extension.Role
	}
	return ""
}

func (am *AgentMessage) AsLlm() *Message {
	return am.Llm
}

func LlmMessage(m Message) AgentMessage {
	return AgentMessage{Llm: &m}
}

func ExtensionMessageAM(em ExtensionMessage) AgentMessage {
	return AgentMessage{Extension: &em}
}

// ---------------------------------------------------------------------------
// Stop reasons & usage
// ---------------------------------------------------------------------------

type StopReason string

const (
	StopReasonStop    StopReason = "stop"
	StopReasonLength  StopReason = "length"
	StopReasonToolUse StopReason = "toolUse"
	StopReasonError   StopReason = "error"
	StopReasonAborted StopReason = "aborted"
)

func (s StopReason) String() string {
	return string(s)
}

// Usage tracks token usage
type Usage struct {
	Input       uint64 `json:"input"`
	Output      uint64 `json:"output"`
	CacheRead   uint64 `json:"cacheRead,omitempty"`
	CacheWrite  uint64 `json:"cacheWrite,omitempty"`
	TotalTokens uint64 `json:"totalTokens,omitempty"`
}

func (u *Usage) CacheHitRate() float64 {
	totalInput := u.Input + u.CacheRead + u.CacheWrite
	if totalInput == 0 {
		return 0.0
	}
	return float64(u.CacheRead) / float64(totalInput)
}

// ---------------------------------------------------------------------------
// Cache configuration
// ---------------------------------------------------------------------------

type CacheStrategy string

const (
	CacheStrategyAuto     CacheStrategy = "auto"
	CacheStrategyDisabled CacheStrategy = "disabled"
	CacheStrategyManual   CacheStrategy = "manual"
)

// CacheConfig controls prompt caching behavior
type CacheConfig struct {
	Enabled  bool               `json:"enabled"`
	Strategy CacheStrategy      `json:"strategy"`
	Manual   *ManualCacheConfig `json:"manual,omitempty"`
}

// ManualCacheConfig defines which parts of the prompt should use cache breakpoints
type ManualCacheConfig struct {
	CacheSystem   bool `json:"cacheSystem"`
	CacheTools    bool `json:"cacheTools"`
	CacheMessages bool `json:"cacheMessages"`
}

func DefaultCacheConfig() CacheConfig {
	return CacheConfig{
		Enabled:  true,
		Strategy: CacheStrategyAuto,
	}
}

// ---------------------------------------------------------------------------
// Tool execution strategy
// ---------------------------------------------------------------------------

type ToolExecutionStrategyType string

const (
	ToolExecutionSequential ToolExecutionStrategyType = "sequential"
	ToolExecutionParallel   ToolExecutionStrategyType = "parallel"
	ToolExecutionBatched    ToolExecutionStrategyType = "batched"
)

type ToolExecutionStrategy struct {
	Type ToolExecutionStrategyType `json:"type"`
	Size int                       `json:"size,omitempty"` // For Batched
}

func DefaultToolExecutionStrategy() ToolExecutionStrategy {
	return ToolExecutionStrategy{Type: ToolExecutionParallel}
}

// ---------------------------------------------------------------------------
// Thinking level
// ---------------------------------------------------------------------------

type ThinkingLevel string

const (
	ThinkingOff     ThinkingLevel = "off"
	ThinkingMinimal ThinkingLevel = "minimal"
	ThinkingLow     ThinkingLevel = "low"
	ThinkingMedium  ThinkingLevel = "medium"
	ThinkingHigh    ThinkingLevel = "high"
)

// ---------------------------------------------------------------------------
// Tool definition
// ---------------------------------------------------------------------------

type ToolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

// ToolResult represents the result of tool execution
type ToolResult struct {
	Content []Content       `json:"content"`
	Details json.RawMessage `json:"details,omitempty"`
}

func NewToolResult(content []Content) ToolResult {
	return ToolResult{Content: content}
}

func TextToolResult(text string) ToolResult {
	return ToolResult{Content: []Content{TextContent(text)}}
}

func ErrorToolResult(err string) ToolResult {
	return ToolResult{Content: []Content{TextContent(err)}}
}

// ToolError represents a tool execution error
type ToolError struct {
	Failed    string
	NotFound  string
	Invalid   string
	Cancelled bool
}

func (e *ToolError) Error() string {
	if e.Failed != "" {
		return e.Failed
	}
	if e.NotFound != "" {
		return "Tool not found: " + e.NotFound
	}
	if e.Invalid != "" {
		return "Invalid arguments: " + e.Invalid
	}
	if e.Cancelled {
		return "Cancelled"
	}
	return "Unknown error"
}

func NewToolNotFoundError(name string) *ToolError {
	return &ToolError{NotFound: name}
}

func NewToolInvalidArgsError(msg string) *ToolError {
	return &ToolError{Invalid: msg}
}

func NewToolFailedError(msg string) *ToolError {
	return &ToolError{Failed: msg}
}

// ToolContext provides per-invocation context for tool execution
type ToolContext struct {
	ToolCallID string
	ToolName   string
	Cancel     CancellationToken
	OnUpdate   func(ToolResult)
	OnProgress func(string)
}

type CancellationToken struct {
	cancel chan struct{}
}

func NewCancellationToken() CancellationToken {
	return CancellationToken{cancel: make(chan struct{}, 1)}
}

func (t *CancellationToken) IsCancelled() bool {
	select {
	case <-t.cancel:
		return true
	default:
		return false
	}
}

func (t *CancellationToken) Cancel() {
	select {
	case t.cancel <- struct{}{}:
	default:
	}
}

// Done returns a channel that is closed (or receives) when the token is
// cancelled.  Unlike IsCancelled, receiving from Done is non-destructive
// only when used in a select alongside other cases — callers must not drain
// the channel manually.
func (t *CancellationToken) Done() <-chan struct{} {
	return t.cancel
}

// ---------------------------------------------------------------------------
// Agent events (for streaming UI updates)
// ---------------------------------------------------------------------------

type EventType string

const (
	EventAgentStart          EventType = "agentStart"
	EventAgentEnd            EventType = "agentEnd"
	EventTurnStart           EventType = "turnStart"
	EventTurnEnd             EventType = "turnEnd"
	EventMessageStart        EventType = "messageStart"
	EventMessageUpdate       EventType = "messageUpdate"
	EventMessageEnd          EventType = "messageEnd"
	EventToolExecutionStart  EventType = "toolExecutionStart"
	EventToolExecutionUpdate EventType = "toolExecutionUpdate"
	EventToolExecutionEnd    EventType = "toolExecutionEnd"
	EventProgressMessage     EventType = "progressMessage"
	EventInputRejected       EventType = "inputRejected"
)

type StreamDeltaType string

const (
	StreamDeltaText     StreamDeltaType = "text"
	StreamDeltaThinking StreamDeltaType = "thinking"
	StreamDeltaToolCall StreamDeltaType = "toolCallDelta"
)

// AgentEvent represents an event emitted during agent execution
type AgentEvent struct {
	Type      EventType       `json:"type"`
	Timestamp time.Time       `json:"timestamp"`
	Turn      int             `json:"turn"`
	Data      json.RawMessage `json:"data,omitempty"`
}

// Event helpers
type EventData struct {
	Prompt        string          `json:"prompt,omitempty"`
	Turn          int             `json:"turn,omitempty"`
	Message       *AgentMessage   `json:"message,omitempty"`
	Delta         string          `json:"delta,omitempty"`
	DeltaType     StreamDeltaType `json:"deltaType,omitempty"`
	ToolCallID    string          `json:"toolCallId,omitempty"`
	ToolName      string          `json:"toolName,omitempty"`
	Args          json.RawMessage `json:"args,omitempty"`
	PartialResult *ToolResult     `json:"partialResult,omitempty"`
	Result        *ToolResult     `json:"result,omitempty"`
	IsError       bool            `json:"isError,omitempty"`
	Text          string          `json:"text,omitempty"`
	Reason        string          `json:"reason,omitempty"`
	Messages      []AgentMessage  `json:"messages,omitempty"`
	ToolResults   []Message       `json:"toolResults,omitempty"`
}

func (e *AgentEvent) SetData(data EventData) {
	bytes, _ := json.Marshal(data)
	e.Data = bytes
}

// ---------------------------------------------------------------------------
// Agent context (passed to the loop)
// ---------------------------------------------------------------------------

type AgentContext struct {
	SystemPrompt string
	Messages     []AgentMessage
	Tools        []AgentTool
}

// AgentTool is the tool interface (same as provider.AgentTool)
type AgentTool interface {
	Name() string
	Label() string
	Description() string
	ParametersSchema() json.RawMessage
	Execute(params json.RawMessage, ctx ToolContext) (ToolResult, error)
}

// ---------------------------------------------------------------------------
// Input filtering
// ---------------------------------------------------------------------------

type FilterResultType string

const (
	FilterPass   FilterResultType = "pass"
	FilterWarn   FilterResultType = "warn"
	FilterReject FilterResultType = "reject"
)

type FilterResult struct {
	Type    FilterResultType
	Message string
}

// InputFilter filters user input before LLM calls
type InputFilter interface {
	Filter(text string) FilterResult
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func nowMillis() int64 {
	return time.Now().UnixMilli()
}

func NowMillis() int64 {
	return nowMillis()
}

func Now() time.Time {
	return time.Now()
}

func (s StopReason) MarshalJSON() ([]byte, error) {
	return json.Marshal(s.String())
}

// Provider error phrases for context overflow detection
var OverflowPhrases = []string{
	"prompt is too long",
	"input is too long",
	"exceeds the context window",
	"exceeds the maximum",
	"maximum prompt length",
	"reduce the length of the messages",
	"maximum context length",
	"exceeds the limit of",
	"exceeds the available context size",
	"greater than the context length",
	"context window exceeds limit",
	"context length exceeded",
	"too many tokens",
	"token limit exceeded",
}

func IsContextOverflowMessage(msg string) bool {
	lower := strings.ToLower(msg)
	for _, phrase := range OverflowPhrases {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	return false
}
