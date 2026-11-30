---
name: review-branch
description: Perform a read-only cross-agent code review of a git branch or working diff against PLAN.md Scope, checking correctness, edge cases, security, and test coverage before merge.
---

# Review branch: independent pre-merge audit

Perform a strict, read-only review of changes before merge. Never edit files, commit, or merge.

Target from `$ARGUMENTS`:
- If a branch or ref is given (e.g. `agy/t-01`, `codex/t-02`, `worktree-agent-a1b2c3`): review `HEAD...<branch>`.
- If empty: review the current working tree (`git status --short` and `git --no-pager diff`).

## 1. Read less
1. Run `git --no-pager diff --stat HEAD...<branch>` (or `git status --short && git --no-pager diff --stat`) first.
2. Skip lockfiles, build output, and generated files unless specifically asked.
3. Inspect only changed hunks (`git --no-pager diff HEAD...<branch> -- <file>`) and read small surrounding line ranges of touched files to verify callers and invariants.

## 2. Check PLAN.md Scope (when a task ID applies)
If the branch name or user names a task ID (e.g. `t-01`, `son-02`):
- Search `PLAN.md` for `^\| <ID> \|` (never read the whole `PLAN.md` or `PLAN-ARCHIVE.md`).
- Check every changed file against `Scope` and confirm `PLAN.md`, `PLAN-ARCHIVE.md`, `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `.claude/`, and `.agents/` were not modified unexpectedly.

## 3. Audit checklist
- **Correctness & edge cases**: off-by-one, nil/empty inputs, error handling/wrapping, concurrency, platform paths (Windows/Unix).
- **Duplication & code quality**: unnecessary special cases, reimplemented helpers, unintended side effects on callers.
- **Security**: leaked secrets, `.env`/credential reads, loosened permissions, unsafe shell/destructive commands.
- **Tests**: do tests cover the changed behavior and failure cases, and avoid touching real machine state?

## 4. Zero-findings rule
A large diff (>200 changed lines) with zero findings is itself a finding: do a second focused pass over the largest changed files, error paths, and edge cases before reporting clean.

## 5. Output format
Group findings by severity with exact `file:line` references:
- **Blocker**: bugs, regressions, scope/shared-file violations, security risks, or missing critical tests.
- **Should fix**: maintainability, edge cases, or test gaps.
- **Nit**: minor style or naming notes.

End with exactly one verdict line:
- `Verdict: APPROVE` (no blockers)
- `Verdict: CHANGES NEEDED` (one or more blockers)
