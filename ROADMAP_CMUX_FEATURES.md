# cmux-Inspired Feature Roadmap for `am`

This document turns the `cmux.com` comparison into an implementation roadmap for `am`.

The goal is not to clone cmux wholesale. `am` already covers several of the same fundamentals:

- tree-structured session management
- daemon-backed PTY persistence
- worktree-aware organization
- session fork/resume
- queued follow-up input

The best additions are the missing operator features around attention, automation, metadata, and multi-session workflow control.

## Product Direction

Keep `am` as a terminal-first agent session manager.

Do not expand into cmux's browser-automation or native desktop-app surface unless that becomes a separate product goal. Those features are expensive and would pull the architecture away from the current strengths in `internal/tui`, `internal/daemon`, and `internal/pty`.

## Priorities

1. Attention notifications and unread state
2. Public automation CLI and event stream
3. Rich tree metadata and session state badges
4. User-managed groups and pinning
5. Restore and recovery UX

## Phase 1: Attention Notifications and Unread State

### Why

This is the clearest gap versus cmux.

Right now `am` receives daemon events for title changes and exits, but it does not model "this session needs me now". That means users must visually inspect the tree and terminal pane instead of navigating by attention.

### User-facing outcomes

- sessions can be marked `unread` or `needs_attention`
- tree rows show attention badges
- keybinding to jump to next attention-needed session
- optional desktop notification or shell hook
- optional activity log showing recent session events

### Suggested behavior

- Mark a session unread when:
  - new output arrives for an inactive session
  - a harness emits a known approval or input-needed pattern
  - a session exits unexpectedly
- Clear unread when:
  - the user focuses the session
  - the user explicitly marks it read
- Distinguish:
  - `unread`: passive new output
  - `needs_attention`: action required, error, approval, or exit

### Implementation areas

- [internal/model/node.go](/home/gngeorgiev/projects/am/internal/model/node.go)
  - add persisted per-node state such as `Unread`, `NeedsAttention`, `LastEventAt`, `LastEventKind`
- [internal/state/store.go](/home/gngeorgiev/projects/am/internal/state/store.go)
  - persist new node state
- [internal/daemon/protocol.go](/home/gngeorgiev/projects/am/internal/daemon/protocol.go)
  - add richer event types beyond title/exit, likely output activity and state transitions
- [internal/daemon/server.go](/home/gngeorgiev/projects/am/internal/daemon/server.go)
  - emit events when sessions produce output or match attention patterns
- [internal/daemon/remote_manager.go](/home/gngeorgiev/projects/am/internal/daemon/remote_manager.go)
  - forward new events to the TUI
- [internal/tui/app.go](/home/gngeorgiev/projects/am/internal/tui/app.go)
  - maintain unread state, clear on focus, add jump action
- [internal/tui/tree_view.go](/home/gngeorgiev/projects/am/internal/tui/tree_view.go)
  - render unread/attention badges
- [internal/config/config.go](/home/gngeorgiev/projects/am/internal/config/config.go)
  - add notification and pattern settings

### Config additions

Possible TOML shape:

```toml
[notifications]
enabled = true
desktop = true
on_unread = false
on_attention = true

[notifications.patterns]
approval = ["Approve?", "Press Enter to confirm"]
input_needed = ["Waiting for your input", "Continue?"]
error = ["Error:", "No conversation found"]
```

### Testing

- daemon protocol tests for new event types
- state-store tests for persistence
- tree rendering tests for badges
- TUI behavior tests for unread clearing and jump navigation

### Risks

- output-based heuristics will be harness-specific
- too many notifications will create noise

Start with manual pattern config plus conservative defaults.

## Phase 2: Public Automation CLI and Event Stream

### Why

`am` already has a useful internal RPC layer over a Unix socket, but it is not exposed as a stable user-facing automation surface. cmux gains leverage from being scriptable.

This phase makes `am` composable with shell scripts, other agent tools, and future editor integrations.

### User-facing outcomes

