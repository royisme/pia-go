package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/yologdev/yoagent/provider"
	"github.com/yologdev/yoagent/types"
	"golang.org/x/sync/errgroup"
)

type partialToolCallState struct {
	ID            string
	Name          string
	ArgumentsText string
}

type ConvertToLlmFn func([]types.AgentMessage) []types.Message
type TransformContextFn func([]types.AgentMessage) []types.AgentMessage
type GetMessagesFn func() []types.AgentMessage
type BeforeTurnFn func([]types.AgentMessage, int) bool
type AfterTurnFn func([]types.AgentMessage, types.Usage)
type OnErrorFn func(string)

// AgentLoopConfig configuration for the agent loop
type AgentLoopConfig struct {
	Provider            provider.StreamProvider
	RunContext          context.Context
	Model               string
	APIKey              string
	ThinkingLevel       types.ThinkingLevel
	MaxTokens           *int
	Temperature         *float32
	ModelConfig         *provider.ModelConfig
	ConvertToLlm        ConvertToLlmFn
	TransformContext    TransformContextFn
	GetSteeringMessages GetMessagesFn
	GetFollowUpMessages GetMessagesFn
	ContextConfig       *ContextConfig
	CompactionStrategy  CompactionStrategy
	ExecutionLimits     *ExecutionLimits
	CacheConfig         types.CacheConfig
	ToolExecution       types.ToolExecutionStrategy
	RetryConfig         RetryConfig
	BeforeTurn          BeforeTurnFn
	AfterTurn           AfterTurnFn
	OnError             OnErrorFn
	InputFilters        []types.InputFilter
}

// AgentLoop represents a running agent loop
type AgentLoop struct {
	context *types.AgentContext
	config  *AgentLoopConfig
	events  chan types.AgentEvent
	cancel  context.CancelFunc
}

// NewAgentLoop creates a new agent loop
func NewAgentLoop(ctx *types.AgentContext, config *AgentLoopConfig) *AgentLoop {
	return &AgentLoop{
		context: ctx,
		config:  config,
		events:  make(chan types.AgentEvent, 100),
	}
}

// Events returns the event channel
func (l *AgentLoop) Events() <-chan types.AgentEvent {
	return l.events
}

// Start starts the agent loop with new prompts
func (l *AgentLoop) Start(prompts []types.AgentMessage) {
	go l.run(prompts)
}

