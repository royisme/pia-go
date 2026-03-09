package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yologdev/yoagent/provider"
	"github.com/yologdev/yoagent/skills"
	"github.com/yologdev/yoagent/types"
)

type testTool struct{}
type progressTool struct{}
type updatingTool struct{}
type steerTool struct {
	onExecute func()
}
type blockingProvider struct {
	started chan struct{}
}
type recordingProvider struct {
	mu      sync.Mutex
	seen    []provider.StreamConfig
	message string
}
type fixedEstimator struct{ perMessage int }
type deltaProvider struct {
	mu    sync.Mutex
	turns int
}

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

func (updatingTool) Name() string                      { return "read_file" }
func (updatingTool) Label() string                     { return "Read File" }
func (updatingTool) Description() string               { return "Read file with partial updates for tests" }
func (updatingTool) ParametersSchema() json.RawMessage { return json.RawMessage(`{"type":"object"}`) }
func (updatingTool) Execute(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error) {
	if ctx.OnUpdate != nil {
		ctx.OnUpdate(types.TextToolResult("partial tool output"))
	}
	return types.TextToolResult("final tool output"), nil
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

func (p *recordingProvider) Stream(ctx context.Context, config provider.StreamConfig, events chan<- provider.StreamEvent) error {
	_ = ctx
	p.mu.Lock()
	p.seen = append(p.seen, config)
	p.mu.Unlock()

	events <- provider.StreamEvent{Type: provider.StreamEventStart}
	msg := types.NewAssistantMessage([]types.Content{types.TextContent(p.message)}, types.StopReasonStop)
	msg.Model = config.Model
	msg.Provider = "mock"
	events <- provider.StreamEvent{Type: provider.StreamEventDone, Message: &msg}
	return nil
}

func (p *recordingProvider) LastConfig() provider.StreamConfig {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.seen[len(p.seen)-1]
}

func (p *deltaProvider) Stream(ctx context.Context, config provider.StreamConfig, events chan<- provider.StreamEvent) error {
	_ = ctx
	p.mu.Lock()
	defer p.mu.Unlock()
	p.turns++

	events <- provider.StreamEvent{Type: provider.StreamEventStart}
	if p.turns == 1 {
		events <- provider.StreamEvent{Type: provider.StreamEventTextDelta, ContentIndex: 0, Delta: "Hello"}
		events <- provider.StreamEvent{Type: provider.StreamEventTextDelta, ContentIndex: 0, Delta: " world"}
		events <- provider.StreamEvent{Type: provider.StreamEventThinkingDelta, ContentIndex: 1, Delta: "reason"}
		events <- provider.StreamEvent{Type: provider.StreamEventToolCallStart, ContentIndex: 2, ID: "tool-1", Name: "read_file"}
		events <- provider.StreamEvent{Type: provider.StreamEventToolCallDelta, ContentIndex: 2, ID: "tool-1", Name: "read_file", Delta: `{"path":"`}
		events <- provider.StreamEvent{Type: provider.StreamEventToolCallDelta, ContentIndex: 2, ID: "tool-1", Name: "read_file", Delta: `test.txt"}`}
		events <- provider.StreamEvent{Type: provider.StreamEventToolCallEnd, ContentIndex: 2, ID: "tool-1", Name: "read_file"}
		msg := types.NewAssistantMessage([]types.Content{
			types.TextContent("Hello world"),
			types.ThinkingContent("reason"),
			types.ToolCallContent("tool-1", "read_file", json.RawMessage(`{"path":"test.txt"}`)),
		}, types.StopReasonToolUse)
		msg.Model = config.Model
		msg.Provider = "delta"
		events <- provider.StreamEvent{Type: provider.StreamEventDone, Message: &msg}
		return nil
	}

	events <- provider.StreamEvent{Type: provider.StreamEventTextDelta, ContentIndex: 0, Delta: "done"}
	msg := types.NewAssistantMessage([]types.Content{types.TextContent("done")}, types.StopReasonStop)
	msg.Model = config.Model
	msg.Provider = "delta"
	events <- provider.StreamEvent{Type: provider.StreamEventDone, Message: &msg}
	return nil
}

func collectEvents(ch <-chan types.AgentEvent) []types.AgentEvent {
	var events []types.AgentEvent
	for event := range ch {
		events = append(events, event)
	}
	return events
}

func decodeEventData(t *testing.T, event types.AgentEvent) types.EventData {
	t.Helper()
	var data types.EventData
	if err := json.Unmarshal(event.Data, &data); err != nil {
		t.Fatalf("unmarshal event data for %s: %v", event.Type, err)
	}
	return data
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

func TestAgentWithSkillsAppendsPromptFragment(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "git"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: git\ndescription: Git helper\n---\n\nUse git carefully.\n"
	if err := os.WriteFile(filepath.Join(root, "git", "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	loadedSkills, err := skills.Load([]string{root})
	if err != nil {
		t.Fatalf("load skills: %v", err)
	}

	a := New(&recordingProvider{message: "ok"}).
		WithModel("mock").
		WithAPIKey("test").
		WithSystemPrompt("You are helpful.").
		WithSkills(loadedSkills)

	collectEvents(a.Prompt("hi"))

	config := a.provider.(*recordingProvider).LastConfig()
	if !strings.Contains(config.SystemPrompt, "You are helpful.") {
		t.Fatalf("expected original system prompt, got %q", config.SystemPrompt)
	}
	if !strings.Contains(config.SystemPrompt, "<available_skills>") || !strings.Contains(config.SystemPrompt, "<name>git</name>") {
		t.Fatalf("expected injected skills prompt, got %q", config.SystemPrompt)
	}
	if !strings.Contains(config.SystemPrompt, "SKILL.md") {
		t.Fatalf("expected skill location in system prompt, got %q", config.SystemPrompt)
	}
}

func TestAgentWithSkillsUsesOnlySkillPromptWhenSystemPromptEmpty(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "git"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: git\ndescription: Git helper\n---\n\nUse git carefully.\n"
	if err := os.WriteFile(filepath.Join(root, "git", "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	loadedSkills, err := skills.Load([]string{root})
	if err != nil {
		t.Fatalf("load skills: %v", err)
	}

	recorder := &recordingProvider{message: "ok"}
	a := New(recorder).
		WithModel("mock").
		WithAPIKey("test").
		WithSkills(loadedSkills)

	collectEvents(a.Prompt("hi"))

	config := recorder.LastConfig()
	if strings.TrimSpace(config.SystemPrompt) != strings.TrimSpace(loadedSkills.FormatForPrompt()) {
		t.Fatalf("expected skill prompt only, got %q", config.SystemPrompt)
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

func TestAgentMessageUpdatesCarryAccumulatedState(t *testing.T) {
	a := New(&deltaProvider{}).
		WithModel("mock").
		WithAPIKey("test").
		WithTools([]types.AgentTool{testTool{}})

	events := collectEvents(a.Prompt("read the file"))

	var sawHello bool
	var sawHelloWorld bool
	var sawThinking bool
	var sawToolArgs bool
	for _, event := range events {
		if event.Type != types.EventMessageUpdate {
			continue
		}
		data := decodeEventData(t, event)
		if data.Message == nil || data.Message.Llm == nil {
			t.Fatalf("expected message payload on update: %+v", data)
		}
		switch data.DeltaType {
		case types.StreamDeltaText:
			if len(data.Message.Llm.Content) > 0 && data.Message.Llm.Content[0].Text == "Hello" {
				sawHello = true
			}
			if len(data.Message.Llm.Content) > 0 && data.Message.Llm.Content[0].Text == "Hello world" {
				sawHelloWorld = true
			}
		case types.StreamDeltaThinking:
			if len(data.Message.Llm.Content) > 1 && data.Message.Llm.Content[1].Thinking == "reason" {
				sawThinking = true
			}
		case types.StreamDeltaToolCall:
			if len(data.Message.Llm.Content) > 2 && string(data.Message.Llm.Content[2].Arguments) == `{"path":"test.txt"}` {
				sawToolArgs = true
			}
		}
	}

	if !sawHello || !sawHelloWorld || !sawThinking || !sawToolArgs {
		t.Fatalf("expected accumulated message updates, got hello=%v helloWorld=%v thinking=%v toolArgs=%v", sawHello, sawHelloWorld, sawThinking, sawToolArgs)
	}
}

func TestAgentToolUpdateEventsAndTurnEndOrdering(t *testing.T) {
	args, _ := json.Marshal(map[string]any{"path": "test.txt"})
	provider := provider.NewMockProvider(
		provider.MockToolCallResponse(provider.MockToolCall{Name: "read_file", Arguments: args}),
		provider.MockTextResponse("done after tool"),
	)
	a := New(provider).
		WithModel("mock").
		WithAPIKey("test").
		WithTools([]types.AgentTool{updatingTool{}})

	events := collectEvents(a.Prompt("read the file"))

	toolStartIdx := -1
	toolUpdateIdx := -1
	toolEndIdx := -1
	toolMessageEndIdx := -1
	firstTurnEndIdx := -1
	for i, event := range events {
		switch event.Type {
		case types.EventToolExecutionStart:
			if toolStartIdx == -1 {
				toolStartIdx = i
			}
		case types.EventToolExecutionUpdate:
			if toolUpdateIdx == -1 {
				toolUpdateIdx = i
			}
			data := decodeEventData(t, event)
			if data.PartialResult == nil || len(data.PartialResult.Content) != 1 || data.PartialResult.Content[0].Text != "partial tool output" {
				t.Fatalf("unexpected partial tool result: %+v", data.PartialResult)
			}
		case types.EventToolExecutionEnd:
			if toolEndIdx == -1 {
				toolEndIdx = i
			}
		case types.EventMessageEnd:
			data := decodeEventData(t, event)
			if data.Message != nil && data.Message.Llm != nil && data.Message.Llm.Role == types.RoleToolResult && toolMessageEndIdx == -1 {
				toolMessageEndIdx = i
			}
		case types.EventTurnEnd:
			if firstTurnEndIdx == -1 {
				firstTurnEndIdx = i
				data := decodeEventData(t, event)
				if len(data.ToolResults) != 1 || len(data.ToolResults[0].Content) != 1 || data.ToolResults[0].Content[0].Text != "final tool output" {
					t.Fatalf("expected turn end to include final tool result, got %+v", data.ToolResults)
				}
			}
		}
	}

	if !(toolStartIdx >= 0 && toolUpdateIdx > toolStartIdx && toolEndIdx > toolUpdateIdx && toolMessageEndIdx > toolEndIdx && firstTurnEndIdx > toolMessageEndIdx) {
		t.Fatalf("unexpected event ordering: start=%d update=%d end=%d toolMessageEnd=%d turnEnd=%d", toolStartIdx, toolUpdateIdx, toolEndIdx, toolMessageEndIdx, firstTurnEndIdx)
	}

	for _, msg := range a.Messages() {
		if msg.Llm == nil {
			continue
		}
		for _, content := range msg.Llm.Content {
			if content.Type == types.ContentTypeText && content.Text == "partial tool output" {
				t.Fatalf("partial tool output should not be appended to conversation context")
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

func TestAgentSaveMessagesUsesFlatSchemaAndSupportsLegacyRestore(t *testing.T) {
	messages := []types.AgentMessage{
		types.LlmMessage(types.UserTextMessage("hello")),
		types.ExtensionMessageAM(types.NewExtensionMessage("status_update", map[string]any{"status": "running"})),
	}
	a := New(provider.NewMockProvider()).WithMessages(messages)

	snapshot, err := a.SaveMessages()
	if err != nil {
		t.Fatalf("save failed: %v", err)
	}
	if len(snapshot) == 0 || snapshot[0] != '[' {
		t.Fatalf("expected JSON array snapshot, got %q", snapshot)
	}
	if contains := jsonContains(snapshot, `"Llm"`) || jsonContains(snapshot, `"Extension"`); contains {
		t.Fatalf("expected flat persisted schema, got %s", snapshot)
	}
	if !jsonContains(snapshot, `"role":"user"`) || !jsonContains(snapshot, `"role":"extension"`) {
		t.Fatalf("expected role-tagged messages in snapshot, got %s", snapshot)
	}

	legacy := `[{"Llm":{"role":"user","content":[{"type":"text","text":"legacy"}],"timestamp":1}}]`
	b := New(provider.NewMockProvider())
	if err := b.RestoreMessages(legacy); err != nil {
		t.Fatalf("legacy restore failed: %v", err)
	}
	if len(b.Messages()) != 1 || b.Messages()[0].Llm == nil || b.Messages()[0].Llm.Content[0].Text != "legacy" {
		t.Fatalf("unexpected legacy restore result: %#v", b.Messages())
	}
}

func TestAgentContinuesAfterRestore(t *testing.T) {
	a := New(provider.NewMockProvider(provider.MockTextResponse("first response"))).
		WithModel("mock").
		WithAPIKey("test")
	collectEvents(a.Prompt("hello"))

	snapshot, err := a.SaveMessages()
	if err != nil {
		t.Fatalf("save failed: %v", err)
	}

	recorder := &recordingProvider{message: "second response"}
	b := New(recorder).
		WithModel("mock").
		WithAPIKey("test")
	if err := b.RestoreMessages(snapshot); err != nil {
		t.Fatalf("restore failed: %v", err)
	}

	collectEvents(b.Prompt("follow up"))

	config := recorder.LastConfig()
	if len(config.Messages) != 3 {
		t.Fatalf("expected restored history plus follow-up prompt, got %d messages", len(config.Messages))
	}
	if config.Messages[0].Content[0].Text != "hello" || config.Messages[1].Content[0].Text != "first response" || config.Messages[2].Content[0].Text != "follow up" {
		t.Fatalf("unexpected provider history: %#v", config.Messages)
	}

	if len(b.Messages()) != 4 {
		t.Fatalf("expected 4 messages after restored follow-up, got %d", len(b.Messages()))
	}
}

func TestAgentSaveStateRestoreStateResumesQueuedFollowUp(t *testing.T) {
	a := New(provider.NewMockProvider()).WithModel("mock").WithAPIKey("test")
	a.SetFollowUpMode(QueueModeAll)
	a.AppendMessage(types.LlmMessage(types.UserTextMessage("existing")))
	a.FollowUp(types.LlmMessage(types.UserTextMessage("queued follow-up")))

	snapshot, err := a.SaveState()
	if err != nil {
		t.Fatalf("save state failed: %v", err)
	}

	b := New(provider.NewMockProvider(provider.MockTextResponse("resumed"))).WithModel("mock").WithAPIKey("test")
	if err := b.RestoreState(snapshot); err != nil {
		t.Fatalf("restore state failed: %v", err)
	}

	collectEvents(b.ContinueLoop())

	msgs := b.Messages()
	if len(msgs) != 3 {
		t.Fatalf("expected existing + queued follow-up + assistant, got %d", len(msgs))
	}
	if msgs[1].Llm == nil || msgs[1].Llm.Role != types.RoleUser || msgs[1].Llm.Content[0].Text != "queued follow-up" {
		t.Fatalf("expected queued follow-up to resume first, got %#v", msgs[1].Llm)
	}
	if msgs[2].Llm == nil || msgs[2].Llm.Content[0].Text != "resumed" {
		t.Fatalf("unexpected resumed assistant message: %#v", msgs[2].Llm)
	}
}

func jsonContains(snapshot, needle string) bool {
	return json.Valid([]byte(snapshot)) && strings.Contains(snapshot, needle)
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
	if msgs[0].Llm == nil || !strings.Contains(msgs[0].Llm.Content[0].Text, "Context compacted") {
		t.Fatalf("expected compaction marker to lead trimmed context, got %#v", msgs[0].Llm)
	}
	if msgs[1].Llm == nil || msgs[1].Llm.Content[0].Text != "new prompt" {
		t.Fatalf("expected newest prompt to be retained, got %#v", msgs[1].Llm)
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

func TestEstimateContextUsesLatestAssistantUsageBaseline(t *testing.T) {
	assistant := types.NewAssistantMessage([]types.Content{types.TextContent("done")}, types.StopReasonStop)
	assistant.Usage = types.Usage{Input: 24, Output: 6}
	toolResult := types.NewToolResultMessage("tool-1", "read_file", []types.Content{types.TextContent("tail follow-up")}, false)
	messages := []types.AgentMessage{
		types.LlmMessage(types.UserTextMessage(strings.Repeat("x", 400))),
		types.LlmMessage(assistant),
		types.LlmMessage(toolResult),
	}

	report := EstimateContext(messages, &ContextConfig{MaxTokens: 100})
	if !report.Estimate.UsesUsageBaseline {
		t.Fatalf("expected usage baseline to be used: %+v", report.Estimate)
	}
	if report.Estimate.BaselineTokens != 30 {
		t.Fatalf("expected baseline tokens 30, got %d", report.Estimate.BaselineTokens)
	}
	if report.Estimate.TrailingTokens <= 0 {
		t.Fatalf("expected trailing tokens to be estimated, got %+v", report.Estimate)
	}
	if report.Estimate.EstimatedTokens != report.Estimate.BaselineTokens+report.Estimate.TrailingTokens {
		t.Fatalf("expected estimate to equal baseline + trailing, got %+v", report.Estimate)
	}
}

func TestLevel1TruncateToolOutputsKeepsHeadAndTail(t *testing.T) {
	toolResult := types.NewToolResultMessage(
		"tool-1",
		"read_file",
		[]types.Content{types.TextContent(`line1
line2
line3
line4
line5
line6`)},
		false,
	)
	compacted := level1TruncateToolOutputs([]types.AgentMessage{types.LlmMessage(toolResult)}, 4)
	got := compacted[0].Llm.Content[0].Text
	if !strings.Contains(got, "line1") || !strings.Contains(got, "line6") {
		t.Fatalf("expected head and tail to remain, got %q", got)
	}
	if !strings.Contains(got, "2 lines truncated") {
		t.Fatalf("expected truncation marker, got %q", got)
	}
}

func TestLevel2SummarizeOldTurnsDropsOldToolResults(t *testing.T) {
	assistant := types.NewAssistantMessage([]types.Content{
		types.TextContent("looked up the repository"),
		types.ToolCallContent("tool-1", "read_file", json.RawMessage(`{"path":"README.md"}`)),
	}, types.StopReasonToolUse)
	toolResult := types.NewToolResultMessage("tool-1", "read_file", []types.Content{types.TextContent("very long tool output")}, false)
	recent := types.UserTextMessage("latest user prompt")

	compacted := level2SummarizeOldTurns([]types.AgentMessage{
		types.LlmMessage(types.UserTextMessage("initial request")),
		types.LlmMessage(assistant),
		types.LlmMessage(toolResult),
		types.LlmMessage(recent),
	}, 1)

	if len(compacted) != 3 {
		t.Fatalf("expected summarized old section plus recent message, got %d", len(compacted))
	}
	if compacted[1].Llm == nil || !strings.HasPrefix(compacted[1].Llm.Content[0].Text, "[Summary]") {
		t.Fatalf("expected summary marker, got %#v", compacted[1].Llm)
	}
	if compacted[2].Llm == nil || compacted[2].Llm.Content[0].Text != "latest user prompt" {
		t.Fatalf("expected recent message to stay intact, got %#v", compacted[2].Llm)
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

func TestAgentOpenAICompatEndToEndToolLoop(t *testing.T) {
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode request failed: %v", err)
		}

		w.Header().Set("Content-Type", "text/event-stream")
		switch requestCount {
		case 1:
			fmt.Fprintln(w, `data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"read_file","arguments":"{\"path\":\"go.mod\"}"}}]}}]}`)
			fmt.Fprintln(w, `data: {"choices":[{"index":0,"finish_reason":"tool_calls"}]}`)
			fmt.Fprintln(w, `data: [DONE]`)
		case 2:
			messages, _ := payload["messages"].([]any)
			if len(messages) != 4 {
				t.Fatalf("unexpected message count on follow-up: %d", len(messages))
			}
			systemOrDeveloper, _ := messages[0].(map[string]any)
			if role := systemOrDeveloper["role"]; role != "system" && role != "developer" {
				t.Fatalf("unexpected system prompt role: %+v", systemOrDeveloper)
			}
			assistant, _ := messages[2].(map[string]any)
			toolCalls, _ := assistant["tool_calls"].([]any)
			if len(toolCalls) != 1 {
				t.Fatalf("expected assistant tool_calls on follow-up, got %+v", assistant)
			}
			toolMsg, _ := messages[3].(map[string]any)
			if toolMsg["role"] != "tool" || toolMsg["tool_call_id"] != "call_1" {
				t.Fatalf("unexpected tool message payload: %+v", toolMsg)
			}
			fmt.Fprintln(w, `data: {"choices":[{"index":0,"delta":{"content":"Read result confirmed."}}]}`)
			fmt.Fprintln(w, `data: {"choices":[{"index":0,"finish_reason":"stop"}]}`)
			fmt.Fprintln(w, `data: [DONE]`)
		default:
			t.Fatalf("unexpected request count: %d", requestCount)
		}
	}))
	defer server.Close()

	a := New(provider.NewOpenAICompatProvider(server.URL)).
		WithModel("gpt-test").
		WithAPIKey("test").
		WithSystemPrompt("Use tools when required.").
		WithTools([]types.AgentTool{testTool{}})

	for range a.Prompt("Read go.mod with the tool and summarize briefly.") {
	}

	if requestCount != 2 {
		t.Fatalf("expected 2 provider calls, got %d", requestCount)
	}
	messages := a.Messages()
	if len(messages) != 4 {
		t.Fatalf("unexpected stored message count: %d", len(messages))
	}
	final := messages[len(messages)-1].AsLlm()
	if final == nil || len(final.Content) == 0 || final.Content[0].Text != "Read result confirmed." {
		t.Fatalf("unexpected final assistant message: %+v", final)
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

func TestAgentZeroSizedBatchFallsBackToParallel(t *testing.T) {
	args, _ := json.Marshal(map[string]any{"path": "test.txt"})
	provider := provider.NewMockProvider(
		provider.MockToolCallResponse(
			provider.MockToolCall{Name: "read_file", Arguments: args},
			provider.MockToolCall{Name: "read_file", Arguments: args},
		),
		provider.MockTextResponse("done"),
	)
	a := New(provider).
		WithModel("mock").
		WithAPIKey("test").
		WithTools([]types.AgentTool{testTool{}}).
		WithToolExecution(types.ToolExecutionStrategy{Type: types.ToolExecutionBatched, Size: 0})

	collectEvents(a.Prompt("run tools"))

	msgs := a.Messages()
	toolResults := 0
	for _, msg := range msgs {
		if msg.Llm != nil && msg.Llm.Role == types.RoleToolResult {
			toolResults++
		}
	}
	if toolResults != 2 {
		t.Fatalf("expected 2 tool results, got %d", toolResults)
	}
	if msgs[len(msgs)-1].Llm == nil || msgs[len(msgs)-1].Llm.Content[0].Text != "done" {
		t.Fatalf("unexpected final assistant message: %#v", msgs[len(msgs)-1].Llm)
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
