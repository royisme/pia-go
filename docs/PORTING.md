# yoagent Go Porting Tracker

Source of truth: Rust reference at `/Users/royzhu/software/myproject/go/yoagent_ref`.

## Goal
Port yoagent to idiomatic Go with staged, testable progress toward feature parity.

## Status Legend
- ✅ Done
- 🚧 Partial / follow-up remains
- ❌ Not Done
- ⏸ Deferred

## Current Snapshot

### Implemented parity
- ✅ Agent loop: basic prompt → stream → tools → loop flow is implemented.
- ✅ Event stream: agent, message, and tool lifecycle events exist.
- ✅ Tool progress events: `ToolContext.OnProgress` emits public `progressMessage` agent events and stays out of LLM context.
- ✅ Steering / interrupt / follow-up: active loop cancellation, inherited tool cancellation, and queued follow-up handling are implemented and covered by tests.
- ✅ Built-in tools: `bash`, `read`, `write`, `edit`, `list`, and `search` are present.
- ✅ State persistence: save / restore message flow is implemented.
- ✅ Context tracking: explicit context estimate/report plus estimated-budget compaction is implemented.
- ✅ Skills loading: AgentSkills-style discovery is present.
- ✅ CLI: interactive CLI is present.
- ✅ Test baseline: `go test ./...` passes as of T005.

### Partial parity / known gaps
- 🚧 Multi-provider runtime: OpenAI-compatible runtime plus a thin Azure OpenAI adapter are implemented.
- 🚧 Additional providers: Anthropic, Google, and Bedrock remain configuration-surface only and do not yet have concrete runtime implementations.

### Deferred / remaining work
- ❌ Additional provider runtimes for non-OpenAI-compatible APIs.
- ❌ Any parity gaps not yet captured by task docs should be added before new implementation work starts.

## Feature Matrix

| Area | Status | Notes |
|---|---:|---|
| Agent loop | ✅ | Basic prompt → stream → tools → loop implemented |
| Event stream | ✅ | Core agent/message/tool lifecycle exists |
| Tool progress events | ✅ | `ToolContext.OnProgress` emits public `progressMessage` agent events without entering LLM context |
| Steering / interrupt / follow-up | ✅ | Abort cancels the active loop/stream, tool cancellation tokens inherit loop cancellation, and queued steering/follow-up messages are consumed reliably |
| Built-in tools | ✅ | `bash`, `read`, `write`, `edit`, `list`, and `search` present |
| State persistence | ✅ | Save/restore messages implemented |
| Context tracking | ✅ | Estimated-budget compaction preserves recent messages while trimming older context |
| Multi-provider API surface | ✅ | Registry/model config drive per-model base URL, header, and provider-name overrides; Azure OpenAI adapter registered |
| Concrete provider implementations | 🚧 | OpenAI-compatible runtime and Azure OpenAI adapter implemented; Anthropic/Google/Bedrock remain pending |
| Skills loading | ✅ | AgentSkills-style discovery present |
| CLI | ✅ | Interactive CLI present |
| Tests | ✅ | `go test ./...` passes during T005 |

## Work Queue
1. ✅ T001 - Tool progress event pipeline
2. ✅ T002 - Context tracking and compaction structure
3. ✅ T003 - Steering / interrupt reliability
4. ✅ T004 - Provider expansion surface / compatibility layer
5. ✅ T005 - Docs parity cleanup + repo hygiene