func (l *AgentLoop) run(prompts []types.AgentMessage) {
	defer close(l.events)

	baseCtx := l.config.RunContext
	if baseCtx == nil {
		baseCtx = context.Background()
	}

	ctx, cancel := context.WithCancel(baseCtx)
	l.cancel = cancel
	defer cancel()

	resumeOnly := len(prompts) == 0

	if !resumeOnly {
		prompts = l.applyInputFilters(prompts)
		if len(prompts) == 0 {
			return
		}

		l.context.Messages = append(l.context.Messages, prompts...)

		l.emit(types.EventAgentStart, types.EventData{Prompt: "prompts added"})
	} else if len(l.context.Messages) == 0 {
		return
	} else {
		l.emit(types.EventAgentStart, types.EventData{Prompt: "resume"})
	}

	turnNumber := 0
	var tracker *ExecutionTracker
	if l.config.ExecutionLimits != nil {
		tracker = NewExecutionTracker(*l.config.ExecutionLimits)
	}

	var pending []types.AgentMessage

	// Main loop
	for {
		select {
		case <-ctx.Done():
			l.emit(types.EventAgentEnd, types.EventData{Messages: l.context.Messages})
			return
		default:
		}

		// Get steering messages unless a prior outer-loop carryover exists.
		if len(pending) == 0 {
			pending = l.getSteeringMessages()
			if len(pending) == 0 && resumeOnly {
				pending = l.getFollowUpMessages()
			}
			resumeOnly = false
		}

		// Inner loop
		hasToolCalls := false
		for {
			select {
			case <-ctx.Done():
				l.emit(types.EventAgentEnd, types.EventData{Messages: l.context.Messages})
				return
			default:
			}

			// Inject pending messages
			injectedPending := len(pending) > 0
			for _, msg := range pending {
				l.context.Messages = append(l.context.Messages, msg)
				l.emitMsg(types.EventMessageStart, msg)
				l.emitMsg(types.EventMessageEnd, msg)
			}
			pending = nil
			if injectedPending {
				hasToolCalls = false
			}

			// Check execution limits
			if tracker != nil {
				if reason := tracker.CheckLimits(); reason != "" {
					log.Printf("Execution limit reached: %s", reason)
					msg := types.UserTextMessage(fmt.Sprintf("[Agent stopped: %s]", reason))
					l.context.Messages = append(l.context.Messages, types.LlmMessage(msg))
					l.emitMsg(types.EventMessageStart, types.LlmMessage(msg))
					l.emitMsg(types.EventMessageEnd, types.LlmMessage(msg))
					l.emit(types.EventAgentEnd, types.EventData{Messages: l.context.Messages})
					return
				}
			}

			// before_turn callback
			if l.config.BeforeTurn != nil {
				if !l.config.BeforeTurn(l.context.Messages, turnNumber) {
					return
				}
			}
			turnNumber++

			// Context compaction
			if l.config.ContextConfig != nil {
				strategy := l.config.CompactionStrategy
				if strategy == nil && l.config.ContextConfig != nil {
					strategy = l.config.ContextConfig.Strategy
				}
				if strategy == nil {
					strategy = DefaultCompaction{}
				}
				l.context.Messages = strategy.Compact(l.context.Messages, l.config.ContextConfig)
			}

			l.emit(types.EventTurnStart, types.EventData{Turn: turnNumber})

			// Stream assistant response
			message, err := l.streamAssistantResponse(ctx)
			if err != nil {
				log.Printf("Provider error: %v", err)
				stopReason := types.StopReasonError
				if isCancelledError(err) || ctx.Err() != nil {
					stopReason = types.StopReasonAborted
				}
				msg := types.NewAssistantMessage(
					[]types.Content{types.TextContent("")},
					stopReason,
				)
				msg.Model = l.config.Model
				msg.Provider = "unknown"
				errMsg := err.Error()
				msg.ErrorMessage = &errMsg
				message = &msg
			}

			// Add message to context
			agentMsg := types.LlmMessage(*message)
			l.context.Messages = append(l.context.Messages, agentMsg)

			// Check for error/abort
			if message.StopReason == types.StopReasonError || message.StopReason == types.StopReasonAborted {
				if message.StopReason == types.StopReasonError && l.config.OnError != nil {
					l.config.OnError(msgOrDefault(message.ErrorMessage, "Unknown error"))
				}
				if l.config.AfterTurn != nil {
					l.config.AfterTurn(l.context.Messages, message.Usage)
				}
				l.emit(types.EventTurnEnd, types.EventData{
					Message:     &agentMsg,
					ToolResults: []types.Message{},
				})
				l.emit(types.EventAgentEnd, types.EventData{Messages: l.context.Messages})
				return
			}

			// Extract tool calls
			toolCalls := extractToolCalls(message)

			var toolResults []types.Message

			if len(toolCalls) > 0 {
				// Execute tools
				execResult := l.executeToolCalls(toolCalls, ctx)
				toolResults = execResult.ToolResults
				pending = execResult.SteeringMessages

				for _, result := range toolResults {
					am := types.LlmMessage(result)
					l.context.Messages = append(l.context.Messages, am)
				}

				hasToolCalls = true
			}

			if l.config.AfterTurn != nil {
				l.config.AfterTurn(l.context.Messages, message.Usage)
			}
			l.emit(types.EventTurnEnd, types.EventData{
				Message:     &agentMsg,
				ToolResults: toolResults,
			})

			// Check steering after turn
			if len(pending) > 0 {
				continue
			}

			// Get new steering messages
			pending = l.getSteeringMessages()

			// Exit if no more tool calls and no pending
			if !hasToolCalls && len(pending) == 0 {
				break
			}
			hasToolCalls = false
		}

		// Check for follow-ups
		followUps := l.getFollowUpMessages()
		if len(followUps) > 0 {
			pending = followUps
			continue
		}

		break
	}

	l.emit(types.EventAgentEnd, types.EventData{Messages: l.context.Messages})
}

