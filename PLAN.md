| ID | Task | Pri | SP | Status | Agent | Depends | Scope | Verify | Notes | Session |
|---|---|---|---|---|---|---|---|---|---|---|
| T-21 | Test: wj plan help says the orchestrator runs claude, codex and agy rows as workers | P2 | 1 | BLOCKED | agy | - | `plan_help_test.go` | `go test -run TestPlanHelp ./...` | Test passes, staged; git commit denied by user's Antigravity deny rule (Orca mode) | wisjoycomm/t-21 |
| T-93 | Investigate: which runtime (sh/PowerShell/node) for .tools scripts replacing wj guard and wj plan; list every wj call in kit/ | P1 | 3 | DONE | claude:sonnet | - | `guard.go`, `plan.go`, `kit/orca`, `init.go` | - | Node .mjs; 4 wj calls in kit/ (2 hooks, 2 skill texts); init.go ties at 743-813 | - |
