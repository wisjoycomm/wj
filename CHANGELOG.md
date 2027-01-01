# Changelog

What changed for your projects and for you, newest first, a few lines per version.

## 0.3.8
- `wj fetch` and `wj models` keep the settings you added to the OpenCode and Codex providers, and an OpenCode default model from another provider.
- `wj proxy project on` no longer overwrites your own `NODE_EXTRA_CA_CERTS` or `NO_PROXY`; `wj proxy stop` stops only the proxy.
- `wj proxy run -proxy http://user:password@...` keeps your login and does not print the password.
- Cached tokens of OpenAI-style APIs are no longer counted twice in `wj proxy usage` (lines already logged stay as they were).
- `wj usage prune -older` refuses a day count so large it would delete every session; `wj tools ... -shell` is saved only after you confirm.
- `wj check` follows `CLAUDE_CONFIG_DIR` and `XDG_CONFIG_HOME`. With the base package unticked, network optimize now changes nothing.
- Fixed: a hang when moving a file with a very long name to the trash, and a slow `wj-setup usage`.

## 0.3.7
- Setup covers Codex: every skill in `.claude/skills/`, also the ones you or your agents made, gets a pointer in `.agents/skills/`, the only
  project folder Codex reads skills from. In Codex, call a skill with `$name`. A skill you wrote in `.agents/skills/` yourself stays as it is.
- The read guard also works in Codex (`.codex/hooks.json`): it stops reads of `.env` and lockfiles, printing a file over 500 lines, and
  patches to files your `Edit(...)` deny rules name. Codex runs it only in a project you trust, after you approve it once with `/hooks`.
- `.agents/skills.json` of an older kit moves to `.tmp/wj-old-kit/` when it only listed `.claude/skills`, so Antigravity should not list skills twice.
- Run `wj update`, then setup again in each project to get this.

## 0.3.6
- With `--orca`, a task is one commit: its files and its change in `PLAN.md` together. There are no more commits with only the plan, except
  when you change computers. Workers no longer commit; the orchestrator does, and a task that gets a review is committed after it.
- Run setup again in a project to get this. Let the tasks that are running finish first: their workers still follow the old steps.

## 0.3.5
- The installers and `wj update` also install `wj-setup` beside `wj`, with the same SHA-256 check. There is no `wj-setup` build for macOS
  and ARM64 yet: there they say so and install only `wj`.
- On a machine that has 0.3.4 or older, run `wj update` twice: the first run brings the new `wj`, the second adds `wj-setup`.

## 0.3.4
- Setup renames the feature table Product Craft writes (`docs/PLAN.md` or `.docs/PLAN.md`) to `.docs/feature-status.md`, so the only
  `PLAN.md` left is the task table in the project root. A `PLAN.md` you wrote yourself keeps its name. Goes with Product Craft 0.10.0,
  which writes the new name itself; an older Product Craft makes `docs/PLAN.md` again.

## 0.3.3
- `wj overlay` is view only: clicks pass through to the window below, except on the small square in its top-left corner (drag,
  double-click to expand, right-click for the menu). The whole overlay is fainter, at 60% of before.
- Setup also moves `docs/PLAN.md` into `.docs/` with the other project docs.

## 0.3.2
- Project docs (`overview.md`, `architecture.md`, `specs/`, `design/`, `tasks/`, `later/`, `reviews/`, `tests/`) are now in `.docs/`. Setup moves them
  from `docs/` in a project it set up before; commit the move yourself. Tools that read `docs/` will no longer find them.
- Setup now updates wj's own skills, worker and tools (your different copy goes to `.tmp/wj-old-kit/`). Before, it left them as they were,
  so the 0.3.1 text below only reaches an existing project with this version.

## 0.3.1
- `/orca-orchestrator` no longer investigates a goal itself while planning (running the editor, comparing screenshots, reading code for
  causes): that becomes the first task, for a worker.
