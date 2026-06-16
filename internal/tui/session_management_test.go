package tui

import (
	"testing"

	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/pty"
)

type recordingSessionManager struct {
	NoopSessionManager
	running  map[model.NodeID]bool
	launched []model.NodeID
	closed   []model.NodeID
}

func newRecordingSessionManager() *recordingSessionManager {
	return &recordingSessionManager{running: make(map[model.NodeID]bool)}
}

func (m *recordingSessionManager) Launch(nodeID model.NodeID, width, height int, command string, args []string, workDir string, opts *pty.LaunchOptions) error {
	m.running[nodeID] = true
	m.launched = append(m.launched, nodeID)
	return nil
}

func (m *recordingSessionManager) IsRunning(nodeID model.NodeID) bool {
	return m.running[nodeID]
}

func (m *recordingSessionManager) RunningIDs() []model.NodeID {
	ids := make([]model.NodeID, 0, len(m.running))
	for id, running := range m.running {
		if running {
			ids = append(ids, id)
		}
	}
	return ids
}

func (m *recordingSessionManager) Close(nodeID model.NodeID) error {
	delete(m.running, nodeID)
	m.closed = append(m.closed, nodeID)
	return nil
}

func newSessionManagementTestApp(t *testing.T) (*App, *model.Tree, *recordingSessionManager) {
	t.Helper()
	cfg := config.DefaultConfig()
	tree := model.NewTree(t.TempDir())
	mgr := newRecordingSessionManager()
	app := NewApp(tree, nil, cfg, mgr)
	app.treeView.SetSize(100, 20)
	return app, tree, mgr
}

func TestStopSessionPreservesRestorableNode(t *testing.T) {
	app, tree, mgr := newSessionManagementTestApp(t)
	node, _ := tree.AddChild(tree.Root, "session", "sid", tree.Nodes[tree.Root].WorkDir)
	node.HasHistory = true
	mgr.running[node.ID] = true
	app.treeView.SetRunning(node.ID, true)
	app.treeView.Refresh()
	app.treeView.MoveTo(node.ID)
	app.mode = ModeInsert
	tree.SetActive(node.ID)

	app.executeAction(config.ActionStopSession)

	if mgr.running[node.ID] {
		t.Fatal("expected stopped session process to be closed")
	}
	if len(mgr.closed) != 1 || mgr.closed[0] != node.ID {
		t.Fatalf("expected close for %s, got %v", node.ID, mgr.closed)
	}
	if !node.HasHistory || node.SessionID != "sid" {
		t.Fatalf("expected session metadata preserved, history=%v session_id=%q", node.HasHistory, node.SessionID)
	}
	if !node.ManualStopped {
		t.Fatal("expected node marked manually stopped")
	}
	if app.treeView.runningNodes[node.ID] {
		t.Fatal("expected tree running state cleared")
	}
	if app.mode != ModeNormal {
		t.Fatalf("expected normal mode after stopping active session, got %v", app.mode)
	}
}

func TestRestoreSessionClearsManualStopAndAttachesSelectedSession(t *testing.T) {
	app, tree, mgr := newSessionManagementTestApp(t)
	node, _ := tree.AddChild(tree.Root, "session", "sid", tree.Nodes[tree.Root].WorkDir)
	node.HasHistory = true
	node.ManualStopped = true
	app.treeView.Refresh()
	app.treeView.MoveTo(node.ID)

	app.executeAction(config.ActionRestoreSession)

	if len(mgr.launched) != 1 || mgr.launched[0] != node.ID {
		t.Fatalf("expected launch for %s, got %v", node.ID, mgr.launched)
	}
	if node.ManualStopped {
		t.Fatal("expected restore to clear manual stop flag")
	}
	if !app.treeView.runningNodes[node.ID] {
		t.Fatal("expected tree running state set")
	}
	if tree.Active != node.ID || app.mode != ModeInsert {
		t.Fatalf("expected restored selected session attached in insert mode, active=%s mode=%v", tree.Active, app.mode)
	}
}

func TestEnterDoesNotRestoreStoppedHistoricalSession(t *testing.T) {
	app, tree, mgr := newSessionManagementTestApp(t)
	node, _ := tree.AddChild(tree.Root, "session", "sid", tree.Nodes[tree.Root].WorkDir)
	node.HasHistory = true
	node.ManualStopped = true
	app.treeView.Refresh()
	app.treeView.MoveTo(node.ID)

	app.executeAction(config.ActionEnterSession)

	if len(mgr.launched) != 0 {
		t.Fatalf("expected enter to not restore stopped historical session, got launches %v", mgr.launched)
	}
	if app.mode != ModeNormal {
		t.Fatalf("expected normal mode, got %v", app.mode)
	}
}

func TestRestoreGroupRestoresDescendantsWithoutAttaching(t *testing.T) {
	app, tree, mgr := newSessionManagementTestApp(t)
	group, _ := tree.AddManualGroup(tree.Root, "group", tree.Nodes[tree.Root].WorkDir)
	first, _ := tree.AddChild(group.ID, "first", "sid-1", tree.Nodes[tree.Root].WorkDir)
	second, _ := tree.AddChild(group.ID, "second", "sid-2", tree.Nodes[tree.Root].WorkDir)
	for _, node := range []*model.TreeNode{first, second} {
		node.HasHistory = true
		node.ManualStopped = true
	}
	app.treeView.Refresh()
	app.treeView.MoveTo(group.ID)
	app.mode = ModeNormal

	app.executeAction(config.ActionRestoreSession)

	if len(mgr.launched) != 2 {
		t.Fatalf("expected two restored descendants, got %v", mgr.launched)
	}
	if first.ManualStopped || second.ManualStopped {
		t.Fatalf("expected group restore to clear manual stop flags, first=%v second=%v", first.ManualStopped, second.ManualStopped)
	}
	if app.mode != ModeNormal {
		t.Fatalf("expected group restore to keep normal mode, got %v", app.mode)
	}
}
