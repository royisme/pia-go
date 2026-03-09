# yoagent Go Parity Backlog

Date: 2026-03-08
Source of truth reference: `/Users/royzhu/software/myproject/go/yoagent_ref`

## Working Mode
From this point forward, parity work should be driven from this backlog rather than asking for step-by-step human decisions after each completed task. Only escalate on real strategic forks, risky changes, or final completion review.

## Completed
- T001 Tool progress event pipeline
- T002 Context tracking and compaction structure
- T003 Steering / interrupt reliability
- T004 Provider expansion surface / compatibility layer
- T005 Repo hygiene / git / parity docs cleanup
- T006 Anthropic adapter
- T007 OpenAI-compatible default path cleanup
- T008 Provider config examples and smoke coverage
- T009 Anthropic parity expansion
- T010 Anthropic runtime-scope completion
- T011 State persistence and resume parity
- T012 Event model parity pass
- T013 Tool runtime parity pass
- T014 Context management follow-up
- T015 Skills parity pass
- T016 End-to-end validation pass
- T017 OpenAI-compatible provider parity follow-up
- T018 CLI / sample flow validation support

## Provider Scope Freeze
Current provider target is sufficient for now:
- OpenAI-compatible path (OpenAI + LiteLLM Proxy)
- Anthropic native adapter

Deferred for now:
- Google provider implementation
- Bedrock provider implementation

## Remaining Priority Queue

### P1
- No active P1 parity tasks remain inside the current scoped target.

### P2 / Deferred / Optional
1. Anthropic live validation pass
   - run against the real API once `ANTHROPIC_API_KEY` is available
2. OpenAI Responses provider (separate adapter, not a replacement)
   - only if future scope expands beyond the current OpenAI-compatible chat/completions target
3. Transcript/export/debug convenience
   - only if needed for deeper runtime inspection
4. Additional provider runtimes
   - Google / Bedrock remain explicitly deferred

## Completion Standard
The parity effort is considered complete when:
1. Core backlog items are implemented or explicitly deferred.
2. `go test ./...` passes.
3. Representative end-to-end runtime flow(s) can be executed successfully.
4. `docs/PORTING.md` and this backlog clearly describe what is complete vs intentionally out of scope.
