# T002 - Context Tracking and Compaction Structure

## Objective
Upgrade context management from naive message-count truncation to an explicit, testable context tracking and compaction structure.

## Context
Current implementation compacts by simply truncating message history to a fixed count. The port needs a clearer abstraction for estimating context size, deciding when compaction is needed, and applying a predictable compaction strategy.

## Required Reading
- `docs/PORTING.md`
- `docs/issues.md`
- `docs/process.md`
- `agent/agent.go`
- `agent/agent_loop.go`
- `types/types.go`
- existing tests under `agent/`

## Requirements
1. Introduce an explicit context tracking abstraction (for example tracker/estimate/report types) that makes context pressure visible and testable.
2. Replace or augment naive max-message truncation with a more structured compaction decision based on estimated size/token budget.
3. Preserve Go-idiomatic API shape and keep the patch scoped.
4. Add or update tests that prove compaction behavior is triggered and bounded by the configured budget.
5. Update `docs/process.md` and `docs/PORTING.md` after implementation.

## Non-goals
- Full provider-accurate token accounting for every protocol.
- LLM-generated summarization compaction.

## Suggested Approach
- Add a lightweight estimator (text-length/message-based heuristic is acceptable if explicit and documented).
- Make compaction operate against a clear budget in `ContextConfig`.
- Prefer retaining recent messages while trimming older ones, but do so through the new tracking abstraction rather than hard-coded message count only.
- Ensure this remains compatible with current loop behavior.

## Acceptance Checklist
- [ ] Explicit context tracking abstraction added
- [ ] Compaction uses tracked/estimated budget instead of only raw message count
- [ ] Tests added/updated
- [ ] `go test ./...` passes
- [ ] Docs updated
