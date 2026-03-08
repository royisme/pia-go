# T005 - Repo Hygiene / Git / Parity Docs Cleanup

## Objective
Finish this current implementation wave by cleaning up repository hygiene, improving parity documentation, and—if appropriate—initializing git with a meaningful milestone commit.

## Context
The repository has accumulated a useful MVP-plus implementation across T001-T004, but repo hygiene and documentation still need consolidation. The workspace currently may not be initialized as a git repository.

## Required Reading
- `docs/PORTING.md`
- `docs/issues.md`
- `docs/process.md`
- current repository root contents
- `git status` / repo state if available

## Requirements
1. Improve documentation so completed vs partial vs deferred parity is explicit and readable.
2. Clean up repository hygiene where reasonable for a scoped patch (ignore generated artifacts if needed, normalize docs, etc.).
3. If the repo is not already a git repository, initialize it and create a meaningful milestone commit capturing the current implementation wave.
4. Add any small documentation updates needed so future task-driven Codex work remains easy.
5. Update `docs/process.md` and `docs/PORTING.md` after implementation.

## Suggested Focus Areas
- Confirm `.gitignore` is sufficient for local build/test artifacts.
- Make `docs/PORTING.md` a stronger source of truth with completed/partial/deferred sections or clearer notes.
- If initializing git, use a concise milestone commit message reflecting T001-T005 work.

## Non-goals
- Publishing the repo remotely.
- Major code refactors unrelated to hygiene/docs.

## Acceptance Checklist
- [ ] Parity docs cleaned up
- [ ] Repo hygiene improved
- [ ] Git initialized and milestone commit created if appropriate
- [ ] `go test ./...` passes
- [ ] Docs updated
