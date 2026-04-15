package model

import "time"

// NodeID is a short identifier for a tree node (first 8 chars of UUID).
type NodeID string

// Tool name constants for coding assistant integrations.
const (
	ToolClaude = "claude"
	ToolCodex  = "codex"
)

// ValidTools is the set of recognized tool names.
var ValidTools = map[string]bool{
	ToolClaude: true,
	ToolCodex:  true,
}

// TreeNode represents a single node in the session tree.
type TreeNode struct {
	ID          NodeID   `json:"id"`
	Name        string   `json:"name"`
	SessionID   string   `json:"session_id,omitempty"`
	ParentID    NodeID   `json:"parent_id,omitempty"`
	ChildrenIDs []NodeID `json:"children_ids"`
	WorkDir     string   `json:"work_dir"`
	CreatedAt   int64    `json:"created_at"`
	IsRoot      bool     `json:"is_root,omitempty"`
	IsGroup     bool     `json:"is_group,omitempty"`      // non-session grouping node (e.g. worktree)
	HasHistory  bool     `json:"has_history,omitempty"`    // true after first interaction with the tool
	IsSubagent  bool     `json:"is_subagent,omitempty"`   // ephemeral subagent node (not persisted)
	SubagentID  string   `json:"-"`                        // tool_use ID of the agent invocation (not persisted)
	// Tool is the coding assistant for this session: "claude" or "codex".
	// Empty string defaults to "claude" for backward compatibility.
	Tool        string   `json:"tool,omitempty"`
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

// IsRunnable returns true if this node can have a session (not root, group, or subagent).
func (n *TreeNode) IsRunnable() bool {
	return !n.IsRoot && !n.IsGroup && !n.IsSubagent
}

// IsViewable returns true if this node can be entered for viewing (sessions and subagents).
func (n *TreeNode) IsViewable() bool {
	return !n.IsRoot && !n.IsGroup
}
