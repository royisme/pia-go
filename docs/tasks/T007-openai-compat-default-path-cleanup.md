# T007 - OpenAI-Compatible Default Path Cleanup

## Objective
Now that Anthropic has a first-pass native adapter, make the approved provider strategy cleaner in code by tightening and documenting the OpenAI-compatible path as the true default route for OpenAI and LiteLLM Proxy.

## Context
The strategy is now approved and partially implemented:
- OpenAI-compatible is the primary path for OpenAI / LiteLLM Proxy
- Anthropic has a dedicated native adapter

The next step is to make the OpenAI-compatible path cleaner, more explicit, and easier to configure as the default route.

## Required Reading
- `docs/provider-adoption-plan.md`
- `docs/PORTING.md`
- `docs/issues.md`
- `docs/process.md`
- `provider/*.go`
- provider tests

## Requirements
1. Make the OpenAI-compatible provider path explicit and clean for OpenAI + LiteLLM Proxy usage.
2. Improve config / registry / helper behavior where needed so URL + key + model configuration is straightforward.
3. Add/update tests for this default-path behavior.
4. Keep changes scoped and pragmatic.
5. Update `docs/process.md` and `docs/PORTING.md`.

## Suggested Focus
- Clarify provider/model helper APIs for OpenAI-compatible endpoints.
- Tighten request construction and provider naming where needed.
- Make sure LiteLLM Proxy is treated as a first-class OpenAI-compatible configuration pattern in docs/tests.

## Non-goals
- Replacing the current OpenAI-compatible transport with a different SDK in this task.
- Broad provider expansion beyond OpenAI-compatible cleanup.

## Acceptance Checklist
- [ ] OpenAI-compatible default path is cleaner and more explicit
- [ ] LiteLLM Proxy configuration path is covered by tests/docs
- [ ] `go test ./...` passes
- [ ] Docs updated
