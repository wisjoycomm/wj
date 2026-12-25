# Project setup adds specs, a read guard and an optional Orca build

What changed: setting up a project now also adds the `product-spec` skill and its rules (no feature is built before you approve its spec), the read guard with deny rules for `.env` and lockfiles in `.claude/settings.json`, and a first commit when the folder has none. The Orca box in the app, or `wj-setup --orca`, adds the `orca-build` skill. `wj-setup` is now part of each release.
Why: a new project needs docs and designs a person can check before agents write code, and Orca needs a commit to make worktrees from.
How to change it back: delete the `specs` block in `AGENTS.md`, the two skill folders in `.claude/skills/` and `.agents/skills/`, `.tools/guard/`, `.agents/hooks.json`, and the hook and deny lines in `.claude/settings.json`.
