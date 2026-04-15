package model

import (
	"testing"
)

func TestNewTree(t *testing.T) {
	tree := NewTree("/tmp/test")

	if tree.Root != "root" {
		t.Fatalf("expected root ID 'root', got %q", tree.Root)
	}
	if tree.NodeCount() != 1 {
		t.Fatalf("expected 1 node, got %d", tree.NodeCount())
	}

	root, ok := tree.Find("root")
	if !ok {
		t.Fatal("root node not found")
	}
	if !root.IsRoot {
		t.Fatal("root node should have IsRoot=true")
	}
	if root.WorkDir != "/tmp/test" {
		t.Fatalf("expected workdir '/tmp/test', got %q", root.WorkDir)
	}
}

func TestAddChild(t *testing.T) {
	tree := NewTree("/tmp/test")

	node, err := tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")
	if err != nil {
		t.Fatalf("AddChild failed: %v", err)
	}
	if node.Name != "session-1" {
		t.Fatalf("expected name 'session-1', got %q", node.Name)
	}
	if node.SessionID != "uuid-1" {
		t.Fatalf("expected session ID 'uuid-1', got %q", node.SessionID)
	}
	if node.ParentID != "root" {
		t.Fatalf("expected parent 'root', got %q", node.ParentID)
	}
	if tree.NodeCount() != 2 {
		t.Fatalf("expected 2 nodes, got %d", tree.NodeCount())
	}

	// Verify parent has the child
	root, _ := tree.Find("root")
	if len(root.ChildrenIDs) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.ChildrenIDs))
	}
}

func TestAddChildToNonExistentParent(t *testing.T) {
	tree := NewTree("/tmp/test")

	_, err := tree.AddChild("nonexistent", "s", "u", "/tmp")
	if err == nil {
		t.Fatal("expected error for non-existent parent")
	}
}

func TestRemove(t *testing.T) {
	tree := NewTree("/tmp/test")

	n1, _ := tree.AddChild("root", "s1", "u1", "/tmp/test")
	n2, _ := tree.AddChild(n1.ID, "s1a", "u2", "/tmp/test")
	tree.AddChild(n2.ID, "s1a1", "u3", "/tmp/test")
	tree.AddChild("root", "s2", "u4", "/tmp/test")

	// Tree: root -> s1 -> s1a -> s1a1
	//             -> s2
	if tree.NodeCount() != 5 {
		t.Fatalf("expected 5 nodes, got %d", tree.NodeCount())
	}

	// Remove s1 should remove s1, s1a, s1a1
	err := tree.Remove(n1.ID)
	if err != nil {
		t.Fatalf("Remove failed: %v", err)
	}
	if tree.NodeCount() != 2 {
		t.Fatalf("expected 2 nodes after remove, got %d", tree.NodeCount())
	}

	// s1 and descendants should be gone
	if _, ok := tree.Find(n1.ID); ok {
		t.Fatal("s1 should be removed")
	}
	if _, ok := tree.Find(n2.ID); ok {
		t.Fatal("s1a should be removed")
	}
}

func TestRemoveRoot(t *testing.T) {
	tree := NewTree("/tmp/test")

	err := tree.Remove("root")
	if err != ErrCannotRemoveRoot {
		t.Fatalf("expected ErrCannotRemoveRoot, got %v", err)
	}
}

func TestRemoveResetsActive(t *testing.T) {
	tree := NewTree("/tmp/test")

	n1, _ := tree.AddChild("root", "s1", "u1", "/tmp/test")
	tree.SetActive(n1.ID)

	if tree.Active != n1.ID {
		t.Fatalf("expected active %q, got %q", n1.ID, tree.Active)
	}

	tree.Remove(n1.ID)

	if tree.Active != "root" {
		t.Fatalf("expected active reset to root, got %q", tree.Active)
	}
}

func TestChildren(t *testing.T) {
	tree := NewTree("/tmp/test")

	tree.AddChild("root", "s1", "u1", "/tmp/test")
	tree.AddChild("root", "s2", "u2", "/tmp/test")

	children := tree.Children("root")
	if len(children) != 2 {
		t.Fatalf("expected 2 children, got %d", len(children))
	}
}

