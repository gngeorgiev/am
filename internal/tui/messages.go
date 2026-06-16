package tui

import (
	"time"

	"github.com/gngeorgiev/am/internal/config"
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

// SessionOutputMsg indicates a session produced terminal output.
type SessionOutputMsg struct {
	NodeID               model.NodeID
	Text                 string
	EventKind            string
	EventText            string
	HarnessStatus        string
	HarnessActive        bool
	HarnessActivityKnown bool
}

// SessionStatusMsg carries daemon-owned harness lifecycle/activity status.
type SessionStatusMsg struct {
	NodeID model.NodeID
	Status string
}

// SessionExitedMsg indicates a session's process has exited (from daemon).
type SessionExitedMsg struct {
	NodeID model.NodeID
}

// SessionInvalidMsg indicates a session had an invalid/stale session ID.
type SessionInvalidMsg struct {
	NodeID model.NodeID
}

// ConfigChangedMsg carries daemon-computed config updates.
type ConfigChangedMsg struct {
	Config *config.Config
}

// QueueChangedMsg carries daemon-owned queued message updates.
type QueueChangedMsg struct {
	Messages map[model.NodeID]string
	Claims   []QueueClaimMsg
}

type QueueClaimMsg struct {
	NodeID    model.NodeID
	TargetID  model.NodeID
	Message   string
	ClaimedAt int64
}

// autoNameMsg carries an LLM-generated session name.
type autoNameMsg struct {
	NodeID model.NodeID
	Name   string
}
