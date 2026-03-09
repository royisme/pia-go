package agent

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/yologdev/yoagent/provider"
	"github.com/yologdev/yoagent/types"
)

func makeSubAgentTool(t *testing.T, responses ...provider.MockResponse) *SubAgentTool {
	t.Helper()
	if len(responses) == 0 {
		responses = []provider.MockResponse{provider.MockTextResponse("hello from sub-agent")}
	}
	mock := provider.NewMockProvider(responses...)
	return NewSubAgentTool(
		"test-sub-agent",
		"A test sub-agent",
		"You are a helpful sub-agent.",
		nil,
		mock,
		provider.ModelConfig{ID: "mock-model"},
	)
}

func newToolCtx() types.ToolContext {
	cancel := types.NewCancellationToken()
	return types.ToolContext{
		ToolCallID: "test-call-id",
		ToolName:   "test-sub-agent",
		Cancel:     cancel,
		OnProgress: nil,
	}
}

// TestSubAgent_NormalExecution verifies that Execute returns the sub-agent's
// response text.
func TestSubAgent_NormalExecution(t *testing.T) {
	tool := makeSubAgentTool(t, provider.MockTextResponse("hello from sub-agent"))

	params, _ := json.Marshal(map[string]string{"task": "say hello"})
	result, err := tool.Execute(params, newToolCtx())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Content) == 0 {
		t.Fatal("expected non-empty content")
	}
	got := result.Content[0].Text
	if got != "hello from sub-agent" {
		t.Errorf("expected 'hello from sub-agent', got %q", got)
	}
}

// TestSubAgent_ContextCancellation verifies that Execute returns promptly when
// the parent CancellationToken is cancelled, and returns a cancellation error.
func TestSubAgent_ContextCancellation(t *testing.T) {
	// Use a blocking mock that hangs until its context is cancelled.
	// This ensures Execute cannot complete normally before we cancel it.
	mock := provider.NewMockProvider(provider.MockBlockingResponse())
	tool := NewSubAgentTool(
		"cancel-sub-agent",
		"A cancellable sub-agent",
		"You are a sub-agent.",
		nil,
		mock,
		provider.ModelConfig{ID: "mock-model"},
	)

	cancelToken := types.NewCancellationToken()
	ctx := types.ToolContext{
		ToolCallID: "cancel-test",
		ToolName:   "cancel-sub-agent",
		Cancel:     cancelToken,
	}

	params, _ := json.Marshal(map[string]string{"task": "do something slow"})

	done := make(chan error, 1)
	go func() {
		_, err := tool.Execute(params, ctx)
		done <- err
	}()

	// Give the sub-agent a moment to start its blocking provider call, then cancel.
	time.Sleep(50 * time.Millisecond)
	cancelToken.Cancel()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected a cancellation error, got nil")
		}
		if !strings.Contains(err.Error(), "cancelled") {
			t.Errorf("expected error to mention cancellation, got: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Execute did not return within 3 seconds after context cancellation")
	}
}

// TestSubAgent_RecursiveFilter verifies that SubAgentTool instances in the
// tools list are filtered out during construction.
func TestSubAgent_RecursiveFilter(t *testing.T) {
	mock := provider.NewMockProvider(provider.MockTextResponse("hi"))

	inner := NewSubAgentTool(
		"inner-sub-agent",
		"inner",
		"inner prompt",
		nil,
		mock,
		provider.ModelConfig{ID: "mock-model"},
	)

	// Provide a mix of a regular tool stub and a SubAgentTool.
	// Since we can't create an anonymous struct implementing an interface in Go
	// without a named type, we rely on SubAgentTool itself as a "normal" tool
	// by embedding it — but the filter checks *SubAgentTool specifically.
	// Instead, pass inner twice and check both are filtered.

	outer := NewSubAgentTool(
		"outer-sub-agent",
		"outer",
		"outer prompt",
		[]types.AgentTool{inner, inner}, // two SubAgentTools → both filtered
		mock,
		provider.ModelConfig{ID: "mock-model"},
	)

	if len(outer.tools) != 0 {
		t.Errorf("expected 0 tools after filtering SubAgentTools, got %d", len(outer.tools))
	}
}

// TestSubAgent_ProgressForwarding verifies that OnProgress is called during
// execution.
func TestSubAgent_ProgressForwarding(t *testing.T) {
	tool := makeSubAgentTool(t, provider.MockTextResponse("progress test"))

	var progressMsgs []string
	cancelToken := types.NewCancellationToken()
	ctx := types.ToolContext{
		ToolCallID: "progress-test",
		ToolName:   "test-sub-agent",
		Cancel:     cancelToken,
		OnProgress: func(text string) {
			progressMsgs = append(progressMsgs, text)
		},
	}

	params, _ := json.Marshal(map[string]string{"task": "test progress"})
	_, err := tool.Execute(params, ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(progressMsgs) == 0 {
		t.Error("expected at least one progress message, got none")
	}
	for _, msg := range progressMsgs {
		if len(msg) < len("[sub-agent: test-sub-agent] ") {
			t.Errorf("progress message too short: %q", msg)
		}
	}
}