func TestParent(t *testing.T) {
	tree := NewTree("/tmp/test")

	n1, _ := tree.AddChild("root", "s1", "u1", "/tmp/test")

	parent, ok := tree.Parent(n1.ID)
	if !ok {
		t.Fatal("expected to find parent")
	}
	if parent.ID != "root" {
		t.Fatalf("expected parent 'root', got %q", parent.ID)
	}
}

func TestWalk(t *testing.T) {
	tree := NewTree("/tmp/test")

	n1, _ := tree.AddChild("root", "s1", "u1", "/tmp/test")
	tree.AddChild(n1.ID, "s1a", "u2", "/tmp/test")
	tree.AddChild("root", "s2", "u3", "/tmp/test")

	var visited []string
	tree.Walk(func(node *TreeNode, depth int) bool {
		visited = append(visited, node.Name)
		return true
	})

	if len(visited) != 4 {
		t.Fatalf("expected 4 visited nodes, got %d: %v", len(visited), visited)
	}
	if visited[0] != "Root" {
		t.Fatalf("expected first visited 'Root', got %q", visited[0])
	}
}

func TestDescendants(t *testing.T) {
	tree := NewTree("/tmp/test")

	n1, _ := tree.AddChild("root", "s1", "u1", "/tmp/test")
	n1a, _ := tree.AddChild(n1.ID, "s1a", "u2", "/tmp/test")
	tree.AddChild(n1a.ID, "s1a1", "u3", "/tmp/test")
	tree.AddChild("root", "s2", "u4", "/tmp/test")

	desc := tree.Descendants(n1.ID)
	if len(desc) != 2 {
		t.Fatalf("expected 2 descendants of s1, got %d: %v", len(desc), desc)
	}

	desc = tree.Descendants("root")
	if len(desc) != 4 {
		t.Fatalf("expected 4 descendants of root, got %d: %v", len(desc), desc)
	}

	desc = tree.Descendants(n1a.ID)
	if len(desc) != 1 {
		t.Fatalf("expected 1 descendant of s1a, got %d: %v", len(desc), desc)
	}
}

func TestFlattenVisible(t *testing.T) {
	tree := NewTree("/tmp/test")

	n1, _ := tree.AddChild("root", "s1", "u1", "/tmp/test")
	tree.AddChild(n1.ID, "s1a", "u2", "/tmp/test")
	tree.AddChild("root", "s2", "u3", "/tmp/test")

	// All expanded
	flat := tree.FlattenVisible(nil)
	if len(flat) != 4 {
		t.Fatalf("expected 4 flat nodes, got %d", len(flat))
	}

	// Collapse s1
	collapsed := map[NodeID]bool{n1.ID: true}
	flat = tree.FlattenVisible(collapsed)
	if len(flat) != 3 {
		t.Fatalf("expected 3 flat nodes with s1 collapsed, got %d", len(flat))
	}
}

func TestFlattenVisibleAncestorIsLast(t *testing.T) {
	tree := NewTree("/tmp/test")

	// Root
	//   ├─ A (not last)
	//   │  └─ A1
	//   └─ B (last)
	//      └─ B1
	a, _ := tree.AddChild("root", "A", "uA", "/tmp/test")
	tree.AddChild(a.ID, "A1", "uA1", "/tmp/test")
	b, _ := tree.AddChild("root", "B", "uB", "/tmp/test")
	tree.AddChild(b.ID, "B1", "uB1", "/tmp/test")

	flat := tree.FlattenVisible(nil)
	if len(flat) != 5 {
		t.Fatalf("expected 5 flat nodes, got %d", len(flat))
	}

	// Root (depth 0): no ancestors
	if len(flat[0].AncestorIsLast) != 0 {
		t.Errorf("root: expected 0 ancestors, got %d", len(flat[0].AncestorIsLast))
	}

	// A (depth 1, not last): no ancestor columns needed
	if flat[1].IsLastChild {
		t.Errorf("A should not be last child")
	}
	if len(flat[1].AncestorIsLast) != 0 {
		t.Errorf("A: expected 0 ancestors, got %d", len(flat[1].AncestorIsLast))
	}

	// A1 (depth 2, last): ancestor A is NOT last → AncestorIsLast=[false]
	if !flat[2].IsLastChild {
		t.Errorf("A1 should be last child")
	}
	if len(flat[2].AncestorIsLast) != 1 || flat[2].AncestorIsLast[0] != false {
		t.Errorf("A1: expected AncestorIsLast=[false], got %v", flat[2].AncestorIsLast)
	}

	// B (depth 1, last): no ancestor columns needed
	if !flat[3].IsLastChild {
		t.Errorf("B should be last child")
	}

	// B1 (depth 2, last): ancestor B IS last → AncestorIsLast=[true]
	if len(flat[4].AncestorIsLast) != 1 || flat[4].AncestorIsLast[0] != true {
		t.Errorf("B1: expected AncestorIsLast=[true], got %v", flat[4].AncestorIsLast)
	}
}

