## Orca: plan and parallel workers
- Ask me before deleting anything you did not create in this task.
- Tasks live in `PLAN.md`, one table. Grep it for `^\| [A-Z]+-` with `-n`; don't read the whole file.
- Never read or search `PLAN-ARCHIVE.md`. For an old task Grep the ID in it with `head_limit` 5.
- Run `/orca-orchestrator <goal>` in Claude Code, Antigravity or Codex: whichever agent runs it is the orchestrator. With Orca running it launches `claude`, `codex` and `agy` workers via `orca` CLI; without Orca agents launch each other directly (`Agent`/`invoke_subagent`, `claude -p`, `codex exec`, `agy -p`).
- `/orca-dream` reviews past sessions and memory; `/review-branch` runs read-only cross-agent code review.
