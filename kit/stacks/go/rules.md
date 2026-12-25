## Go
- Run `gofmt -l .`, `go vet ./...` and `go test ./...` before calling a change done.
- Never edit `go.sum` by hand. Run `go mod tidy` only when dependencies changed.
- Wrap errors with context (`fmt.Errorf("...: %w", err)`) and handle them; don't discard them without a reason.
- Prefer the standard library. Don't add a dependency without saying why in your report.
- Use `t.TempDir()` and `t.Setenv` in tests, so they never touch the real machine.
- Fix what `go vet` reports; don't suppress it. Test behaviour with table tests and assert relations, not exact values you chose.
- Compare errors with `errors.Is` / `errors.As`, never by message text. Pass `context.Context` as the first parameter of anything that blocks.