func (l *AgentLoop) applyInputFilters(prompts []types.AgentMessage) []types.AgentMessage {
	if len(l.config.InputFilters) == 0 {
		return prompts
	}

	// Collect user text from prompts
	var userText string
	for _, p := range prompts {
		if p.Llm != nil && p.Llm.Role == types.RoleUser {
			for _, c := range p.Llm.Content {
				if c.Type == types.ContentTypeText {
					userText += c.Text + "\n"
				}
			}
		}
	}

	var warnings []string
	for _, filter := range l.config.InputFilters {
		result := filter.Filter(userText)
		switch result.Type {
		case types.FilterPass:
			// OK
		case types.FilterWarn:
			warnings = append(warnings, result.Message)
		case types.FilterReject:
			l.emit(types.EventInputRejected, types.EventData{Reason: result.Message})
			l.emit(types.EventAgentEnd, types.EventData{Messages: []types.AgentMessage{}})
			return []types.AgentMessage{}
		}
	}

	// Append warnings to prompts
	if len(warnings) > 0 {
		warningText := ""
		for _, w := range warnings {
			warningText += fmt.Sprintf("[Warning: %s]\n", w)
		}
		// Find and extend the last user message
		for i := len(prompts) - 1; i >= 0; i-- {
			if prompts[i].Llm != nil && prompts[i].Llm.Role == types.RoleUser {
				prompts[i].Llm.Content = append(prompts[i].Llm.Content, types.TextContent(warningText))
				break
			}
		}
	}

	return prompts
}

