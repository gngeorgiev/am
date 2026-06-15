package tui

import (
	"testing"

	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/model"
)

// newTestGlobalApp creates a minimal global App with the given tree for testing.
func newTestGlobalApp(tree *model.Tree) *App {
	cfg := config.DefaultConfig()
	mgr := &NoopSessionManager{}
	return NewGlobalApp(tree, cfg, mgr)
}

// buildGlobalTestTree builds a tree mimicking global mode structure:
//
//	root
//	├── projectA (group, WorkDir=/proj/a)
//	│   ├── session1
//	│   └── worktreeGroup (group, WorkDir=/proj/a/.wt/feat)
//	│       └── session2
//	└── projectB (group, WorkDir=/proj/b)
//	    └── session3
func buildGlobalTestTree() *model.Tree {
	tree := model.NewTree("")

	// Project A
	groupA, _ := tree.AddGroup(tree.Root, "projectA", "/proj/a")
	tree.AddChild(groupA.ID, "session1", "uuid-1", "/proj/a")
	wtGroup, _ := tree.AddGroup(groupA.ID, "feat", "/proj/a/.wt/feat")
	tree.AddChild(wtGroup.ID, "session2", "uuid-2", "/proj/a/.wt/feat")

	// Project B
	groupB, _ := tree.AddGroup(tree.Root, "projectB", "/proj/b")
	tree.AddChild(groupB.ID, "session3", "uuid-3", "/proj/b")

	return tree
}

// --- projectRoot() tests ---

func TestProjectRoot_NormalMode(t *testing.T) {
	tree := model.NewTree("/normal/project")
	cfg := config.DefaultConfig()
	app := NewApp(tree, nil, cfg, &NoopSessionManager{})

	if app.projectRoot() != tree.Root {
		t.Error("normal mode projectRoot should return tree.Root")
	}
}

func TestProjectRoot_GlobalMode_CursorNil(t *testing.T) {
	tree := model.NewTree("")
	app := newTestGlobalApp(tree)
	// Empty tree, no nodes to select — cursor is nil.
	if app.projectRoot() != tree.Root {
		t.Error("global mode with nil cursor should fall back to tree.Root")
	}
}

func TestProjectRoot_GlobalMode_CursorOnProjectGroup(t *testing.T) {
	tree := buildGlobalTestTree()
	app := newTestGlobalApp(tree)

	// Find projectA group node.
	groupA := findNodeByName(tree, "projectA")
	app.treeView.Refresh()
	app.treeView.MoveTo(groupA.ID)

	result := app.projectRoot()
	if result != groupA.ID {
		t.Errorf("expected projectRoot=%s (projectA), got %s", groupA.ID, result)
	}
}

func TestProjectRoot_GlobalMode_CursorOnSessionUnderGroup(t *testing.T) {
	tree := buildGlobalTestTree()
	app := newTestGlobalApp(tree)

	s1 := findNodeByName(tree, "session1")
	app.treeView.Refresh()
	app.treeView.MoveTo(s1.ID)

	result := app.projectRoot()
	groupA := findNodeByName(tree, "projectA")
	if result != groupA.ID {
		t.Errorf("expected projectRoot=%s (projectA), got %s", groupA.ID, result)
	}
}

func TestProjectRoot_GlobalMode_CursorOnNestedWorktreeSession(t *testing.T) {
	tree := buildGlobalTestTree()
	app := newTestGlobalApp(tree)

	s2 := findNodeByName(tree, "session2")
	app.treeView.Refresh()
	app.treeView.MoveTo(s2.ID)

	result := app.projectRoot()
	groupA := findNodeByName(tree, "projectA")
	if result != groupA.ID {
		t.Errorf("expected projectRoot=%s (projectA), got %s", groupA.ID, result)
	}
}

func TestProjectRoot_GlobalMode_CursorOnProjectB(t *testing.T) {
	tree := buildGlobalTestTree()
	app := newTestGlobalApp(tree)

	s3 := findNodeByName(tree, "session3")
	app.treeView.Refresh()
	app.treeView.MoveTo(s3.ID)

	result := app.projectRoot()
	groupB := findNodeByName(tree, "projectB")
	if result != groupB.ID {
		t.Errorf("expected projectRoot=%s (projectB), got %s", groupB.ID, result)
	}
}

// --- createSessionUnder guard ---

func TestCreateSessionUnder_GlobalMode_BlocksGlobalRoot(t *testing.T) {
	tree := model.NewTree("")
	app := newTestGlobalApp(tree)
	initialCount := tree.NodeCount()

	app.createSessionUnder(tree.Root)

	if tree.NodeCount() != initialCount {
		t.Errorf("expected no new nodes (blocked at global root), got %d → %d", initialCount, tree.NodeCount())
	}
}

