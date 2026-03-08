package agent

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/yologdev/yoagent/provider"
	"github.com/yologdev/yoagent/types"
)

type testTool struct{}
type progressTool struct{}
type steerTool struct {
	onExecute func()
}
type blockingProvider struct {
	started chan struct{}
}
type fixedEstimator struct{ perMessage int }

func (e fixedEstimator) Estimate(messages []types.AgentMessage) ContextEstimate {
	return ContextEstimate{
		MessageCount:    len(messages),
		EstimatedTokens: len(messages) * e.perMessage,
	}
}

func (testTool) Name() string                      { return "read_file" }
func (testTool) Label() string                     { return "Read File" }
func (testTool) Description() string               { return "Read file for tests" }
func (testTool) ParametersSchema() json.RawMessage { return json.RawMessage(`{"type":"object"}`) }
func (testTool) Execute(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error) {
	return types.TextToolResult("hello from tool"), nil
}

func (progressTool) Name() string                      { return "read_file" }
func (progressTool) Label() string                     { return "Read File" }
func (progressTool) Description() string               { return "Read file with progress for tests" }
func (progressTool) ParametersSchema() json.RawMessage { return json.RawMessage(`{"type":"object"}`) }
func (progressTool) Execute(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error) {
	if ctx.OnProgress != nil {
		ctx.OnProgress("Read 1 lines from test.txt")
	}
	return types.TextToolResult("hello from tool"), nil
}

func (t steerTool) Name() string                      { return "read_file" }
func (t steerTool) Label() string                     { return "Read File" }
func (t steerTool) Description() string               { return "Read file and steer for tests" }
func (t steerTool) ParametersSchema() json.RawMessage { return json.RawMessage(`{"type":"object"}`) }
func (t steerTool) Execute(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error) {
	if t.onExecute != nil {
		t.onExecute()
	}
	return types.TextToolResult("hello from tool"), nil
}

func (p *blockingProvider) Stream(ctx context.Context, config provider.StreamConfig, events chan<- provider.StreamEvent) error {
	select {
	case <-p.started:
	default:
		close(p.started)
	}
	events <- provider.StreamEvent{Type: provider.StreamEventStart}
	<-ctx.Done()
	return &provider.ProviderError{Cancelled: true}
}

func collectEvents(ch <-chan types.AgentEvent) []types.AgentEvent {
	var events []types.AgentEvent
	for event := range ch {
		events = append(events, event)
	}
	return events
}

func TestAgentPromptText(t *testing.T) {
	a := New(provider.NewMockProvider(provider.MockTextResponse("hello, world"))).
		WithModel("mock").
		WithAPIKey("test").
		WithSystemPrompt("You are helpful.")
	events := collectEvents(a.Prompt("hi"))
	if len(events) == 0 {
		t.Fatalf("expected events")
	}
	msgs := a.Messages()
	if len(msgs) != 2 {
		t.Fatalf("expected user+assistant messages, got %d", len(msgs))
	}
	if msgs[1].Llm == nil || msgs[1].Llm.Content[0].Text != "hello, world" {
		t.Fatalf("unexpected assistant message: %#v", msgs[1].Llm)
	}
}

func TestAgentToolLoop(t *testing.T) {
	args, _ := json.Marshal(map[string]any{"path": "test.txt"})
	provider := provider.NewMockProvider(
		provider.MockToolCallResponse(provider.MockToolCall{Name: "read_file", Arguments: args}),
		provider.MockTextResponse("The file contains hello"),
	)
	a := New(provider).
		WithModel("mock").
		WithAPIKey("test").
		WithSystemPrompt("You are helpful.").
		WithTools([]types.AgentTool{testTool{}})
	collectEvents(a.Prompt("read the file"))
	msgs := a.Messages()
	if len(msgs) != 4 {
		t.Fatalf("expected 4 messages, got %d", len(msgs))
	}
	if msgs[2].Llm == nil || msgs[2].Llm.Role != types.RoleToolResult {
		t.Fatalf("expected tool result message")
	}
	if msgs[3].Llm == nil || msgs[3].Llm.Content[0].Text != "The file contains hello" {
		t.Fatalf("unexpected final assistant message")
	}
}