func (l *AgentLoop) streamAssistantResponse(ctx context.Context) (*types.Message, error) {
	// Transform context
	messages := l.context.Messages
	if l.config.TransformContext != nil {
		messages = l.config.TransformContext(messages)
	}

	// Convert to LLM messages
	var llmMessages []types.Message
	if l.config.ConvertToLlm != nil {
		llmMessages = l.config.ConvertToLlm(messages)
	} else {
		llmMessages = defaultConvertToLlm(messages)
	}

	toolDefs := provider.CreateToolDefinitions(l.context.Tools)
	streamConfig := provider.StreamConfig{
		Model:         l.config.Model,
		SystemPrompt:  l.context.SystemPrompt,
		Messages:      llmMessages,
		Tools:         toolDefs,
		ThinkingLevel: l.config.ThinkingLevel,
		APIKey:        l.config.APIKey,
		MaxTokens:     l.config.MaxTokens,
		Temperature:   l.config.Temperature,
		ModelConfig:   l.config.ModelConfig,
		CacheConfig:   l.config.CacheConfig,
	}

	var lastErr error
	maxAttempts := l.config.RetryConfig.MaxRetries + 1
	if maxAttempts < 1 {
		maxAttempts = 1
	}

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		events := make(chan provider.StreamEvent, 100)
		errCh := make(chan error, 1)
		go func() {
			defer close(events)
			errCh <- l.config.Provider.Stream(ctx, streamConfig, events)
		}()

		// Process events
		var partialMessage *types.Message
		var finalMessage *types.Message

		for event := range events {
			switch event.Type {
			case provider.StreamEventStart:
				placeholder := types.NewAssistantMessage([]types.Content{}, types.StopReasonStop)
				placeholder.Model = l.config.Model
				am := types.LlmMessage(placeholder)
				partialMessage = &placeholder
				l.emit(types.EventMessageStart, types.EventData{Message: &am})

			case provider.StreamEventTextDelta:
				if partialMessage != nil {
					appendTextDelta(partialMessage, event.ContentIndex, event.Delta)
					am := types.LlmMessage(*partialMessage)
					l.emit(types.EventMessageUpdate, types.EventData{
						Message:   &am,
						Delta:     event.Delta,
						DeltaType: types.StreamDeltaText,
					})
				}

			case provider.StreamEventThinkingDelta:
				if partialMessage != nil {
					appendThinkingDelta(partialMessage, event.ContentIndex, event.Delta)
					am := types.LlmMessage(*partialMessage)
					l.emit(types.EventMessageUpdate, types.EventData{
						Message:   &am,
						Delta:     event.Delta,
						DeltaType: types.StreamDeltaThinking,
					})
				}

			case provider.StreamEventToolCallStart:
				if partialMessage != nil {
					ensureToolCallContent(partialMessage, event.ContentIndex, event.ID, event.Name)
				}

			case provider.StreamEventToolCallDelta:
				if partialMessage != nil {
					appendToolCallDelta(partialMessage, event.ContentIndex, event.ID, event.Name, event.Delta)
					am := types.LlmMessage(*partialMessage)
					l.emit(types.EventMessageUpdate, types.EventData{
						Message:   &am,
						Delta:     event.Delta,
						DeltaType: types.StreamDeltaToolCall,
					})
				}

			case provider.StreamEventDone:
				if event.Message != nil {
					finalMessage = event.Message
					am := types.LlmMessage(*finalMessage)
					l.emit(types.EventMessageEnd, types.EventData{Message: &am})
				}

			case provider.StreamEventError:
				if event.Message != nil {
					finalMessage = event.Message
					am := types.LlmMessage(*finalMessage)
					l.emit(types.EventMessageEnd, types.EventData{Message: &am})
				}
			}
		}

		providerErr := <-errCh
		if finalMessage != nil {
			return finalMessage, nil
		}
		if providerErr == nil {
			providerErr = &provider.ProviderError{Other: "stream ended unexpectedly"}
		}
		lastErr = providerErr
		if !isRetryableError(providerErr) || attempt == maxAttempts {
			return nil, providerErr
		}
		delay := retryDelay(l.config.RetryConfig, attempt, providerErr)
		log.Printf("Retry attempt %d/%d after %v: %v", attempt, maxAttempts, delay, providerErr)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
	}

	return nil, lastErr
}

func (l *AgentLoop) getSteeringMessages() []types.AgentMessage {
	if l.config.GetSteeringMessages != nil {
		return l.config.GetSteeringMessages()
	}
	return nil
}

func (l *AgentLoop) getFollowUpMessages() []types.AgentMessage {
	if l.config.GetFollowUpMessages != nil {
		return l.config.GetFollowUpMessages()
	}
	return nil
}

type ToolExecutionResult struct {
	ToolResults      []types.Message
	SteeringMessages []types.AgentMessage
}

func (l *AgentLoop) executeToolCalls(toolCalls []ToolCall, ctx context.Context) ToolExecutionResult {
	strategy := l.config.ToolExecution

	switch strategy.Type {
	case types.ToolExecutionSequential:
		return l.executeSequential(toolCalls, ctx)
	case types.ToolExecutionParallel:
		return l.executeParallel(toolCalls, ctx)
	case types.ToolExecutionBatched:
		if strategy.Size <= 0 {
			return l.executeParallel(toolCalls, ctx)
		}
		return l.executeBatched(toolCalls, strategy.Size, ctx)
	}

	return l.executeParallel(toolCalls, ctx)
}

type ToolCall struct {
	ID        string
	Name      string
	Arguments json.RawMessage
}

func extractToolCalls(msg *types.Message) []ToolCall {
	var calls []ToolCall
	for _, c := range msg.Content {
		if c.Type == types.ContentTypeToolCall {
			calls = append(calls, ToolCall{
				ID:        c.ID,
				Name:      c.Name,
				Arguments: c.Arguments,
			})
		}
	}
	return calls
}

