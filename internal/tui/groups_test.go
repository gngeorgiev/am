package tui

import (
	"testing"

	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/model"
)

func newGroupTestApp(t *testing.T) (*App, *model.Tree) {
	t.Helper()
	cfg := config.DefaultConfig()
	tree := model.NewTree(t.TempDir())
	app := NewApp(tree, nil, cfg, &NoopSessionManager{})
	app.treeView.SetSize(100, 20)
	return app, tree
}

func TestNewGroupCreatesManualGroup(t *testing.T) {
	app, tree := newGroupTestApp(t)

	app.executeAction(config.ActionNewGroup)
	app.handleDialogResult(dialogResultMsg{Kind: DialogInput, Confirmed: true, Input: "Inbox"})

	group := findNodeByName(tree, "Inbox")
	if group == nil {
		t.Fatal("expected manual group to be created")
	}
	if !group.IsGroup || !group.IsManualGroup {
		t.Fatalf("expected manual group flags, is_group=%v manual=%v", group.IsGroup, group.IsManualGroup)
	}
	if app.treeView.CursorNodeID() != group.ID {
		t.Fatalf("expected cursor on new group, got %s", app.treeView.CursorNodeID())
	}
}

func TestMoveNodeMovesSessionToManualGroup(t *testing.T) {
	app, tree := newGroupTestApp(t)
	group, _ := tree.AddManualGroup(tree.Root, "Inbox", tree.Nodes[tree.Root].WorkDir)
	session, _ := tree.AddChild(tree.Root, "session", "sid", tree.Nodes[tree.Root].WorkDir)
	app.treeView.Refresh()
	app.treeView.MoveTo(session.ID)

	app.executeAction(config.ActionMoveNode)
	if app.pendingMoveCandidates == nil {
		t.Fatal("expected move candidates")
	}
	app.handleDialogResult(dialogResultMsg{Kind: DialogSelect, Confirmed: true, SelectedIdx: 0})

	if session.ParentID != group.ID {
		t.Fatalf("expected session moved to group %s, got %s", group.ID, session.ParentID)
	}
}

func TestTogglePinPinsAndOrdersNode(t *testing.T) {
	app, tree := newGroupTestApp(t)
	first, _ := tree.AddChild(tree.Root, "first", "sid-1", tree.Nodes[tree.Root].WorkDir)
	second, _ := tree.AddChild(tree.Root, "second", "sid-2", tree.Nodes[tree.Root].WorkDir)
	app.treeView.Refresh()
	app.treeView.MoveTo(second.ID)

	app.executeAction(config.ActionTogglePin)

	if !second.Pinned {
		t.Fatal("expected second node pinned")
	}
	children := tree.Children(tree.Root)
	if children[0].ID != second.ID || children[1].ID != first.ID {
		t.Fatalf("expected pinned second first, got %s then %s", children[0].ID, children[1].ID)
	}
	if app.treeView.CursorNodeID() != second.ID {
		t.Fatalf("expected cursor to stay on pinned node, got %s", app.treeView.CursorNodeID())
	}
}

func TestDeleteManualGroupDoesNotPromptWorktreeCleanup(t *testing.T) {
	app, tree := newGroupTestApp(t)
	group, _ := tree.AddManualGroup(tree.Root, "Inbox", tree.Nodes[tree.Root].WorkDir)
	app.treeView.Refresh()
	app.treeView.MoveTo(group.ID)

	app.deleteSession()
	app.handleDialogResult(dialogResultMsg{Kind: DialogConfirm, Confirmed: true})

	if app.pendingWorktreeClean != nil {
		t.Fatal("manual group deletion should not prompt worktree cleanup")
	}
	if _, ok := tree.Find(group.ID); ok {
		t.Fatal("expected manual group to be deleted")
	}
}

func TestNewGroupBlockedAtGlobalRoot(t *testing.T) {
	tree := model.NewTree("")
	app := NewGlobalApp(tree, config.DefaultConfig(), &NoopSessionManager{})
	app.treeView.SetSize(100, 20)

	app.executeAction(config.ActionNewGroup)

	if app.dialog != nil {
		t.Fatal("expected no dialog when creating a group at the global root")
	}
	if tree.NodeCount() != 1 {
		t.Fatalf("expected no group to be created, got %d nodes", tree.NodeCount())
	}
}

func TestGlobalMoveDestinationsStayWithinProject(t *testing.T) {
	tree := model.NewTree("")
	projectA, _ := tree.AddGroup(tree.Root, "project-a", "/tmp/project-a")
	projectB, _ := tree.AddGroup(tree.Root, "project-b", "/tmp/project-b")
	groupA, _ := tree.AddManualGroup(projectA.ID, "Inbox A", projectA.WorkDir)
	groupB, _ := tree.AddManualGroup(projectB.ID, "Inbox B", projectB.WorkDir)
	session, _ := tree.AddChild(projectA.ID, "session", "sid", projectA.WorkDir)

	app := NewGlobalApp(tree, config.DefaultConfig(), &NoopSessionManager{})
	app.treeView.SetSize(100, 20)
	app.treeView.MoveTo(session.ID)

	candidates, labels := app.moveDestinations(session)

	if containsNodeID(candidates, groupB.ID) {
		t.Fatalf("expected move destinations to exclude other project group %s; candidates=%v labels=%v", groupB.ID, candidates, labels)
	}
	if !containsNodeID(candidates, groupA.ID) {
		t.Fatalf("expected move destinations to include same project manual group %s; candidates=%v labels=%v", groupA.ID, candidates, labels)
	}
	if containsNodeID(candidates, tree.Root) {
		t.Fatalf("expected move destinations to exclude global root; candidates=%v labels=%v", candidates, labels)
	}
}

func containsNodeID(ids []model.NodeID, want model.NodeID) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}
