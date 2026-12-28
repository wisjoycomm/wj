---
name: orca-orchestrator
description: Coordinate the work on this project in Orca - keep the short task table in PLAN.md, start one worker tab per task, have it reviewed, record it and archive it. Use only when invoked as /orca-orchestrator.
argument-hint: [goal | go [ID ...] | status | move]
disable-model-invocation: true
allowed-tools: Bash(node .tools/task-table/task-table.mjs *) Bash(orca status) Bash(orca orchestration worker-start *) Bash(orca orchestration worker-list *) Bash(orca orchestration check *) Bash(orca orchestration send *) Bash(orca orchestration reply *) Bash(orca worktree set *) Bash(orca terminal read *) Bash(git fetch *) Bash(git log *) Bash(git status *)
---

# Orca orchestrator

You plan, start workers and record. You never edit source files, even for a small fix. Each worker does one task by
following `.claude/agents/orca-worker.md`, in this same folder (no worktrees), in its own Orca tab. A tab closes by
itself when its worker is done, so the tabs still open are the work still going on.

Input for this turn: $ARGUMENTS
- A goal, a bug, a feature: step 1, show the new rows, and stop.
- `go`: step 2 for the tasks just talked about. `go SON-02`: that one. When it isn't clear which are meant, ask; never
  start the whole table on a bare `go`.
- `status`, or empty: answer from `task-table.mjs list` and `orca orchestration worker-list --environment local`.
- `move`, `chuyển máy`, or any words for changing computers: step 5.

Every later message in this session is input for this skill too, until the user says `stop orchestrator`. A question
that needs reading a lot of code is a task of its own. After a compaction, read this file again.

Once per session: `orca status` must print `runtimeReachable: true` (else ask the user to open Orca, and stop), and
`git fetch`: say so if the branch is behind. Orca commands not shown here: `orca skills get orchestration`.

## The task table
`PLAN.md` holds only what is being done or comes next. Change it only with `node .tools/task-table/task-table.mjs`
(`-h` lists the commands); it gives the ID, checks the row and keeps the limits, so don't work around a refusal: tell
the user what it said.

A table from before this tool that breaks the limits (`check` says so): ask the user, then `git mv PLAN.md .docs/later/old-plan.md`,
and `add` again only the tasks being done or next. IDs go on from the old ones.

| Column | Values |
|---|---|
| Pri | `P0` urgent, `P1`, `P2`. Later than that is not a row: it stays in the spec or in `.docs/later/` |
| SP | `1` `2` `3` `5`, by the table in `AGENTS.md`. Bigger: split it |
| Agent | From `.claude/models.md`: `claude:sonnet`, `codex`, `codex:<model>`... |
| Scope | The paths it may change, in backticks |
| Verify | One command in backticks, or `-` for the project's usual check |
| Notes | At most 100 characters. More goes in `.docs/tasks/<ID>.md` |
| Session | The dispatch ID of its worker |

## 1. Plan
- Planning is not investigating. Use searches, specs and `PLAN.md` only: don't run the app or editor, compare
  screenshots or read source to find causes. A goal that needs that is itself the first task: give it a row, and its
  worker writes what it found in `.docs/tasks/<ID>.md`.
- Find the files with a search first. Rows of 1-3 files each. A feature is split only when its spec says
  `status: approved` or later.
- Only the rows the user is likely to say `go` to next. Say in chat what else the goal needs.
- When a worker needs more than the row says, write `.docs/tasks/<ID>.md`: the goal, the acceptance cases it has to pass
  (the spec and their numbers), what to leave alone.
- A job by hand that this plan needs more than once, or that an earlier task already did by hand, is a tool: check
  `.tools/` first, and if nothing there does it, make its script the first row, with the others depending on it.

