package agent

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/yologdev/yoagent/provider"
	"github.com/yologdev/yoagent/types"
)

const subAgentDefaultMaxTurns = 10

// SubAgentTool implements types.AgentTool, allowing a parent Agent to delegate
// a task to an isolated child AgentLoop.
type SubAgentTool struct {
	name         string
	description  string
	systemPrompt string
	tools        []types.AgentTool
	provider     provider.StreamProvider
	modelConfig  provider.ModelConfig
	maxTurns     int
}

// NewSubAgentTool creates a SubAgentTool.  Any SubAgentTool instances present
// in tools are silently filtered out to prevent unbounded recursion.
func NewSubAgentTool(
	name, description, systemPrompt string,
	tools []types.AgentTool,
	p provider.StreamProvider,
	model provider.ModelConfig,
) *SubAgentTool {
	filtered := make([]types.AgentTool, 0, len(tools))
	for _, t := range tools {
		if _, ok := t.(*SubAgentTool); !ok {
			filtered = append(filtered, t)
		}
	}
	return &SubAgentTool{
		name:         name,
		description:  description,
		systemPrompt: systemPrompt,
		tools:        filtered,
		provider:     p,
		modelConfig:  model,
		maxTurns:     subAgentDefaultMaxTurns,
	}
}

// Name returns the tool name.
func (t *SubAgentTool) Name() string { return t.name }

// Label returns a human-readable label (same as name).
func (t *SubAgentTool) Label() string { return t.name }

// Description returns the tool description.
func (t *SubAgentTool) Description() string { return t.description }

// ParametersSchema returns the JSON schema for the tool parameters.
func (t *SubAgentTool) ParametersSchema() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"task": {
				"type": "string",
				"description": "Natural language task description for the sub-agent"
			}
		},
		"required": ["task"]
	}`)
}

// Execute runs the sub-agent loop with the given task and returns the final
// assistant response as a ToolResult.  The parent context.Context is wired
// through AgentLoopConfig.RunContext so that cancellation propagates.
func (t *SubAgentTool) Execute(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error) {
	var args struct {
		Task string `json:"task"`
	}
	if err := json.Unmarshal(params, &args); err != nil {
		return types.ToolResult{}, fmt.Errorf("sub-agent %s: invalid params: %w", t.name, err)
	}
	if args.Task == "" {
		return types.ToolResult{}, fmt.Errorf("sub-agent %s: task must not be empty", t.name)
	}

	// Derive a cancellable context and wire it to the parent CancellationToken.
	// We select directly on the token's Done channel so cancellation is
	// immediate — no polling delay.
	runCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-ctx.Cancel.Done():
			cancel()
		case <-runCtx.Done():
			// already done via normal completion or defer — nothing to do
		}
	}()

	agentCtx := &types.AgentContext{
		SystemPrompt: t.systemPrompt,
		Tools:        append([]types.AgentTool{}, t.tools...),
	}

	mc := t.modelConfig
	limits := ExecutionLimits{
		MaxTurns:   t.maxTurns,
		MaxTokens:  1_000_000,
		MaxSeconds: 300,
	}

	cfg := &AgentLoopConfig{
		Provider:        t.provider,
		RunContext:      runCtx,
		Model:           mc.ID,
		ModelConfig:     &mc,
		ExecutionLimits: &limits,
	}

	loop := NewAgentLoop(agentCtx, cfg)
	loop.Start([]types.AgentMessage{
		types.LlmMessage(types.UserTextMessage(args.Task)),
	})

	var lastText string
	for event := range loop.Events() {
		// Forward progress events to the parent's OnProgress callback.
		if ctx.OnProgress != nil {
			desc := string(event.Type)
			if event.Type == types.EventMessageUpdate {
				var data types.EventData
				if err := json.Unmarshal(event.Data, &data); err == nil && data.Delta != "" {
					desc = data.Delta
				}
			}
			ctx.OnProgress(fmt.Sprintf("[sub-agent: %s] %s", t.name, desc))
		}

		if event.Type == types.EventAgentEnd {
			var data types.EventData
			if err := json.Unmarshal(event.Data, &data); err == nil {
				lastText = extractLastAssistantText(data.Messages)
			}
		}
	}

	if lastText == "" {
		lastText = "(sub-agent produced no output)"
	}
	// Surface cancellation so callers can distinguish it from genuine
	// no-output — the context is only cancelled by the watcher goroutine
	// (i.e., the parent token fired), never by defer cancel alone.
	if runCtx.Err() != nil {
		return types.ToolResult{}, fmt.Errorf("sub-agent %s: cancelled", t.name)
	}
	return types.TextToolResult(lastText), nil
}

// extractLastAssistantText returns the text content of the last assistant
// message in msgs.  It prefers ContentTypeText; if the final assistant message
// contains only thinking content it returns that instead, so thinking-only
// responses are not silently skipped.
func extractLastAssistantText(msgs []types.AgentMessage) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		m := msgs[i]
		if m.Llm == nil || m.Llm.Role != types.RoleAssistant {
			continue
		}
		var text, thinking string
		for _, c := range m.Llm.Content {
			switch c.Type {
			case types.ContentTypeText:
				text += c.Text
			case types.ContentTypeThinking:
				thinking += c.Thinking
			}
		}
		if text != "" {
			return text
		}
		if thinking != "" {
			return thinking
		}
	}
	return ""
}
