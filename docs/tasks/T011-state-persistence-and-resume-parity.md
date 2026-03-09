# T011 - State Persistence and Resume Parity

## Objective
Continue translating Rust yoagent functionality beyond provider work by strengthening state persistence and resume behavior in the Go port.

## Context
Provider work is good enough for now. The next priority is to keep closing parity gaps from the Rust reference outside the provider layer. State persistence / pause / resume is a high-value runtime capability that aligns with the original parity goals.

## Required Reading
- `docs/PORTING.md`
- `docs/issues.md`
- `docs/process.md`
- `agent/*.go`
- persistence/state-related files if present
- relevant tests under `agent/`
- `/Users/royzhu/software/myproject/go/yoagent_ref` docs/source as needed

## Requirements
1. Strengthen the Go port's state persistence and resume story beyond the current baseline.
2. Improve runtime persistence semantics where practical without broad architecture rewrites.
3. Add/update tests.
4. Run `go test ./...`.
5. Update `docs/process.md` and `docs/PORTING.md`.

## Suggested Focus Areas
- message save/restore completeness
- run/resume behavior after interruption or pause
- persistence format stability/clarity
- transcript/export or resume helper behavior if it fits cleanly
- explicit tests for persistence + resume paths

## Non-goals
- provider expansion
- Google implementation
- broad CLI redesign unless directly needed for persistence/resume support

## Acceptance Checklist
- [ ] State persistence/resume behavior materially improved
- [ ] Tests added/updated
- [ ] `go test ./...` passes
- [ ] Docs updated
