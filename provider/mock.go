package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/yologdev/yoagent/types"
)

type MockToolCall struct {
	Name      string
	Arguments json.RawMessage
}

type MockResponse struct {
	Text      string
	ToolCalls []MockToolCall
	Err       error
	Block     bool // if true, Stream blocks until ctx is cancelled
}

type MockProvider struct {
	mu        sync.Mutex
	responses []MockResponse
}

func NewMockProvider(responses ...MockResponse) *MockProvider {
	return &MockProvider{responses: responses}
}

func MockTextResponse(text string) MockResponse {
	return MockResponse{Text: text}
}

func MockToolCallResponse(calls ...MockToolCall) MockResponse {
	return MockResponse{ToolCalls: calls}
}

// MockBlockingResponse returns a MockResponse that blocks Stream until the
// context is cancelled, simulating a slow or hung provider.
func MockBlockingResponse() MockResponse {
	return MockResponse{Block: true}
}

func (p *MockProvider) Stream(ctx context.Context, config StreamConfig, events chan<- StreamEvent) error {
	p.mu.Lock()
	var response MockResponse
	if len(p.responses) == 0 {
		response = MockResponse{Text: "(no more mock responses)"}
	} else {
		response = p.responses[0]
		p.responses = p.responses[1:]
	}
	p.mu.Unlock()

	if response.Err != nil {
		return response.Err
	}
	if response.Block {
		<-ctx.Done()
		return &ProviderError{Cancelled: true}
	}
	select {
	case <-ctx.Done():
		return &ProviderError{Cancelled: true}
	default:
	}

	events <- StreamEvent{Type: StreamEventStart}
	if response.Text != "" {
		events <- StreamEvent{Type: StreamEventTextDelta, ContentIndex: 0, Delta: response.Text}
		msg := types.NewAssistantMessage([]types.Content{types.TextContent(response.Text)}, types.StopReasonStop)
		msg.Model = config.Model
		msg.Provider = "mock"
		events <- StreamEvent{Type: StreamEventDone, Message: &msg}
		return nil
	}

	content := make([]types.Content, 0, len(response.ToolCalls))
	for i, call := range response.ToolCalls {
		id := fmt.Sprintf("mock-tool-%d", i)
		events <- StreamEvent{Type: StreamEventToolCallStart, ContentIndex: i, ID: id, Name: call.Name}
		events <- StreamEvent{Type: StreamEventToolCallDelta, ContentIndex: i, ID: id, Name: call.Name, Delta: string(call.Arguments)}
		events <- StreamEvent{Type: StreamEventToolCallEnd, ContentIndex: i, ID: id, Name: call.Name}
		content = append(content, types.ToolCallContent(id, call.Name, call.Arguments))
	}
	msg := types.NewAssistantMessage(content, types.StopReasonToolUse)
	msg.Model = config.Model
	msg.Provider = "mock"
	events <- StreamEvent{Type: StreamEventDone, Message: &msg}
	return nil
}
