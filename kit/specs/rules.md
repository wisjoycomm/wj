## Specs and design
- `.docs/` says what the product should be: `overview.md`, `architecture.md`, `specs/<feature>.md` and the screens in `design/<feature>.html`. Working notes (`pitfalls.md`, `changes/`) sit in the same folder. These files may be written without a separate request while you follow the `product-spec` skill.
- A new feature or a change of behaviour starts from its spec. Build it only when the spec says `status: approved`. A bug fix that brings the code back to its spec needs no new spec.
- Only the user approves. Set `status: approved` only right after the user names that spec, or the architecture, and says it is approved. If its text changes afterwards, set it back to `needs_approval`.
- Read the feature's spec and `.docs/architecture.md` before you build. When the code must differ from them, stop and ask.
- To list where features stand: search `^status:` in `.docs/specs/`.
