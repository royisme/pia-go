package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/yologdev/yoagent/agent"
	"github.com/yologdev/yoagent/provider"
	"github.com/yologdev/yoagent/tools"
	"github.com/yologdev/yoagent/types"
)

func main() {
	apiKey := os.Getenv("BAILIAN_API_KEY")
	if apiKey == "" {
		apiKey = os.Getenv("OPENAI_API_KEY")
	}
	if apiKey == "" {
		fmt.Fprintln(os.Stderr, "Error: Please set BAILIAN_API_KEY or OPENAI_API_KEY environment variable")
		os.Exit(1)
	}

	model := os.Getenv("MODEL")
	if model == "" {
		model = "qwen3.5-plus"
	}

	baseURL := os.Getenv("BASE_URL")
	if baseURL == "" {
		baseURL = "https://dashscope.aliyuncs.com/compatible-mode/v1"
	}

	// Create provider
	p := provider.NewOpenAICompatProvider(baseURL).
		WithHeader("Authorization", "Bearer "+apiKey)

	// Create agent with built-in tools
	a := agent.New(p).
		WithModel(model).
		WithAPIKey(apiKey).
		WithSystemPrompt("You are a helpful AI assistant. You have access to tools for file operations and shell commands.").
		WithTools(tools.Globals()).
		WithThinking(types.ThinkingOff)

	fmt.Println("yoagent CLI - Type 'exit' or 'quit' to stop")
	fmt.Println("Model:", model)
	fmt.Println()

	scanner := bufio.NewScanner(os.Stdin)

	for {
		fmt.Print("> ")
		if !scanner.Scan() {
			break
		}

		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			continue
		}

		if input == "exit" || input == "quit" {
			break
		}

		// Run agent
		events := a.Prompt(input)

		var currentContent strings.Builder

		for event := range events {
			switch event.Type {
			case types.EventTurnStart:
				// fmt.Println("\n[Turn starting...]")

			case types.EventMessageUpdate:
				var data types.EventData
				if err := json.Unmarshal(event.Data, &data); err == nil {
					if data.DeltaType == types.StreamDeltaText {
						fmt.Print(data.Delta)
						currentContent.WriteString(data.Delta)
					}
				}

			case types.EventToolExecutionStart:
				var data types.EventData
				if err := json.Unmarshal(event.Data, &data); err == nil {
					fmt.Printf("\n\n🔧 Executing tool: %s\n", data.ToolName)
				}

			case types.EventToolExecutionUpdate:
				// Partial results (not sent to LLM)

			case types.EventToolExecutionEnd:
				var data types.EventData
				if err := json.Unmarshal(event.Data, &data); err == nil {
					if data.Result != nil && len(data.Result.Content) > 0 {
						for _, c := range data.Result.Content {
							if c.Type == types.ContentTypeText {
								fmt.Printf("Result: %s\n", truncate(c.Text, 200))
							}
						}
					}
					if data.IsError {
						fmt.Println("❌ Tool execution failed")
					} else {
						fmt.Println("✅ Tool execution complete")
					}
				}

			case types.EventMessageEnd:
				// Message complete

			case types.EventTurnEnd:
				fmt.Println()

			case types.EventAgentEnd:
				// Agent finished

			case types.EventInputRejected:
				var data types.EventData
				if err := json.Unmarshal(event.Data, &data); err == nil {
					fmt.Printf("❌ Input rejected: %s\n", data.Reason)
				}

			case types.EventProgressMessage:
				var data types.EventData
				if err := json.Unmarshal(event.Data, &data); err == nil {
					fmt.Printf("\n[Progress] %s\n", data.Text)
				}
			}
		}

		fmt.Println()
	}
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

var _ = context.Background()