- `am sessions list --json`
- `am sessions send ID --message "..."`
- `am sessions queue ID --message "..."`
- `am sessions focus ID`
- `am sessions events --json`
- `am sessions mark-read ID`

### Suggested CLI shape

Prefer adding a new top-level subtree instead of overloading existing commands:

```text
am sessions list [--json] [--all-projects]
am sessions send <node-id> --message "..."
am sessions queue <node-id> --message "..."
am sessions focus <node-id>
am sessions events [--follow] [--json]
am sessions mark-read <node-id>
```

### Implementation areas

- [cmd/](/home/gngeorgiev/projects/am/cmd)
  - add `sessions` command group and subcommands
- [internal/daemon/protocol.go](/home/gngeorgiev/projects/am/internal/daemon/protocol.go)
  - add RPC methods needed for focus, marks, event streaming, and querying metadata
- [internal/daemon/client.go](/home/gngeorgiev/projects/am/internal/daemon/client.go)
  - expose reusable event-reading helpers for non-TUI commands
- [internal/daemon/server.go](/home/gngeorgiev/projects/am/internal/daemon/server.go)
  - serve new RPC methods
- [internal/state/](/home/gngeorgiev/projects/am/internal/state)
  - support querying node metadata cleanly from CLI paths

### Design notes

- Keep daemon transport private, but make the CLI contract public and documented.
- Favor JSON output stability early.
- Avoid introducing a separate HTTP server. The Unix socket is already the correct control plane.

### Testing

- command tests for JSON output
- daemon integration tests for new RPC methods
- event streaming tests for subscription behavior

### Risks

- node IDs are project-local today; cross-project automation may need explicit project selectors
- focus semantics are TUI-centric; define whether `focus` mutates persisted active state or emits an intent event

## Phase 3: Rich Tree Metadata and State Badges

### Why

The current tree is structurally good but information-light. cmux makes the session list more operational by surfacing status inline.

### User-facing outcomes

- badges for harness, queued message, unread, attention, running/exited
- optional branch/worktree indicator on session rows
- optional secondary text: cwd, last event, elapsed runtime
- easier scanning in large trees

### Suggested metadata to surface

- harness id
- branch or worktree group name
- queued-message indicator
- session state: running, exited, invalid, waiting, attention
- relative age: `2m`, `18m`, `3h`

### Implementation areas

- [internal/config/config.go](/home/gngeorgiev/projects/am/internal/config/config.go)
  - extend node formatting config
- [internal/tui/tree_view.go](/home/gngeorgiev/projects/am/internal/tui/tree_view.go)
  - render suffix badges and optional second line
- [internal/tui/status_bar.go](/home/gngeorgiev/projects/am/internal/tui/status_bar.go)
  - expose active-node state variables
- [internal/model/node.go](/home/gngeorgiev/projects/am/internal/model/node.go)
  - store session state metadata needed for rendering

### Example config direction

```toml
[style.node_format]
session = "{shortcut} {name} {badges}"
group = "{expand} {name} ({branch})"

[style.badges]
queued = "Q"
unread = "•"
attention = "!"
running = "●"
```

### Testing

- tree rendering snapshots
- status-bar variable expansion tests
- config parsing tests

### Risks

- terminal-width pressure in narrow panes
- color-only indicators will be insufficient

Badges should always have textual fallbacks.

## Phase 4: User-Managed Groups and Pinning

### Why

`am` already supports group nodes, but they are currently driven by project and worktree structure via `AddGroup`. cmux-style workflow grouping would make the tree more useful for long-running parallel work.

### User-facing outcomes

- create arbitrary groups under root or under a project
- move sessions into groups
- pin sessions or groups to the top
- collapse/expand groups independently of worktree semantics
- batch actions on groups

### Suggested scope

Start with:

- create group
- rename group
- move node into group
- pin/unpin group or session

Leave batch actions for a later pass.

### Implementation areas

- [internal/model/tree.go](/home/gngeorgiev/projects/am/internal/model/tree.go)
  - support ordering rules and pin metadata
- [internal/model/node.go](/home/gngeorgiev/projects/am/internal/model/node.go)
  - add `Pinned` and optional manual-group metadata
