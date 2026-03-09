# T008 - Provider Config Examples and Smoke Coverage

## Objective
Now that the provider strategy is in place in code, make it easier to use and safer to evolve by adding explicit configuration examples and lightweight smoke coverage for the two approved paths:
- OpenAI-compatible (OpenAI / LiteLLM Proxy)
- Anthropic native adapter

## Context
The provider architecture is now clearer, but practical usage still benefits from explicit examples and a small amount of integration-style coverage around provider configuration.

## Required Reading
- `docs/provider-adoption-plan.md`
- `docs/PORTING.md`
- `docs/issues.md`
- `docs/process.md`
- provider tests and model helpers

## Requirements
1. Add clear config examples for:
   - OpenAI
   - LiteLLM Proxy
   - Anthropic
2. Add lightweight smoke/integration-style coverage around provider config/helper usage where practical.
3. Keep the patch scoped and pragmatic.
4. Update `docs/process.md` and `docs/PORTING.md`.

## Suggested Focus
- Add a provider config examples doc (or expand existing docs) showing the exact model/helper/config usage.
- Add tests that validate representative config/model helper flows stay stable.
- Avoid real network calls.

## Non-goals
- New provider implementations.
- Broad refactors.

## Acceptance Checklist
- [ ] Config examples added for OpenAI / LiteLLM Proxy / Anthropic
- [ ] Smoke coverage added/updated
- [ ] `go test ./...` passes
- [ ] Docs updated