func TestRename(t *testing.T) {
	tree := NewTree("/tmp/test")

	n1, _ := tree.AddChild("root", "old-name", "u1", "/tmp/test")

	err := tree.Rename(n1.ID, "new-name")
	if err != nil {
		t.Fatalf("Rename failed: %v", err)
	}

	node, _ := tree.Find(n1.ID)
	if node.Name != "new-name" {
		t.Fatalf("expected name 'new-name', got %q", node.Name)
	}
}

func TestSiblingNavigation(t *testing.T) {
	tree := NewTree("/tmp/test")

	n1, _ := tree.AddChild("root", "s1", "u1", "/tmp/test")
	n2, _ := tree.AddChild("root", "s2", "u2", "/tmp/test")
	n3, _ := tree.AddChild("root", "s3", "u3", "/tmp/test")

	// Next sibling of s1 should be s2
	next, ok := tree.NextSibling(n1.ID)
	if !ok || next != n2.ID {
		t.Fatalf("expected next sibling %q, got %q (ok=%v)", n2.ID, next, ok)
	}

	// Next sibling of s3 should not exist
	_, ok = tree.NextSibling(n3.ID)
	if ok {
		t.Fatal("s3 should have no next sibling")
	}

	// Prev sibling of s2 should be s1
	prev, ok := tree.PrevSibling(n2.ID)
	if !ok || prev != n1.ID {
		t.Fatalf("expected prev sibling %q, got %q (ok=%v)", n1.ID, prev, ok)
	}

	// Prev sibling of s1 should not exist
	_, ok = tree.PrevSibling(n1.ID)
	if ok {
		t.Fatal("s1 should have no prev sibling")
	}
}

func TestSessionNodes(t *testing.T) {
	tree := NewTree("/tmp/test")

	tree.AddChild("root", "s1", "u1", "/tmp/test")
	tree.AddChild("root", "s2", "u2", "/tmp/test")

	sessions := tree.SessionNodes()
	if len(sessions) != 2 {
		t.Fatalf("expected 2 session nodes, got %d", len(sessions))
	}
}

func TestNodeIsRunnable(t *testing.T) {
	root := NewRootNode("/tmp")
	if root.IsRunnable() {
		t.Fatal("root should not be runnable")
	}

	node := &TreeNode{ID: "test", Name: "test"}
	if !node.IsRunnable() {
		t.Fatal("non-root node should be runnable")
	}
}

func TestNodeIsRunnable_Group(t *testing.T) {
	node := &TreeNode{ID: "grp", Name: "group", IsGroup: true}
	if node.IsRunnable() {
		t.Fatal("group node should not be runnable")
	}
}

func TestAddGroup(t *testing.T) {
	tree := NewTree("/tmp/test")

	group, err := tree.AddGroup("root", "feature-branch", "/tmp/worktree")
	if err != nil {
		t.Fatalf("AddGroup failed: %v", err)
	}
	if !group.IsGroup {
		t.Fatal("expected IsGroup=true")
	}
	if group.SessionID != "" {
		t.Fatalf("expected empty session ID for group, got %q", group.SessionID)
	}
	if group.Name != "feature-branch" {
		t.Fatalf("expected name 'feature-branch', got %q", group.Name)
	}
	if group.WorkDir != "/tmp/worktree" {
		t.Fatalf("expected workdir '/tmp/worktree', got %q", group.WorkDir)
	}
	if group.ParentID != "root" {
		t.Fatalf("expected parent 'root', got %q", group.ParentID)
	}
	if tree.NodeCount() != 2 {
		t.Fatalf("expected 2 nodes, got %d", tree.NodeCount())
	}
}

