# T003 - Steering / Interrupt Reliability

## Objective
Strengthen the reliability of steering, interrupt, and follow-up behavior in the Go port so it behaves more predictably under concurrent or mid-loop conditions.

## Context
The codebase already has steering queues, follow-up queues, and abort/control hooks, but the current implementation needs a reliability pass and better test coverage to be considered parity-oriented.

## Required Reading
- `docs/PORTING.md`
- `docs/issues.md`
- `docs/process.md`
- `agent/agent.go`
- `agent/agent_loop.go`
- `agent/agent_test.go`
- `types/types.go`

## Requirements
1. Improve reliability of steering/follow-up consumption semantics.
2. Ensure interrupt/abort behavior is testable and behaves consistently during active execution.
3. Add or update tests for the most important edge cases.
4. Keep changes scoped and Go-idiomatic.
5. Update `docs/process.md` and `docs/PORTING.md` after implementation.

## Suggested Focus Areas
- Verify whether `Abort()` actually stops active loop execution promptly.
- Check queue consumption under `QueueModeOneAtATime` vs `QueueModeAll`.
- Ensure steering messages can preempt remaining tool work in supported execution modes where intended.
- Tighten event sequencing only where necessary; avoid broad rewrites.

## Non-goals
- Large redesign of the public API.
- Full async orchestration framework.

## Acceptance Checklist
- [ ] Reliability improvements implemented
- [ ] Abort/interrupt behavior covered by tests
- [ ] Steering/follow-up queue behavior covered by tests
- [ ] `go test ./...` passes
- [ ] Docs updated
