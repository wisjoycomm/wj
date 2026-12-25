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