- `wj-setup --apply` marks each step it did as `done` and says at the end whether anything is left.

## 0.3.0
- **Removed from `wj`:** `init`, `doctor`, `plan`, `verify`, `digest`, `map` and `guard`. Run the new setup once in each project made
  with 0.2.26 or older: until then its workers can't run `wj verify`, and its `wj guard` hook lets every read through without a message.
- That setup takes the old parts out: the older Orca skills and worker move to `.tmp/wj-old-kit/` (copy back what you had changed in
  them), hooks and permissions that call a removed command go away, and other lines that still call one are listed. `PLAN.md` is not touched.
- Setting up a project moved to two new programs in each release: `wj-app` (a window) and `wj-setup` (a command; `wj-setup <folder>
  --orca --apply`), for Windows and Linux; on macOS build them from source. They add the shared rules, the rules of each stack, the `product-spec` skill, the read guard and a first commit, and
  keep the text and settings you wrote.
- The Orca option adds `/orca-orchestrator`: small tasks in a `PLAN.md` table of at most 20 rows, one Orca tab per task, a review for the
  riskier ones, and `docs/tasks/<ID>.md` for a task that stopped half-way, so another computer can go on.
- It comes with `.tools/task-table/task-table.mjs`, which keeps that table and its limits. Unity projects also get
  `.tools/unity-editor-kitwright/`, so an agent without Unity tools can use the open editor.

## 0.2.26
- Added manual gateway model support (`wj fetch add ID1,ID2`, `wj fetch remove ID1,ID2`, `wj fetch list`, flags `-add`/`-remove`/`-list`, and Menu 3 item 4) stored per gateway in `~/.wj/custom-models.json` (no credentials stored) for renamed/unlisted models not returned by `/v1/models`.
- Automatically deduplicates manual models against `/v1/models`: entries already returned by the gateway are skipped/pruned on `wj fetch`, while unlisted manual models are merged and applied across Claude Code (including Claude-named models directly into `/model` and tier upgrades when verified), Codex CLI, OpenCode, and saved profiles.

## 0.2.25
- Added `wj fetch` (also Menu 3 item 3) to fetch the latest gateway model list once per gateway and apply it across all connected tools: Claude Code (global and project `.claude/settings.local.json`), Codex CLI (`config.toml` + `wj-models.json`), OpenCode (global and untracked project `opencode.json`), and matching saved profiles (`~/.wj/profiles/*.json`).
- Automatically upgrades pinned/default models to the newest version in the same family (and replaces models removed by the gateway while keeping hand-picked models that still exist), fills missing Claude tier env pins, and supports `-only claude,codex,opencode` and `-dry-run` (read-only preview with zero token probes).

## 0.2.24
- Fixed inline command suggestions (autosuggest) on Windows: `install-cli.ps1` now upgrades `NuGet` and `PowerShellGet` first, then installs `PSReadLine >= 2.2` and `PSFzf` in a fresh `powershell.exe -EncodedCommand` process (avoiding inbox `PowerShellGet 1.0.0.1` missing `-AllowClobber`/`-SkipPublisherCheck`), and enables Clink `autosuggest.enable`, `autosuggest.strategy`, and `clink.colorize_input` for CMD.
- Fixed `Alt+Enter` triggering Windows Terminal fullscreen instead of opening a new terminal: `reloadWhkdIfRunning` (`shell.go`) and Komorebi `Alt+Shift+C` (`install-wm.ps1`) now launch `whkd` detached via `Start-Process whkd -WindowStyle Hidden`, and `install-cli.ps1` unbinds Windows Terminal's default `alt+enter` fullscreen shortcut (`F11` still toggles fullscreen).

