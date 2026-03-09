# Provider Config Examples

This document shows the approved provider setup paths for the Go port:
- OpenAI via the OpenAI-compatible transport
- LiteLLM Proxy via the same OpenAI-compatible transport
- Anthropic via the native Anthropic adapter

All examples assume you are using the default provider registry:

```go
registry := provider.DefaultRegistry()
```

## OpenAI

Use `provider.OpenAIModel(...)` when talking directly to OpenAI.

```go
registry := provider.DefaultRegistry()

agent := agent.New(registry).
	WithAPIKey(os.Getenv("OPENAI_API_KEY")).
	WithModelConfig(provider.OpenAIModel("gpt-4o-mini")).
	WithSystemPrompt("You are a helpful assistant.")
```

`provider.OpenAIModel(...)` defaults the base URL to `https://api.openai.com/v1` and keeps the provider name as `openai`.

## LiteLLM Proxy

Use `provider.LiteLLMProxyModel(...)` when routing through a LiteLLM Proxy endpoint.

```go
registry := provider.DefaultRegistry()

agent := agent.New(registry).
	WithAPIKey(os.Getenv("LITELLM_API_KEY")).
	WithModelConfig(provider.LiteLLMProxyModel(
		"http://localhost:4000/v1",
		"gpt-4o-mini",
	)).
	WithSystemPrompt("You are a helpful assistant.")
```

If your proxy needs extra headers, add them through `ModelConfig.Headers`.

```go
model := provider.LiteLLMProxyModel("http://localhost:4000/v1", "gpt-4o-mini")
model.Headers = map[string]string{
	"X-Workspace": "dev",
}

agent := agent.New(provider.DefaultRegistry()).
	WithAPIKey(os.Getenv("LITELLM_API_KEY")).
	WithModelConfig(model)
```

## Anthropic

Use `provider.AnthropicModel(...)` for the native Anthropic adapter.

```go
registry := provider.DefaultRegistry()

agent := agent.New(registry).
	WithAPIKey(os.Getenv("ANTHROPIC_API_KEY")).
	WithModelConfig(provider.AnthropicModel("claude-3-5-haiku-latest")).
	WithSystemPrompt("You are a helpful assistant.")
```

For a custom Anthropic-compatible gateway or extra headers, override the model config directly.

```go
model := provider.AnthropicModel("claude-3-5-haiku-latest")
model.BaseURL = "https://anthropic-gateway.example.com"
model.Headers = map[string]string{
	"X-Env": "staging",
}

agent := agent.New(provider.DefaultRegistry()).
	WithAPIKey(os.Getenv("ANTHROPIC_API_KEY")).
	WithModelConfig(model)
```

## Notes

- `agent.WithModelConfig(...)` is the preferred way to select provider/runtime behavior.
- `provider.DefaultRegistry()` already registers the supported provider adapters for the approved paths.
- These examples are config-only; they do not make real network calls in tests.
