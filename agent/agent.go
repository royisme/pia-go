package agent

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/yologdev/yoagent/provider"
	"github.com/yologdev/yoagent/skills"
	"github.com/yologdev/yoagent/types"
)

type StateSnapshot struct {
	Version       int                  `json:"version"`
	Messages      []types.AgentMessage `json:"messages"`
	SteeringQueue []types.AgentMessage `json:"steeringQueue,omitempty"`
	FollowUpQueue []types.AgentMessage `json:"followUpQueue,omitempty"`
	SteeringMode  QueueMode            `json:"steeringMode,omitempty"`
	FollowUpMode  QueueMode            `json:"followUpMode,omitempty"`
}

// QueueMode for steering and follow-up messages
type QueueMode int

const (
	QueueModeOneAtATime QueueMode = iota
	QueueModeAll
)

// Agent is the main stateful agent wrapper
type Agent struct {
	// State
	SystemPrompt  string
	Model         string
	APIKey        string
	ThinkingLevel types.ThinkingLevel
	MaxTokens     *int
	Temperature   *float32
	modelConfig   *provider.ModelConfig
	messages      []types.AgentMessage
	tools         []types.AgentTool
	provider      provider.StreamProvider

	// Queues
	steeringQueue []types.AgentMessage
	followUpQueue []types.AgentMessage
	steeringMode  QueueMode
	followUpMode  QueueMode
	queueMu       sync.Mutex

	// Context, limits & caching
	ContextConfig      *ContextConfig
	ExecutionLimits    *ExecutionLimits
	CacheConfig        types.CacheConfig
	ToolExecution      types.ToolExecutionStrategy
	RetryConfig        RetryConfig
	CompactionStrategy CompactionStrategy

	// Lifecycle callbacks
	beforeTurn BeforeTurnFn
	afterTurn  AfterTurnFn
	onError    OnErrorFn

	// Input filters
	inputFilters []types.InputFilter

	// Control
	cancel      func()
	isStreaming bool
}

// New creates a new Agent
func New(provider provider.StreamProvider) *Agent {
	return &Agent{
		provider:      provider,
		tools:         make([]types.AgentTool, 0),
		messages:      make([]types.AgentMessage, 0),
		steeringQueue: make([]types.AgentMessage, 0),
		followUpQueue: make([]types.AgentMessage, 0),
		steeringMode:  QueueModeOneAtATime,
		followUpMode:  QueueModeOneAtATime,
		ContextConfig: &ContextConfig{
			MaxTokens:   100000,
			MinMessages: 1,
			Estimator:   DefaultContextEstimator{},
			Strategy:    DefaultCompaction{},
		},
		ExecutionLimits: &ExecutionLimits{
			MaxTurns:   50,
			MaxTokens:  1000000,
			MaxSeconds: 600,
		},
		CacheConfig:   types.DefaultCacheConfig(),
		ToolExecution: types.DefaultToolExecutionStrategy(),
		RetryConfig:   DefaultRetryConfig(),
	}
}

// Builder setters

func (a *Agent) WithSystemPrompt(prompt string) *Agent {
	a.SystemPrompt = prompt
	return a
}

func (a *Agent) WithSkills(skillSet *skills.SkillSet) *Agent {
	if skillSet == nil {
		return a
	}

	promptFragment := skillSet.FormatForPrompt()
	if promptFragment == "" {
		return a
	}

	if a.SystemPrompt == "" {
		a.SystemPrompt = promptFragment
	} else {
		a.SystemPrompt += "\n\n" + promptFragment
	}

	return a
}

func (a *Agent) WithModel(model string) *Agent {
	a.Model = model
	return a
}

func (a *Agent) WithAPIKey(key string) *Agent {
	a.APIKey = key
	return a
}

func (a *Agent) WithThinking(level types.ThinkingLevel) *Agent {
	a.ThinkingLevel = level
	return a
}

func (a *Agent) WithTools(tools []types.AgentTool) *Agent {
	a.tools = tools
	return a
}

func (a *Agent) WithModelConfig(config provider.ModelConfig) *Agent {
	a.modelConfig = &config
	return a
}

func (a *Agent) WithMaxTokens(max int) *Agent {
	a.MaxTokens = &max
	return a
}

func (a *Agent) WithContextConfig(config ContextConfig) *Agent {
	a.ContextConfig = &config
	return a
}

func (a *Agent) WithCacheConfig(config types.CacheConfig) *Agent {
	a.CacheConfig = config
	return a
}

func (a *Agent) WithToolExecution(strategy types.ToolExecutionStrategy) *Agent {
	a.ToolExecution = strategy
	return a
}

func (a *Agent) WithRetryConfig(config RetryConfig) *Agent {
	a.RetryConfig = config
	return a
}

func (a *Agent) WithExecutionLimits(limits ExecutionLimits) *Agent {
	a.ExecutionLimits = &limits
	return a
}