## 0.2.23
- Added `wj net` (Windows Network & Stability Optimizer): read-only `diagnose`/`verify`, safe default `optimize` with persistent backup at `~/.wj/network-backup.json`, optional flags (`-doh`, `-clean-temp`, `-disable-rsc`, `-disable-fast-startup`, `-disable-startup`), `-dry-run`, `-json` for scripts/agents, and `revert`.
- Simplified Menu 1 (`Ứng dụng & môi trường`) to only two items: **Cài đặt** and **Gỡ cài đặt**, each opening a unified checkbox checklist covering AI/coding apps (no duplicates), CLI tools, shell/WM/WSL/network setup and uninstall/revert actions.
- Added persistent default Windows shell selection (`PowerShell 5` vs `CMD`, via Menu 1 or `wj tools shell powershell|cmd`) that syncs immediately to Windows Terminal (`defaultProfile`) and Komorebi (`whkdrc` `Alt+Enter` normal and `Alt+Shift+Enter` Admin).
- Menu 3 now opens `Kết nối và cấu hình agent` directly without the intermediate token submenu (`wj usage` and `wj overlay` remain available from the CLI).

## 0.2.22
- Interactive checkbox picker (`pickChecklist`) for `wj apps install`, `wj apps update`, `wj tools install cli`, and `wj tools uninstall cli`: move with arrows, press Space to tick multiple individual apps or CLI tools (no longer bundled into fixed groups), then press Enter once to run everything together. Added `-items` flag (including `shell-config` for config-only updates).
- Windows CLI setup (`wj tools install cli`) targets built-in Windows PowerShell 5.1 only (no PowerShell 7 needed) with fixes for PS 5.1: TLS 1.2 enabled in scripts and `install.cmd`, UTF-8 BOM profiles, UTF-8 console encoding, automatic `PSReadLine >= 2.2` and `PSFzf` installation, Starship initialized before zoxide, safer Clink/Windows Terminal config, and PS 5.1 parser validation in CI.
- Komorebi window-manager setup (`whkdrc`): `Alt+Enter` opens Windows Terminal normally (non-admin), and `Alt+Shift+Enter` opens Windows Terminal as Administrator.

## 0.2.21
- `wj init` and `wj init -update` install the guard and the plan worker as Node scripts in `.tools/guard/guard.mjs`
  and `.tools/plan/plan-worker.mjs`. A machine without `wj` can run them with `node`.
- The hooks call `guard.mjs` and let every call through when `node` is missing. Old `wj guard` hooks are migrated.
- Test files are not installed into a project.
- `AGENTS.md` has a new rule: write no code comments in new or changed code.

## 0.2.20
- The Antigravity `wj guard` hook in `.agents/hooks.json` is now the short `wj guard || exit 0`; a machine
  without `wj` still lets every call through (tested with `agy` on Windows). `wj init` replaces the 0.2.19
  command; a command you changed yourself stays.
- `wj init -update` is the one command to bring a project to the new kit: it asks nothing, keeps the project's
  jobs and its level (a lite project stays lite), and removes old kit files. A kit file you never edited is
  replaced by the new one; before, it was merged by Claude Code and could keep old text. A file you edited is
  still merged, with a backup. Without `-update`, Enter now keeps the jobs the project has.
- `/orca-orchestrator` without Orca is shorter to follow: a task for the agent you are in uses its own subagent
  tool, every other task runs as a `claude -p`, `codex exec` or `agy -p` worker. `agy:<full model id>` tasks now
  run on Antigravity too, as an `agy -p` worker.
- Skills are two tiers: one thin top-level `SKILL.md` per area of work (the only part loaded every session) and
  each job in `jobs/<job>.md`, read only when needed. `AGENTS.md` says so; `wj init -update` and `wj doctor`
  now report a project with more than 25 top-level skills, or a `SKILL.md` over 3000 bytes without `jobs/`.
  They only report: ask an agent to regroup. The kit's own `orca-*` skills are left out.
