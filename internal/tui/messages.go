package tui

import (
	"time"

	"github.com/gngeorgiev/am/internal/model"
)

// centralTickMsg triggers terminal polling and UI refresh.
type centralTickMsg time.Time

// prefixTimeoutMsg fires when the prefix key window expires.
type prefixTimeoutMsg struct{}

// sessionCreatedMsg indicates a new session was created and launched.
type sessionCreatedMsg struct {
	NodeID model.NodeID
}

// sessionExitedMsg indicates a session's process has exited.
type sessionExitedMsg struct {
	NodeID model.NodeID
}

// stateSavedMsg indicates the state was saved to disk.
type stateSavedMsg struct {
	Err error
}

// nodeDeletedMsg indicates a node was removed from the tree.
type nodeDeletedMsg struct {
	NodeID model.NodeID
}

// nodeRenamedMsg indicates a node was renamed.
type nodeRenamedMsg struct {
	NodeID model.NodeID
	Name   string
}

// TermTitleMsg indicates the terminal title changed (via OSC 0/2).
type TermTitleMsg struct {
	NodeID model.NodeID
	Title  string
}

// SessionExitedMsg indicates a session's process has exited (from daemon).
type SessionExitedMsg struct {
	NodeID model.NodeID
}

// SessionInvalidMsg indicates a session had an invalid/stale session ID.
type SessionInvalidMsg struct {
	NodeID model.NodeID
}

// autoNameMsg carries an LLM-generated session name.
type autoNameMsg struct {
	NodeID model.NodeID
	Name   string
}

// subagentScanResult carries detected subagents back from a background goroutine.
type subagentScanResult struct {
	// PerSession maps parent nodeID → detected subagents.
	PerSession map[model.NodeID][]subagentEntry
}

type subagentEntry struct {
	AgentID     string    // directory-level agent ID
	Description string
	JSONLPath   string    // path to the subagent's own .jsonl
	WorkDir     string
	Active      bool      // true if .jsonl was recently modified
	CreatedAt   time.Time // .meta.json modification time (batch grouping)
}
