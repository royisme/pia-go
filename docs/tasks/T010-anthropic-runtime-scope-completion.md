# T010 - Anthropic Runtime-Scope Completion

## Objective
Push Anthropic support as far as reasonably possible within yoagent's current unified runtime model, without broad provider-agnostic refactors.

## Context
Anthropic support is now materially stronger after T009, but there are still likely remaining gaps between:
- what Anthropic's native API can express
- what yoagent's current unified runtime model can express cleanly

This task should maximize Anthropic completeness **within the current runtime scope**.

## Scope Boundary
In scope:
- complete or tighten Anthropic support inside the current unified runtime/event/content/tool abstractions
- add tests and documentation to make the support boundary explicit

Out of scope:
- Google implementation
- Bedrock implementation
- large cross-provider refactors
- major public API redesign just to expose every Anthropic-native special case

## Required Reading
- `docs/provider-adoption-plan.md`
- `docs/PORTING.md`
- `docs/issues.md`
- `docs/process.md`
- `provider/anthropic.go`
- `provider/anthropic_test.go`
- relevant runtime/provider types

## Requirements
1. Identify and close remaining Anthropic gaps that fit within the current unified runtime model.
2. Strengthen tests so the supported boundary is explicit and stable.
3. Document what is fully supported vs intentionally outside scope.
4. Keep changes scoped and Go-idiomatic.
5. Run `go test ./...`.
6. Update `docs/process.md` and `docs/PORTING.md`.

## Suggested Focus Areas
- remaining block/content combinations that still fit the runtime model
- final normalization consistency across streaming and non-streaming paths
- stronger stop-reason / finish-state consistency
- clearer supported-vs-out-of-scope documentation for Anthropic
- test matrix completeness for runtime-scope-supported behavior

## Acceptance Checklist
- [ ] Anthropic runtime-scope support is tighter/more complete
- [ ] Supported vs out-of-scope Anthropic behavior is documented clearly
- [ ] Tests expanded meaningfully
- [ ] `go test ./...` passes
- [ ] Docs updated