func (a *Agent) WithMessages(msgs []types.AgentMessage) *Agent {
	a.messages = msgs
	return a
}

func (a *Agent) OnBeforeTurn(fn BeforeTurnFn) *Agent {
	a.beforeTurn = fn
	return a
}

func (a *Agent) OnAfterTurn(fn AfterTurnFn) *Agent {
	a.afterTurn = fn
	return a
}

func (a *Agent) OnError(fn OnErrorFn) *Agent {
	a.onError = fn
	return a
}

func (a *Agent) WithInputFilter(filter types.InputFilter) *Agent {
	a.inputFilters = append(a.inputFilters, filter)
	return a
}

func (a *Agent) WithCompactionStrategy(strategy CompactionStrategy) *Agent {
	a.CompactionStrategy = strategy
	return a
}

func (a *Agent) WithoutContextManagement() *Agent {
	a.ContextConfig = nil
	a.ExecutionLimits = nil
	return a
}

// State access

func (a *Agent) Messages() []types.AgentMessage {
	return a.messages
}

func (a *Agent) IsStreaming() bool {
	return a.isStreaming
}

func (a *Agent) SetTools(tools []types.AgentTool) {
	a.tools = tools
}

func (a *Agent) ClearMessages() {
	a.messages = make([]types.AgentMessage, 0)
}

func (a *Agent) AppendMessage(msg types.AgentMessage) {
	a.messages = append(a.messages, msg)
}

func (a *Agent) ReplaceMessages(msgs []types.AgentMessage) {
	a.messages = msgs
}

func (a *Agent) SaveMessages() (string, error) {
	data, err := json.Marshal(a.messages)
	return string(data), err
}

func (a *Agent) RestoreMessages(jsonStr string) error {
	var msgs []types.AgentMessage
	if err := json.Unmarshal([]byte(jsonStr), &msgs); err != nil {
		return err
	}
	a.messages = msgs
	return nil
}

func (a *Agent) SaveState() (string, error) {
	a.queueMu.Lock()
	defer a.queueMu.Unlock()

	snapshot := StateSnapshot{
		Version:       1,
		Messages:      append([]types.AgentMessage{}, a.messages...),
		SteeringQueue: append([]types.AgentMessage{}, a.steeringQueue...),
		FollowUpQueue: append([]types.AgentMessage{}, a.followUpQueue...),
		SteeringMode:  a.steeringMode,
		FollowUpMode:  a.followUpMode,
	}

	data, err := json.Marshal(snapshot)
	return string(data), err
}

func (a *Agent) RestoreState(jsonStr string) error {
	if len(jsonStr) > 0 && jsonStr[0] == '[' {
		if err := a.RestoreMessages(jsonStr); err != nil {
			return err
		}
		a.queueMu.Lock()
		a.steeringQueue = nil
		a.followUpQueue = nil
		a.steeringMode = QueueModeOneAtATime
		a.followUpMode = QueueModeOneAtATime
		a.queueMu.Unlock()
		return nil
	}

	var snapshot StateSnapshot
	if err := json.Unmarshal([]byte(jsonStr), &snapshot); err != nil {
		return err
	}

	a.messages = append([]types.AgentMessage{}, snapshot.Messages...)
	a.queueMu.Lock()
	a.steeringQueue = append([]types.AgentMessage{}, snapshot.SteeringQueue...)
	a.followUpQueue = append([]types.AgentMessage{}, snapshot.FollowUpQueue...)
	a.steeringMode = snapshot.SteeringMode
	a.followUpMode = snapshot.FollowUpMode
	a.queueMu.Unlock()
	return nil
}

// Queue management

func (a *Agent) Steer(msg types.AgentMessage) {
	a.queueMu.Lock()
	defer a.queueMu.Unlock()
	a.steeringQueue = append(a.steeringQueue, msg)
}

func (a *Agent) FollowUp(msg types.AgentMessage) {
	a.queueMu.Lock()
	defer a.queueMu.Unlock()
	a.followUpQueue = append(a.followUpQueue, msg)
}

func (a *Agent) ClearSteeringQueue() {
	a.queueMu.Lock()
	defer a.queueMu.Unlock()
	a.steeringQueue = make([]types.AgentMessage, 0)
}

func (a *Agent) ClearFollowUpQueue() {
	a.queueMu.Lock()
	defer a.queueMu.Unlock()
	a.followUpQueue = make([]types.AgentMessage, 0)
}

func (a *Agent) ClearAllQueues() {
	a.ClearSteeringQueue()
	a.ClearFollowUpQueue()
}

func (a *Agent) SetSteeringMode(mode QueueMode) {
	a.steeringMode = mode
}

func (a *Agent) SetFollowUpMode(mode QueueMode) {
	a.followUpMode = mode
}

// Control

