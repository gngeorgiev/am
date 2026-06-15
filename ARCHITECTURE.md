# am — Architecture

am is a terminal multiplexer for coding assistant sessions (Claude Code, Codex). It provides a tree-structured session manager with a TUI, persistent daemon for PTY management, and git worktree integration.

## High-Level Overview

```
┌─────────────┐     Unix Socket      ┌──────────────┐
│  TUI (App)  │ ◄──── JSON-line ────► │    Daemon     │
│  bubbletea  │       RPC/Events      │  pty.Manager  │
│             │                       │  per-project  │
│ RemoteManager                       │               │
│ (SessionManager)                    │  PTY sessions │
└──────┬──────┘                       └───────────────┘
       │
       ├── TreeView (left pane)
       ├── Terminal output (right pane)
       ├── StatusBar (bottom)
       └── Dialogs / HelpPopup (overlay)
```

The TUI process (`am` with no subcommand) connects to a singleton user daemon. The daemon owns all PTY sessions and computed config across projects and persists across TUI restarts. Communication uses a JSON-line protocol over a Unix socket.

## Process Model

- **TUI process**: Bubbletea app, handles user input, renders UI, requests computed config from the daemon, and communicates with daemon via `RemoteManager`.
- **Daemon process**: Long-lived singleton background process. Owns per-project `pty.Manager` instances which hold PTY file descriptors and VT emulators. Auto-exits after 30s idle (no clients, no sessions).
- **Coding assistant processes** (Claude Code or Codex): Child processes of the daemon, one per session, each with its own PTY.

## Data Flow

### Session Launch
1. User presses `c` (new) or `f` (fork) in TUI
2. TUI creates `TreeNode`, updates tree, marks dirty
3. TUI calls `RemoteManager.Launch()` → RPC to daemon
4. Daemon creates PTY, spawns Claude Code process
5. Daemon reads PTY output → feeds VT emulator → caches render
6. TUI polls cached content on tick for display

### User Input (Insert Mode)
1. Keystrokes forwarded via `RemoteManager.WriteInput()` → RPC `write_input`
2. Daemon writes bytes to PTY stdin
3. PTY output flows back through VT emulator → render cache → TUI display

### Events (Daemon → TUI)
- `title_changed` — OSC escape sequence captured from PTY output
- `session_output` — PTY output used for unread/attention notification state
- `session_exited` — Claude Code process terminated normally
- `session_invalid` — Process exited with "No conversation found" error
- `config_changed` — daemon reloaded `config.toml`; TUI reapplies UI, hotkeys, launchers, and layout

## Package Details

### `cmd/` — CLI Commands

| Command | File | Description |
|---------|------|-------------|
| (root) | `root.go` | Launches TUI: ensures daemon, requests daemon-computed config, restores sessions, runs bubbletea |
| `new` | `new.go` | Create session under root (CLI-only, no TUI) |
| `list` | `list.go` | List sessions (`--tree` for hierarchy) |
| `attach` | `attach.go` | Attach directly to a session by node ID (replaces process via `syscall.Exec`) |
| `fork` | `fork.go` | Fork session from parent node ID |
| `delete` | `delete.go` | Remove node and all descendants |
| `rename` | `rename.go` | Rename a node |
| `config init` | `config.go` | Write default config template |
| `config path` | `config.go` | Print config file path |
| `daemon` | `daemon.go` | Start/stop the singleton daemon |
| `daemon stop` | `daemon.go` | Graceful shutdown or SIGTERM |
| `daemon status` | `daemon.go` | Show PID, socket, running session IDs |

### `internal/model/` — Tree Data Model

**TreeNode** represents a session, group, or root:
- `ID` (8-char hex) — unique within tree
- `SessionID` (UUID) — tool session identifier (empty for groups/root)
- `ParentID`, `ChildrenIDs` — tree structure
- `Tool` — coding assistant: `"claude"` or `"codex"` (empty defaults to claude)
- `IsRoot`, `IsGroup` — node type flags
- `IsManualGroup` — user-created organizational group flag
- `Pinned` — pinned nodes sort before unpinned siblings
- `HasHistory` — true after first interaction with the coding assistant
- `WorkDir` — working directory (may differ for worktree nodes)

