package model

import "time"

// NodeID is a short identifier for a tree node (first 8 chars of UUID).
type NodeID string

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
	HasHistory  bool     `json:"has_history,omitempty"` // true after first interaction with claude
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

// IsRunnable returns true if this node can have a claude session (i.e. not root).
func (n *TreeNode) IsRunnable() bool {
	return !n.IsRoot
}
