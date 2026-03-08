# API Design

## Packages

- `agent` — stateful agent wrapper, core loop, retry, context limits.
- `provider` — stream provider interface, model descriptors, provider registry, OpenAI-compatible runtime, mock provider.
- `tools` — built-in coding tools.
- `skills` — AgentSkills-compatible skill discovery/formatting.
- `types` — cross-package domain types.

## Public API shape

### Create an agent

```go
p := provider.NewOpenAICompatProvider("https://api.openai.com")
a := agent.New(p).
    WithModel("gpt-4o-mini").
    WithAPIKey(os.Getenv("OPENAI_API_KEY")).
    WithSystemPrompt("You are a helpful assistant.").
    WithTools(tools.Globals())
```

### Stream events

```go
events := a.Prompt("find TODOs in this repo")
for event := range events {
    // consume `types.AgentEvent`
}
```

### Multi-provider registration

```go
registry := provider.DefaultRegistry()
registry.Register(provider.APIOpenAICompletions, provider.NewOpenAICompatProvider("http://localhost:1234"))
```

## Design choices

- Favor plain Go structs over deep interface trees.
- Keep provider runtime behind a single `StreamProvider` interface.
- Keep tool contracts JSON-shaped to match LLM tool calling payloads.
- Keep events append-only and UI-friendly.