func (l *AgentLoop) executeSequential(toolCalls []ToolCall, ctx context.Context) ToolExecutionResult {
	var results []types.Message
	var steering []types.AgentMessage

	for i, tc := range toolCalls {
		result, _ := l.executeSingleTool(tc, ctx)

		results = append(results, result)

		// Check steering after each tool
		steering = l.getSteeringMessages()
		if len(steering) > 0 {
			// Skip remaining tools
			for _, skipTC := range toolCalls[i+1:] {
				results = append(results, l.skipToolCall(skipTC))
			}
			break
		}
	}

	return ToolExecutionResult{
		ToolResults:      results,
		SteeringMessages: steering,
	}
}

func (l *AgentLoop) executeParallel(toolCalls []ToolCall, ctx context.Context) ToolExecutionResult {
	g := errgroup.Group{}

	results := make([]types.Message, len(toolCalls))
	for i, tc := range toolCalls {
		i := i
		tc := tc
		g.Go(func() error {
			result, _ := l.executeSingleTool(tc, ctx)
			results[i] = result
			return nil
		})
	}

	_ = g.Wait()

	// Check steering after batch
	steering := l.getSteeringMessages()

	return ToolExecutionResult{
		ToolResults:      results,
		SteeringMessages: steering,
	}
}

func (l *AgentLoop) executeBatched(toolCalls []ToolCall, size int, ctx context.Context) ToolExecutionResult {
	var results []types.Message
	var steering []types.AgentMessage

	for i := 0; i < len(toolCalls); i += size {
		end := i + size
		if end > len(toolCalls) {
			end = len(toolCalls)
		}
		batch := toolCalls[i:end]

		batchResult := l.executeParallel(batch, ctx)
		results = append(results, batchResult.ToolResults...)

		// Check steering between batches
		steering = batchResult.SteeringMessages
		if len(steering) == 0 {
			steering = l.getSteeringMessages()
		}
		if len(steering) > 0 {
			// Skip remaining
			for _, skipTC := range toolCalls[end:] {
				results = append(results, l.skipToolCall(skipTC))
			}
			break
		}
	}

	return ToolExecutionResult{
		ToolResults:      results,
		SteeringMessages: steering,
	}
}

func (l *AgentLoop) executeSingleTool(tc ToolCall, execCtx context.Context) (types.Message, bool) {
	// Find tool
	var tool provider.AgentTool
	for _, t := range l.context.Tools {
		if t.Name() == tc.Name {
			tool = t
			break
		}
	}

	// Emit start event
	l.emit(types.EventToolExecutionStart, types.EventData{
		ToolCallID: tc.ID,
		ToolName:   tc.Name,
		Args:       tc.Arguments,
	})

	cancelToken := types.NewCancellationToken()
	done := make(chan struct{})
	defer close(done)
	if execCtx != nil {
		go func() {
			select {
			case <-execCtx.Done():
				cancelToken.Cancel()
			case <-done:
			}
		}()
	}

	// Build context
	toolCtx := types.ToolContext{
		ToolCallID: tc.ID,
		ToolName:   tc.Name,
		Cancel:     cancelToken,
		OnUpdate: func(partial types.ToolResult) {
			l.emit(types.EventToolExecutionUpdate, types.EventData{
				ToolCallID:    tc.ID,
				ToolName:      tc.Name,
				PartialResult: &partial,
			})
		},
		OnProgress: func(text string) {
			l.emit(types.EventProgressMessage, types.EventData{
				ToolCallID: tc.ID,
				ToolName:   tc.Name,
				Text:       text,
			})
		},
	}

	var result types.ToolResult
	var isError bool

	if tool != nil {
		r, err := tool.Execute(tc.Arguments, toolCtx)
		if err != nil {
			result = types.ErrorToolResult(err.Error())
			isError = true
		} else {
			result = r
		}
	} else {
		result = types.ErrorToolResult(fmt.Sprintf("Tool %s not found", tc.Name))
		isError = true
	}

	// Emit end event
	l.emit(types.EventToolExecutionEnd, types.EventData{
		ToolCallID: tc.ID,
		ToolName:   tc.Name,
		Result:     &result,
		IsError:    isError,
	})

	// Create message
	msg := types.NewToolResultMessage(tc.ID, tc.Name, result.Content, isError)

	// Emit message events
	l.emitMsg(types.EventMessageStart, types.LlmMessage(msg))
	l.emitMsg(types.EventMessageEnd, types.LlmMessage(msg))

	return msg, isError
}

