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
- ✅ Event stream: agent, message, and tool lifecycle events exist, with tighter T012 sequencing and accumulated streaming update payloads.
- ✅ Tool runtime events: `ToolContext.OnProgress` and `ToolContext.OnUpdate` emit public runtime events and stay out of LLM context.
- ✅ Steering / interrupt / follow-up: active loop cancellation, inherited tool cancellation, and queued follow-up handling are implemented and covered by tests.
- ✅ Built-in tools: `bash`, `read`, `write`, `edit`, `list`, and `search` are present, with T013 tightening around bash timeout/output handling, bounded list/search output, relative path traversal rejection, and line-numbered file reads.
- ✅ State persistence: flat message snapshots, backward-compatible restore, richer state snapshots, and resume helpers are implemented.
- ✅ Context tracking: explicit context estimate/report, usage-aware estimation baseline, and tiered compaction (tool-output truncation → old-turn summarization → first/recent retention) are implemented.
- ✅ Skills loading: AgentSkills-style discovery is present, with Rust-aligned system-prompt injection via `Agent.WithSkills()`, later-directory override semantics, and tolerant frontmatter parsing for real AgentSkills metadata blocks.
- ✅ CLI: interactive CLI is present.
- ✅ In-repo validation entrypoint: T018 adds `go run ./cmd/validate-openai-compat` for repo-local OpenAI-compatible validation, with env-configurable base URL / model / API key / prompt / thinking level and a built-in stub mode that replaces the old `/tmp` harnesses.
- ✅ Provider config examples: OpenAI, LiteLLM Proxy, and Anthropic setup examples are documented.
- ✅ End-to-end validation baseline: T016 now covers a real OpenAI-compatible SSE stream, a full agent → tool → follow-up loop against a local stub provider, and a live attempt against Roy's local OpenAI-compatible endpoint with the observed failure recorded.
- ✅ OpenAI-compatible parity follow-up: T017 aligns request-side compat gating (`developer` vs `system`, `reasoning_effort`, max-token field, usage-in-stream opt-in), broadens reasoning stream parsing, and preserves final thinking blocks in streamed assistant messages.
- ✅ Test baseline: `go test ./...` passes as of T018.

### Partial parity / known gaps
- 🚧 Multi-provider runtime: OpenAI-compatible runtime is now the explicit default path for OpenAI and LiteLLM Proxy, plus Azure OpenAI and expanded Anthropic native adapters are implemented.
- 🚧 Additional providers: Google and Bedrock remain configuration-surface only and do not yet have concrete runtime implementations.

### Runtime validation status (T016)

#### Validated in this repo/runtime
- ✅ OpenAI-compatible SSE parsing now handles standard `text/event-stream` `data:` chunks instead of only raw concatenated JSON objects.
- ✅ OpenAI-compatible assistant tool calls now round-trip into the next request as assistant `tool_calls` plus tool-result `role=tool` messages.
- ✅ Final assistant messages from the OpenAI-compatible stream preserve tool calls, so the Go agent loop actually executes tools and performs the follow-up provider turn.
- ✅ OpenAI-compatible request building now uses compat-gated `reasoning_effort` rather than the previous Go-only `thinking: {type:"enabled"}` payload on the chat/completions path.
- ✅ OpenAI-compatible reasoning parsing now accepts Rust-style `reasoning_content` and `reasoning` deltas, keeps a legacy `thinking` fallback, and preserves final thinking content in the assistant message.
- ✅ OpenAI-compatible default compat behavior is now more conservative: generic compat models keep the default `openai` thinking format instead of inferring provider-specific formats, and OpenAI-chat model defaults include explicit context/max-token baselines without globally asserting reasoning support.
- ✅ A real end-to-end runtime harness (outside `go test`) exercised prompt → streamed tool call → tool execution/progress event → follow-up streamed assistant reply using the translated Go runtime.

