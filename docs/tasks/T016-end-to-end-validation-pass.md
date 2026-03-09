# T016 - End-to-end validation pass

## Objective
Validate the translated Go runtime with representative real flows, not only unit tests, and capture any final parity gaps that remain after T001-T015.

## Context
The provider/runtime/tool/context/skills surfaces are now materially tighter. Final completion requires running realistic flows through the translated system. Roy also provided a local OpenAI-compatible validation endpoint suitable for small tasks and image-capable testing:
- base URL: `http://127.0.0.1:8288/v1`
- model: `z-lab/Qwen3.5-4B-PARO`
- no API key required

## Required Reading
- `docs/parity-backlog.md`
- `docs/PORTING.md`
- `docs/issues.md`
- `docs/process.md`
- relevant runtime / examples / CLI entrypoints in this repo
- `/Users/royzhu/software/myproject/go/yoagent_ref` docs/source as needed

## Requirements
1. Run representative end-to-end flows through the Go runtime.
2. Include at least one OpenAI-compatible validation path using Roy's local endpoint when practical.
3. Validate Anthropic path as far as practical within current environment/credentials.
4. Record what was actually exercised versus what remains unvalidated.
5. Add/update tests or minimal support code only if needed to enable validation.
6. Run `go test ./...` after any code changes.
7. Update `docs/process.md` and `docs/PORTING.md`.

## Suggested Focus Areas
- real agent prompt -> tool loop -> response flow
- OpenAI-compatible runtime flow against local endpoint
- image-capable request path if practical and cheap
- Anthropic runtime smoke path or clearly documented validation limit
- final parity notes grounded in runtime behavior, not just source inspection

## Non-goals
- broad new feature work
- provider expansion
- speculative refactors

## Acceptance Checklist
- [ ] Representative real flows executed
- [ ] OpenAI-compatible validation exercised or clearly documented if blocked
- [ ] Anthropic validation exercised or clearly documented if blocked
- [ ] `go test ./...` passes
- [ ] Docs updated with final runtime-validation status
