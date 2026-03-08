# Feature Matrix

Date: 2026-03-08
Source of truth: `yoagent_ref` Rust implementation plus its docs/tests.

## Phase 0

| Area | Rust ref | Go status | Notes |
|---|---|---:|---|
| Stateful agent wrapper | Yes | Done | `agent/agent.go` |
| Prompt → stream → tools → loop | Yes | Done | `agent/agent_loop.go` |
| Event stream | Yes | Done | agent/message/tool lifecycle events |
| Persistence save/restore | Yes | Done | JSON message snapshot |
| Skills loading | Yes | Done | AgentSkills-style `SKILL.md` |
| Built-in tools | Yes | Done | bash/read/write/edit/list/search |
| Retry/backoff | Yes | Done | Exponential backoff on retryable provider errors |
| Provider registry | Yes | Done | `provider/registry.go` |
| Model/API config | Yes | Done | `provider/model.go` |
| Context compaction | Yes | Partial | approximate token budget + truncation strategy |
| Multi-provider protocols | 7 protocols | Partial | registry/API modeled; OpenAI-compatible runtime implemented |
| CLI | Yes | Done | `main.go` interactive loop |
| Tests | Yes | Done | loop/provider/skills/tools coverage |

## Non-goals in this pass

- Native Anthropic/Google/Bedrock wire implementations.
- Sub-agent/MCP parity.
- Prompt-caching provider semantics beyond config surface.

These are isolated behind `provider.StreamProvider` and `provider.ModelConfig` so they can be added without breaking the public API.