func TestAddGroupToNonExistentParent(t *testing.T) {
	tree := NewTree("/tmp/test")

	_, err := tree.AddGroup("nonexistent", "grp", "/tmp")
	if err == nil {
		t.Fatal("expected error for non-existent parent")
	}
}

func TestAddChildUnderGroup(t *testing.T) {
	tree := NewTree("/tmp/test")

	group, _ := tree.AddGroup("root", "worktree", "/tmp/wt")
	child, err := tree.AddChild(group.ID, "session-1", "uuid-1", "/tmp/wt")
	if err != nil {
		t.Fatalf("AddChild under group failed: %v", err)
	}
	if child.ParentID != group.ID {
		t.Fatalf("expected parent %q, got %q", group.ID, child.ParentID)
	}

	children := tree.Children(group.ID)
	if len(children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(children))
	}
}

func TestSessionNodesExcludesGroups(t *testing.T) {
	tree := NewTree("/tmp/test")

	tree.AddGroup("root", "worktree", "/tmp/wt")
	tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")

	sessions := tree.SessionNodes()
	if len(sessions) != 1 {
		t.Fatalf("expected 1 session node (excluding group), got %d", len(sessions))
	}
	if sessions[0].Name != "session-1" {
		t.Fatalf("expected session 'session-1', got %q", sessions[0].Name)
	}
}

func TestSessionNodesExcludesEmptySessionID(t *testing.T) {
	tree := NewTree("/tmp/test")

	// A child with empty session ID shouldn't appear in SessionNodes
	tree.AddChild("root", "no-session", "", "/tmp/test")
	tree.AddChild("root", "has-session", "uuid-1", "/tmp/test")

	sessions := tree.SessionNodes()
	if len(sessions) != 1 {
		t.Fatalf("expected 1 session node, got %d", len(sessions))
	}
}

func TestRemoveGroup(t *testing.T) {
	tree := NewTree("/tmp/test")

	group, _ := tree.AddGroup("root", "worktree", "/tmp/wt")
	tree.AddChild(group.ID, "s1", "u1", "/tmp/wt")
	tree.AddChild(group.ID, "s2", "u2", "/tmp/wt")

	// Tree: root -> worktree -> s1, s2
	if tree.NodeCount() != 4 {
		t.Fatalf("expected 4 nodes, got %d", tree.NodeCount())
	}

	err := tree.Remove(group.ID)
	if err != nil {
		t.Fatalf("Remove group failed: %v", err)
	}

	// Should remove group and all children
	if tree.NodeCount() != 1 {
		t.Fatalf("expected 1 node after removing group, got %d", tree.NodeCount())
	}
}

func TestDescendantsNonExistent(t *testing.T) {
	tree := NewTree("/tmp/test")
	desc := tree.Descendants("nonexistent")
	if desc != nil {
		t.Fatalf("expected nil for non-existent node, got %v", desc)
	}
}

func TestDescendantsLeafNode(t *testing.T) {
	tree := NewTree("/tmp/test")
	leaf, _ := tree.AddChild("root", "leaf", "u1", "/tmp/test")
	desc := tree.Descendants(leaf.ID)
	if len(desc) != 0 {
		t.Fatalf("expected 0 descendants for leaf, got %d", len(desc))
	}
}

func TestRemoveNonExistent(t *testing.T) {
	tree := NewTree("/tmp/test")
	err := tree.Remove("nonexistent")
	if err == nil {
		t.Fatal("expected error for non-existent node")
	}
}

func TestSetActiveNonExistent(t *testing.T) {
	tree := NewTree("/tmp/test")
	err := tree.SetActive("nonexistent")
	if err == nil {
		t.Fatal("expected error for non-existent node")
	}
}

func TestRenameNonExistent(t *testing.T) {
	tree := NewTree("/tmp/test")
	err := tree.Rename("nonexistent", "new")
	if err == nil {
		t.Fatal("expected error for non-existent node")
	}
}

