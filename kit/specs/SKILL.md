---
name: product-spec
description: Turn an idea or an existing project into docs the user can check - overview, architecture, one spec per feature and clickable screen mockups - and take the user's approval before any code. Use when the user starts a new product, asks for a spec, a plan or a design, or wants a new feature that has no approved spec.
argument-hint: [idea | feature | approve <feature>]
---

# Product spec

You write docs here, never product code. Write them in the user's language; keep the file names, front matter keys, status words, and the `## Parts` and `## Libraries` headings as shown below.

Input: $ARGUMENTS
- An idea, or a project without `.docs/overview.md`: steps 1, 2, 3.
- A feature: step 2 for that feature, then 3.
- An approval: step 4.

## 1. Overview and architecture
Read what is there first: README, code, and `.docs/`. Ask the user only what changes the result (who it is for, what the first version must do, platform, limits), at most 5 questions in one message.

`.docs/overview.md`: the problem, who it is for, what is out of scope, and `## Features`, one line each: name, one sentence, priority 1 (core), 2 (important) or 3 (later). This list is the backlog.

`.docs/architecture.md`:

```markdown
---
status: needs_approval
---
# <Product>: architecture

## Parts
- src/ui/: screens and components. Uses: src/domain/
- src/domain/: the rules, no reading or writing. Uses: nothing

## Libraries
- react: the interface

## Data
## Decisions
```

Each part is a folder or a file, with the parts it may use. Under Decisions give the choice, the reason and what was rejected.

## 2. Specs and screens
Write at most 3 specs that wait for approval at a time, priority 1 first. If 3 already wait, ask the user to check those first. More specs than the user can read help nobody.

`.docs/specs/<feature>.md`:

```markdown
---
feature: Sign in
status: needs_approval
priority: 1
area: frontend
---
# Sign in

## What it does
## Screens
- [Sign in](../design/sign-in.html): empty, loading, wrong password
## Data and rules
## Acceptance cases
1. **A wrong password is refused.**
   - Steps: ...
   - Expected: ...
   - Checked by: a test, or what to look at
## Out of scope
## Open points
```

Each acceptance case can be checked by someone who did not write the code, and covers failures as well as the normal path. Put what you don't know under Open points; never guess it.

A feature with screens gets `.docs/design/<feature>.html`: one page that opens without a server or network, made-up data, every state named in the spec, usable at phone and desktop width. Colours, sizes and fonts come from `.docs/design/style.css`, linked by every mockup. For a feature without screens write `None` under Screens.

Before you show them, compare spec, screens and architecture with each other and fix what disagrees.

## 3. Show them to the user
If `orca status` prints `runtimeReachable: true`, open them in Orca:
- a doc: `orca file open .docs/specs/<feature>.md`
- a mockup: `orca tab create --json`, then `orca goto --page <browserPageId> --url file:///<absolute path with forward slashes>`

Otherwise give the paths. Then list what to check: the decisions, the open points, and the names of the docs that wait. End your turn. The user may edit the files directly: read them again before you change them.

## 4. Approval
Only for the docs the user named in this message. Refuse a spec that still has open points, and ask about them. Set `status: approved`, commit the approved docs and their mockups, and name the next feature that can be built. The architecture is approved before the first feature is built.
