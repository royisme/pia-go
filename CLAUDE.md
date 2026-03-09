# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

**yoagent** (`github.com/yologdev/yoagent`) is a Go-based self-iterating agent framework. The goal is an agent that can reason, call tools, and ultimately upgrade/evolve itself. The CLI entry point accepts user messages in a REPL loop and drives a streaming LLM agent.

## Commands

```bash
# Build
go build ./...

# Run the CLI (requires env vars)
BAILIAN_API_KEY=<key> MODEL=<model-id> go run main.go

# Run all tests
go test ./...

# Run tests in a specific package
go test ./agent/...
go test ./provider/...

# Run a single test
go test ./agent/ -run TestAgentLoop

# Validate OpenAI compatibility (utility binary)
go run ./cmd/validate-openai-compat/

# Lint (if golangci-lint is installed)
golangci-lint run
```

**Environment variables:**
- `BAILIAN_API_KEY` or `OPENAI_API_KEY` — required API key
- `MODEL` — model ID string (defaults to `qwen-plus` if unset)

## Architecture

### Data flow

```
main.go (REPL) → agent.Agent → AgentLoop → provider.StreamProvider → LLM API
                                    ↓
                              tool execution (tools.AgentTool interface)
                                    ↓
                           steering / follow-up messages
```

### Key packages

| Package | Role |
|---|---|
| `agent/` | `Agent` builder + `AgentLoop` (the core agentic loop) |
| `provider/` | LLM provider abstraction: Anthropic, OpenAI-compat, Azure. `ProviderRegistry` dispatches by `ApiProtocol`. |
| `types/` | Shared value types: `Message`, `Content`, `AgentTool` interface, events, usage, cache config |
| `tools/` | Built-in tool implementations (`tools.Globals()` returns the default set) |
| `skills/` | File-based skill loader — reads `SKILL.md` files with YAML frontmatter, formats them as XML for system prompts |
| `internal/validation/` | OpenAI API compatibility validation |

### Agent loop (`agent/agent_loop.go`)

The loop is the core execution engine:

1. Sends pending messages to the provider via streaming
2. On `stop_reason == tool_use`: collects tool calls, executes them concurrently, appends results
3. Checks **steering messages** (injected mid-loop guidance) and **follow-up messages** after each outer iteration
4. Enforces `ExecutionLimits` (turn count, tool call count) via `ExecutionTracker`
5. Handles retryable provider errors with exponential backoff (`RetryConfig`)
6. Emits typed `AgentEvent`s throughout: `EventAgentStart`, `EventTurnEnd`, `EventAgentEnd`, etc.

`AgentLoopConfig` exposes hooks: `BeforeTurn`, `AfterTurn`, `SteeringMessages`, `FollowUpMessages`, `TransformContext`, `InputFilters`.

### Provider layer (`provider/`)

- `StreamProvider` interface: `Stream(ctx, StreamConfig, chan<- StreamEvent) error`
- `ModelConfig` carries `API ApiProtocol` which selects the provider from `ProviderRegistry`
- Supported protocols: `APIOpenAICompletions`, `APIAnthropicMessages`, `APIAzureOpenAIResponses`
- `ProviderError` is the standard error type; implement `retryableError` interface for automatic retry

### Skills system (`skills/`)

Skills are markdown files (`SKILL.md`) with YAML frontmatter (`name`, `description`). Loaded from directories via `skills.Load(dirs)`, merged with `SkillSet.Merge()`, and injected into system prompts as `<available_skills>` XML via `FormatForPrompt()`. Later directories win on name conflicts.

### Types (`types/types.go`)

Central definitions used across all packages — do not create parallel type hierarchies. Key types:
- `Message` (role: user/assistant/toolResult), `Content` (text/image/thinking/toolCall)
- `AgentTool` interface: `Name()`, `Description()`, `ParametersSchema()`, `Execute()`
- `AgentEvent` + `EventData` for the event stream
- `OverflowPhrases` — string list for detecting context-window overflow errors from providers
