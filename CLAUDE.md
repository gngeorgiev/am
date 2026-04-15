# am - Development Guidelines

## Build & Run

- `make build` — compile to `bin/am`
- `make test` — run `go test ./... -v`
- `make vet` — run `go vet ./...`
- `make install` — install to `$GOPATH/bin`

## Testing

- **All new code must have tests.** Every new file, function, or significant change requires corresponding test coverage.
- **Always write tests alongside your changes** — do not defer testing to a later step. Tests are part of the change, not a follow-up.
- Tests go in `_test.go` files colocated with the source in the same package.
- Use standard Go `testing` package — no external assertion libraries.
- Use `t.TempDir()` for file-system isolation.
- Use `t.Helper()` in test helper functions.
- Use descriptive error messages with actual values: `t.Errorf("expected %q, got %q", want, got)`.
- Run `go test ./...` before committing to verify nothing is broken.

## Commit Practices

- **Commit after each meaningful change** — every completed feature, bug fix, or refactor should be committed immediately. Do not batch unrelated changes or wait until the end.
- Run tests before committing.
- A "meaningful change" includes: a new function with its tests, a bug fix with its regression test, a refactor that passes all existing tests, etc.

## Project Structure

- `cmd/` — Cobra commands: root (TUI), new, list, attach, fork, delete, rename, config (init/path), daemon (start/stop/status)
- `internal/config/` — TOML configuration (`~/.config/am/config.toml`), keybinding definitions, style/theme settings
- `internal/model/` — Tree data model: `TreeNode` (sessions, groups, roots), `Tree` (operations, traversal, flattening)
- `internal/state/` — Per-workdir JSON persistence (`states/{hash}.json`), atomic writes, `Store` interface
- `internal/tool/` — `Launcher` interface: abstraction for coding assistant CLI integration (Claude, Codex)
- `internal/claude/` — Claude Code `Launcher`: builds commands for new/resume/fork sessions, session file reading, subagent detection
- `internal/codex/` — Codex CLI `Launcher`: builds commands for new/resume/fork sessions, session ID discovery
- `internal/pty/` — `SessionManager` interface, local `Manager` with PTY+VT emulator per session, OSC title parsing, scrollback, render caching
- `internal/daemon/` — Unix socket server/client, JSON-line RPC protocol, `RemoteManager` (proxy implementing `SessionManager`), event broadcasting, idle timeout
- `internal/tui/` — Bubbletea app: modal input (Normal/Insert/Prefix/Dialog), `TreeView`, `StatusBar`, `Dialog`, `HelpPopup`, worktree management, session sync, auto-naming, message queueing
- `test/e2e/` — End-to-end tests using tmux (`TmuxSession` helper)

## Key Interfaces

- `tool.Launcher` — abstraction over coding assistant CLIs (`claude.Launcher`, `codex.Launcher`)
- `pty.SessionManager` — abstraction over local PTY (`pty.Manager`) and daemon-proxied PTY (`daemon.RemoteManager`)
- `state.Store` — load/save tree state per working directory

## Architecture

See [ARCHITECTURE.md](ARCHITECTURE.md) for detailed system design.
