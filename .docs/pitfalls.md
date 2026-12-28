# Pitfalls

Mistakes made in this project, what they cost, and the rule that prevents each one.
Read before your first change; add an entry when you make a new mistake worth not repeating.
Keep entries short: what happened, then the rule.

## Git

**A commit landed on `main` without review.** `git switch main && git pull` ran with uncommitted
changes; the switch worked, the pull refused, and the failure was read as "still on my branch".
- Check `git branch --show-current` before every commit and push.
- Push by name (`git push origin <branch>`), never a bare `git push`.

**A `&&` chain hid a failure.** A hook failed mid-chain, but later separate lines still ran.
- Run commit, push and merge as separate steps and read each result.

**A scratch test turned off this repo's commit hook.** It ran `git config core.hooksPath` in a folder under `.tmp/` that was not
a git repo of its own, so git changed the config of this repo.
- Run `git init` in a scratch project first, and check `git rev-parse --show-toplevel` before any `git config` or commit there.

## Release

**0.3.0 was merged and tagged before macOS was tested.** GitHub had no macOS machine and ended three jobs as cancelled; `gh pr checks
--watch --fail-fast` exits 0 for those, and the script trusted it. The release build then failed on a bug those jobs would have shown.
- Read the result of each check (`--json bucket`), not the exit code of the command that waits for them.

**`\b` in `git grep -E` found nothing on macOS.** Its regex library has no `\b`, and no match is not an error.
- Use `git grep -w` for whole words.
