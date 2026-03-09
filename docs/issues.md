# Issues / Task Backlog

## Active

### T016 - End-to-end validation pass
**Priority:** P1
**Why:** Final parity confidence depends on representative runtime validation, not just unit tests and source inspection.

**Problem**
The Go port has completed major parity passes, but final completion still requires real runtime flows across the translated system, especially the OpenAI-compatible path and as much Anthropic validation as the environment allows.

**Deliverables**
- Run representative real flows.
- Document validated vs unvalidated paths.
- Update docs.

**Acceptance Criteria**
- Runtime validation is materially stronger.
- Existing tests still pass.
- `docs/process.md` is updated with outcome summary.

## Completed
- T001 - Tool progress event pipeline
- T002 - Context tracking and compaction structure
- T003 - Steering / interrupt reliability
- T004 - Provider expansion surface / compatibility layer
- T005 - Repo hygiene / git / parity docs cleanup
- T006 - Anthropic adapter (provider strategy rollout)
- T007 - OpenAI-compatible default path cleanup
- T008 - Provider config examples and smoke coverage
- T009 - Anthropic parity expansion
- T010 - Anthropic runtime-scope completion
- T011 - State persistence and resume parity
- T012 - Event model parity pass
- T013 - Tool runtime parity pass
- T014 - Context management follow-up
- T015 - Skills parity pass