#### Validation entrypoint status (T018)
- ✅ The old ad hoc `/tmp/yoagent_runtime_validation*.go` flow is now replaced by the in-repo command `go run ./cmd/validate-openai-compat`.
- ✅ `YOAGENT_VALIDATE_STUB=1 go run ./cmd/validate-openai-compat` now exercises a deterministic repo-local OpenAI-compatible SSE path with prompt → tool call → tool progress event → follow-up assistant reply.
- ✅ On March 8, 2026, the same command was run against Roy's local endpoint `http://127.0.0.1:8288/v1` with model `z-lab/Qwen3.5-4B-PARO`, confirming that the repo-local entrypoint can hit the live OpenAI-compatible path without any `/tmp` harness.
- ⚠️ That March 8, 2026 Roy-endpoint run returned visible reasoning markup plus `VALIDATION_OK` even with `YOAGENT_VALIDATE_THINKING=off`, so transport/runtime wiring succeeded but endpoint-side reasoning suppression is still not guaranteed by this repo alone.

#### Representative validation usage
- Stubbed repo-local tool-loop validation:
  - `YOAGENT_VALIDATE_STUB=1 go run ./cmd/validate-openai-compat`
- Roy local OpenAI-compatible endpoint example (no API key required):
  - `YOAGENT_VALIDATE_BASE_URL=http://127.0.0.1:8288/v1 YOAGENT_VALIDATE_MODEL=z-lab/Qwen3.5-4B-PARO YOAGENT_VALIDATE_PROMPT='Reply with exactly VALIDATION_OK and nothing else.' YOAGENT_VALIDATE_THINKING=off go run ./cmd/validate-openai-compat`
- Generic custom endpoint example:
  - `YOAGENT_VALIDATE_BASE_URL=https://example.com/v1 YOAGENT_VALIDATE_MODEL=my-model YOAGENT_VALIDATE_API_KEY=sk-... YOAGENT_VALIDATE_PROMPT='Say VALIDATION_OK' YOAGENT_VALIDATE_THINKING=minimal go run ./cmd/validate-openai-compat`

#### Exercised against Roy's local OpenAI-compatible endpoint
- ✅ The repo-local validation entrypoint reached `http://127.0.0.1:8288/v1` with model `z-lab/Qwen3.5-4B-PARO` on March 8, 2026.
- ✅ The Go runtime received a successful model response containing `VALIDATION_OK`, confirming the live OpenAI-compatible path works end-to-end after Roy's server-side fix.
- ⚠️ The same run still returned visible reasoning markup alongside `VALIDATION_OK` even with `YOAGENT_VALIDATE_THINKING=off`, so endpoint-side reasoning suppression remains outside the repo-local parity guarantee.

#### Anthropic status
- ⚠️ No live Anthropic credential was available in the current environment, so native Anthropic runtime validation could not be executed end-to-end against the real API in T016.
- ✅ Anthropic adapter behavior remains covered by existing provider tests for message/tool translation and unified stream-event mapping.
- ⚠️ Therefore Anthropic live network/tool-loop behavior remains unvalidated in this environment.

### Anthropic runtime scope

#### Supported inside the current unified runtime model
- Anthropic native Messages streaming through the dedicated `anthropic` adapter.
- User content blocks that fit the current shared content model: text and image.
- Assistant content blocks that fit the current shared content model: text, thinking, and tool use.
- Tool result messages that fit the current shared content model: text/image payloads plus `is_error`.
- Usage normalization for input/output/cache tokens, including merged final usage from streaming deltas.
- Stop-reason normalization for `tool_use`, `end_turn`, `stop_sequence`, `pause_turn`, `max_tokens`, `refusal`, and context-window exhaustion mapped into existing unified stop states.

#### Intentionally out of scope for now
- Anthropic server-tool families and their result block families (for example server tool use, web/code/bash/text-editor/tool-search/container-upload blocks).
- Anthropic-native content types that do not fit yoagent's current shared message model, such as document/search-result/tool-reference style payloads.
- Provider-specific public API expansion or cross-provider runtime redesign just to expose Anthropic-only special cases.

