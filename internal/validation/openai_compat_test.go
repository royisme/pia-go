package validation

import (
	"context"
	"testing"

	"github.com/yologdev/yoagent/types"
)

func TestRunOpenAICompatValidationStub(t *testing.T) {
	result, err := RunOpenAICompatValidation(context.Background(), Config{UseStub: true})
	if err != nil {
		t.Fatalf("RunOpenAICompatValidation returned error: %v", err)
	}

	if !result.UsedStub {
		t.Fatalf("expected stub mode result")
	}
	if result.ProviderCalls != 2 {
		t.Fatalf("expected 2 provider calls, got %d", result.ProviderCalls)
	}
	if result.ToolStarts != 1 {
		t.Fatalf("expected 1 tool start, got %d", result.ToolStarts)
	}
	if result.ProgressEvents != 1 {
		t.Fatalf("expected 1 progress event, got %d", result.ProgressEvents)
	}
	if result.StopReason != types.StopReasonStop {
		t.Fatalf("expected stop reason %q, got %q", types.StopReasonStop, result.StopReason)
	}
	if result.FinalText != "Validated tool loop end-to-end." {
		t.Fatalf("unexpected final text: %q", result.FinalText)
	}
}
