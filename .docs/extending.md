# Extending wj

Where each kind of change goes. Follow `AGENTS.md` and give each addition a test.

| You want to add | Where | How |
|---|---|---|
| A project setup step | `crates/core/src/lib.rs` | Add a `Step` (or a variant) and list it in `steps()`. It must say when it is `done` and be safe to `apply` twice. The app and `wj-setup` both pick it up. |
| A stack (go, web, rust…) | `kit/stacks/<id>/` and `STACKS` in `crates/core/src/lib.rs` | `rules.md` (a `## <Name>` section) and `gitignore`; one `STACKS` row: id, marker file, rules, gitignore. |
| A shared rule for every agent | `kit/base/AGENTS.md` | One bullet in the section it belongs to. Then run `cargo run -p wj-setup -- . --apply` so this repo's `AGENTS.md` gets the same text. |
| A skill or rule for specs and design | `kit/specs/` | `rules.md` goes into every project's `AGENTS.md`, `SKILL.md` becomes `.claude/skills/product-spec/`. Setup itself writes the pointer Codex needs in `.agents/skills/`. Keep the status words the same as Product Craft's. |
| How tasks run in Orca | `kit/orca/` | Added only with `--orca`: `orchestrator.md` (the skill), `worker.md`, `models.md`, `rules.md` (a block in `AGENTS.md`) and `task-table.mjs`, the only thing that writes `PLAN.md`. A limit or a column belongs in the script and its test, not only in the text. |
| A ready-made tool for every project | `kit/orca/` or `kit/stacks/<id>/`, then `ORCA_FILES` or `steps()` in `crates/core/src/lib.rs` | A script that lands in `.tools/<area>/`. It prints what it does with `-h`, reads the project it is in, and has no path or name of one project in it. Say when to use it in the rules or the skill that goes with it. |
| Something setup no longer installs | `OLD_KIT_FILES` or `REMOVED_COMMANDS` in `crates/core/src/lib.rs` | Setup moves the files of an older kit to `.tmp/wj-old-kit/`, drops hooks and permissions that call a removed command, and lists the lines a person has to fix. |
| A screen in the app | `apps/wj-app/src/main.rs` | A `Tab` variant, a title in `Tab::title`, a `*_ui` method that uses `card`, `form`, `primary`, `secondary`, and one `match` arm. Colours and sizes are the constants at the top of the UI part, never literals in a screen. |
| Anything the app does that is not UI | `crates/core` | Logic goes in core, and the CLI (`apps/wj-cli`) must be able to do it too. |
| A wj command (Go) | `toolkit.go` `appCommandTable` | One row, plus its line in `wj help` (a test fails otherwise). |
| A project check | `xtask/src/` | A module, one `match` arm in `main.rs`, and a line in `ci()`. |
| A command ported from Go | `crates/core/src/<name>.rs` | `report()` returns data, `render()` prints it as the Go tool did; compare with the Go output on a real machine (`wj-setup check` is identical to `wj check`), then call it from the app and from `apps/wj-cli`. Remove the Go command only after that. |
| A user-visible change | `.docs/changes/<branch>.md` | Title, `What changed:`, `Why:`, `How to change it back:`. |

## Layers

`crates/*` never use a UI library; only `apps/*` draw, and an app never depends on another app.
`cargo xtask layers` enforces it.
