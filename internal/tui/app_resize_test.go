package tui

import (
	"testing"

	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/model"
)

type resizeCall struct {
	nodeID model.NodeID
	width  int
	height int
}

type recordingResizeManager struct {
	NoopSessionManager
	runningIDs []model.NodeID
	calls      []resizeCall
}

func (m *recordingResizeManager) RunningIDs() []model.NodeID {
	return m.runningIDs
}

func (m *recordingResizeManager) ResizePTY(nodeID model.NodeID, width, height int) {
	m.calls = append(m.calls, resizeCall{nodeID: nodeID, width: width, height: height})
}

func TestToggleTreeResizesRunningPTYs(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.General.TreePaneWidth = 44
	tree := model.NewTree("/tmp/test")
	node, _ := tree.AddChild(tree.Root, "session", "sid", "/tmp/test")
	tree.SetActive(node.ID)
	mgr := &recordingResizeManager{runningIDs: []model.NodeID{node.ID}}
	app := NewApp(tree, nil, cfg, mgr)

	app.handleResize(120, 40)
	mgr.calls = nil

	app.executeAction(config.ActionToggleTree)

	if !app.treeVisible {
		if got := app.layout.TermPaneWidth; got != 120 {
			t.Fatalf("expected hidden tree terminal width 120, got %d", got)
		}
	} else {
		t.Fatal("expected tree to be hidden after toggle")
	}
	assertLastResize(t, mgr, node.ID, 120, 39)

	app.executeAction(config.ActionToggleTree)

	if got := app.layout.TermPaneWidth; got != 75 {
		t.Fatalf("expected visible tree terminal width 75, got %d", got)
	}
	assertLastResize(t, mgr, node.ID, 75, 39)
}

func TestConfigTreeWidthChangeResizesRunningPTYs(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.General.TreePaneWidth = 30
	tree := model.NewTree("/tmp/test")
	node, _ := tree.AddChild(tree.Root, "session", "sid", "/tmp/test")
	mgr := &recordingResizeManager{runningIDs: []model.NodeID{node.ID}}
	app := NewApp(tree, nil, cfg, mgr)

	app.handleResize(100, 20)
	mgr.calls = nil

	next := config.DefaultConfig()
	next.General.TreePaneWidth = 10
	app.applyConfig(next)

	if got := app.layout.TermPaneWidth; got != 89 {
		t.Fatalf("expected terminal width 89 after config reload, got %d", got)
	}
	assertLastResize(t, mgr, node.ID, 89, 19)
}

func assertLastResize(t *testing.T, mgr *recordingResizeManager, nodeID model.NodeID, width, height int) {
	t.Helper()
	if len(mgr.calls) == 0 {
		t.Fatal("expected ResizePTY call")
	}
	got := mgr.calls[len(mgr.calls)-1]
	if got.nodeID != nodeID || got.width != width || got.height != height {
		t.Fatalf("expected resize {%s %d %d}, got {%s %d %d}", nodeID, width, height, got.nodeID, got.width, got.height)
	}
}
