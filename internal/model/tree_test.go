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