- [internal/tui/app.go](/home/gngeorgiev/projects/am/internal/tui/app.go)
  - new dialogs and actions for create/move/pin
- [internal/tui/tree_view.go](/home/gngeorgiev/projects/am/internal/tui/tree_view.go)
  - render pins and preserve deterministic ordering
- [internal/config/keys.go](/home/gngeorgiev/projects/am/internal/config/keys.go)
  - add key actions

### Design notes

- Preserve existing worktree group behavior.
- Treat manual groups and worktree groups as different flavors of the same node type.
- Avoid reordering children implicitly unless pinning is enabled.

### Testing

- tree model tests for ordering and movement
- TUI tests for dialogs and cursor stability
- persistence tests for pinned/manual groups

### Risks

- tree mutation complexity will increase
- project/worktree grouping semantics can become ambiguous if manual grouping is too flexible

Constrain the first iteration to keep the model understandable.

## Phase 5: Restore and Recovery UX

### Why

`am` already restores sessions with history during startup, but the behavior is mostly implicit. cmux turns recovery and session continuity into an explicit product feature.

### User-facing outcomes

- clear restore status on startup
- explicit commands for restore/restart
- per-session recovery diagnostics
- better handling of stale or invalid session IDs

### Candidate features

- `am sessions restore`
- `am sessions restart <node-id>`
- a TUI recovery dialog when resume fails
- state markers for `stale`, `resume_failed`, `needs_reauth`

### Implementation areas

- [cmd/root.go](/home/gngeorgiev/projects/am/cmd/root.go)
  - factor startup restore into reusable logic
- [cmd/](/home/gngeorgiev/projects/am/cmd)
  - add explicit restore/restart commands
- [internal/tui/app.go](/home/gngeorgiev/projects/am/internal/tui/app.go)
  - show recovery feedback and actions
- [internal/daemon/server.go](/home/gngeorgiev/projects/am/internal/daemon/server.go)
  - improve failure classification around launch and exit
- harness packages:
  - [internal/claude/](/home/gngeorgiev/projects/am/internal/claude)
  - [internal/codex/](/home/gngeorgiev/projects/am/internal/codex)
  - [internal/opencode/](/home/gngeorgiev/projects/am/internal/opencode)

### Testing

- startup restore tests
- invalid session recovery tests
- harness-specific resume failure tests

### Risks

- harness CLIs differ in how they report missing or expired sessions
- automatic recovery can become dangerous if it restarts the wrong thing

Prefer explicit user confirmation for destructive or ambiguous recovery actions.

## Optional Later Phases

These are useful, but lower priority than the five phases above.

### Command Palette / Fuzzy Navigation

- fast jump to session by name, branch, or worktree
- useful once trees become large

### Session Event Feed Pane

- timeline of state changes and notifications
- complementary to the main terminal pane

### Notification Hooks

- run a user command when a session needs attention
- useful for tmux status bars, shell popups, and external orchestration

### Skill / Agent Integration

- expose `am` control through an installable skill or plugin
- enables agents to create, focus, and queue work programmatically

## Recommended Execution Order

### Milestone A

- Phase 1 attention model
- minimal badges in tree
- jump-to-next-attention

This gives the biggest user-visible improvement with limited CLI churn.

### Milestone B

- Phase 2 public automation CLI
- event stream
- mark-read/send/queue commands

This makes `am` scriptable and opens the door for integrations.

### Milestone C

- Phase 3 metadata polish
- Phase 4 manual groups and pinning

This improves scaling for larger projects and longer-lived workflows.

### Milestone D

- Phase 5 restore and recovery UX

This is important, but easier to do well after attention state and automation primitives exist.

## Suggested First Implementation Slice

If only one slice should be built first, do this:

1. add persisted `Unread` and `NeedsAttention` fields on nodes
2. emit daemon events for output activity and attention-pattern matches
3. render badges in the tree
4. add a keybinding for next-attention
5. add a minimal `am sessions events --json` command

That slice is coherent, demonstrably valuable, and aligned with the current architecture.
