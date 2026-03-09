# T017 - OpenAI-compatible provider parity follow-up

## Goal
Bring the Go `provider/openai_compat.go` path materially closer to the Rust reference in `yoagent_ref/src/provider/openai_compat.rs`, focusing on request/stream compatibility rather than adding brand-new provider scope.

## Why
Post-T016 runtime validation showed the main OpenAI-compatible chat/completions path works, but a parity audit found remaining implementation gaps vs the Rust reference:
- Go sends `thinking: {type: "enabled"}` while Rust uses compat-gated `reasoning_effort` for OpenAI-compatible reasoning control.
- Go reasoning/thinking streaming parsing is narrower than Rust (`thinking` only vs Rust's `reasoning` / `reasoning_content` handling by compat format).
- Go model defaults/capability semantics around OpenAI-compatible reasoning are more aggressive than Rust's conservative defaults.
- We should tighten parity without replacing the existing OpenAI-compatible path or introducing the OpenAI Responses provider yet.

## Scope
In scope:
- align OpenAI-compatible request building with Rust parity where applicable
- align reasoning/thinking request fields and compat gating semantics
- broaden streaming reasoning parsing to match Rust-style compat formats
- align model compat defaults where appropriate for the current Go architecture
- add/update targeted tests
- update `docs/process.md` and `docs/PORTING.md`

Out of scope:
- adding a full `OpenAIResponsesProvider`
- changing provider scope beyond OpenAI-compatible + Anthropic
- server-side behavior changes

## Reference Files
- `/Users/royzhu/software/myproject/go/yoagent/provider/openai_compat.go`
- `/Users/royzhu/software/myproject/go/yoagent/provider/model.go`
- `/Users/royzhu/software/myproject/go/yoagent/provider/provider_test.go`
- `/Users/royzhu/software/myproject/go/yoagent_ref/src/provider/openai_compat.rs`
- `/Users/royzhu/software/myproject/go/yoagent_ref/src/provider/model.rs`

## Expected Outcome
- Go OpenAI-compatible provider behaves closer to Rust for reasoning request encoding and streaming parsing.
- Tests demonstrate parity-sensitive behaviors.
- Docs clearly record what was aligned and what still remains intentionally deferred.
