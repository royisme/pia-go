package main

import (
	"context"
	"fmt"
	"os"

	"github.com/yologdev/yoagent/internal/validation"
)

func main() {
	config, err := validation.ConfigFromEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid validation config: %v\n", err)
		os.Exit(2)
	}

	result, err := validation.RunOpenAICompatValidation(context.Background(), config)
	if err != nil {
		fmt.Fprintf(os.Stderr, "validation run failed: %v\n", err)
		os.Exit(1)
	}

	mode := "remote"
	if result.UsedStub {
		mode = "stub"
	}

	fmt.Printf("mode=%s\n", mode)
	fmt.Printf("base_url=%s\n", result.BaseURL)
	fmt.Printf("model=%s\n", result.Model)
	fmt.Printf("thinking=%s\n", result.Thinking)
	fmt.Printf("prompt=%s\n", result.Prompt)
	if result.UsedStub {
		fmt.Printf("provider_calls=%d\n", result.ProviderCalls)
	}
	fmt.Printf("tool_starts=%d\n", result.ToolStarts)
	fmt.Printf("progress_events=%d\n", result.ProgressEvents)
	fmt.Printf("stop_reason=%s\n", result.StopReason)
	if result.ErrorMessage != "" {
		fmt.Printf("error=%s\n", result.ErrorMessage)
	}
	fmt.Printf("final_text=%s\n", result.FinalText)
}
