package agent

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/yologdev/yoagent/types"
)

const defaultToolOutputMaxLines = 50

// ContextConfig controls how conversation context is estimated and compacted.
type ContextConfig struct {
	MaxTokens          int
	ReservedTokens     int
	MinMessages        int
	KeepFirst          int
	KeepRecent         int
	ToolOutputMaxLines int
	Estimator          ContextEstimator
	Strategy           CompactionStrategy
}

// ContextEstimator provides approximate context sizing that is explicit and testable.
type ContextEstimator interface {
	Estimate(messages []types.AgentMessage) ContextEstimate
}

// ContextEstimate captures the tracked size of the current context.
type ContextEstimate struct {
	MessageCount      int
	EstimatedTokens   int
	BaselineTokens    int
	TrailingTokens    int
	UsesUsageBaseline bool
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

// DefaultContextEstimator uses the latest assistant usage as a baseline when available,
// then falls back to lightweight content estimation for trailing messages.
type DefaultContextEstimator struct{}

func (e DefaultContextEstimator) Estimate(messages []types.AgentMessage) ContextEstimate {
	estimate := ContextEstimate{MessageCount: len(messages)}
	if len(messages) == 0 {
		return estimate
	}

	baselineTokens, baselineIndex, ok := latestUsageBaseline(messages)
	if ok {
		trailing := 0
		for _, message := range messages[baselineIndex+1:] {
			trailing += estimateAgentMessageTokens(message)
		}
		estimate.BaselineTokens = baselineTokens
		estimate.TrailingTokens = trailing
		estimate.EstimatedTokens = baselineTokens + trailing
		estimate.UsesUsageBaseline = true
		return estimate
	}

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
	budget := effectiveContextBudget(config)
	estimate := estimator.Estimate(messages)
	report := ContextReport{Estimate: estimate, BudgetTokens: budget}
	if budget > 0 && estimate.EstimatedTokens > budget {
		report.NeedsCompaction = true
		report.OverflowTokens = estimate.EstimatedTokens - budget
	}
	return report
}

// DefaultCompaction applies pragmatic tiered compaction:
// truncate old tool output, summarize old assistant turns, then keep first/recent messages.
type DefaultCompaction struct{}

func (c DefaultCompaction) Compact(messages []types.AgentMessage, config *ContextConfig) []types.AgentMessage {
	if config == nil || len(messages) == 0 {
		return messages
	}
	budget := effectiveContextBudget(config)
	if budget <= 0 {
		return messages
	}
	if !EstimateContext(messages, config).NeedsCompaction {
		return messages
	}

	toolLines := config.ToolOutputMaxLines
	if toolLines <= 0 {
		toolLines = defaultToolOutputMaxLines
	}
	compacted := level1TruncateToolOutputs(messages, toolLines)
	if !EstimateContext(compacted, config).NeedsCompaction {
		return compacted
	}

	keepRecent := config.KeepRecent
	if keepRecent <= 0 {
		keepRecent = config.MinMessages
	}
	if keepRecent <= 0 {
		keepRecent = 1
	}
	compacted = level2SummarizeOldTurns(compacted, keepRecent)
	if !EstimateContext(compacted, config).NeedsCompaction {
		return compacted
	}

	return level3DropMiddle(compacted, config, budget)
}

func effectiveContextBudget(config *ContextConfig) int {
	if config == nil || config.MaxTokens <= 0 {
		return 0
	}
	reserved := config.ReservedTokens
	if reserved < 0 {
		reserved = 0
	}
	budget := config.MaxTokens - reserved
	if budget < 0 {
		return 0
	}
	return budget
}

func latestUsageBaseline(messages []types.AgentMessage) (tokens, index int, ok bool) {
	for i := len(messages) - 1; i >= 0; i-- {
		llm := messages[i].AsLlm()
		if llm == nil || llm.Role != types.RoleAssistant {
			continue
		}
		total := usageTotal(llm.Usage)
		if total <= 0 {
			continue
		}
		return total, i, true
	}
	return 0, 0, false
}

func usageTotal(usage types.Usage) int {
	total := usage.TotalTokens
	if total == 0 {
		total = usage.Input + usage.Output + usage.CacheRead + usage.CacheWrite
	}
	if total > math.MaxInt {
		return math.MaxInt
	}
	return int(total)
}

func level1TruncateToolOutputs(messages []types.AgentMessage, maxLines int) []types.AgentMessage {
	if maxLines <= 0 {
		return append([]types.AgentMessage(nil), messages...)
	}
	result := make([]types.AgentMessage, 0, len(messages))
	for _, message := range messages {
		llm := message.AsLlm()
		if llm == nil || llm.Role != types.RoleToolResult {
			result = append(result, message)
			continue
		}
		clone := *llm
		clone.Content = make([]types.Content, 0, len(llm.Content))
		for _, content := range llm.Content {
			updated := content
			if content.Type == types.ContentTypeText {
				updated.Text = truncateTextHeadTail(content.Text, maxLines)
			}
			clone.Content = append(clone.Content, updated)
		}
		result = append(result, types.LlmMessage(clone))
	}
	return result
}

func truncateTextHeadTail(text string, maxLines int) string {
	if maxLines <= 0 {
		return text
	}
	lines := strings.Split(text, "\n")
	if len(lines) <= maxLines {
		return text
	}
	head := maxLines / 2
	tail := maxLines - head
	if head == 0 {
		head = 1
		tail = maxLines - head
	}
	if tail <= 0 {
		tail = 1
	}
	if head+tail > len(lines) {
		return text
	}
	omitted := len(lines) - head - tail
	var b strings.Builder
	b.WriteString(strings.Join(lines[:head], "\n"))
	fmt.Fprintf(&b, "\n\n[... %d lines truncated ...]\n\n", omitted)
	b.WriteString(strings.Join(lines[len(lines)-tail:], "\n"))
	return b.String()
}

func level2SummarizeOldTurns(messages []types.AgentMessage, keepRecent int) []types.AgentMessage {
	if keepRecent <= 0 || len(messages) <= keepRecent {
		return append([]types.AgentMessage(nil), messages...)
	}

	boundary := len(messages) - keepRecent
	result := make([]types.AgentMessage, 0, len(messages))
	for i := 0; i < boundary; i++ {
		llm := messages[i].AsLlm()
		if llm == nil {
			result = append(result, messages[i])
			continue
		}

		switch llm.Role {
		case types.RoleAssistant:
			result = append(result, types.LlmMessage(summaryMessage(summarizeAssistantMessage(*llm))))
			for i+1 < boundary {
				next := messages[i+1].AsLlm()
				if next == nil || next.Role != types.RoleToolResult {
					break
				}
				i++
			}
		case types.RoleToolResult:
			continue
		default:
			result = append(result, messages[i])
		}
	}
	result = append(result, messages[boundary:]...)
	return result
}

func summarizeAssistantMessage(message types.Message) string {
	textParts := make([]string, 0, len(message.Content))
	toolCount := 0
	for _, content := range message.Content {
		switch content.Type {
		case types.ContentTypeText:
			trimmed := strings.TrimSpace(content.Text)
			if trimmed != "" && len(trimmed) <= 200 {
				textParts = append(textParts, trimmed)
			}
		case types.ContentTypeToolCall:
			toolCount++
		}
	}
	if len(textParts) > 0 {
		return strings.Join(textParts, " ")
	}
	if toolCount > 0 {
		return fmt.Sprintf("[Assistant used %d tool(s)]", toolCount)
	}
	return "[Assistant response]"
}

func summaryMessage(summary string) types.Message {
	return types.UserTextMessage("[Summary] " + summary)
}

func level3DropMiddle(messages []types.AgentMessage, config *ContextConfig, budget int) []types.AgentMessage {
	if len(messages) == 0 || budget <= 0 {
		return messages
	}
	keepFirst := config.KeepFirst
	if keepFirst < 0 {
		keepFirst = 0
	}
	keepRecent := config.KeepRecent
	if keepRecent <= 0 {
		keepRecent = config.MinMessages
	}
	if keepRecent <= 0 {
		keepRecent = 1
	}

	length := len(messages)
	firstEnd := keepFirst
	if firstEnd > length {
		firstEnd = length
	}
	recentStart := length - keepRecent
	if recentStart < 0 {
		recentStart = 0
	}
	if firstEnd >= recentStart {
		return keepWithinBudget(messages, budget)
	}

	removed := recentStart - firstEnd
	marker := contextCompactedMarker(fmt.Sprintf("[Context compacted: %d messages removed to fit context window]", removed))

	result := make([]types.AgentMessage, 0, firstEnd+1+(length-recentStart))
	result = append(result, messages[:firstEnd]...)
	result = append(result, marker)
	result = append(result, messages[recentStart:]...)
	if EstimateContext(result, config).NeedsCompaction {
		return keepWithinBudget(result, budget)
	}
	return result
}

func keepWithinBudget(messages []types.AgentMessage, budget int) []types.AgentMessage {
	if len(messages) == 0 || budget <= 0 {
		return messages
	}

	retained := make([]types.AgentMessage, 0, len(messages))
	remaining := budget
	for i := len(messages) - 1; i >= 0; i-- {
		tokens := estimateAgentMessageTokens(messages[i])
		if tokens > remaining {
			break
		}
		remaining -= tokens
		retained = append(retained, messages[i])
	}
	for i, j := 0, len(retained)-1; i < j; i, j = i+1, j-1 {
		retained[i], retained[j] = retained[j], retained[i]
	}
	removed := len(messages) - len(retained)
	if removed <= 0 {
		return retained
	}

	marker := contextCompactedMarker(fmt.Sprintf("[Context compacted: %d messages removed]", removed))
	markerTokens := estimateAgentMessageTokens(marker)
	if markerTokens >= budget {
		return retained
	}
	for len(retained) > 0 && markerTokens+estimateSliceTokens(retained) > budget {
		retained = retained[1:]
	}
	return append([]types.AgentMessage{marker}, retained...)
}

func contextCompactedMarker(text string) types.AgentMessage {
	return types.LlmMessage(types.UserTextMessage(text))
}

func estimateSliceTokens(messages []types.AgentMessage) int {
	total := 0
	for _, message := range messages {
		total += estimateAgentMessageTokens(message)
	}
	return total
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
		// tokens = clamp(len(base64Data) * 3 / 4 / 750, 85, 16000)
		dataLen := len(content.Data)
		rawTokens := float64(dataLen) * 3 / 4 / 750
		tokens += clamp(rawTokens, 85, 16000)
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

func clamp(value, min, max float64) int {
	if value < min {
		return int(min)
	}
	if value > max {
		return int(max)
	}
	return int(value)
}