**Tree** holds all nodes with a root pointer and active selection. Key operations: `AddChild`, `AddGroup`, `Remove`, `Walk`, `FlattenVisible` (produces `FlatNode` list for rendering with depth/expansion metadata).

### `internal/state/` — Persistence

Per-workdir JSON state files at `~/.config/am/states/{sha256(workdir)[:12]}.json`.

```json
{
  "version": 1,
  "work_dir": "/path/to/project",
  "tree": { "root": "abc123", "nodes": {...}, "active": "def456" },
  "created_at": 1234567890,
  "updated_at": 1234567890
}
```

Writes are atomic (temp file → rename). The TUI saves on a dirty flag during tick.

### `internal/config/` — Configuration

TOML config at `~/.config/am/config.toml`. Main sections:

- **General**: `tree_pane_width`, `tick_rate_ms`, `default_harness`, `prefix_timeout_ms`, `queue_prompt_pattern`, `auto_attach`, `jump_modifier`, `jump_alphabet`, `worktree_dir`
- **Notifications**: unread/attention behavior, desktop notification toggles, custom command hook, cooldown, and attention patterns
- **Harnesses**: `[harnesses.<id>]` entries with `provider`, `command`, `env`, `auto_name_cmd`, and `auto_name_for`. Provider controls session semantics (`claude`, `codex`, `opencode`, or `generic`); the harness id is stored on session nodes.
- **Keys**: Prefix settings and action-to-key mappings (e.g., `prefix = "ctrl+space"`, optional `hold_prefix = "ctrl"`, `cursor_up = "k"`, `enter_session = "enter"`)
- **Style**: `active_indicator`, `border_color`, `status_bar` (per-mode templates with `{mode}`, `{name}`, `{key:ACTION}` variables), `node_format` (per-type label templates), `tree_rows` (any number of tree metadata row templates), `tree` colors

Unset fields use built-in defaults. Keys support prefix mode via `ctrl+space` plus optional held-modifier prefixes such as `hold_prefix = "ctrl"`.

### `internal/tool/` — Launcher Interface

Defines the `Launcher` interface that abstracts coding assistant CLI integration. Implementations exist for Claude Code, Codex, and generic custom harnesses. Methods: `NewSession`, `ResumeSession`, `ForkSession`, `BuildCmd`, `BinPath`.

### `internal/claude/` — Claude Code Integration

Implements `tool.Launcher`. Parses the harness `command` string into binary + args. Builds commands:
- `NewSession(sessionID, workDir)` → `claude --session-id {id}`
- `ResumeSession(sessionID, workDir)` → `claude -r {id}`
- `ForkSession(parentID, newID, workDir)` → `claude -r {parent} --fork-session --session-id {new}`

Also: session file reading (JSONL parser).

### `internal/codex/` — Codex CLI Integration

Implements `tool.Launcher`. Parses the harness `command` string into binary + args. Builds commands:
- `NewSession(_, workDir)` → `codex` (session ID assigned by Codex, discovered post-launch)
- `ResumeSession(sessionID, workDir)` → `codex resume {id}`
- `ForkSession(parentID, _, workDir)` → `codex fork {parentID}`

Also: session ID discovery from `~/.codex/sessions/`.

### `internal/pty/` — PTY + VT Emulator

**SessionManager interface** — abstracts PTY operations: `Launch`, `WriteInput`, `GetCachedContent`, `RenderScrollback`, `ResizePTY`, `IsRunning`, `Close`, etc.

**Manager** (local implementation) — per-session:
- PTY master fd (`creack/pty`)
- VT100 emulator (`charmbracelet/x/vt`)
- Goroutines: `readLoop` (PTY→VT), `renderLoop` (debounced render caching), `responseLoop` (VT queries→PTY)
- OSC title sequence interception (strips before feeding to VT)
- Output callbacks used by the daemon to broadcast session activity
- Scrollback support via VT emulator history

