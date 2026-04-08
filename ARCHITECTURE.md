# agen3 — Architecture

agen3 is a terminal multiplexer for Claude Code sessions. It provides a tree-structured session manager with a TUI, persistent daemon for PTY management, and git worktree integration.

## High-Level Overview

```
┌─────────────┐     Unix Socket      ┌──────────────┐
│  TUI (App)  │ ◄──── JSON-line ────► │    Daemon     │
│  bubbletea  │       RPC/Events      │  pty.Manager  │
│             │                       │  per-workdir  │
│ RemoteManager                       │               │
│ (SessionManager)                    │  PTY sessions │
└──────┬──────┘                       └───────────────┘
       │
       ├── TreeView (left pane)
       ├── Terminal output (right pane)
       ├── StatusBar (bottom)
       └── Dialogs / HelpPopup (overlay)
```

The TUI process (`agen3` with no subcommand) spawns a daemon per working directory. The daemon owns all PTY sessions and persists across TUI restarts. Communication uses a JSON-line protocol over a Unix socket.

## Process Model

- **TUI process**: Bubbletea app, handles user input, renders UI, communicates with daemon via `RemoteManager`.
- **Daemon process**: Long-lived background process per workdir. Owns `pty.Manager` which holds PTY file descriptors and VT emulators. Auto-exits after 30s idle (no clients, no sessions).
- **Claude Code processes**: Child processes of the daemon, one per session, each with its own PTY.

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
- `session_exited` — Claude Code process terminated normally
- `session_invalid` — Process exited with "No conversation found" error

## Package Details

### `cmd/` — CLI Commands

| Command | File | Description |
|---------|------|-------------|
| (root) | `root.go` | Launches TUI: loads config, ensures daemon, restores sessions, runs bubbletea |
| `new` | `new.go` | Create session under root (CLI-only, no TUI) |
| `list` | `list.go` | List sessions (`--tree` for hierarchy) |
| `attach` | `attach.go` | Attach directly to a session by node ID (replaces process via `syscall.Exec`) |
| `fork` | `fork.go` | Fork session from parent node ID |
| `delete` | `delete.go` | Remove node and all descendants |
| `rename` | `rename.go` | Rename a node |
| `config init` | `config.go` | Write default config template |
| `config path` | `config.go` | Print config file path |
| `daemon` | `daemon.go` | Start daemon for workdir |
| `daemon stop` | `daemon.go` | Graceful shutdown or SIGTERM |
| `daemon status` | `daemon.go` | Show PID, socket, running session IDs |

### `internal/model/` — Tree Data Model

**TreeNode** represents a session, group, or root:
- `ID` (8-char hex) — unique within tree
- `SessionID` (UUID) — Claude session identifier (empty for groups/root)
- `ParentID`, `ChildrenIDs` — tree structure
- `IsRoot`, `IsGroup` — node type flags
- `HasHistory` — true after first Claude interaction
- `WorkDir` — working directory (may differ for worktree nodes)

**Tree** holds all nodes with a root pointer and active selection. Key operations: `AddChild`, `AddGroup`, `Remove`, `Walk`, `FlattenVisible` (produces `FlatNode` list for rendering with depth/expansion metadata).

### `internal/state/` — Persistence

Per-workdir JSON state files at `~/.config/agen3/states/{sha256(workdir)[:12]}.json`.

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

TOML config at `~/.config/agen3/config.toml`. Three sections:

- **General**: `tree_pane_width`, `tick_rate_ms`, `claude_cmd`, `prefix_timeout_ms`, `auto_name_cmd`, `auto_name_for`, `queue_prompt_pattern`, `auto_attach`, `jump_modifier`, `jump_alphabet`, `worktree_dir`
- **Keys**: Action-to-key mappings (e.g., `cursor_up = "k"`, `enter_session = "enter"`)
- **Style**: `active_indicator`, `border_color`, `status_bar` (per-mode templates with `{mode}`, `{name}`, `{key:ACTION}` variables), `node_format` (per-type templates), `tree` colors