- The kit fits more projects. Run `wj init -update` in a project to get these:
  - Every `Bash(...)` permission rule gets a `PowerShell(...)` twin. Before, the kit's rules for `git push` (ask),
    `git reset --hard` and `git clean` (deny) were written for Bash only.
  - Every project, with or without a job, now blocks reading `node_modules/`, `.venv/`, `__pycache__/` and the
    lockfiles of common languages (npm, pnpm, yarn, bun, Go, Rust, PHP, Ruby, Python, NuGet, CocoaPods, Dart, Gradle).
  - New job `dotnet` (C#, ASP.NET), found by a `.sln` or `.csproj`: rules, `dotnet build` / `test` / `restore`
    without asking, `obj/` and `bin/` output blocked. `wj verify` runs `dotnet test` when a task has no Verify.
  - `wj init` finds jobs two folders down (a monorepo, a project in a subfolder), not only in the root.
  - Job `web` allows the test and typecheck commands of pnpm, yarn and bun too; `python` allows `python -m pytest`.

## 0.2.19
- Antigravity compatibility in `wj init` (and `-lite` / `-remove`), `wj doctor`, `wj verify`, `wj check` and `wj map`: installs `GEMINI.md`, `.agents/skills.json`, `.agents/hooks.json`, and updates `wj guard` to enforce `.claude/settings.json` `Read`/`Edit` deny rules (including `.env`, `~/.ssh`, `~/.aws`) for both Claude Code and Antigravity.
- Symmetric `/orca-orchestrator` and `/orca-dream` across Claude Code, Antigravity (`agy`) and Codex: whichever agent runs `/orca-orchestrator` becomes the orchestrator (using Orca when running, or direct `Agent`/`invoke_subagent`/`claude -p`/`codex exec`/`agy -p` without Orca), with shared `.agents/skills/` wrappers (`orca-orchestrator`, `orca-dream`, `review-branch`) and `.agents/skills.json` excluding wrapped skills to prevent duplicates.
- `wj digest` now reads Codex (`sessions/` and `archived_sessions/`) and Antigravity (`transcript_full.jsonl` / `transcript.jsonl`) transcripts alongside Claude Code, and decodes percent-encoded Windows workspace URIs (`file:///d%3A/...`) in Antigravity conversation metadata.

## 0.2.18
- `wj plan prefix SON` gives this machine its own task ID prefix, so two people planning on two branches no longer
  hand out the same ID: new tasks are `SON-01`, `SON-02`... It writes `SON <your git name>` to
  `.claude/plan-prefixes` (commit it) and refuses a prefix someone else holds. `wj plan` shows NEXT ID in your
  prefix and reminds you when the project has prefixes but this machine has none; `wj plan check` flags duplicates.
  Old `T-` IDs keep working.
- Orchestrator and worker files accept IDs like `SON-01`; the orchestrator takes the prefix from
  `git config --get wj.planPrefix`.

## 0.2.17
- The overlay keeps a project that uses Codex for an hour after its last call. Before, it disappeared after 10
  minutes, because Codex, unlike Claude Code, leaves no sign that a session is still open.

## 0.2.16
- `wj usage` keeps what it read in a store under `~/.wj`: later runs read only what was added to session files, and
  usage of deleted sessions stays in the reports. The first run after updating still reads every file once.
- `wj usage prune [--older 30d] [--yes]` deletes old Claude Code and Codex session files that the store already
  holds, never a running session. Without `--yes` it only lists them. Deleted sessions can no longer be resumed.
- New projects: `.claude/settings.json` denies reading `.env`, `~/.ssh`, `~/.aws` and other secret files, denies
  `gh` commands that write to GitHub, and asks before `gh pr create` and `gh pr merge`. `AGENTS.md` gets a short
  Security section.

## 0.2.15
- `/orca-orchestrator` runs `codex` and `agy` rows itself, as workers like `claude` rows: in an Orca tab, or without
  Orca with `codex exec` / `agy -p` in the task's own worktree (branch `orca/<id>`). Only Antigravity in an Orca tab
  can't commit if your Antigravity settings deny `git commit`.
- `.claude/models.md` (new projects; an existing one is yours and not overwritten): UI and images go to
  `codex:cx/gpt-6.2-sol`, security and math to `codex:cx/gpt-6.2-astra`. A Codex task that comes back BLOCKED goes
  to `claude:opus`.

## 0.2.14
- `wj models` moves Opus, Sonnet, Haiku, Fable and the subagent model to the newest Claude the gateway lists, once
  it answers, and says what moved. A default you picked by hand stays. `wj configure` now picks the newest Haiku
  for subagents (it took the first one listed).
- Overlay shows money next to tokens: `131.2M = 50.62$` for the period and `47.0M  18.23$` per project (API list
  prices). The word "hôm nay" is gone from the header; week and month still say so.
- Overlay background is half see-through by default (50%, was 92%), with a darker halo right around the text so it
  stays readable. `wj overlay -opacity 35` sets it (20-100), even on an open overlay, and remembers it. The menu
  has 20, 35, 50, 65, 80, 100%.
- Compact overlay is shorter: the chart shows the last 7 days (or 7 weeks, 7 months), and the header only the 7-day
  total. The 30-day and all-time totals are in the expanded view.
- Overlay limits: one line each for the running 5-hour block (with the time left) and the last 7 days, as
  used/limit and percent, yellow from 80%, red when over. By default the limit is your own record (largest block,
  largest week); `wj overlay -limit-5h 20M -limit-week 500M` sets numbers, `off` hides a line.

## 0.2.13
- Overlay: a small column chart under the total, like `wj usage` (days, weeks or months, the current one in
  colour), and a bar under each project for its share of the total.
- `wj init` on a project from an older kit that still has `scripts/` or `docs/`: Claude Code moves them to
  `.tools/` and `.docs/` and fixes every path that points at them. Files a build, CI or docs site uses stay put.
  It prints what moved where; you review and commit.
- Rules: `.tools/` has one folder per broad area of work, with long plain names for folders and scripts.
- Fix: wj 0.2.11 also copied `settings.local.json` to the project root, where nothing reads it. `wj init` removes
  that copy while it is unchanged.

## 0.2.12
- Rules: scripts to reuse go in `.tools/` and docs in `.docs/` (was `scripts/` and `docs/`), so they sort first.
  Move an existing `scripts/` or `docs/` folder yourself if you want it to match.
- wj repo: `.tools/release.sh` and `/release` do a whole release in one command (`.docs/release.md`).

## 0.2.11
- Agents never run `wj`: skills, worker and rules do every step by hand. `wj` is the tool you run.
- `wj init` merges a file that differs from the kit with Claude Code instead of keeping or replacing it (old file
  kept as `.bak`). `-no-merge` turns it off.
- New file map `.claude/map.md`: every folder with its scripts, assets and main files. `wj digest`, `wj init` and
  `wj map` write it; `/orca-dream` fills its Notes.
- `/orca-dream` reads memory from Claude Code's own folder too, and works from the digest you give it.
- `/orca-orchestrator`: the session stays the orchestrator until `stop orchestrator`; PLAN.md goes into the next
  commit instead of a commit of its own.
- Unity: rules moved into settings (no `Edit` of scenes and prefabs, ask before reading big YAML assets).
- Rules: reply plainly and cite sources; turn a job that repeats into a script plus a skill.
- Memory in `.claude/memory/` is shared through git; `settings.local.json` turns off unused skills.
- `wj top` removed: `wj usage` refreshes itself and shows progress on the first load; the overlay counts the same
  periods as `wj usage`. Model prices refresh daily from OpenRouter.

## 0.2.10
- `wj tools install wsl`: WSL2 and Ubuntu, with a RAM cap in `~/.wslconfig`.
- Connection scope: the whole machine or this project only (Claude, OpenCode).
