# T001 - Tool Progress Event Pipeline

## Objective
Implement a real progress-event pipeline from tool execution to the public agent event stream.

## Context
The codebase already exposes `ctx.OnProgress(...)` in tool execution contexts, but progress is not yet wired through the loop in a fully testable and documented way.

## Required Reading
- `docs/PORTING.md`
- `docs/issues.md`
- `docs/process.md`
- `agent/agent_loop.go`
- `types/types.go`
- relevant tests under `agent/` and `tools/`

## Requirements
1. When a tool invokes the progress callback, the agent loop must emit a progress/update event.
2. Progress events must not be appended to LLM conversation context/messages.
3. Existing event semantics should remain stable.
4. Add or update tests to validate this behavior.
5. Update `docs/process.md` and `docs/PORTING.md` after implementation.

## Suggested Approach
- Inspect how `types.ToolContext` models progress hooks.
- Add loop-local progress forwarding during `executeSingleTool`.
- Emit a dedicated event type already present in the codebase if available; otherwise use the closest existing public event shape without breaking callers.
- Keep the patch minimal and idiomatic.

## Acceptance Checklist
- [ ] Progress callback emits visible agent events
- [ ] No contamination of LLM context/messages
- [ ] Tests added/updated
- [ ] `go test ./...` passes
- [ ] Docs updated
