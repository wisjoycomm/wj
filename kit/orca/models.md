# Which agent does which task

The orchestrator reads this file when it plans and writes the result in the Agent column of `PLAN.md`. It is yours to
edit: wj never overwrites it. The first row that fits wins.

| Task | Agent |
|---|---|
| Security, money, permissions, data migration, concurrency, whatever its size | `claude:opus` |
| Screens, layout, visual polish, images | `codex` |
| SP 1-2 and fully described: a rename, a small fix, a test, docs | `claude:haiku` |
| SP 3-5 | `claude:sonnet` |

An Agent is `claude:<model>`, `codex`, `codex:<model>` or `antigravity`. `orca agent installed` lists the agents and
`orca agent models` their models. An agent that isn't installed: use the next row that fits.

A task that comes back BLOCKED after a real attempt goes one step up: `claude:haiku`, `claude:sonnet`, `claude:opus`.
A task Codex could not finish goes to `claude:opus`.