func TestFlattenVisibleWithGroups(t *testing.T) {
	tree := NewTree("/tmp/test")

	group, _ := tree.AddGroup("root", "wt", "/tmp/wt")
	tree.AddChild(group.ID, "s1", "u1", "/tmp/wt")
	tree.AddChild("root", "s2", "u2", "/tmp/test")

	flat := tree.FlattenVisible(nil)
	// root, group, s1, s2 = 4 nodes
	if len(flat) != 4 {
		t.Fatalf("expected 4 flat nodes, got %d", len(flat))
	}

	// Collapse the group
	collapsed := map[NodeID]bool{group.ID: true}
	flat = tree.FlattenVisible(collapsed)
	// root, group (collapsed), s2 = 3 nodes
	if len(flat) != 3 {
		t.Fatalf("expected 3 flat nodes with group collapsed, got %d", len(flat))
	}
}

func TestChildrenNonExistent(t *testing.T) {
	tree := NewTree("/tmp/test")
	children := tree.Children("nonexistent")
	if children != nil {
		t.Fatalf("expected nil for non-existent node, got %v", children)
	}
}

func TestParentNonExistent(t *testing.T) {
	tree := NewTree("/tmp/test")
	_, ok := tree.Parent("nonexistent")
	if ok {
		t.Fatal("expected not found for non-existent node")
	}
}

func TestNextSiblingNonExistent(t *testing.T) {
	tree := NewTree("/tmp/test")
	_, ok := tree.NextSibling("nonexistent")
	if ok {
		t.Fatal("expected not found")
	}
}

func TestPrevSiblingNonExistent(t *testing.T) {
	tree := NewTree("/tmp/test")
	_, ok := tree.PrevSibling("nonexistent")
	if ok {
		t.Fatal("expected not found")
	}
}

func TestFindEnclosingGroup(t *testing.T) {
	tree := NewTree("/tmp/test")

	// Create a group under root.
	group, err := tree.AddGroup(tree.Root, "feature-branch", "/tmp/worktree")
	if err != nil {
		t.Fatal(err)
	}

	// Create a session under the group.
	session, err := tree.AddChild(group.ID, "session-1", "sid-1", "/tmp/worktree")
	if err != nil {
		t.Fatal(err)
	}

	// Create a session directly under root (no group).
	rootSession, err := tree.AddChild(tree.Root, "root-session", "sid-2", "/tmp/test")
	if err != nil {
		t.Fatal(err)
	}

	// Session inside group should find the group.
	found := tree.FindEnclosingGroup(session.ID)
	if found == nil {
		t.Fatal("expected to find enclosing group")
	}
	if found.ID != group.ID {
		t.Fatalf("expected group %q, got %q", group.ID, found.ID)
	}

	// Group itself should return itself.
	found = tree.FindEnclosingGroup(group.ID)
	if found == nil {
		t.Fatal("expected group to find itself")
	}
	if found.ID != group.ID {
		t.Fatalf("expected group %q, got %q", group.ID, found.ID)
	}

	// Session under root should return nil.
	found = tree.FindEnclosingGroup(rootSession.ID)
	if found != nil {
		t.Fatalf("expected nil for root session, got %q", found.ID)
	}

	// Root itself should return nil.
	found = tree.FindEnclosingGroup(tree.Root)
	if found != nil {
		t.Fatalf("expected nil for root, got %q", found.ID)
	}

	// Non-existent node should return nil.
	found = tree.FindEnclosingGroup("nonexistent")
	if found != nil {
		t.Fatal("expected nil for non-existent node")
	}
}