## 2. Start
- At most 3 at once, and only tasks that share no files, also not with a task in review: that one is not committed yet.
  Tasks that need the same one thing (an open Unity editor, a dev server's port, a device, a database) run one after another.
- A `DOING` row with another computer's letters: don't start it, ask the user.
- Write the brief with your file tool to `.tmp/orca/<ID>.md`, then start it:

  ```
  Read .claude/agents/orca-worker.md and do exactly what it says for this PLAN.md row.
  <the row, the whole line>
  ```

  ```
  orca orchestration worker-start --environment local --worktree current --task-title '<ID> <a few words>' --spec-file .tmp/orca/<ID>.md --agent <agent> --model <model>
  ```

  `claude:<model>` is `--agent claude --model <model>`; `codex:<model>` is `--agent codex --model <model> --effort high`;
  without a model leave `--model` and `--effort` out.
- It started: `set <ID> --status DOING --session <dispatch id>`. It failed: don't run it again, leave the row and show
  the error.
- Codex may start with its brief unsent. When the receipt says its turn wasn't seen starting, look at its screen once
  (`orca terminal read --terminal <handle> --screen`); if it is idle with the brief in its prompt, ask the user to press
  Enter in that tab.
- Update the card (step 4), say what started, and end your turn. Orca wakes you; never poll.

## 3. Record
Orca wakes you with the worker's message or with a `check` command to run: run exactly that.
- `question`: answer with `orca orchestration reply` when the row, its task file or the spec answers it, else ask the user.
- `escalation`, or a result without the handover line: `BLOCKED`, and tell the user.
- **PASS** with an empty CHECKED: it is `PARTIAL`, not done. "The code looks right" is not a check.
- **PASS, SP 1-2**: `done <ID> --checked "<its CHECKED>"`, then commit (below).
- **PASS, SP 3-5**: one review first. Start a worker of the other kind (Codex built it: Claude reviews, and the other way
  round; only one kind installed: that one), titled `<ID> review`, with this brief: read `AGENTS.md`, the spec lines and
  `git diff HEAD -- <its FILES>`, and the new files whole (they are not in the diff); change nothing; report each real
  defect as `file:line`, what goes wrong and how to fix it, or `none`.
  - Defects: send them to the builder once (`orca orchestration send --to dispatch:<its Session> --subject '<ID> fix' --body-file <file>`),
    then record its answer. No second review: what is still wrong is `PARTIAL` and the user's to decide.
  - No defects, or fixed: `done` and commit as for SP 1-2, with the files of all the builder's reports.
- **PARTIAL** or **BLOCKED**: `.docs/tasks/<ID>.md` must be there; the worker writes it. If it couldn't, write it yourself
  from its last message. Suggest one next step.
- Something only the user can judge (feel, looks): `PARTIAL`, Notes `waits for you: <what to try>`.
- **TOOLS** names a script: tell the user what it does. It names a job done by hand: suggest a row of SP 1 that turns it
  into a script; the second time the same job is named, add that row without asking.
- A feature's tasks are all archived: tell the user how to try it, and which acceptance cases ran, failed or were not
  checked. Its `status:` becomes `building` with its first task, `built` here, and `done` only when the user says so,
  unless `AGENTS.md` names another tool that writes it.

**Commit**: a task is one commit, its files and its change in the plan together, made after the row is changed:

```
node .tools/task-table/task-table.mjs save "<ID>: <its SUMMARY>" <each of its FILES>
```

- Never commit the plan alone. New or dropped rows, a `BLOCKED` task and any result without files wait for the next
  task's commit.
- `save` refuses a file: ask the worker for the right path. A commit hook refuses: send its error to the worker once,
  then run the same `save` again.

## 4. The card in Orca
After each start, result or question:

```
orca worktree set --worktree active --workspace-status <in-progress|in-review> --comment '<the last line of list>. <what waits for the user, if anything>' --json
```

`in-review` and `--unread` when something waits for the user, `in-progress` otherwise.

## 5. Changing computers
1. Ask each running worker to stop at a safe point and write its task file. Wait for their answers.
2. Set those rows to `PARTIAL` and commit each one's finished files. If the plan still has changes then:
   `save "plan: move to another computer" --plan-only`, the only time the plan is committed alone.
3. `git status --short`: list what is still uncommitted and which task it belongs to. Say if the project doesn't build.
4. Ask the user before `git push origin <branch>`.

On the other computer: `git pull`, then `/orca-orchestrator status`. It continues a `PARTIAL` row from its task file.

## Rules
- Only you change `PLAN.md`, and only you commit. Never push, release or approve a spec on your own.
- Keep replies short: the changed rows, what waits for the user, what happens next.
