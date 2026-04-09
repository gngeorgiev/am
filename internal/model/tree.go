package model

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNodeNotFound = errors.New("node not found")
	ErrCannotRemoveRoot = errors.New("cannot remove root node")
	ErrParentNotFound = errors.New("parent node not found")
)

// Tree manages the hierarchical session structure.
type Tree struct {
	Root   NodeID                `json:"root"`
	Nodes  map[NodeID]*TreeNode  `json:"nodes"`
	Active NodeID                `json:"active"`
}

// FlatNode is a tree node with rendering metadata for the tree view.
type FlatNode struct {
	Node           *TreeNode
	Depth          int
	IsLastChild    bool
	HasChildren    bool
	Expanded       bool
	AncestorIsLast []bool // for each ancestor depth 1..Depth-1, whether that ancestor is the last child
}

// NewTree creates a new tree with an opaque root node.
func NewTree(workDir string) *Tree {
	root := NewRootNode(workDir)
	return &Tree{
		Root:   root.ID,
		Nodes:  map[NodeID]*TreeNode{root.ID: root},
		Active: root.ID,
	}
}

// generateNodeID creates a short node ID from a new UUID.
func generateNodeID() NodeID {
	id := uuid.New().String()
	return NodeID(id[:8])
}

// AddChild creates a new child node under the given parent.
func (t *Tree) AddChild(parentID NodeID, name, sessionID, workDir string) (*TreeNode, error) {
	parent, ok := t.Nodes[parentID]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrParentNotFound, parentID)
	}

	id := generateNodeID()
	// Ensure uniqueness (extremely unlikely collision, but be safe)
	for _, exists := t.Nodes[id]; exists; _, exists = t.Nodes[id] {
		id = generateNodeID()
	}

	node := &TreeNode{
		ID:          id,
		Name:        name,
		SessionID:   sessionID,
		ParentID:    parentID,
		ChildrenIDs: []NodeID{},
		WorkDir:     workDir,
		CreatedAt:   time.Now().Unix(),
	}

	t.Nodes[id] = node
	parent.ChildrenIDs = append(parent.ChildrenIDs, id)
	return node, nil
}

// AddGroup creates a non-session grouping node (e.g. for worktrees).
func (t *Tree) AddGroup(parentID NodeID, name, workDir string) (*TreeNode, error) {
	node, err := t.AddChild(parentID, name, "", workDir)
	if err != nil {
		return nil, err
	}
	node.IsGroup = true
	return node, nil
}

// AddSubagent creates an ephemeral subagent node under the given parent.
// The nodeID is derived from the tool_use ID to provide stable identity.
// Returns the node, whether it was newly created, and any error.
func (t *Tree) AddSubagent(parentID NodeID, name, sessionID, workDir, toolUseID string) (*TreeNode, bool, error) {
	parent, ok := t.Nodes[parentID]
	if !ok {
		return nil, false, fmt.Errorf("%w: %s", ErrParentNotFound, parentID)
	}

	// Use a stable ID derived from the tool_use ID so we can match existing nodes.
	id := SubagentNodeID(toolUseID)

	// If already exists, just update it.
	if existing, ok := t.Nodes[id]; ok {
		existing.Name = name
		existing.SessionID = sessionID
		existing.SubagentID = toolUseID
		return existing, false, nil
	}

	node := &TreeNode{
		ID:          id,
		Name:        name,
		SessionID:   sessionID,
		ParentID:    parentID,
		ChildrenIDs: []NodeID{},
		WorkDir:     workDir,
		CreatedAt:   time.Now().Unix(),
		IsSubagent:  true,
		SubagentID:  toolUseID,
	}

	t.Nodes[id] = node
	parent.ChildrenIDs = append(parent.ChildrenIDs, id)
	return node, true, nil
}

// SubagentNodeID returns a stable NodeID for a subagent based on its tool_use ID.
func SubagentNodeID(toolUseID string) NodeID {
	return NodeID("sa-" + toolUseID)
}

// RemoveSubagents removes all subagent nodes under a given parent
// whose IDs are not in the alive set.
func (t *Tree) RemoveSubagents(parentID NodeID, aliveIDs map[string]bool) {
	parent, ok := t.Nodes[parentID]
	if !ok {
		return
	}

	var toRemove []NodeID
	for _, childID := range parent.ChildrenIDs {
		child, ok := t.Nodes[childID]
		if !ok || !child.IsSubagent {
			continue
		}
		if !aliveIDs[child.SubagentID] {
			toRemove = append(toRemove, childID)
		}
	}

	for _, id := range toRemove {
		t.Remove(id)
	}
}