func TestAddSubagent(t *testing.T) {
	tree := NewTree("/tmp/test")
	session, _ := tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")

	sa, created, err := tree.AddSubagent(session.ID, "subagent abc", "sa-uuid", "/tmp/test", "tool-123")
	if err != nil {
		t.Fatalf("AddSubagent failed: %v", err)
	}
	if !created {
		t.Fatal("expected created=true for new subagent")
	}
	if !sa.IsSubagent {
		t.Fatal("expected IsSubagent=true")
	}
	if sa.SubagentID != "tool-123" {
		t.Fatalf("expected SubagentID 'tool-123', got %q", sa.SubagentID)
	}
	if sa.ID != SubagentNodeID("tool-123") {
		t.Fatalf("expected stable ID %q, got %q", SubagentNodeID("tool-123"), sa.ID)
	}
	if sa.ParentID != session.ID {
		t.Fatalf("expected parent %q, got %q", session.ID, sa.ParentID)
	}

	// Adding same tool_use ID again should update, not duplicate.
	sa2, created2, err := tree.AddSubagent(session.ID, "updated name", "sa-uuid-2", "/tmp/test", "tool-123")
	if err != nil {
		t.Fatalf("AddSubagent update failed: %v", err)
	}
	if created2 {
		t.Fatal("expected created=false for existing subagent")
	}
	if sa2.ID != sa.ID {
		t.Fatal("expected same node ID for same tool_use ID")
	}
	if sa2.Name != "updated name" {
		t.Fatalf("expected updated name, got %q", sa2.Name)
	}
}

func TestRemoveSubagents(t *testing.T) {
	tree := NewTree("/tmp/test")
	session, _ := tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")

	tree.AddSubagent(session.ID, "sa-1", "sid-1", "/tmp/test", "t-100")
	tree.AddSubagent(session.ID, "sa-2", "sid-2", "/tmp/test", "t-200")
	tree.AddSubagent(session.ID, "sa-3", "sid-3", "/tmp/test", "t-300")

	// Remove stale subagents (only t-200 is alive).
	alive := map[string]bool{"t-200": true}
	tree.RemoveSubagents(session.ID, alive)

	if _, ok := tree.Find(SubagentNodeID("t-100")); ok {
		t.Fatal("subagent t-100 should have been removed")
	}
	if _, ok := tree.Find(SubagentNodeID("t-300")); ok {
		t.Fatal("subagent t-300 should have been removed")
	}
	if _, ok := tree.Find(SubagentNodeID("t-200")); !ok {
		t.Fatal("subagent t-200 should still exist")
	}
}

func TestSubagentNodes(t *testing.T) {
	tree := NewTree("/tmp/test")
	session, _ := tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")

	tree.AddSubagent(session.ID, "sa-1", "sid-1", "/tmp/test", "t-100")
	tree.AddSubagent(session.ID, "sa-2", "sid-2", "/tmp/test", "t-200")

	nodes := tree.SubagentNodes()
	if len(nodes) != 2 {
		t.Fatalf("expected 2 subagent nodes, got %d", len(nodes))
	}
	for _, n := range nodes {
		if !n.IsSubagent {
			t.Fatalf("node %q should be subagent", n.ID)
		}
	}
}

func TestCloneWithoutSubagents(t *testing.T) {
	tree := NewTree("/tmp/test")
	session, _ := tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")

	tree.AddSubagent(session.ID, "sa-1", "sid-1", "/tmp/test", "t-100")
	tree.AddSubagent(session.ID, "sa-2", "sid-2", "/tmp/test", "t-200")

	clone := tree.CloneWithoutSubagents()

	for _, n := range clone.Nodes {
		if n.IsSubagent {
			t.Fatalf("clone should not contain subagent node %q", n.ID)
		}
	}

	clonedSession, ok := clone.Find(session.ID)
	if !ok {
		t.Fatal("session not found in clone")
	}
	if len(clonedSession.ChildrenIDs) != 0 {
		t.Fatalf("expected 0 children in cloned session, got %d", len(clonedSession.ChildrenIDs))
	}

	if len(tree.SubagentNodes()) != 2 {
		t.Fatal("original tree should still have 2 subagent nodes")
	}
}

func TestCloneWithoutSubagentsNoSubagents(t *testing.T) {
	tree := NewTree("/tmp/test")
	tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")

	clone := tree.CloneWithoutSubagents()

	if clone != tree {
		t.Fatal("expected same tree reference when no subagents")
	}
}

func TestSubagentIsNotRunnable(t *testing.T) {
	tree := NewTree("/tmp/test")
	session, _ := tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")
	sa, _, _ := tree.AddSubagent(session.ID, "sa-1", "sid-1", "/tmp/test", "t-100")

	if sa.IsRunnable() {
		t.Fatal("subagent should not be runnable")
	}
	if !sa.IsViewable() {
		t.Fatal("subagent should be viewable")
	}
	if !session.IsRunnable() {
		t.Fatal("session should be runnable")
	}
	if !session.IsViewable() {
		t.Fatal("session should be viewable")
	}
}