### `internal/daemon/` — RPC Server/Client

**Server**: Listens on Unix socket (`~/.config/am/daemon/am.sock`), holds per-project `pty.Manager` instances, owns computed config, broadcasts session/config events to subscribed clients, idle-timeout shutdown.

**Client**: Connects to socket, sends JSON-line requests, receives responses via pending-request map, receives pushed events.

**RemoteManager**: Implements `SessionManager` by proxying all calls through `Client`. Auto-reconnects on failure. Used by TUI.

**Protocol**: JSON-line over Unix socket.
```
→ {"id":"1","method":"launch","params":{...}}
← {"id":"1","data":null}
← {"type":"title_changed","data":{"node_id":"abc","title":"..."}}
← {"type":"session_output","data":{"node_id":"abc","text":"..."}}
← {"type":"config_changed","data":{"config":{...}}}
```

### `internal/tui/` — Terminal UI

**App** (bubbletea Model) — orchestrates all UI components.

**Input Modes**:
- **Normal** — tree navigation, action shortcuts, jump shortcuts (1-9, modifier+letter for 10+)
- **Insert** — keystrokes forwarded to PTY, first message captured for auto-naming
- **Prefix** — after `ctrl+space`, next key triggers action, then returns to Normal
- **Dialog** — modal confirm/input dialogs

**Components**:
- `TreeView` — renders tree with indentation, expand/collapse, running indicators, cursor highlight, global mode project styling, and configurable metadata rows
- `StatusBar` — template-driven per-mode status with variable substitution
- `Dialog` — confirm, input, select (searchable list), and input-select (text+filterable list) modals
- `HelpPopup` — searchable keybinding reference overlay

**Features**:
- **Auto-naming**: Captures first message sent to the coding assistant, optionally runs the selected harness's `auto_name_cmd`
- **Message queueing**: Queue a message for a session; delivered when `queue_prompt_pattern` detected in output
- **Notifications**: inactive output marks sessions unread, configured output patterns mark sessions as needing attention, and optional desktop alerts are sent through `osascript` on macOS or `notify-send` on Linux
- **Session sync**: Watches Claude project directories for session ID changes (fsnotify); polls for Codex session ID discovery
- **Worktree management**: Create sessions in git worktrees via filterable branch picker, group nodes per branch, cleanup with merge detection
- **User-managed groups and pinning**: Create manual groups, move nodes into them, and pin important nodes above unpinned siblings
- **Global mode**: Multi-project viewer (`--global` flag), aggregates running am instances via tmux, project groups at depth-0, tmux session switching
- **Mouse selection**: Click-drag text selection with clipboard copy, scroll while selected, mode preservation
- **Jump shortcuts**: Sessions 1-9 via number keys, 10+ via configurable modifier+letter

### `test/e2e/` — End-to-End Tests

Uses tmux for full TUI testing. `TmuxSession` helper provides:
- `SendKeys`/`SendSpecialKey` — simulate input
- `CapturePane` — read terminal content
- `WaitForContent` — poll for expected text with timeout

## File Paths

| Purpose | Path |
|---------|------|
| Config | `~/.config/am/config.toml` |
| State files | `~/.config/am/states/{hash}.json` |
| Daemon socket | `~/.config/am/daemon/am.sock` |
| Daemon PID | `~/.config/am/daemon/am.pid` |

Hash is `sha256(workdir)[:12]`.

## Key Dependencies

- `charmbracelet/bubbletea/v2` — TUI framework
- `charmbracelet/lipgloss/v2` — terminal styling
- `charmbracelet/x/vt` — VT100 emulator
- `creack/pty` — PTY allocation
- `BurntSushi/toml` — config parsing
- `spf13/cobra` — CLI framework
- `google/uuid` — session ID generation