// SubagentNodes returns all subagent nodes in the tree.
func (t *Tree) SubagentNodes() []*TreeNode {
	var nodes []*TreeNode
	for _, node := range t.Nodes {
		if node.IsSubagent {
			nodes = append(nodes, node)
		}
	}
	return nodes
}

// Remove removes a node and all its descendants from the tree.
// Cannot remove the root node.
func (t *Tree) Remove(id NodeID) error {
	node, ok := t.Nodes[id]
	if !ok {
		return fmt.Errorf("%w: %s", ErrNodeNotFound, id)
	}
	if node.IsRoot {
		return ErrCannotRemoveRoot
	}

	// Collect all descendants
	toRemove := t.collectDescendants(id)
	toRemove = append(toRemove, id)

	// Remove from parent's children list
	if parent, ok := t.Nodes[node.ParentID]; ok {
		parent.ChildrenIDs = removeFromSlice(parent.ChildrenIDs, id)
	}

	// Delete all collected nodes
	for _, rid := range toRemove {
		delete(t.Nodes, rid)
	}

	// If active node was removed, reset to root
	if _, ok := t.Nodes[t.Active]; !ok {
		t.Active = t.Root
	}

	return nil
}

// Descendants returns all descendant node IDs (recursive).
func (t *Tree) Descendants(id NodeID) []NodeID {
	return t.collectDescendants(id)
}

// collectDescendants returns all descendant node IDs (recursive).
func (t *Tree) collectDescendants(id NodeID) []NodeID {
	node, ok := t.Nodes[id]
	if !ok {
		return nil
	}
	var result []NodeID
	for _, childID := range node.ChildrenIDs {
		result = append(result, childID)
		result = append(result, t.collectDescendants(childID)...)
	}
	return result
}

// Find returns a node by ID.
func (t *Tree) Find(id NodeID) (*TreeNode, bool) {
	node, ok := t.Nodes[id]
	return node, ok
}

// Children returns the direct children of a node.
func (t *Tree) Children(id NodeID) []*TreeNode {
	node, ok := t.Nodes[id]
	if !ok {
		return nil
	}
	children := make([]*TreeNode, 0, len(node.ChildrenIDs))
	for _, childID := range node.ChildrenIDs {
		if child, ok := t.Nodes[childID]; ok {
			children = append(children, child)
		}
	}
	return children
}

// Parent returns the parent of a node.
func (t *Tree) Parent(id NodeID) (*TreeNode, bool) {
	node, ok := t.Nodes[id]
	if !ok {
		return nil, false
	}
	parent, ok := t.Nodes[node.ParentID]
	return parent, ok
}

// Walk performs a depth-first traversal of the tree, calling fn for each node.
// If fn returns false, traversal stops.
func (t *Tree) Walk(fn func(node *TreeNode, depth int) bool) {
	root, ok := t.Nodes[t.Root]
	if !ok {
		return
	}
	t.walkNode(root, 0, fn)
}

func (t *Tree) walkNode(node *TreeNode, depth int, fn func(*TreeNode, int) bool) bool {
	if !fn(node, depth) {
		return false
	}
	for _, childID := range node.ChildrenIDs {
		if child, ok := t.Nodes[childID]; ok {
			if !t.walkNode(child, depth+1, fn) {
				return false
			}
		}
	}
	return true
}

// FlattenVisible returns all nodes in DFS order with rendering metadata.
// The collapsed set determines which nodes have their children hidden.
func (t *Tree) FlattenVisible(collapsed map[NodeID]bool) []FlatNode {
	var result []FlatNode
	root, ok := t.Nodes[t.Root]
	if !ok {
		return result
	}
	t.flattenNode(root, 0, true, nil, collapsed, &result)
	return result
}

func (t *Tree) flattenNode(node *TreeNode, depth int, isLast bool, ancestors []bool, collapsed map[NodeID]bool, result *[]FlatNode) {
	hasChildren := len(node.ChildrenIDs) > 0
	expanded := !collapsed[node.ID]

	// Copy ancestors for this node
	var ancCopy []bool
	if len(ancestors) > 0 {
		ancCopy = make([]bool, len(ancestors))
		copy(ancCopy, ancestors)
	}

	*result = append(*result, FlatNode{
		Node:           node,
		Depth:          depth,
		IsLastChild:    isLast,
		HasChildren:    hasChildren,
		Expanded:       expanded,
		AncestorIsLast: ancCopy,
	})

	if !expanded || !hasChildren {
		return
	}

	children := t.Children(node.ID)
	// Build ancestor info for children (skip root level)
	var childAncestors []bool
	if depth > 0 {
		childAncestors = make([]bool, len(ancestors)+1)
		copy(childAncestors, ancestors)
		childAncestors[len(ancestors)] = isLast
	}
	for i, child := range children {
		t.flattenNode(child, depth+1, i == len(children)-1, childAncestors, collapsed, result)
	}
}

