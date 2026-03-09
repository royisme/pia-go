package validation

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"

	"github.com/yologdev/yoagent/agent"
	"github.com/yologdev/yoagent/provider"
	"github.com/yologdev/yoagent/types"
)

const (
	defaultBaseURL        = "https://api.openai.com/v1"
	defaultExternalPrompt = "Reply with exactly VALIDATION_OK and nothing else."
	defaultStubPrompt     = "Read go.mod and summarize briefly."
	defaultModel          = "gpt-4o-mini"
)

type Config struct {
	BaseURL      string
	Model        string
	APIKey       string
	Prompt       string
	SystemPrompt string
	Thinking     types.ThinkingLevel
	UseStub      bool
}

type Result struct {
	BaseURL        string
	Model          string
	Prompt         string
	Thinking       types.ThinkingLevel
	UsedStub       bool
	ProviderCalls  int
	ToolStarts     int
	ProgressEvents int
	StopReason     types.StopReason
	FinalText      string
	ErrorMessage   string
}

func DefaultConfig() Config {
	return Config{
		BaseURL:      defaultBaseURL,
		Model:        defaultModel,
		Prompt:       defaultExternalPrompt,
		SystemPrompt: "You are a concise validation assistant.",
		Thinking:     types.ThinkingOff,
	}
}

func ConfigFromEnv() (Config, error) {
	config := DefaultConfig()
	config.BaseURL = strings.TrimSpace(os.Getenv("YOAGENT_VALIDATE_BASE_URL"))
	config.Model = firstNonEmpty(strings.TrimSpace(os.Getenv("YOAGENT_VALIDATE_MODEL")), config.Model)
	config.APIKey = os.Getenv("YOAGENT_VALIDATE_API_KEY")
	config.Prompt = firstNonEmpty(strings.TrimSpace(os.Getenv("YOAGENT_VALIDATE_PROMPT")), config.Prompt)
	config.SystemPrompt = firstNonEmpty(strings.TrimSpace(os.Getenv("YOAGENT_VALIDATE_SYSTEM_PROMPT")), config.SystemPrompt)

	thinking, err := parseThinkingLevel(firstNonEmpty(strings.TrimSpace(os.Getenv("YOAGENT_VALIDATE_THINKING")), string(config.Thinking)))
	if err != nil {
		return Config{}, err
	}
	config.Thinking = thinking

	if raw := strings.TrimSpace(os.Getenv("YOAGENT_VALIDATE_STUB")); raw != "" {
		useStub, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, fmt.Errorf("parse YOAGENT_VALIDATE_STUB: %w", err)
		}
		config.UseStub = useStub
	}

	if config.UseStub && strings.TrimSpace(os.Getenv("YOAGENT_VALIDATE_PROMPT")) == "" {
		config.Prompt = defaultStubPrompt
	}

	return config, nil
}

func RunOpenAICompatValidation(ctx context.Context, config Config) (Result, error) {
	config = withDefaults(config)
	result := Result{
		BaseURL:  config.BaseURL,
		Model:    config.Model,
		Prompt:   config.Prompt,
		Thinking: config.Thinking,
		UsedStub: config.UseStub,
	}

	baseURL := config.BaseURL
	var closeStub func()
	if config.UseStub {
		baseURL, closeStub = newStubServer(&result)
		defer closeStub()
		result.BaseURL = baseURL
	}

	modelConfig := provider.LocalOpenAICompatModel(baseURL, config.Model)
	p := provider.NewOpenAICompatProvider(baseURL)
	a := agent.New(p).
		WithModel(config.Model).
		WithModelConfig(modelConfig).
		WithAPIKey(config.APIKey).
		WithSystemPrompt(config.SystemPrompt).
		WithThinking(config.Thinking).
		WithTools([]types.AgentTool{validationReadTool{}})

	for event := range a.Prompt(config.Prompt) {
		switch event.Type {
		case types.EventToolExecutionStart:
			result.ToolStarts++
		case types.EventProgressMessage:
			result.ProgressEvents++
		}
	}

	if len(a.Messages()) == 0 {
		return result, fmt.Errorf("validation finished without messages")
	}

	final := a.Messages()[len(a.Messages())-1].AsLlm()
	if final == nil {
		return result, fmt.Errorf("final message is not an llm message")
	}

	result.StopReason = final.StopReason
	result.FinalText = firstTextContent(final.Content)
	if final.ErrorMessage != nil {
		result.ErrorMessage = *final.ErrorMessage
	}

	return result, nil
}

type validationReadTool struct{}

func (validationReadTool) Name() string { return "read_repo_marker" }

func (validationReadTool) Label() string { return "Read Repo Marker" }

func (validationReadTool) Description() string {
	return "Read a small marker from the repo for validation."
}

func (validationReadTool) ParametersSchema() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}},"additionalProperties":true}`)
}

func (validationReadTool) Execute(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error) {
	if ctx.OnProgress != nil {
		ctx.OnProgress("Read 1 lines from go.mod")
	}
	return types.TextToolResult("module github.com/yologdev/yoagent"), nil
}

func newStubServer(result *Result) (string, func()) {
	turn := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		turn++
		result.ProviderCalls = turn
		w.Header().Set("Content-Type", "text/event-stream")
		switch turn {
		case 1:
			fmt.Fprintln(w, `data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"read_repo_marker","arguments":"{\"path\":\"go.mod\"}"}}]}}]}`)
			fmt.Fprintln(w, `data: {"choices":[{"index":0,"finish_reason":"tool_calls"}]}`)
			fmt.Fprintln(w, `data: [DONE]`)
		case 2:
			fmt.Fprintln(w, `data: {"choices":[{"index":0,"delta":{"content":"Validated tool loop end-to-end."}}]}`)
			fmt.Fprintln(w, `data: {"choices":[{"index":0,"finish_reason":"stop"}],"usage":{"input":21,"output":8}}`)
			fmt.Fprintln(w, `data: [DONE]`)
		default:
			http.Error(w, "unexpected validation turn", http.StatusBadRequest)
		}
	}))

	return server.URL, server.Close
}

func parseThinkingLevel(value string) (types.ThinkingLevel, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", string(types.ThinkingOff):
		return types.ThinkingOff, nil
	case string(types.ThinkingMinimal):
		return types.ThinkingMinimal, nil
	case string(types.ThinkingLow):
		return types.ThinkingLow, nil
	case string(types.ThinkingMedium):
		return types.ThinkingMedium, nil
	case string(types.ThinkingHigh):
		return types.ThinkingHigh, nil
	default:
		return "", fmt.Errorf("unsupported thinking level %q", value)
	}
}

func withDefaults(config Config) Config {
	defaults := DefaultConfig()
	config.Model = firstNonEmpty(strings.TrimSpace(config.Model), defaults.Model)
	config.SystemPrompt = firstNonEmpty(strings.TrimSpace(config.SystemPrompt), defaults.SystemPrompt)
	if config.UseStub {
		config.Prompt = firstNonEmpty(strings.TrimSpace(config.Prompt), defaultStubPrompt)
	} else {
		config.Prompt = firstNonEmpty(strings.TrimSpace(config.Prompt), defaults.Prompt)
		config.BaseURL = firstNonEmpty(config.BaseURL, defaults.BaseURL)
	}
	if config.Thinking == "" {
		config.Thinking = defaults.Thinking
	}
	config.BaseURL = strings.TrimSpace(config.BaseURL)
	return config
}

func firstTextContent(content []types.Content) string {
	for _, part := range content {
		if part.Type == types.ContentTypeText {
			return part.Text
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
