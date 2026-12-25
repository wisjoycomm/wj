---
name: orca-build
description: Build approved specs with Orca workers - one agent builds each feature in its own worktree, a different agent reviews it against the spec, and the user checks it before the merge. Use only when invoked as /orca-build.
argument-hint: [<feature> ... | merge <feature>]
disable-model-invocation: true
---

# Orca build

You coordinate and never write product code in this session. Specs come from the `product-spec` skill.

Input: $ARGUMENTS
- Features: step 1. With no input, list the approved specs and ask which to build.
- `merge <feature>`: step 4.

## 1. Check before starting
- `orca status` prints `runtimeReachable: true`. If not, ask the user to open Orca and stop.
- Run `orca repo add --path .`; it is safe when the project is already there.
- Run `orca skills get orchestration` once and follow it for starting, waiting for and messaging workers. It matches the installed Orca version, so it wins over the commands below.
- `docs/architecture.md` and each named spec say `status: approved` and are committed. Otherwise stop and say which are missing.
- At most 3 features at once, and none that change the same files.

## 2. Build
Set the spec to `status: building` and commit. Write `.tmp/orca/<feature>.md` for the worker:
- read `AGENTS.md`, `docs/architecture.md`, `docs/specs/<feature>.md` and its mockup;
- build only that spec and stay inside the architecture; don't edit `docs/`; if it can't be done that way, stop and report why;
- write a test for each acceptance case a program can check, run the project's checks, commit on its own branch, don't push;
- report the branch, the commit, and for each acceptance case: pass, fail or not measured, with the evidence.

```
orca orchestration worker-start --environment local --worktree new-child --name <feature> --base-branch <current branch> --agent <agent> --task-title "Build <feature>" --spec-file .tmp/orca/<feature>.md
```

`orca agent installed` lists the agents. Use the one the user named, else the one you run as. End your turn after starting; Orca wakes you.

## 3. Review
Start a reviewer in the builder's worktree (`--worktree branch:<branch>`), with a different agent when one is installed. It reads the diff against the spec, the architecture and the mockup, runs the checks itself, changes nothing, and reports what must be fixed with `file:line`.

Send the fixes to the builder's worker, then have them reviewed again: at most 2 rounds. No evidence means not measured, never pass.
- Something still wrong after 2 rounds: `status: failing`, and tell the user what is left.
- Otherwise: `status: built`. Tell the user the worktree to open in Orca, how to run it, the result of each acceptance case, and what only a person can judge. Commit the status and end your turn.

Never merge here.

## 4. Merge
Only for a feature the user asked to merge after trying it. Merge its branch into the current one, run the project's checks, set `status: done` and commit. If the merge conflicts or a check fails, undo the merge with `git merge --abort`, or leave it unpushed and report. Ask before you remove the worktree or its branch, and before any push.
