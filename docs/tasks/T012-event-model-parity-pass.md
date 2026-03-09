# T012 - Event Model Parity Pass

## Objective
Tighten the event model against Rust yoagent behavior by improving event sequencing, delta consistency, and lifecycle completeness where gaps still exist.

## Context
Now that provider scope is frozen and persistence/resume is stronger, event semantics are the next high-leverage parity area. This should align the Go port more closely with Rust yoagent's observable runtime behavior.

## Required Reading
- `docs/parity-backlog.md`
- `docs/PORTING.md`
- `docs/issues.md`
- `docs/process.md`
- `agent/*.go`
- relevant event/type definitions
- `/Users/royzhu/software/myproject/go/yoagent_ref` docs/source as needed

## Requirements
1. Identify and close important event-model gaps relative to the Rust reference.
2. Improve sequencing/delta/lifecycle consistency where practical without broad rewrites.
3. Add/update tests.
4. Run `go test ./...`.
5. Update `docs/process.md` and `docs/PORTING.md`.

## Suggested Focus Areas
- lifecycle ordering guarantees
- delta/update consistency for streamed messages
- tool execution event sequencing
- final turn/agent completion semantics
- event tests covering representative flows

## Non-goals
- provider expansion
- broad CLI redesign
- unrelated refactors

## Acceptance Checklist
- [ ] Event-model behavior materially improved
- [ ] Tests added/updated
- [ ] `go test ./...` passes
- [ ] Docs updated
