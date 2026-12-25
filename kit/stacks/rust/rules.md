## Rust
- Never read or search `target/` or `Cargo.lock`. Don't edit `Cargo.lock` by hand.
- Before calling a change done, run `cargo fmt --check`, `cargo clippy --all-targets -- -D warnings` and `cargo test` for the crates you changed. Fix what clippy reports; don't add `#[allow(...)]` or edit lint config to silence it.
- Non-test code does not panic: no `unwrap()`, `expect()` or unchecked indexing on input you don't control. Return an error with context.
- No `unsafe` unless the project names the module that may hold it; each block gets a `// SAFETY:` comment.
- Use `chrono` or `time` for calendar dates; don't hand-roll calendar or UTC math.
- Prefer the standard library. Add a dependency only after checking its licence and saying why in your report.
- Integration tests: one binary per crate, `tests/it/main.rs`. Use `tempfile` or `std::env::temp_dir` so tests never touch the real machine.
- Run external programs through one helper in the project, not scattered `Command::new` calls, so they are easy to bound and test.
