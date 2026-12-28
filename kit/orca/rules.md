## Tasks and Orca
How much process a task gets, by story points (SP):

| SP | What it is | Steps |
|---|---|---|
| 1-2 | A fix or a tweak that changes no rule | Change it, run the usual check, use the changed thing once, commit. No spec, no review. Finished in one sitting, it needs no row in `PLAN.md`. |
| 3-5 | Changes a rule, a number or a screen, or touches money, permissions, saved data or a server (never below 3) | If a spec line changes, say which one and ask the user first (a yes approves that line, and the spec keeps its status); add 1-3 acceptance cases. Then the same steps, one review by another agent, and one round of fixes. |
| 8+ | A new feature | Only from an approved spec, with at most 12 acceptance cases. Split it into tasks of SP 1-5. |

- One feature at a time. Finish before you start: at most 3 tasks half-done at once.
- Say what you tried and saw. What you didn't check is "not checked", never "works" and never done.
- `PLAN.md` is a short table of the tasks being done or next. Only the orchestrator changes it, with `node .tools/task-table/task-table.mjs` (`-h`; `list` shows it). Its changes go in the commit of the task, never in a commit of their own. `.docs/tasks/<ID>.md` holds the details of a task and where a half-done one stopped. `.docs/later/` holds what is put off. Finished tasks go to `PLAN-ARCHIVE.md`: search it for an ID, never read it whole.
- Orca tabs, chats and `.tmp/` stay on one computer. What the next person or computer needs goes in these files, committed.
- `/orca-orchestrator <goal>` plans, starts one Orca tab per task, reviews and records. Use it only when the user calls it.
