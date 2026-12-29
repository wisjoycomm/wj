# Project setup covers Codex too

What changed: setup writes a pointer in `.agents/skills/` for every skill in `.claude/skills/`, and adds the read guard to
`.codex/hooks.json` (it checks shell commands and `apply_patch`). A pointer follows its skill's description when you run setup
again; a skill you wrote in `.agents/skills/` stays. `.agents/skills.json` of an older kit, which only listed `.claude/skills`,
moves to `.tmp/wj-old-kit/`. The shared rules ask agents to add the pointer for each new skill. Run setup again in each
project, then approve the hook once in Codex with `/hooks`.
Why: Codex reads skills only from `.agents/skills/`, so it did not see the skills agents made, and it had no guard.
How to change it back: delete the pointers in `.agents/skills/` and the guard entry in `.codex/hooks.json`; setup adds them
again the next time it runs. To keep the hook but turn it off, set `"WJ_GUARD": "off"` under `env` in `.claude/settings.json`.
