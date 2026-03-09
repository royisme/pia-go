# T014 - Context Management Follow-up

## Objective
Continue Rust yoagent parity work by deepening context-management behavior beyond the current estimated-budget baseline.

## Context
The Go port already has explicit context tracking and estimated-budget compaction, but Rust parity likely still expects more confidence around overflow detection, compaction semantics, and supporting building blocks.

## Required Reading
- `docs/parity-backlog.md`
- `docs/PORTING.md`
- `docs/issues.md`
- `docs/process.md`
- `agent/context.go`
- related agent/context tests
- `/Users/royzhu/software/myproject/go/yoagent_ref` docs/source as needed

## Requirements
1. Identify and close important context-management gaps relative to the Rust reference.
2. Improve overflow/compaction semantics and supporting building blocks where practical.
3. Add/update tests.
4. Run `go test ./...`.
5. Update `docs/process.md` and `docs/PORTING.md`.

## Suggested Focus Areas
- overflow threshold behavior
- compaction decision/report quality
- layered compaction building blocks if they fit cleanly
- stronger tests around budget pressure and context trimming behavior

## Non-goals
- provider work
- broad summarization system implementation unless a small supporting abstraction fits naturally
- unrelated refactors

## Acceptance Checklist
- [ ] Context management behavior materially improved
- [ ] Tests added/updated
- [ ] `go test ./...` passes
- [ ] Docs updated
