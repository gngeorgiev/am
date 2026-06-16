# am — Agent Manager

A terminal multiplexer for [Claude Code](https://docs.anthropic.com/en/docs/claude-code), Codex via ACP, and other coding-agent sessions. Organize multiple conversations in a tree, fork and resume them, and manage git worktrees — all from a single TUI.

![am screenshot](screenshots/screen.png)

> **Tip:** `am` works great with [`ws`](https://gitlab.com/ggeorgiev_gitlab/ws), a fast interactive git worktree switcher.

## Why

Claude Code and Codex each run one conversation at a time. When you're juggling a bug fix, a feature branch, and an exploratory refactor in the same project, you end up constantly restarting or losing context. `am` keeps every conversation alive in the background and lets you switch between them instantly.

## Install

```bash
go install gitlab.com/ggeorgiev_gitlab/am@latest
```

Or build from source:

```bash
make build    # bin/am
make install  # copies to $GOPATH/bin
```

## Quick Start

```bash
cd your-project
am
```

This opens the TUI and starts the background daemon if needed. The daemon owns all PTY sessions and persists across TUI restarts — you can close and reopen the TUI without losing any running conversations.

Press `c` to create your first session, then `Enter` to attach. You're now talking to your coding assistant. Press `Ctrl+Space` to detach back to the tree.

## Features

### Tree-Structured Sessions

Sessions are organized in a branching tree. Create child sessions, fork conversations at any point, and group related work under branches.

```
▼ root
  ├── fix auth bug ●
  ├── ▼ ⎇ feature/new-api (../new-api)
  │   ├── implement endpoints ●
  │   └── write tests
  └── explore caching
```

### Git Worktree Integration

Press `w` to create a worktree. If your cursor is inside an existing worktree, the new worktree branches from that worktree's branch. Press `W` to always create a worktree from main under root. `am` creates the branch, sets up the worktree, and groups sessions under it. Deleting the branch cleans up the worktree automatically.

### Session Forking

Press `f` on any session to fork it — the new session becomes a child of the cursor session and inherits the full conversation history. Useful for exploring alternative approaches without losing your original thread.

### Session Lifecycle

By default, `am` restores saved sessions on startup. Set `restore_on_startup` to `"all"`, `"active"`, or `"none"` to control that behavior. Press `S` to stop the selected running session or group: this terminates the live PTY/process but keeps the tree node, session id, history, metadata, and placement so it can be restored later. Press `R` to restore the selected stopped session/group, or `A` to restore all stopped sessions.

### Auto-Naming

Sessions are automatically named based on the first message you send. By default, forked sessions get a short LLM-generated label (via Claude Haiku). Configurable to run on all sessions or disabled entirely.

### Message Queueing

Press `q` to open the queue box for the selected session, group, or worktree. The textbox is focused by default so you can type a message and press `Enter` to queue it. Press `Esc` once to leave the textbox and select existing queued messages for editing; press `Esc` again to close the queue box.

Queued messages on a session are delivered to that session when it shows `queue_prompt_pattern`. Queued messages on a group are claimed by the first ready direct child; if that child is another group or a worktree, it delegates the same way through its own children. The queue list shows pending prompts and recent picked prompts with the harness that claimed them. Press `Enter` on a pending prompt to edit it, or on a picked prompt to jump to the claiming harness. Delivery is paused while the queue box is open so drafts are not sent while you are editing them.

The bottom of the harness pane always shows a compact queue hint. When messages are queued, it shows up to three pending or recently picked prompts with a `q` edit hint.

### Scrollback

`Ctrl+U` / `Ctrl+D` to scroll through terminal history while in normal mode.

### Mouse Support

Click tree nodes to select them. Click-drag in the terminal pane to select text, then press `y` to copy it with the platform clipboard (`pbcopy`, `wl-copy`, `xclip`, or `xsel`).

## Keybindings

### Normal Mode

| Key | Action |
|-----|--------|
| `j` / `k` | Move cursor down / up |
| `h` / `l` | Collapse / expand node |
| `n` / `N` | Next / previous sibling |
| `a` | Jump to next attention-needed session |
| `p` | Open project in tmux |
| `Enter` / `i` | Attach to session (enter insert mode) |
| `c` | New session (in current worktree, or root) |
| `C` | New session under root |
| `f` | Fork session (child of cursor, inherits history) |
| `g` | New user-managed group |
| `m` | Move node to a user-managed group |
| `P` | Pin/unpin node |
| `u` | Mark selected session or group read |
| `S` | Stop selected session or group |
| `R` | Restore selected stopped session or group |
| `A` | Restore all stopped sessions |
| `w` | New worktree (from current branch if in worktree) |
| `W` | New worktree from main under root |
| `x` | Delete session |
| `r` | Rename session |
| `t` | Toggle tree pane |
| `q` | Open queue box |
| `Ctrl+U` / `Ctrl+D` | Scroll up / down |
| `1`-`9` | Jump to session 1-9 |
| `Ctrl+p` | Command palette |
| `Ctrl+b`..`Ctrl+z` except `Ctrl+p` | Jump to session 10+ |
| `?` | Help |
| `Q` | Quit |

### Insert Mode

All keystrokes go to the coding assistant process.

| Key | Action |
|-----|--------|
| `Ctrl+Space` | Detach (return to normal mode) |

All keybindings are configurable. Run `am config init` to generate a config file, then edit `~/.config/am/config.toml`.

## CLI Commands

```
am                    Launch the TUI
am new [-n NAME] [--tool HARNESS]  Create a new session
am list [--tree]      List sessions
am attach ID          Attach directly to a session
am fork ID            Fork a session
am delete ID          Delete a session and descendants
am rename ID NAME     Rename a session
am config init        Generate default config file
am config path        Print config file path
am daemon status      Show daemon status
am daemon stop        Stop the daemon
```

## Configuration

Config file: `~/.config/am/config.toml`

```toml
[general]
tree_pane_width = 44
default_harness = "claude"
restore_on_startup = "all"     # "all", "active", or "none"
auto_attach = true
queue_prompt_pattern = "❯"
worktree_dir = ""              # auto-detect if empty

[notifications]
enabled = true
desktop = true                 # macOS: osascript, Linux: notify-send
on_unread = false
on_attention = true
cooldown_seconds = 30
attention_patterns = ["approve?", "approval", "permission", "continue?", "waiting for your input", "needs your input", "error:", "failed"]
# command = "am-notify"        # optional custom command; receives title and body args

[harnesses.claude]
provider = "claude"
command = "claude"
env = {}
auto_name_cmd = "claude -p --model haiku \"Summarize this task in 3-5 words for a tab label. Output ONLY the label, nothing else:\" --no-session-persistence"
auto_name_for = "fork"        # "fork", "all", or "none"

[harnesses.codex]
provider = "acp"
command = "npx --yes @zed-industries/codex-acp"
env = {}
auto_name_cmd = "codex exec \"Summarize this task in 3-5 words for a tab label. Output ONLY the label, nothing else:\""
auto_name_for = "fork"

[harnesses.opencode]
provider = "opencode"
command = "opencode"
env = {}
auto_name_cmd = "opencode run \"Summarize this task in 3-5 words for a tab label. Output ONLY the label, nothing else:\""
auto_name_for = "fork"

[harnesses.acp-example]
provider = "acp"
command = "example-acp-agent"
env = {}

[harnesses.codex-yolo]
provider = "acp"
command = "npx --yes @zed-industries/codex-acp -c approval_policy=never -c sandbox_mode=danger-full-access"
env = {}

[harnesses.codex-local]
provider = "codex"
command = "codex --model gpt-5.1"
env = { OPENAI_BASE_URL = "http://localhost:11434/v1", OPENAI_API_KEY = "local" }
auto_name_cmd = "codex exec \"Summarize this task in 3-5 words for a tab label. Output ONLY the label, nothing else:\""
auto_name_for = "all"

[harnesses.pi]
provider = "generic"
command = "pi-agent"
env = { PI_ENV = "dev" }

[keys]
prefix = "ctrl+space"
# Optional: hold this modifier plus a binding key as an alternate prefix.
# Example: hold_prefix = "ctrl" makes ctrl+c act like prefix+c.
hold_prefix = "ctrl"

[keys.bindings]
cursor_up = "k"
cursor_down = "j"
new_session = "c"
stop_session = "S"
restore_session = "R"
restore_all = "A"
# ... all actions are rebindable

[style]
active_indicator = "●"
pin_indicator = "◆"
unread_indicator = "●"
attention_indicator = "◉"
border_color = "#2A2D26"

[style.node_format]
default = "{name}"
running = "{running} {name}"
group = "{name}"
project = "{name}"

[style.icons]
running = "▶"
idle = "◌"
attention = "!"
unread = "•"
queued = "…"
stopped = "■"
new = "+"
default = "•"
project = "󰉋"
group = "▸"
manual_group = "▸"
branch = ""
context = ""
notification = ""

[[style.tree_rows]]
format = "{shortcut}{tree_prefix}{expand}{pin}{badges}{label}"

[[style.tree_rows]]
format = "{indent}{meta} · {age}"

# Add as many rows as you want. Available variables include:
# {label}, {name}, {id}, {session_id}, {workdir}, {workdir_base},
# {shortcut}, {shortcut_key}, {tree_prefix}, {expand}, {indent},
# {tool}, {provider}, {status}, {type}, {history}, {manual_stopped}, {queued}, {unread},
# {status_icon}, {type_icon}, {branch_icon}, {context_icon},
# {notification_icon}, {attention}, {badges}, {pin}, {pinned}, {manual_group},
# {last_event_kind}, {last_event_text}, {last_event_age}, {notification}, {branch},
# {group_branch}, {git_branch}, {context}, {meta}, {parent_name},
# {children_count}, {depth}, {age}, {running}.
# Example extra row:
# [[style.tree_rows]]
# format = "{indent}{status} {tool}/{provider} {branch} {workdir_base}"

[style.status_bar]
normal = "{mode}  {name}  {key:cursor_up}/{key:cursor_down}:nav  {key:enter_session}:attach  {key:new_session}:new  {key:fork_session}:fork  {key:queue_message}:queue  {key:new_group}:group  {key:toggle_pin}:pin  {key:next_attention}:attention  {key:mark_read}:read  {key:restore_session}:restore  {key:stop_session}:stop  {key:toggle_tree}:tree  {key:command_palette}:cmds  {key:help}:help  {key:quit}:quit"
insert = "{mode}  {name}  {prefix}:detach  {key:queue_message}:queue  {queue}"
prefix = "{mode}  {name}  {key:new_session}:new  {key:new_root_session}:root  {key:fork_session}:fork  {key:queue_message}:queue  {key:new_group}:group  {key:move_node}:move  {key:toggle_pin}:pin  {key:rename_session}:rename  {key:restore_session}:restore  {key:restore_all}:restore-all  {key:stop_session}:stop  {key:delete_session}:del  {key:quit}:quit"
```

See `am config init` for the full default configuration with all available options.

### ACP harnesses

`provider = "acp"` runs the harness command as an Agent Client Protocol server through `am acp-run`. The command must speak ACP over stdio. For Codex, the default uses `npx` so you do not need a globally installed `codex-acp` binary.

The default `codex` harness uses:

```toml
[harnesses.codex]
provider = "acp"
command = "npx --yes @zed-industries/codex-acp"
```

To run Codex ACP in yolo/full-access mode, use a separate explicit harness:

```toml
[harnesses.codex-yolo]
provider = "acp"
command = "npx --yes @zed-industries/codex-acp -c approval_policy=never -c sandbox_mode=danger-full-access"
```

This is equivalent to Codex's yolo/full-access settings: no approval prompts and no sandbox restrictions. Only use it inside a repository or container you already trust to contain the blast radius.

If you prefer a global install, run `npm install -g @zed-industries/codex-acp` and set `command = "codex-acp"`.

## Architecture

`am` runs as a TUI plus one background daemon:

- **TUI**: Renders the interface, handles input, requests computed config from the daemon, and communicates over a Unix socket
- **Daemon**: Owns all PTY file descriptors, coding assistant child processes, and computed config; broadcasts config changes to subscribed UIs; persists across TUI restarts; auto-exits after 30s idle

State is stored per-directory in `~/.config/am/states/`. The singleton daemon socket lives at `~/.config/am/daemon/am.sock`.

## Requirements

- Go 1.26+
- [Claude Code](https://docs.anthropic.com/en/docs/claude-code), `npx` for the default Codex ACP harness, another ACP-compatible agent configured with `provider = "acp"`, or another assistant CLI configured under `[harnesses]`
- macOS or Linux