Unsupported role/content combinations now fail fast during Anthropic request building instead of being silently dropped.

### Deferred / remaining work
- ⚠️ Anthropic live runtime validation remains pending until `ANTHROPIC_API_KEY` is available.
- ⏸ OpenAI Responses should remain a separate future adapter if scope expands; it should not replace the current OpenAI-compatible chat/completions path.
- ⏸ Additional provider runtimes for non-OpenAI-compatible APIs (for example Google / Bedrock) remain explicitly deferred.

## Feature Matrix

| Area | Status | Notes |
|---|---:|---|
| Agent loop | ✅ | Basic prompt → stream → tools → loop implemented |
| Event stream | ✅ | T012 tightened lifecycle ordering so `turnEnd` now closes after tool execution/results, and streaming `messageUpdate` payloads carry accumulated partial state |
| Tool runtime events | ✅ | `ToolContext.OnProgress` and `ToolContext.OnUpdate` emit public events without entering LLM context |
| Steering / interrupt / follow-up | ✅ | Abort cancels the active loop/stream, tool cancellation tokens inherit loop cancellation, and queued steering/follow-up messages are consumed reliably |
| Built-in tools | ✅ | T013 tightened bash timeout/deny/truncation behavior, normalized search naming/result shape, added line-numbered reads, bounded list/search output, and rejected relative path traversal outside the working tree |
| State persistence | ✅ | Flat role-tagged message snapshots, legacy restore compatibility, `SaveState` / `RestoreState`, and working `ContinueLoop()` resume behavior |
| Context tracking | ✅ | T014 adds usage-aware estimation plus tiered compaction for tool-output truncation, old-turn summarization, and first/recent retention under pressure |
| Multi-provider API surface | ✅ | Registry/model config drive per-model base URL, header, provider-name overrides, and default model injection; OpenAI/LiteLLM Proxy share the OpenAI-compatible path while Azure OpenAI and Anthropic adapters remain registered |
| Concrete provider implementations | 🚧 | OpenAI-compatible runtime now validates SSE + tool-loop round-tripping in real runtime flows; Azure OpenAI and runtime-scope-complete Anthropic implementations are present; Google/Bedrock remain pending |
| Skills loading | ✅ | T015 adds `Agent.WithSkills()` prompt injection, preserves lazy-load semantics through `read_file`, keeps later-directory override behavior, and accepts extra AgentSkills metadata without widening provider scope |
| CLI | ✅ | Interactive CLI plus `cmd/validate-openai-compat` repo-local validation entrypoint |
| Tests | ✅ | `go test ./...` passes during T018, with added OpenAI-compatible request-gating, reasoning-stream parsing, updated agent tool-loop follow-up coverage, and validation entrypoint smoke coverage |

## Work Queue
1. ✅ T001 - Tool progress event pipeline
2. ✅ T002 - Context tracking and compaction structure
3. ✅ T003 - Steering / interrupt reliability
4. ✅ T004 - Provider expansion surface / compatibility layer
5. ✅ T005 - Docs parity cleanup + repo hygiene

6. ✅ T006 - Anthropic adapter (provider strategy rollout)
7. ✅ T007 - OpenAI-compatible default path cleanup
8. ✅ T008 - Provider config examples and smoke coverage
9. ✅ T009 - Anthropic parity expansion
10. ✅ T010 - Anthropic runtime-scope completion
11. ✅ T011 - State persistence and resume parity
12. ✅ T012 - Event model parity pass
13. ✅ T013 - Tool runtime parity pass
14. ✅ T014 - Context management follow-up
15. ✅ T015 - Skills parity pass
16. ✅ T016 - End-to-end validation pass
17. ✅ T017 - OpenAI-compatible provider parity follow-up
18. ✅ T018 - CLI / sample flow validation support