Unset fields use built-in defaults. Keys support prefix mode via `ctrl+space`.

### `internal/claude/` — Launcher

Parses `claude_cmd` config string into binary + args. Builds commands:
- `NewSession(sessionID, workDir)` → `claude --session-id {id}`
- `ResumeSession(sessionID, workDir)` → `claude -r {id}`
- `ForkSession(parentID, newID, workDir)` → `claude -r {parent} --fork-session --session-id {new}`

### `internal/pty/` — PTY + VT Emulator

**SessionManager interface** — abstracts PTY operations: `Launch`, `WriteInput`, `GetCachedContent`, `RenderScrollback`, `ResizePTY`, `IsRunning`, `Close`, etc.

**Manager** (local implementation) — per-session:
- PTY master fd (`creack/pty`)
- VT100 emulator (`charmbracelet/x/vt`)
- Goroutines: `readLoop` (PTY→VT), `renderLoop` (debounced render caching), `responseLoop` (VT queries→PTY)
- OSC title sequence interception (strips before feeding to VT)
- Scrollback support via VT emulator history

### `internal/daemon/` — RPC Server/Client

**Server**: Listens on Unix socket (`~/.config/agen3/daemon/{hash}.sock`), holds `pty.Manager`, broadcasts events to subscribed clients, idle-timeout shutdown.

**Client**: Connects to socket, sends JSON-line requests, receives responses via pending-request map, receives pushed events.

**RemoteManager**: Implements `SessionManager` by proxying all calls through `Client`. Auto-reconnects on failure. Used by TUI.

**Protocol**: JSON-line over Unix socket.
```
→ {"id":"1","method":"launch","params":{...}}
← {"id":"1","data":null}
← {"type":"title_changed","data":{"node_id":"abc","title":"..."}}
```

### `internal/tui/` — Terminal UI

**App** (bubbletea Model) — orchestrates all UI components.

**Input Modes**:
- **Normal** — tree navigation, action shortcuts, jump shortcuts (1-9, modifier+letter for 10+)
- **Insert** — keystrokes forwarded to PTY, first message captured for auto-naming
- **Prefix** — after `ctrl+space`, next key triggers action, then returns to Normal
- **Dialog** — modal confirm/input dialogs

**Components**:
- `TreeView` — renders tree with indentation, expand/collapse, running indicators, cursor highlight
- `StatusBar` — template-driven per-mode status with variable substitution
- `Dialog` — confirm (yes/no) and input (text entry) modals
- `HelpPopup` — searchable keybinding reference overlay

**Features**:
- **Auto-naming**: Captures first message sent to Claude, optionally runs LLM summarization (`auto_name_cmd`)
- **Message queueing**: Queue a message for a session; delivered when `queue_prompt_pattern` detected in output
- **Session sync**: Watches state file for external changes, reloads tree
- **Worktree management**: Create sessions in git worktrees (new branch → `git worktree add`), group nodes per branch, cleanup with merge detection
- **Jump shortcuts**: Sessions 1-9 via number keys, 10+ via configurable modifier+letter

### `test/e2e/` — End-to-End Tests

Uses tmux for full TUI testing. `TmuxSession` helper provides:
- `SendKeys`/`SendSpecialKey` — simulate input
- `CapturePane` — read terminal content
- `WaitForContent` — poll for expected text with timeout

## File Paths

| Purpose | Path |
|---------|------|
| Config | `~/.config/agen3/config.toml` |
| State files | `~/.config/agen3/states/{hash}.json` |
| Daemon socket | `~/.config/agen3/daemon/{hash}.sock` |
| Daemon PID | `~/.config/agen3/daemon/{hash}.pid` |

Hash is `sha256(workdir)[:12]`.

## Key Dependencies

- `charmbracelet/bubbletea/v2` — TUI framework
- `charmbracelet/lipgloss/v2` — terminal styling
- `charmbracelet/x/vt` — VT100 emulator
- `creack/pty` — PTY allocation
- `BurntSushi/toml` — config parsing
- `spf13/cobra` — CLI framework
- `google/uuid` — session ID generation
