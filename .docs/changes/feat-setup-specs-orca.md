# Project setup adds specs and a read guard

What changed: setting up a project now also adds the `product-spec` skill and its rules (no feature is built before you approve its spec), the read guard with deny rules for `.env` and lockfiles in `.claude/settings.json`, and a first commit when the folder has none. `wj-setup` is now part of each release.
Why: a new project needs docs and designs a person can check before agents write code, and Orca workers need a commit to start from.
How to change it back: delete the `specs` block in `AGENTS.md`, the two skill folders in `.claude/skills/` and `.agents/skills/`, `.tools/guard/`, `.agents/hooks.json`, and the hook and deny lines in `.claude/settings.json`.
