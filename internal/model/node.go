package model

import "time"

// NodeID is a short identifier for a tree node (first 8 chars of UUID).
type NodeID string

// Tool name constants for coding assistant integrations.
const (
	ToolClaude   = "claude"
	ToolCodex    = "codex"
	ToolOpenCode = "opencode"
)

const (
	ProviderClaude   = "claude"
	ProviderCodex    = "codex"
	ProviderOpenCode = "opencode"
	ProviderACP      = "acp"
	ProviderGeneric  = "generic"
)

// ValidTools is the set of built-in tool names.
var ValidTools = map[string]bool{
	ToolClaude:   true,
	ToolCodex:    true,
	ToolOpenCode: true,
}

// TreeNode represents a single node in the session tree.
type TreeNode struct {
	ID             NodeID   `json:"id"`
	Name           string   `json:"name"`
	SessionID      string   `json:"session_id,omitempty"`
	ParentID       NodeID   `json:"parent_id,omitempty"`
	ChildrenIDs    []NodeID `json:"children_ids"`
	WorkDir        string   `json:"work_dir"`
	CreatedAt      int64    `json:"created_at"`
	IsRoot         bool     `json:"is_root,omitempty"`
	IsGroup        bool     `json:"is_group,omitempty"`        // non-session grouping node (e.g. worktree)
	IsManualGroup  bool     `json:"is_manual_group,omitempty"` // user-created organizational group
	Pinned         bool     `json:"pinned,omitempty"`          // pinned nodes sort before unpinned siblings
	HasHistory     bool     `json:"has_history,omitempty"`     // true after first interaction with the tool
	ManualStopped  bool     `json:"manual_stopped,omitempty"`  // true when user stopped the live process but kept the session
	Unread         bool     `json:"unread,omitempty"`          // true when inactive session has unseen output
	NeedsAttention bool     `json:"needs_attention,omitempty"` // true when output or exit needs user attention
	LastEventAt    int64    `json:"last_event_at,omitempty"`
	LastEventKind  string   `json:"last_event_kind,omitempty"`
	LastEventText  string   `json:"last_event_text,omitempty"`
	// Tool is the selected harness ID for this session.
	// Empty string defaults to "claude" for backward compatibility.
	Tool string `json:"tool,omitempty"`
}

// NewRootNode creates the opaque root node for a tree.
func NewRootNode(workDir string) *TreeNode {
	return &TreeNode{
		ID:          "root",
		Name:        "Root",
		ChildrenIDs: []NodeID{},
		WorkDir:     workDir,
		CreatedAt:   time.Now().Unix(),
		IsRoot:      true,
	}
}

// ToolOrDefault returns the node's tool, defaulting to ToolClaude if empty.
// Always use this instead of comparing Tool directly.
func (n *TreeNode) ToolOrDefault() string {
	if n.Tool == "" {
		return ToolClaude
	}
	return n.Tool
}

// IsRunnable returns true if this node can have a session (not root or group).
func (n *TreeNode) IsRunnable() bool {
	return !n.IsRoot && !n.IsGroup
}

// IsViewable returns true if this node can be entered for viewing (sessions).
func (n *TreeNode) IsViewable() bool {
	return !n.IsRoot && !n.IsGroup
}
