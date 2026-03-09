# T006 - Anthropic Adapter (Provider Strategy Rollout)

## Objective
Implement the first concrete follow-up to the approved provider strategy: add a native Anthropic adapter while preserving the OpenAI-compatible path as the primary default route for OpenAI/LiteLLM Proxy.

## Approved Strategy
- OpenAI-compatible path is the default path for OpenAI + LiteLLM Proxy.
- Anthropic is integrated via a dedicated adapter.
- yoagent retains its own event/tool/loop abstraction.

## Required Reading
- `docs/provider-adoption-plan.md`
- `docs/PORTING.md`
- `docs/issues.md`
- `docs/process.md`
- `provider/*.go`
- `agent/agent_test.go`
- `provider/provider_test.go`

## Requirements
1. Add a first-pass Anthropic provider adapter in a Go-idiomatic way.
2. Use Anthropic's official Go SDK if practical in this repo context.
3. Map Anthropic streaming/tool events into yoagent's unified provider event model.
4. Keep the patch scoped: first-pass adapter, not full parity for every Anthropic feature.
5. Add/update tests.
6. Run `go test ./...`.
7. Update `docs/process.md` and `docs/PORTING.md`.

## Suggested Scope
- Support basic streaming text deltas.
- Support stop/done mapping.
- Support tool-use mapping if feasible in the first pass.
- Keep model/provider selection explicit via existing model config and registry patterns.

## Non-goals
- Perfect feature parity with every Anthropic message block type.
- Broad provider refactoring beyond what is needed for Anthropic support.

## Acceptance Checklist
- [ ] Anthropic adapter added
- [ ] Unified event mapping works for core path(s)
- [ ] Tests added/updated
- [ ] `go test ./...` passes
- [ ] Docs updated
