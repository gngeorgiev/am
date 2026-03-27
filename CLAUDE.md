# agen3 - Development Guidelines

## Testing

- **All new code must have tests.** Every new file, function, or significant change requires corresponding test coverage.
- Tests go in `_test.go` files colocated with the source in the same package.
- Use standard Go `testing` package — no external assertion libraries.
- Use `t.TempDir()` for file-system isolation.
- Use `t.Helper()` in test helper functions.
- Use descriptive error messages with actual values: `t.Errorf("expected %q, got %q", want, got)`.
- Run `go test ./...` before committing to verify nothing is broken.

## Commit Practices

- Commit after each significant change — don't batch unrelated changes.
- Run tests before committing.

## Project Structure

- `cmd/` — cobra commands (root, daemon, etc.)
- `internal/config/` — TOML configuration
- `internal/model/` — tree data model
- `internal/state/` — persistence layer
- `internal/claude/` — Claude Code launcher
- `internal/pty/` — PTY management and SessionManager interface
- `internal/daemon/` — daemon server/client for persistent sessions
- `internal/tui/` — bubbletea TUI components
- `test/e2e/` — end-to-end tests using tmux
