# T015 - Skills parity pass

## Objective
Continue Rust yoagent parity work by tightening the skills/runtime surface in the Go port, keeping changes minimal and Go-idiomatic.

## Context
Provider work is intentionally stable for now. The next parity layer is the skills surface: registration, execution/runtime behavior, metadata/config shape, and any important integration seams needed for feature parity with the Rust reference.

## Required Reading
- `docs/parity-backlog.md`
- `docs/PORTING.md`
- `docs/issues.md`
- `docs/process.md`
- relevant files under `skills/`
- related tests under `skills/` and `agent/`
- `/Users/royzhu/software/myproject/go/yoagent_ref` docs/source as needed

## Requirements
1. Identify and close important skills/runtime parity gaps relative to the Rust reference.
2. Keep provider scope unchanged.
3. Add/update tests.
4. Run `go test ./...`.
5. Update `docs/process.md` and `docs/PORTING.md`.

## Suggested Focus Areas
- skill registration / discovery surface
- skill execution/runtime contract shape
- metadata/config consistency where it matters for parity
- integration behavior between skills, tools, and agent runtime

## Non-goals
- provider expansion
- unrelated refactors
- speculative large framework redesigns

## Acceptance Checklist
- [ ] Skills/runtime parity materially improved
- [ ] Tests added/updated
- [ ] `go test ./...` passes
- [ ] Docs updated