// NodeCount returns the total number of nodes (including root).
func (t *Tree) NodeCount() int {
	return len(t.Nodes)
}

// SessionNodes returns all non-root, non-subagent nodes that have session IDs.
func (t *Tree) SessionNodes() []*TreeNode {
	var nodes []*TreeNode
	for _, node := range t.Nodes {
		if !node.IsRoot && !node.IsSubagent && node.SessionID != "" {
			nodes = append(nodes, node)
		}
	}
	return nodes
}

// Rename changes a node's display name.
func (t *Tree) Rename(id NodeID, name string) error {
	node, ok := t.Nodes[id]
	if !ok {
		return fmt.Errorf("%w: %s", ErrNodeNotFound, id)
	}
	node.Name = name
	return nil
}

// SetActive sets the active node.
func (t *Tree) SetActive(id NodeID) error {
	if _, ok := t.Nodes[id]; !ok {
		return fmt.Errorf("%w: %s", ErrNodeNotFound, id)
	}
	t.Active = id
	return nil
}

// NextSibling returns the next sibling of a node, or empty if none.
func (t *Tree) NextSibling(id NodeID) (NodeID, bool) {
	node, ok := t.Nodes[id]
	if !ok {
		return "", false
	}
	parent, ok := t.Nodes[node.ParentID]
	if !ok {
		return "", false
	}
	for i, childID := range parent.ChildrenIDs {
		if childID == id && i+1 < len(parent.ChildrenIDs) {
			return parent.ChildrenIDs[i+1], true
		}
	}
	return "", false
}

// PrevSibling returns the previous sibling of a node, or empty if none.
func (t *Tree) PrevSibling(id NodeID) (NodeID, bool) {
	node, ok := t.Nodes[id]
	if !ok {
		return "", false
	}
	parent, ok := t.Nodes[node.ParentID]
	if !ok {
		return "", false
	}
	for i, childID := range parent.ChildrenIDs {
		if childID == id && i > 0 {
			return parent.ChildrenIDs[i-1], true
		}
	}
	return "", false
}

// FindEnclosingGroup walks up from the given node and returns the first
// group ancestor (e.g. a worktree branch node). Returns nil if the node
// is not inside any group.
func (t *Tree) FindEnclosingGroup(id NodeID) *TreeNode {
	cur, ok := t.Nodes[id]
	if !ok {
		return nil
	}
	for {
		if cur.IsGroup {
			return cur
		}
		if cur.IsRoot {
			return nil
		}
		parent, ok := t.Nodes[cur.ParentID]
		if !ok {
			return nil
		}
		cur = parent
	}
}

// CloneWithoutSubagents returns a copy of the tree with all subagent nodes
// removed, or the original tree if none exist. Used for persistence —
// subagent nodes are ephemeral and must not be saved to disk.
func (t *Tree) CloneWithoutSubagents() *Tree {
	clone := &Tree{
		Root:   t.Root,
		Active: t.Active,
		Nodes:  make(map[NodeID]*TreeNode, len(t.Nodes)),
	}

	// Collect subagent IDs to skip.
	subagentIDs := make(map[NodeID]bool)
	for id, node := range t.Nodes {
		if node.IsSubagent {
			subagentIDs[id] = true
		}
	}

	if len(subagentIDs) == 0 {
		// No subagents — just return the original tree.
		return t
	}

	for id, node := range t.Nodes {
		if subagentIDs[id] {
			continue
		}
		// Deep-copy the node to avoid mutating the original.
		cp := *node
		// Filter subagent children from ChildrenIDs.
		filtered := make([]NodeID, 0, len(cp.ChildrenIDs))
		for _, childID := range cp.ChildrenIDs {
			if !subagentIDs[childID] {
				filtered = append(filtered, childID)
			}
		}
		cp.ChildrenIDs = filtered
		clone.Nodes[id] = &cp
	}

	// If active was a subagent, reset to root.
	if subagentIDs[clone.Active] {
		clone.Active = clone.Root
	}

	return clone
}

func removeFromSlice(slice []NodeID, id NodeID) []NodeID {
	result := make([]NodeID, 0, len(slice))
	for _, item := range slice {
		if item != id {
			result = append(result, item)
		}
	}
	return result
}
