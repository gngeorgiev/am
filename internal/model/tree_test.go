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

	sa, err := tree.AddSubagent(session.ID, "subagent abc", "sa-uuid", "/tmp/test", 12345)
	if err != nil {
		t.Fatalf("AddSubagent failed: %v", err)
	}
	if !sa.IsSubagent {
		t.Fatal("expected IsSubagent=true")
	}
	if sa.SubagentPID != 12345 {
		t.Fatalf("expected PID 12345, got %d", sa.SubagentPID)
	}
	if sa.ID != SubagentNodeID(12345) {
		t.Fatalf("expected stable ID %q, got %q", SubagentNodeID(12345), sa.ID)
	}
	if sa.ParentID != session.ID {
		t.Fatalf("expected parent %q, got %q", session.ID, sa.ParentID)
	}
	if !sa.IsSubagent {
		t.Fatal("node should be subagent")
	}

	// Adding same PID again should update, not duplicate.
	sa2, err := tree.AddSubagent(session.ID, "updated name", "sa-uuid-2", "/tmp/test", 12345)
	if err != nil {
		t.Fatalf("AddSubagent update failed: %v", err)
	}
	if sa2.ID != sa.ID {
		t.Fatal("expected same node ID for same PID")
	}
	if sa2.Name != "updated name" {
		t.Fatalf("expected updated name, got %q", sa2.Name)
	}
}

func TestRemoveSubagents(t *testing.T) {
	tree := NewTree("/tmp/test")
	session, _ := tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")

	tree.AddSubagent(session.ID, "sa-1", "sid-1", "/tmp/test", 100)
	tree.AddSubagent(session.ID, "sa-2", "sid-2", "/tmp/test", 200)
	tree.AddSubagent(session.ID, "sa-3", "sid-3", "/tmp/test", 300)

	// Remove stale subagents (only PID 200 is alive).
	alive := map[int]bool{200: true}
	tree.RemoveSubagents(session.ID, alive)

	// sa-1 (100) and sa-3 (300) should be gone.
	if _, ok := tree.Find(SubagentNodeID(100)); ok {
		t.Fatal("subagent 100 should have been removed")
	}
	if _, ok := tree.Find(SubagentNodeID(300)); ok {
		t.Fatal("subagent 300 should have been removed")
	}
	// sa-2 (200) should still exist.
	if _, ok := tree.Find(SubagentNodeID(200)); !ok {
		t.Fatal("subagent 200 should still exist")
	}
}

func TestSubagentNodes(t *testing.T) {
	tree := NewTree("/tmp/test")
	session, _ := tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")

	tree.AddSubagent(session.ID, "sa-1", "sid-1", "/tmp/test", 100)
	tree.AddSubagent(session.ID, "sa-2", "sid-2", "/tmp/test", 200)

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

	tree.AddSubagent(session.ID, "sa-1", "sid-1", "/tmp/test", 100)
	tree.AddSubagent(session.ID, "sa-2", "sid-2", "/tmp/test", 200)

	clone := tree.CloneWithoutSubagents()

	// Clone should not have subagent nodes.
	for _, n := range clone.Nodes {
		if n.IsSubagent {
			t.Fatalf("clone should not contain subagent node %q", n.ID)
		}
	}

	// Session's children should not include subagent IDs.
	clonedSession, ok := clone.Find(session.ID)
	if !ok {
		t.Fatal("session not found in clone")
	}
	for _, childID := range clonedSession.ChildrenIDs {
		if child, ok := clone.Find(childID); ok && child.IsSubagent {
			t.Fatalf("session children should not include subagent %q", childID)
		}
	}
	if len(clonedSession.ChildrenIDs) != 0 {
		t.Fatalf("expected 0 children in cloned session, got %d", len(clonedSession.ChildrenIDs))
	}

	// Original tree should still have subagents.
	if len(tree.SubagentNodes()) != 2 {
		t.Fatal("original tree should still have 2 subagent nodes")
	}
}

func TestCloneWithoutSubagentsNoSubagents(t *testing.T) {
	tree := NewTree("/tmp/test")
	tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")

	clone := tree.CloneWithoutSubagents()

	// When no subagents, returns the original tree.
	if clone != tree {
		t.Fatal("expected same tree reference when no subagents")
	}
}

func TestSubagentIsNotRunnable(t *testing.T) {
	tree := NewTree("/tmp/test")
	session, _ := tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")
	sa, _ := tree.AddSubagent(session.ID, "sa-1", "sid-1", "/tmp/test", 100)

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
