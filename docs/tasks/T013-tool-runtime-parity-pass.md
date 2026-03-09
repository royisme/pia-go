# T013 - Tool Runtime Parity Pass

## Objective
Continue Rust yoagent parity work by tightening the built-in tool runtime against the reference behavior, especially around execution policy, safety, and output handling.

## Context
Event semantics are now tighter after T012. The next high-value area is tool runtime parity: timeouts, truncation, path safety, execution policy behavior, and tool result consistency.

## Required Reading
- `docs/parity-backlog.md`
- `docs/PORTING.md`
- `docs/issues.md`
- `docs/process.md`
- `tools/*.go`
- `agent/*.go` where tool execution is orchestrated
- `/Users/royzhu/software/myproject/go/yoagent_ref` docs/source as needed

## Requirements
1. Identify and close important built-in tool runtime gaps relative to the Rust reference.
2. Improve timeout/truncation/path-safety/policy behavior where practical.
3. Add/update tests.
4. Run `go test ./...`.
5. Update `docs/process.md` and `docs/PORTING.md`.

## Suggested Focus Areas
- bash timeout and output truncation behavior
- path restriction / safety consistency for file tools
- tool execution policy behavior (parallel / sequential / batch) where already modeled
- tool result normalization and user-visible consistency
- tests for representative tool runtime edge cases

## Non-goals
- provider work
- broad CLI redesign
- unrelated refactors

## Acceptance Checklist
- [ ] Tool runtime behavior materially improved
- [ ] Tests added/updated
- [ ] `go test ./...` passes
- [ ] Docs updated