func TestAgentToolProgressEventsStayOutOfContext(t *testing.T) {
	args, _ := json.Marshal(map[string]any{"path": "test.txt"})
	provider := provider.NewMockProvider(
		provider.MockToolCallResponse(provider.MockToolCall{Name: "read_file", Arguments: args}),
		provider.MockTextResponse("The file contains hello"),
	)
	a := New(provider).
		WithModel("mock").
		WithAPIKey("test").
		WithSystemPrompt("You are helpful.").
		WithTools([]types.AgentTool{progressTool{}})

	events := collectEvents(a.Prompt("read the file"))

	var progressCount int
	for _, event := range events {
		if event.Type != types.EventProgressMessage {
			continue
		}
		progressCount++
		var data types.EventData
		if err := json.Unmarshal(event.Data, &data); err != nil {
			t.Fatalf("unmarshal progress event: %v", err)
		}
		if data.ToolCallID == "" || data.ToolName != "read_file" {
			t.Fatalf("unexpected progress metadata: %+v", data)
		}
		if data.Text != "Read 1 lines from test.txt" {
			t.Fatalf("unexpected progress text: %q", data.Text)
		}
	}
	if progressCount != 1 {
		t.Fatalf("expected 1 progress event, got %d", progressCount)
	}

	msgs := a.Messages()
	if len(msgs) != 4 {
		t.Fatalf("expected 4 messages, got %d", len(msgs))
	}
	for _, msg := range msgs {
		if msg.Llm == nil {
			continue
		}
		for _, content := range msg.Llm.Content {
			if content.Type == types.ContentTypeText && content.Text == "Read 1 lines from test.txt" {
				t.Fatalf("progress text should not be appended to LLM context")
			}
		}
	}
}

func TestAgentSaveRestore(t *testing.T) {
	a := New(provider.NewMockProvider(provider.MockTextResponse("saved"))).
		WithModel("mock").
		WithAPIKey("test")
	collectEvents(a.Prompt("persist this"))
	snapshot, err := a.SaveMessages()
	if err != nil {
		t.Fatalf("save failed: %v", err)
	}
	b := New(provider.NewMockProvider()).WithModel("mock")
	if err := b.RestoreMessages(snapshot); err != nil {
		t.Fatalf("restore failed: %v", err)
	}
	if len(b.Messages()) != len(a.Messages()) {
		t.Fatalf("restored message length mismatch")
	}
}

func TestEstimateContextReportsBudgetPressure(t *testing.T) {
	messages := []types.AgentMessage{
		types.LlmMessage(types.UserTextMessage("old")),
		types.LlmMessage(types.UserTextMessage("recent")),
		types.LlmMessage(types.UserTextMessage("latest")),
	}
	report := EstimateContext(messages, &ContextConfig{
		MaxTokens: 25,
		Estimator: fixedEstimator{perMessage: 10},
	})
	if report.Estimate.MessageCount != 3 {
		t.Fatalf("expected 3 messages, got %d", report.Estimate.MessageCount)
	}
	if report.Estimate.EstimatedTokens != 30 {
		t.Fatalf("expected estimated tokens 30, got %d", report.Estimate.EstimatedTokens)
	}
	if !report.NeedsCompaction {
		t.Fatalf("expected compaction pressure report")
	}
	if report.OverflowTokens != 5 {
		t.Fatalf("expected overflow 5, got %d", report.OverflowTokens)
	}
}

func TestAgentCompactsContextToEstimatedBudget(t *testing.T) {
	a := New(provider.NewMockProvider(provider.MockTextResponse("ok"))).
		WithModel("mock").
		WithAPIKey("test").
		WithContextConfig(ContextConfig{
			MaxTokens:   25,
			MinMessages: 1,
			Estimator:   fixedEstimator{perMessage: 10},
			Strategy:    DefaultCompaction{},
		}).
		WithMessages([]types.AgentMessage{
			types.LlmMessage(types.UserTextMessage("oldest")),
			types.LlmMessage(types.UserTextMessage("recent")),
		})

	collectEvents(a.Prompt("new prompt"))

	msgs := a.Messages()
	if len(msgs) != 3 {
		t.Fatalf("expected compacted context plus assistant message, got %d messages", len(msgs))
	}
	if msgs[0].Llm == nil || msgs[0].Llm.Content[0].Text != "recent" {
		t.Fatalf("expected oldest message to be compacted away, got %#v", msgs[0].Llm)
	}
	if msgs[1].Llm == nil || msgs[1].Llm.Content[0].Text != "new prompt" {
		t.Fatalf("expected prompt to be retained, got %#v", msgs[1].Llm)
	}
	report := EstimateContext(msgs[:2], &ContextConfig{
		MaxTokens: 25,
		Estimator: fixedEstimator{perMessage: 10},
	})
	if report.NeedsCompaction {
		t.Fatalf("expected retained pre-response context to fit budget: %+v", report)
	}
	if msgs[2].Llm == nil || msgs[2].Llm.Content[0].Text != "ok" {
		t.Fatalf("unexpected assistant message: %#v", msgs[2].Llm)
	}
}

func TestAgentAbortStopsActiveStream(t *testing.T) {
	p := &blockingProvider{started: make(chan struct{})}
	a := New(p).
		WithModel("mock").
		WithAPIKey("test")

	eventsCh := a.Prompt("hi")
	select {
	case <-p.started:
	case <-time.After(2 * time.Second):
		t.Fatal("provider stream did not start")
	}

	a.Abort()
	events := collectEvents(eventsCh)

	if a.IsStreaming() {
		t.Fatalf("expected agent to stop streaming after abort")
	}

	msgs := a.Messages()
	if len(msgs) != 2 {
		t.Fatalf("expected user plus aborted assistant messages, got %d", len(msgs))
	}
	if msgs[1].Llm == nil || msgs[1].Llm.StopReason != types.StopReasonAborted {
		t.Fatalf("expected aborted assistant message, got %#v", msgs[1].Llm)
	}

	var sawEnd bool
	for _, event := range events {
		if event.Type == types.EventAgentEnd {
			sawEnd = true
		}
	}
	if !sawEnd {
		t.Fatalf("expected agent end event after abort")
	}
}