func TestCreateSessionUnder_GlobalMode_AllowsProjectGroup(t *testing.T) {
	tree := buildGlobalTestTree()
	app := newTestGlobalApp(tree)

	groupA := findNodeByName(tree, "projectA")
	initialCount := tree.NodeCount()

	app.createSessionUnder(groupA.ID)

	// If a tool picker dialog was shown (multiple tools available), simulate selection.
	if app.pendingToolPick != nil {
		app.createSessionWithTool(app.pendingToolPick.parentID, nil, false, model.ToolClaude)
	}

	if tree.NodeCount() <= initialCount {
		t.Error("expected new session node under project group")
	}
}

// --- forkSession guard ---

func TestForkSession_GlobalMode_BlocksWithoutProjectContext(t *testing.T) {
	tree := model.NewTree("")
	app := newTestGlobalApp(tree)
	initialCount := tree.NodeCount()

	app.forkSession()

	if tree.NodeCount() != initialCount {
		t.Error("forkSession should be no-op in global mode without project context")
	}
}

// --- deleteSession guard ---

func TestDeleteSession_GlobalMode_AllowsProjectGroupDeletion(t *testing.T) {
	tree := buildGlobalTestTree()
	app := newTestGlobalApp(tree)
	app.width = 120
	app.height = 40
	app.recalculateLayout()

	groupA := findNodeByName(tree, "projectA")
	app.treeView.Refresh()
	app.treeView.MoveTo(groupA.ID)

	app.deleteSession()

	// Project group deletion should be allowed (opens confirm dialog).
	if app.pendingDelete != groupA.ID {
		t.Errorf("expected pendingDelete=%s, got %s", groupA.ID, app.pendingDelete)
	}
}

func TestDeleteSession_GlobalMode_AllowsSessionDeletion(t *testing.T) {
	tree := buildGlobalTestTree()
	app := newTestGlobalApp(tree)
	app.width = 120
	app.height = 40
	app.recalculateLayout()

	s1 := findNodeByName(tree, "session1")
	app.treeView.Refresh()
	app.treeView.MoveTo(s1.ID)

	app.deleteSession()

	// Session deletion should proceed (opens confirm dialog).
	if app.pendingDelete != s1.ID {
		t.Errorf("expected pendingDelete=%s, got %s", s1.ID, app.pendingDelete)
	}
}

// --- ActionQueueMessage block ---

func TestExecuteAction_GlobalMode_BlocksQueueMessage(t *testing.T) {
	tree := buildGlobalTestTree()
	app := newTestGlobalApp(tree)

	app.executeAction(config.ActionQueueMessage)

	// Should not have opened a dialog.
	if app.dialog != nil && app.dialog.Active() {
		t.Error("ActionQueueMessage should be blocked in global mode")
	}
}

func TestExecuteAction_GlobalMode_AllowsNavigation(t *testing.T) {
	tree := buildGlobalTestTree()
	app := newTestGlobalApp(tree)
	app.treeView.Refresh()

	// Cursor should start at position 0.
	initialCursor := app.treeView.CursorNodeID()

	app.executeAction(config.ActionCursorDown)

	if app.treeView.CursorNodeID() == initialCursor {
		t.Error("ActionCursorDown should work in global mode")
	}
}

func TestHoldPrefixDoesNotStealJumpShortcuts(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Keys.HoldPrefix = "ctrl"
	tree := model.NewTree("/tmp/test")
	var target model.NodeID
	for i := 0; i < 16; i++ {
		node, _ := tree.AddChild(tree.Root, "session", "sid", "/tmp/test")
		if i == 15 {
			target = node.ID
		}
	}
	app := NewApp(tree, nil, cfg, &NoopSessionManager{})
	app.treeView.Refresh()

	app.handleNormalKey("ctrl+h")

	if app.treeView.CursorNodeID() != target {
		t.Fatalf("expected ctrl+h to jump to %s, got %s", target, app.treeView.CursorNodeID())
	}
}

// --- reprefixNode tests ---

func TestReprefixNode_LeafNode(t *testing.T) {
	tree := buildGlobalTestTree()
	app := newTestGlobalApp(tree)

	s1 := findNodeByName(tree, "session1")
	oldID := s1.ID
	app.reprefixNode(s1, "abc123")

	newID := model.NodeID("abc123_" + string(oldID))
	if s1.ID != newID {
		t.Errorf("expected ID %s, got %s", newID, s1.ID)
	}
	if _, ok := tree.Nodes[oldID]; ok {
		t.Error("old ID should be removed from tree")
	}
	if _, ok := tree.Nodes[newID]; !ok {
		t.Error("new ID should be in tree")
	}
}

func TestReprefixNode_NonLeafIsNoOp(t *testing.T) {
	tree := buildGlobalTestTree()
	app := newTestGlobalApp(tree)

	// projectA has children — reprefixNode should be a no-op.
	groupA := findNodeByName(tree, "projectA")
	oldID := groupA.ID
	app.reprefixNode(groupA, "abc123")

	if groupA.ID != oldID {
		t.Errorf("expected ID unchanged %s, got %s (non-leaf should be no-op)", oldID, groupA.ID)
	}
}

// helper

func findNodeByName(tree *model.Tree, name string) *model.TreeNode {
	for _, node := range tree.Nodes {
		if node.Name == name {
			return node
		}
	}
	return nil
}