func (a *Agent) Abort() {
	if a.cancel != nil {
		a.cancel()
	}
}

func (a *Agent) Reset() {
	a.ClearMessages()
	a.ClearAllQueues()
	a.isStreaming = false
	a.cancel = nil
}

// Prompting

func (a *Agent) Prompt(text string) <-chan types.AgentEvent {
	msg := types.UserTextMessage(text)
	return a.PromptMessages([]types.AgentMessage{types.LlmMessage(msg)})
}

func (a *Agent) PromptMessages(messages []types.AgentMessage) <-chan types.AgentEvent {
	events := make(chan types.AgentEvent, 100)

	if a.isStreaming {
		close(events)
		return events
	}

	a.isStreaming = true

	runCtx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel

	go func() {
		defer func() {
			a.isStreaming = false
			a.cancel = nil
			close(events)
		}()

		// Build context
		ctx := &types.AgentContext{
			SystemPrompt: a.SystemPrompt,
			Messages:     append([]types.AgentMessage{}, a.messages...),
			Tools:        append([]types.AgentTool{}, a.tools...),
		}

		// Build config
		config := a.buildConfig()
		config.RunContext = runCtx

		// Create and run loop
		loop := NewAgentLoop(ctx, config)
		loop.Start(messages)
		for event := range loop.Events() {
			events <- event
			if event.Type == types.EventAgentEnd {
				var data types.EventData
				if err := json.Unmarshal(event.Data, &data); err == nil {
					a.messages = data.Messages
				}
			}
		}
	}()

	return events
}

func (a *Agent) ContinueLoop() <-chan types.AgentEvent {
	events := make(chan types.AgentEvent, 100)

	if a.isStreaming {
		close(events)
		return events
	}

	if len(a.messages) == 0 {
		close(events)
		return events
	}

	a.isStreaming = true

	runCtx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel

	go func() {
		defer func() {
			a.isStreaming = false
			a.cancel = nil
			close(events)
		}()

		ctx := &types.AgentContext{
			SystemPrompt: a.SystemPrompt,
			Messages:     append([]types.AgentMessage{}, a.messages...),
			Tools:        append([]types.AgentTool{}, a.tools...),
		}

		config := a.buildConfig()
		config.RunContext = runCtx
		loop := NewAgentLoop(ctx, config)
		loop.Start([]types.AgentMessage{})
		for event := range loop.Events() {
			events <- event
			if event.Type == types.EventAgentEnd {
				var data types.EventData
				if err := json.Unmarshal(event.Data, &data); err == nil {
					a.messages = data.Messages
				}
			}
		}
	}()

	return events
}

func (a *Agent) buildConfig() *AgentLoopConfig {
	steeringMode := a.steeringMode
	steeringQueue := &a.steeringQueue
	followUpMode := a.followUpMode
	followUpQueue := &a.followUpQueue

	return &AgentLoopConfig{
		Provider:         a.provider,
		Model:            a.Model,
		APIKey:           a.APIKey,
		ThinkingLevel:    a.ThinkingLevel,
		MaxTokens:        a.MaxTokens,
		Temperature:      a.Temperature,
		ModelConfig:      a.modelConfig,
		ConvertToLlm:     nil,
		TransformContext: nil,
		GetSteeringMessages: func() []types.AgentMessage {
			a.queueMu.Lock()
			defer a.queueMu.Unlock()
			switch steeringMode {
			case QueueModeOneAtATime:
				if len(*steeringQueue) == 0 {
					return nil
				}
				msg := (*steeringQueue)[0]
				*steeringQueue = (*steeringQueue)[1:]
				return []types.AgentMessage{msg}
			case QueueModeAll:
				msgs := *steeringQueue
				*steeringQueue = make([]types.AgentMessage, 0)
				return msgs
			}
			return nil
		},
		GetFollowUpMessages: func() []types.AgentMessage {
			a.queueMu.Lock()
			defer a.queueMu.Unlock()
			switch followUpMode {
			case QueueModeOneAtATime:
				if len(*followUpQueue) == 0 {
					return nil
				}
				msg := (*followUpQueue)[0]
				*followUpQueue = (*followUpQueue)[1:]
				return []types.AgentMessage{msg}
			case QueueModeAll:
				msgs := *followUpQueue
				*followUpQueue = make([]types.AgentMessage, 0)
				return msgs
			}
			return nil
		},
		ContextConfig:      a.ContextConfig,
		CompactionStrategy: a.CompactionStrategy,
		ExecutionLimits:    a.ExecutionLimits,
		CacheConfig:        a.CacheConfig,
		ToolExecution:      a.ToolExecution,
		RetryConfig:        a.RetryConfig,
		BeforeTurn:         a.beforeTurn,
		AfterTurn:          a.afterTurn,
		OnError:            a.onError,
		InputFilters:       a.inputFilters,
	}
}
