package agent

import (
	"encoding/json"
	"math"

	"github.com/yologdev/yoagent/types"
)

// ContextConfig controls how conversation context is estimated and compacted.
type ContextConfig struct {
	MaxTokens   int
	MinMessages int
	Estimator   ContextEstimator
	Strategy    CompactionStrategy
}

// ContextEstimator provides approximate context sizing that is explicit and testable.
type ContextEstimator interface {
	Estimate(messages []types.AgentMessage) ContextEstimate
}

// ContextEstimate captures the tracked size of the current context.
type ContextEstimate struct {
	MessageCount    int
	EstimatedTokens int
}

// ContextReport summarizes current budget pressure for a message slice.
type ContextReport struct {
	Estimate        ContextEstimate
	BudgetTokens    int
	NeedsCompaction bool
	OverflowTokens  int
}

// CompactionStrategy applies a context budget policy to conversation messages.
type CompactionStrategy interface {
	Compact(messages []types.AgentMessage, config *ContextConfig) []types.AgentMessage
}

// DefaultContextEstimator uses a lightweight heuristic instead of provider-accurate accounting.
type DefaultContextEstimator struct{}

func (e DefaultContextEstimator) Estimate(messages []types.AgentMessage) ContextEstimate {
	estimate := ContextEstimate{MessageCount: len(messages)}
	for _, message := range messages {
		estimate.EstimatedTokens += estimateAgentMessageTokens(message)
	}
	return estimate
}

// EstimateContext reports current context size and whether it exceeds the configured budget.
func EstimateContext(messages []types.AgentMessage, config *ContextConfig) ContextReport {
	if config == nil {
		return ContextReport{}
	}
	estimator := config.Estimator
	if estimator == nil {
		estimator = DefaultContextEstimator{}
	}
	estimate := estimator.Estimate(messages)
	report := ContextReport{Estimate: estimate, BudgetTokens: config.MaxTokens}
	if config.MaxTokens > 0 && estimate.EstimatedTokens > config.MaxTokens {
		report.NeedsCompaction = true
		report.OverflowTokens = estimate.EstimatedTokens - config.MaxTokens
	}
	return report
}

// DefaultCompaction keeps the newest messages that fit inside the configured estimated budget.
type DefaultCompaction struct{}

func (c DefaultCompaction) Compact(messages []types.AgentMessage, config *ContextConfig) []types.AgentMessage {
	if config == nil || len(messages) == 0 {
		return messages
	}
	report := EstimateContext(messages, config)
	if !report.NeedsCompaction {
		return messages
	}
	minMessages := config.MinMessages
	if minMessages <= 0 {
		minMessages = 1
	}
	if minMessages >= len(messages) {
		return messages
	}
	compacted := append([]types.AgentMessage(nil), messages...)
	for len(compacted) > minMessages {
		report = EstimateContext(compacted, config)
		if !report.NeedsCompaction {
			break
		}
		compacted = compacted[1:]
	}
	return compacted
}

func estimateAgentMessageTokens(message types.AgentMessage) int {
	if llm := message.AsLlm(); llm != nil {
		return estimateLlmMessageTokens(*llm)
	}
	if message.Extension != nil {
		return 6 + estimateStringTokens(message.Extension.Role) + estimateStringTokens(message.Extension.Kind) + estimateStringTokens(string(message.Extension.Data))
	}
	return 0
}

func estimateLlmMessageTokens(message types.Message) int {
	tokens := 6 + estimateStringTokens(message.RoleString())
	for _, content := range message.Content {
		tokens += estimateContentTokens(content)
	}
	if message.ToolCallID != "" {
		tokens += estimateStringTokens(message.ToolCallID)
	}
	if message.ToolName != "" {
		tokens += estimateStringTokens(message.ToolName)
	}
	if message.ErrorMessage != nil {
		tokens += estimateStringTokens(*message.ErrorMessage)
	}
	return tokens
}

func estimateContentTokens(content types.Content) int {
	tokens := 2 + estimateStringTokens(string(content.Type))
	switch content.Type {
	case types.ContentTypeText:
		tokens += estimateStringTokens(content.Text)
	case types.ContentTypeImage:
		tokens += estimateStringTokens(content.Data) + estimateStringTokens(content.MimeType)
	case types.ContentTypeThinking:
		tokens += estimateStringTokens(content.Thinking) + estimateStringTokens(content.Signature)
	case types.ContentTypeToolCall:
		tokens += estimateStringTokens(content.ID) + estimateStringTokens(content.Name) + estimateStringTokens(string(content.Arguments))
	default:
		data, _ := json.Marshal(content)
		tokens += estimateStringTokens(string(data))
	}
	return tokens
}

func estimateStringTokens(value string) int {
	if value == "" {
		return 0
	}
	return int(math.Ceil(float64(len(value)) / 4.0))
}