func (l *AgentLoop) skipToolCall(tc ToolCall) types.Message {
	result := types.TextToolResult("Skipped due to queued user message.")

	l.emit(types.EventToolExecutionStart, types.EventData{
		ToolCallID: tc.ID,
		ToolName:   tc.Name,
	})

	l.emit(types.EventToolExecutionEnd, types.EventData{
		ToolCallID: tc.ID,
		ToolName:   tc.Name,
		Result:     &result,
		IsError:    true,
	})

	msg := types.NewToolResultMessage(tc.ID, tc.Name, result.Content, true)

	l.emitMsg(types.EventMessageStart, types.LlmMessage(msg))
	l.emitMsg(types.EventMessageEnd, types.LlmMessage(msg))

	return msg
}

func (l *AgentLoop) emit(eventType types.EventType, data types.EventData) {
	event := types.AgentEvent{
		Type:      eventType,
		Timestamp: types.Now(),
		Data:      dataJSON(data),
	}
	select {
	case l.events <- event:
	default:
		log.Printf("warning: event channel full, dropping event %s", eventType)
	}
}

func (l *AgentLoop) emitMsg(eventType types.EventType, msg types.AgentMessage) {
	l.emit(eventType, types.EventData{Message: &msg})
}

func dataJSON(data types.EventData) []byte {
	b, _ := json.Marshal(data)
	return b
}

func msgOrDefault(msg *string, def string) string {
	if msg != nil {
		return *msg
	}
	return def
}

func defaultConvertToLlm(messages []types.AgentMessage) []types.Message {
	var result []types.Message
	for _, m := range messages {
		if llm := m.AsLlm(); llm != nil {
			result = append(result, *llm)
		}
	}
	return result
}

func ensureContentSlot(message *types.Message, index int) int {
	if index < 0 {
		index = len(message.Content)
	}
	for len(message.Content) <= index {
		message.Content = append(message.Content, types.Content{})
	}
	return index
}

func appendTextDelta(message *types.Message, index int, delta string) {
	idx := ensureContentSlot(message, index)
	content := &message.Content[idx]
	if content.Type != "" && content.Type != types.ContentTypeText {
		message.Content = append(message.Content, types.TextContent(delta))
		return
	}
	content.Type = types.ContentTypeText
	content.Text += delta
}

func appendThinkingDelta(message *types.Message, index int, delta string) {
	idx := ensureContentSlot(message, index)
	content := &message.Content[idx]
	if content.Type != "" && content.Type != types.ContentTypeThinking {
		message.Content = append(message.Content, types.ThinkingContent(delta))
		return
	}
	content.Type = types.ContentTypeThinking
	content.Thinking += delta
}

func ensureToolCallContent(message *types.Message, index int, id, name string) {
	idx := ensureContentSlot(message, index)
	content := &message.Content[idx]
	if content.Type != "" && content.Type != types.ContentTypeToolCall {
		message.Content = append(message.Content, types.ToolCallContent(id, name, nil))
		return
	}
	content.Type = types.ContentTypeToolCall
	if id != "" {
		content.ID = id
	}
	if name != "" {
		content.Name = name
	}
	if content.Arguments == nil {
		content.Arguments = json.RawMessage([]byte{})
	}
}

func appendToolCallDelta(message *types.Message, index int, id, name, delta string) {
	state := partialToolCallState{ID: id, Name: name}
	if existing := toolCallStateAt(message, index); existing != nil {
		state = *existing
	}
	state.ArgumentsText += delta

	ensureToolCallContent(message, index, state.ID, state.Name)
	idx := index
	if idx < 0 || idx >= len(message.Content) || message.Content[idx].Type != types.ContentTypeToolCall {
		idx = len(message.Content) - 1
	}
	content := &message.Content[idx]
	content.ID = state.ID
	content.Name = state.Name
	if json.Valid([]byte(state.ArgumentsText)) {
		content.Arguments = json.RawMessage(state.ArgumentsText)
		return
	}
	encoded, _ := json.Marshal(state.ArgumentsText)
	content.Arguments = encoded
}