func TestAgentBatchedSteeringSkipsRemainingTools(t *testing.T) {
	args, _ := json.Marshal(map[string]any{"path": "test.txt"})
	provider := provider.NewMockProvider(
		provider.MockToolCallResponse(
			provider.MockToolCall{Name: "read_file", Arguments: args},
			provider.MockToolCall{Name: "read_file", Arguments: args},
			provider.MockToolCall{Name: "read_file", Arguments: args},
		),
		provider.MockTextResponse("done after steering"),
	)
	a := New(provider).
		WithModel("mock").
		WithAPIKey("test").
		WithTools([]types.AgentTool{steerTool{}}).
		WithToolExecution(types.ToolExecutionStrategy{Type: types.ToolExecutionBatched, Size: 1})

	var once sync.Once
	a.SetTools([]types.AgentTool{steerTool{onExecute: func() {
		once.Do(func() {
			a.Steer(types.LlmMessage(types.UserTextMessage("please stop remaining tools")))
		})
	}}})

	collectEvents(a.Prompt("run tools"))

	msgs := a.Messages()
	if len(msgs) != 7 {
		t.Fatalf("expected 7 messages with skipped tools and steering, got %d", len(msgs))
	}

	toolResultCount := 0
	skippedCount := 0
	for _, msg := range msgs {
		if msg.Llm == nil || msg.Llm.Role != types.RoleToolResult {
			continue
		}
		toolResultCount++
		if msg.Llm.IsError && len(msg.Llm.Content) > 0 && msg.Llm.Content[0].Text == "Skipped due to queued user message." {
			skippedCount++
		}
	}
	if toolResultCount != 3 {
		t.Fatalf("expected 3 tool result messages, got %d", toolResultCount)
	}
	if skippedCount != 2 {
		t.Fatalf("expected 2 skipped tool results, got %d", skippedCount)
	}
	if msgs[5].Llm == nil || msgs[5].Llm.Role != types.RoleUser || msgs[5].Llm.Content[0].Text != "please stop remaining tools" {
		t.Fatalf("expected injected steering message before final assistant response, got %#v", msgs[5].Llm)
	}
	if msgs[6].Llm == nil || msgs[6].Llm.Content[0].Text != "done after steering" {
		t.Fatalf("unexpected final assistant message: %#v", msgs[6].Llm)
	}
}

func TestAgentFollowUpQueueModes(t *testing.T) {
	t.Run("one-at-a-time", func(t *testing.T) {
		provider := provider.NewMockProvider(
			provider.MockTextResponse("initial"),
			provider.MockTextResponse("after first follow-up"),
			provider.MockTextResponse("after second follow-up"),
		)
		a := New(provider).
			WithModel("mock").
			WithAPIKey("test")
		a.SetFollowUpMode(QueueModeOneAtATime)
		a.FollowUp(types.LlmMessage(types.UserTextMessage("follow-up 1")))
		a.FollowUp(types.LlmMessage(types.UserTextMessage("follow-up 2")))

		collectEvents(a.Prompt("start"))

		msgs := a.Messages()
		if len(msgs) != 6 {
			t.Fatalf("expected 6 messages, got %d", len(msgs))
		}
		if msgs[2].Llm == nil || msgs[2].Llm.Content[0].Text != "follow-up 1" {
			t.Fatalf("expected first follow-up to run alone, got %#v", msgs[2].Llm)
		}
		if msgs[4].Llm == nil || msgs[4].Llm.Content[0].Text != "follow-up 2" {
			t.Fatalf("expected second follow-up on later turn, got %#v", msgs[4].Llm)
		}
	})

	t.Run("all", func(t *testing.T) {
		provider := provider.NewMockProvider(
			provider.MockTextResponse("initial"),
			provider.MockTextResponse("after all follow-ups"),
		)
		a := New(provider).
			WithModel("mock").
			WithAPIKey("test")
		a.SetFollowUpMode(QueueModeAll)
		a.FollowUp(types.LlmMessage(types.UserTextMessage("follow-up 1")))
		a.FollowUp(types.LlmMessage(types.UserTextMessage("follow-up 2")))

		collectEvents(a.Prompt("start"))

		msgs := a.Messages()
		if len(msgs) != 5 {
			t.Fatalf("expected 5 messages, got %d", len(msgs))
		}
		if msgs[2].Llm == nil || msgs[2].Llm.Content[0].Text != "follow-up 1" {
			t.Fatalf("expected first follow-up before grouped response, got %#v", msgs[2].Llm)
		}
		if msgs[3].Llm == nil || msgs[3].Llm.Content[0].Text != "follow-up 2" {
			t.Fatalf("expected second follow-up before grouped response, got %#v", msgs[3].Llm)
		}
	})
}