func TestAddSubagent_NonExistentParent(t *testing.T) {
	tree := NewTree("/tmp/test")
	_, _, err := tree.AddSubagent("nonexistent", "sa", "sid", "/tmp", "tool-1")
	if err == nil {
		t.Fatal("expected error for non-existent parent")
	}
}

func TestAddSubagent_UpdatePreservesParent(t *testing.T) {
	tree := NewTree("/tmp/test")
	session, _ := tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")

	sa1, created1, _ := tree.AddSubagent(session.ID, "original", "sid-1", "/tmp/test", "t-100")
	if !created1 {
		t.Fatal("expected created=true on first add")
	}

	// Update the same subagent
	sa2, created2, _ := tree.AddSubagent(session.ID, "updated", "sid-2", "/tmp/test", "t-100")
	if created2 {
		t.Fatal("expected created=false on update")
	}
	if sa2.Name != "updated" {
		t.Fatalf("expected updated name, got %q", sa2.Name)
	}
	if sa2.SessionID != "sid-2" {
		t.Fatalf("expected updated SessionID, got %q", sa2.SessionID)
	}
	if sa2.SubagentID != "t-100" {
		t.Fatalf("expected SubagentID preserved, got %q", sa2.SubagentID)
	}
	// Parent should not change on update
	if sa1.ParentID != session.ID {
		t.Fatalf("expected parent preserved, got %q", sa1.ParentID)
	}
}

func TestRemoveSubagents_EmptyAliveSet(t *testing.T) {
	tree := NewTree("/tmp/test")
	session, _ := tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")

	tree.AddSubagent(session.ID, "sa-1", "sid-1", "/tmp/test", "t-100")
	tree.AddSubagent(session.ID, "sa-2", "sid-2", "/tmp/test", "t-200")

	// Empty alive set should remove all subagents
	tree.RemoveSubagents(session.ID, map[string]bool{})

	if _, ok := tree.Find(SubagentNodeID("t-100")); ok {
		t.Fatal("sa-1 should have been removed")
	}
	if _, ok := tree.Find(SubagentNodeID("t-200")); ok {
		t.Fatal("sa-2 should have been removed")
	}
}

func TestRemoveSubagents_PreservesNonSubagentChildren(t *testing.T) {
	tree := NewTree("/tmp/test")
	session, _ := tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")

	// Add a regular child and a subagent
	child, _ := tree.AddChild(session.ID, "regular-child", "uuid-2", "/tmp/test")
	tree.AddSubagent(session.ID, "sa-1", "sid-1", "/tmp/test", "t-100")

	// Remove all subagents
	tree.RemoveSubagents(session.ID, map[string]bool{})

	// Regular child should still exist
	if _, ok := tree.Find(child.ID); !ok {
		t.Fatal("regular child should not have been removed")
	}
	// Subagent should be gone
	if _, ok := tree.Find(SubagentNodeID("t-100")); ok {
		t.Fatal("subagent should have been removed")
	}
}

func TestRemoveSubagents_NonExistentParent(t *testing.T) {
	tree := NewTree("/tmp/test")
	// Should not panic
	tree.RemoveSubagents("nonexistent", map[string]bool{})
}

func TestRemoveSubagents_StringBasedIDs(t *testing.T) {
	// Verify that aliveIDs uses the SubagentID (tool_use ID string), not NodeID.
	tree := NewTree("/tmp/test")
	session, _ := tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")

	tree.AddSubagent(session.ID, "sa-1", "sid-1", "/tmp/test", "tool-abc-123")
	tree.AddSubagent(session.ID, "sa-2", "sid-2", "/tmp/test", "tool-def-456")

	// Keep only tool-abc-123 alive (using tool_use ID, not NodeID)
	alive := map[string]bool{"tool-abc-123": true}
	tree.RemoveSubagents(session.ID, alive)

	if _, ok := tree.Find(SubagentNodeID("tool-abc-123")); !ok {
		t.Fatal("sa with tool-abc-123 should still exist")
	}
	if _, ok := tree.Find(SubagentNodeID("tool-def-456")); ok {
		t.Fatal("sa with tool-def-456 should have been removed")
	}
}