func toolCallStateAt(message *types.Message, index int) *partialToolCallState {
	if index < 0 || index >= len(message.Content) {
		return nil
	}
	content := message.Content[index]
	if content.Type != types.ContentTypeToolCall {
		return nil
	}
	state := &partialToolCallState{ID: content.ID, Name: content.Name}
	if len(content.Arguments) == 0 {
		return state
	}
	var partial string
	if err := json.Unmarshal(content.Arguments, &partial); err == nil {
		state.ArgumentsText = partial
		return state
	}
	state.ArgumentsText = string(content.Arguments)
	return state
}

// ExecutionLimits execution limits
type ExecutionLimits struct {
	MaxTurns   int
	MaxTokens  int
	MaxSeconds int
}

func DefaultExecutionLimits() ExecutionLimits {
	return ExecutionLimits{
		MaxTurns:   50,
		MaxTokens:  1000000,
		MaxSeconds: 600,
	}
}

// ExecutionTracker tracks execution limits
type ExecutionTracker struct {
	limits      ExecutionLimits
	turns       int
	totalTokens int
	startTime   int64
}

func NewExecutionTracker(limits ExecutionLimits) *ExecutionTracker {
	return &ExecutionTracker{
		limits:    limits,
		turns:     0,
		startTime: types.NowMillis(),
	}
}

func (t *ExecutionTracker) RecordTurn(tokens int) {
	t.turns++
	t.totalTokens += tokens
}

func (t *ExecutionTracker) CheckLimits() string {
	if t.turns >= t.limits.MaxTurns {
		return fmt.Sprintf("max turns (%d) reached", t.limits.MaxTurns)
	}
	if t.totalTokens >= t.limits.MaxTokens {
		return fmt.Sprintf("max tokens (%d) reached", t.limits.MaxTokens)
	}
	elapsed := types.NowMillis() - t.startTime
	if int(elapsed/1000) >= t.limits.MaxSeconds {
		return fmt.Sprintf("max duration (%ds) reached", t.limits.MaxSeconds)
	}
	return ""
}

// RetryConfig retry configuration
type RetryConfig struct {
	MaxRetries        int
	InitialDelayMs    int
	BackoffMultiplier float64
	MaxDelayMs        int
}

func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxRetries:        3,
		InitialDelayMs:    1000,
		BackoffMultiplier: 2.0,
		MaxDelayMs:        30000,
	}
}

func (c RetryConfig) DelayForAttempt(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	delay := float64(c.InitialDelayMs)
	for i := 1; i < attempt; i++ {
		delay *= c.BackoffMultiplier
		if int(delay) >= c.MaxDelayMs {
			delay = float64(c.MaxDelayMs)
			break
		}
	}
	return time.Duration(int(delay)) * time.Millisecond
}

type retryableError interface {
	IsRetryable() bool
	RetryAfter() *uint64
}

func isRetryableError(err error) bool {
	var retryErr retryableError
	if errors.As(err, &retryErr) {
		return retryErr.IsRetryable()
	}
	return false
}

func retryDelay(cfg RetryConfig, attempt int, err error) time.Duration {
	var retryErr retryableError
	if errors.As(err, &retryErr) {
		if retryAfter := retryErr.RetryAfter(); retryAfter != nil {
			return time.Duration(*retryAfter) * time.Millisecond
		}
	}
	return cfg.DelayForAttempt(attempt)
}

func isCancelledError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return true
	}
	var providerErr *provider.ProviderError
	if errors.As(err, &providerErr) {
		return providerErr.Cancelled
	}
	var toolErr *types.ToolError
	if errors.As(err, &toolErr) {
		return toolErr.Cancelled
	}
	return false
}
