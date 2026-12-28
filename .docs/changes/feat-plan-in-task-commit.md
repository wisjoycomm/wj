# A task and its change in PLAN.md are one commit

What changed: with `--orca`, workers no longer commit. The orchestrator commits a task's files together with its change in `PLAN.md`, `PLAN-ARCHIVE.md` and `.docs/tasks/`. `task-table.mjs save` needs the task's files and refuses a commit with only the plan, except with `--plan-only` when changing computers. A task that gets a review is committed after it.
Why: every result made a second commit with only the plan, which filled the history.
How to change it back: put `kit/orca/task-table.mjs`, `kit/orca/orchestrator.md`, `kit/orca/worker.md` and `kit/orca/rules.md` of wj 0.3.5 back.