func TestSubagentNodeID(t *testing.T) {
	id := SubagentNodeID("tool-123")
	if id != "sa-tool-123" {
		t.Fatalf("expected 'sa-tool-123', got %q", id)
	}
}

func TestSessionNodesExcludesSubagents(t *testing.T) {
	tree := NewTree("/tmp/test")
	session, _ := tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")
	tree.AddSubagent(session.ID, "sa-1", "sid-1", "/tmp/test", "t-100")

	sessions := tree.SessionNodes()
	if len(sessions) != 1 {
		t.Fatalf("expected 1 session node (excluding subagent), got %d", len(sessions))
	}
	if sessions[0].Name != "session-1" {
		t.Fatalf("expected 'session-1', got %q", sessions[0].Name)
	}
}

func TestCloneWithoutSubagents_ActiveSubagent(t *testing.T) {
	tree := NewTree("/tmp/test")
	session, _ := tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")
	sa, _, _ := tree.AddSubagent(session.ID, "sa-1", "sid-1", "/tmp/test", "t-100")

	// Set active to the subagent
	tree.SetActive(sa.ID)

	clone := tree.CloneWithoutSubagents()

	// Clone's active should be reset to root since the subagent was removed
	if clone.Active != clone.Root {
		t.Fatalf("expected active reset to root, got %q", clone.Active)
	}
}

func TestNodeIsViewable(t *testing.T) {
	tests := []struct {
		name     string
		node     *TreeNode
		viewable bool
	}{
		{"root", &TreeNode{ID: "r", IsRoot: true}, false},
		{"group", &TreeNode{ID: "g", IsGroup: true}, false},
		{"session", &TreeNode{ID: "s"}, true},
		{"subagent", &TreeNode{ID: "sa", IsSubagent: true}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.node.IsViewable(); got != tt.viewable {
				t.Errorf("IsViewable() = %v, want %v", got, tt.viewable)
			}
		})
	}
}

func TestWalkEarlyExit(t *testing.T) {
	tree := NewTree("/tmp/test")
	tree.AddChild("root", "s1", "u1", "/tmp/test")
	tree.AddChild("root", "s2", "u2", "/tmp/test")
	tree.AddChild("root", "s3", "u3", "/tmp/test")

	var visited []string
	tree.Walk(func(node *TreeNode, depth int) bool {
		visited = append(visited, node.Name)
		// Stop after first non-root node
		return node.IsRoot
	})

	if len(visited) != 2 {
		t.Fatalf("expected 2 visited nodes (root + s1), got %d: %v", len(visited), visited)
	}
}

func TestRemoveSubagents_BatchReplacement(t *testing.T) {
	// Simulate two batches of subagents detected from disk. When a new batch
	// (active) appears, old batch agents should be pruned by only including
	// active agent IDs in the alive set.
	tree := NewTree("/tmp/test")
	session, _ := tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")

	// Batch 1: two subagents (old, completed).
	tree.AddSubagent(session.ID, "old-1", "sid-1", "/tmp/test", "batch1-a")
	tree.AddSubagent(session.ID, "old-2", "sid-2", "/tmp/test", "batch1-b")

	// Batch 2 arrives: two new subagents (active).
	// Only active IDs go into the alive set — this is the fix.
	alive := map[string]bool{"batch2-x": true, "batch2-y": true}
	tree.RemoveSubagents(session.ID, alive)

	// Old batch should be removed.
	if _, ok := tree.Find(SubagentNodeID("batch1-a")); ok {
		t.Fatal("batch1-a should have been removed")
	}
	if _, ok := tree.Find(SubagentNodeID("batch1-b")); ok {
		t.Fatal("batch1-b should have been removed")
	}

	// Add the new batch.
	tree.AddSubagent(session.ID, "new-1", "sid-3", "/tmp/test", "batch2-x")
	tree.AddSubagent(session.ID, "new-2", "sid-4", "/tmp/test", "batch2-y")

	nodes := tree.SubagentNodes()
	if len(nodes) != 2 {
		t.Fatalf("expected 2 subagent nodes after batch replacement, got %d", len(nodes))
	}
}
