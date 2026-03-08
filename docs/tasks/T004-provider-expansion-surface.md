# T004 - Provider Expansion Surface / Compatibility Layer

## Objective
Improve the provider layer so the Go port is meaningfully closer to multi-provider parity, even if not every wire protocol is implemented end-to-end yet.

## Context
The codebase currently has a provider registry and model config surface, but only OpenAI-compatible runtime behavior is concretely implemented. We need a clearer compatibility layer and, where feasible in a scoped patch, additional concrete provider handling.

## Required Reading
- `docs/PORTING.md`
- `docs/issues.md`
- `docs/process.md`
- `provider/*.go`
- `agent/agent_test.go`
- `provider/provider_test.go`
- reference material from `/Users/royzhu/software/myproject/go/yoagent_ref` as needed

## Requirements
1. Improve the provider compatibility surface so multiple API protocols are represented more concretely and consistently.
2. If feasible within a scoped patch, add at least one additional concrete provider implementation or compatibility adapter beyond the existing OpenAI-compatible runtime path.
3. Add or update tests for registry/provider behavior.
4. Keep the patch pragmatic and Go-idiomatic.
5. Update `docs/process.md` and `docs/PORTING.md` after implementation.

## Suggested Focus Areas
- Normalize/strengthen provider selection through `ModelConfig` + registry.
- Consider adding a thin Azure OpenAI compatibility adapter or another practical provider surface that can reuse the OpenAI-compatible transport shape.
- Improve docs/tests so runtime support vs config-surface support is explicit.

## Non-goals
- Full parity for every provider wire protocol in one pass.
- Very large provider abstraction redesign.

## Acceptance Checklist
- [ ] Provider compatibility surface improved
- [ ] At least one meaningful provider expansion or adapter added if feasible
- [ ] Tests added/updated
- [ ] `go test ./...` passes
- [ ] Docs updated
