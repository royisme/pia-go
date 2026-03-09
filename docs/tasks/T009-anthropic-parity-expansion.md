# T009 - Anthropic Parity Expansion

## Objective
Upgrade the current first-pass Anthropic adapter toward fuller parity so Anthropic becomes a solid primary-class provider alongside the OpenAI-compatible default path.

## Context
The current Anthropic integration is intentionally first-pass only. It already maps core streaming/tool/use semantics, but more complete handling and stronger test coverage are still needed before we can consider Anthropic “done enough.”

## Scope Priority
Anthropic comes before any new Google provider work.
Bedrock is out of scope.

## Required Reading
- `docs/provider-adoption-plan.md`
- `docs/PORTING.md`
- `docs/issues.md`
- `docs/process.md`
- `provider/anthropic.go`
- `provider/anthropic_test.go`
- relevant provider and agent tests

## Requirements
1. Expand Anthropic support beyond the current first-pass implementation.
2. Improve coverage for content block variants, tool-use/result handling, stop reasons, usage, and other practical runtime edge cases where feasible.
3. Keep changes focused and Go-idiomatic.
4. Add/update tests.
5. Run `go test ./...`.
6. Update `docs/process.md` and `docs/PORTING.md`.

## Suggested Focus Areas
- more complete streaming event normalization
- richer block/content handling
- tool-use and tool-result edge cases
- clearer stop-reason mapping
- stronger usage mapping where available
- improved tests for mixed content and edge paths

## Non-goals
- Google provider implementation in this task
- broad provider refactors unrelated to Anthropic

## Acceptance Checklist
- [ ] Anthropic support is materially more complete than first-pass
- [ ] Tests expanded for important Anthropic edge cases
- [ ] `go test ./...` passes
- [ ] Docs updated
