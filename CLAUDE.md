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

- `cmd/` — cobra commands (root, daemon, config, new, list, etc.)
- `internal/config/` — TOML configuration and keybindings
- `internal/model/` — tree data model (nodes, groups, tree operations)
- `internal/state/` — persistence layer (per-workdir state files)
- `internal/claude/` — Claude Code launcher (command building, worktree-aware)
- `internal/pty/` — PTY management, VT emulator, scrollback, SessionManager interface
- `internal/daemon/` — daemon server/client for persistent sessions, RPC protocol
- `internal/tui/` — bubbletea TUI: app, tree view, dialogs, help, shortcuts, session sync, worktree management
- `test/e2e/` — end-to-end tests using tmux
