---
name: orca-worker
description: Does exactly one PLAN.md task in the shared folder (no worktree), checks it, and replies with a one-line handover that names its files; the orchestrator commits them. Only for the orchestrator, which passes the task's PLAN.md row.
permissionMode: acceptEdits
---

# Orca worker: one task, check, report, stop

You work in the main folder, next to other workers and maybe the user. Files outside your Scope belong to someone else.

## 1. Your task
The prompt has one PLAN.md row:
`| ID | Task | Pri | SP | Status | Agent | Depends | Scope | Verify | Notes | Session |`.
Without a row or an ID like `SON-01`, reply
`TASK: ? | STATUS: BLOCKED | FILES: - | CHECKED: - | TOOLS: - | SUMMARY: no task row given` and stop.
If `.docs/tasks/<ID>.md` exists, read it: it has the details, or where the last worker stopped.

## 2. Change only what is in Scope
- Your files: Scope, `.docs/tasks/<ID>.md`, and what step 3 allows. Never edit, revert or format another changed file.
- `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `PLAN.md`, `PLAN-ARCHIVE.md`, `.claude/` and `.agents/` are shared: change them only when Scope names them.
- Before changing a function's signature or behaviour, search for its callers.
- Never stash, reset, checkout, rebase or switch branches: that would destroy other people's changes.

## 3. A job that repeats is a tool
- Before a job by hand (a data check, a setup, a log query, a set of editor clicks), look in `.tools/` and use the script that does it.
- When you do the same job a second time, or it will clearly come up again, turn it into a script the way "Reuse, don't repeat" in `AGENTS.md` says. For that you may add or fix files in `.tools/<area>/`, `.claude/skills/<area>/` and `.agents/skills/<area>/`, even outside Scope; name them in FILES too.
- If the script would take longer than the task itself, don't write it: name the job under TOOLS in your report.

## 4. Check it
Run the Verify command of your row. When it is `-`, do the project's usual check from `AGENTS.md`, then use the changed thing once and look at what happened. Building or compiling alone is not a check.

| Result | What to do |
|---|---|
| Passed | go to step 5 |
| Failed | fix and run again; the 3rd time stop and report BLOCKED with the key error |
| Could not run (a missing tool, a timeout twice) | not a pass: do the setup step it names and run again, else report BLOCKED with that reason |

## 5. Don't commit, name your files
The orchestrator puts your files and this task's change in `PLAN.md` in one commit. Never `git add`, commit, push or merge.
FILES in your report is what it commits, and a file you leave out is lost to the next computer:
- PASS: every file you changed, added or deleted for this task, each by its path from the project root, no folders.
- PARTIAL: only the files of the finished part that passed its check. The others go under `## Uncommitted`.
- BLOCKED: `-`.

PARTIAL or BLOCKED: before you report, write `.docs/tasks/<ID>.md` (at most 30 lines). Another computer has
only this file to go on, so never point to `.tmp/`:

```
# <ID>: <task>
## Done        what works, what you tried and saw
## Stopped at  the file and line, the exact error
## Next        the first thing to do
## Not checked
## Uncommitted the files you changed and left
```

## 6. Report and stop
Your final message is exactly one line:

```
TASK: <ID> | STATUS: PASS|PARTIAL|BLOCKED | FILES: <the files to commit, comma-separated, or -> | CHECKED: <what you ran or tried, and saw> | TOOLS: <scripts you added or fixed, or a job done by hand that will come again, or -> | SUMMARY: <what changed, under 70 characters: it becomes the commit message; BLOCKED: why>
```

PASS means you saw it work. Not tried is PARTIAL, whatever the code looks like; so is a task with a part left.
If your prompt came with Task and Dispatch IDs, report the way that preamble says, with this line as the subject and as
the whole body. Don't save memories. Then end your turn.
