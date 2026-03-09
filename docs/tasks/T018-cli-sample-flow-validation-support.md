# T018 - CLI / sample flow validation support

## Goal
Provide a minimal in-repo runnable validation/sample entrypoint so the Go port can be exercised without relying on ad hoc `/tmp` harnesses, and document the intended local OpenAI-compatible validation flow.

## Why
The runtime is now functionally validated, but the current live validation flow depends on temporary files under `/tmp`. We should make parity verification and future regression checks easier by moving the validation harness into the repository and documenting how to run it.

## Scope
In scope:
- add a minimal sample/validation entrypoint inside the repo
- support OpenAI-compatible runtime validation against local/custom base URLs
- document representative usage, including Roy's local endpoint example
- add any light test/doc updates needed
- update `docs/process.md` and `docs/PORTING.md`

Out of scope:
- a full product CLI
- new provider families
- server-side behavior changes

## Desired UX
A developer should be able to run one command from the repo to validate:
- provider wiring
- streaming runtime flow
- final response capture

## Suggested Parameters
At minimum support env-configurable:
- base URL
- model
- API key (optional / blank-friendly)
- prompt
- thinking level

## Reference
- `/tmp/yoagent_runtime_validation.go`
- `/tmp/yoagent_runtime_validation_roy.go`
- `docs/tasks/T016-end-to-end-validation-pass.md`
- `provider/openai_compat.go`
