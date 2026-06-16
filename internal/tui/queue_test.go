package tui

import (
	"strings"
	"testing"

	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/model"
)

type queueTestManager struct {
	NoopSessionManager
	content map[model.NodeID]string
	writes  map[model.NodeID]string
}

func newQueueTestManager() *queueTestManager {
	return &queueTestManager{
		content: make(map[model.NodeID]string),
		writes:  make(map[model.NodeID]string),
	}
}

func (m *queueTestManager) GetCachedContent(nodeID model.NodeID) (string, bool) {
	content, ok := m.content[nodeID]
	return content, ok
}

func (m *queueTestManager) WriteInput(nodeID model.NodeID, input string) {
	m.writes[nodeID] += input
}

func newQueueTestApp(t *testing.T) (*App, *model.Tree, *model.TreeNode, *queueTestManager) {
	t.Helper()
	cfg := config.DefaultConfig()
	tree := model.NewTree(t.TempDir())
	node, _ := tree.AddChild(tree.Root, "session-1", "sid-1", tree.Nodes[tree.Root].WorkDir)
	tree.SetActive(node.ID)
	mgr := newQueueTestManager()
	app := NewApp(tree, nil, cfg, mgr)
	app.treeView.SetSize(100, 20)
	app.treeView.Refresh()
	app.treeView.MoveTo(node.ID)
	return app, tree, node, mgr
}

func TestQueueMessageOpensQueueBoxAndSavesMessage(t *testing.T) {
	app, _, node, _ := newQueueTestApp(t)

	app.executeAction(config.ActionQueueMessage)
	if !app.queueBoxActive() {
		t.Fatal("expected queue box to open")
	}
	app.queueBox.insertText("queued work")
	app.handleQueueBoxResult(queueBoxResultMsg{
		Kind:    queueBoxResultSave,
		NodeID:  node.ID,
		Message: "queued work",
	})

	if got := app.queuedMessages[node.ID]; got != "queued work" {
		t.Fatalf("expected queued message saved, got %q", got)
	}
	if !app.treeView.queuedNodes[node.ID] {
		t.Fatal("expected tree queued state set")
	}
}

func TestDeliverQueuedMessagesPausedWhileQueueBoxOpen(t *testing.T) {
	app, _, node, mgr := newQueueTestApp(t)
	app.queuedMessages[node.ID] = "queued work"
	app.treeView.SetQueued(node.ID, true)
	mgr.content[node.ID] = "ready ❯"
	app.queueBox = NewQueueBox(node.ID, node.Name, app.queueEntries(), 80, 20)

	app.deliverQueuedMessages()

	if got := mgr.writes[node.ID]; got != "" {
		t.Fatalf("expected no delivery while queue box is open, got %q", got)
	}
	if got := app.queuedMessages[node.ID]; got != "queued work" {
		t.Fatalf("expected queued message retained while queue box is open, got %q", got)
	}

	app.queueBox = nil
	app.deliverQueuedMessages()

	if got := mgr.writes[node.ID]; got != "queued work\r" {
		t.Fatalf("expected delivery after queue box closes, got %q", got)
	}
	if _, ok := app.queuedMessages[node.ID]; ok {
		t.Fatal("expected queued message removed after delivery")
	}
	if app.treeView.queuedNodes[node.ID] {
		t.Fatal("expected tree queued state cleared")
	}
}

func TestQueueEntriesIncludeNamesForQueuedNodes(t *testing.T) {
	app, _, node, _ := newQueueTestApp(t)
	app.queuedMessages[node.ID] = "queued work"

	entries := app.queueEntries()

	if len(entries) != 1 {
		t.Fatalf("expected one queue entry, got %d", len(entries))
	}
	if entries[0].NodeID != node.ID || entries[0].Name != node.Name || entries[0].Message != "queued work" {
		t.Fatalf("unexpected queue entry: %#v", entries[0])
	}
}

func TestQueuePreviewRendersUpToThreeMessagesWithEditHint(t *testing.T) {
	app, tree, first, _ := newQueueTestApp(t)
	first.Name = "session-1"
	second, _ := tree.AddChild(tree.Root, "session-2", "sid-2", tree.Nodes[tree.Root].WorkDir)
	third, _ := tree.AddChild(tree.Root, "session-3", "sid-3", tree.Nodes[tree.Root].WorkDir)
	fourth, _ := tree.AddChild(tree.Root, "session-4", "sid-4", tree.Nodes[tree.Root].WorkDir)
	app.queuedMessages[first.ID] = "first queued"
	app.queuedMessages[second.ID] = "second queued"
	app.queuedMessages[third.ID] = "third queued"
	app.queuedMessages[fourth.ID] = "fourth queued"

	preview := app.renderQueuePreview(80)

	for _, want := range []string{"Queued messages (q to edit, +1 more)"} {
		if !strings.Contains(preview, want) {
			t.Fatalf("expected preview to contain %q, got:\n%s", want, preview)
		}
	}
	visible := 0
	for _, candidate := range []string{"first queued", "second queued", "third queued", "fourth queued"} {
		if strings.Contains(preview, candidate) {
			visible++
		}
	}
	if visible != 3 {
		t.Fatalf("expected preview to show exactly three queued messages, saw %d:\n%s", visible, preview)
	}
}

func TestTerminalPaneReservesRowsForQueuePreview(t *testing.T) {
	app, _, node, mgr := newQueueTestApp(t)
	app.layout.TermPaneWidth = 80
	app.layout.ContentHeight = 12
	mgr.content[node.ID] = strings.Repeat("terminal line\n", 20)
	app.queuedMessages[node.ID] = "queued work"

	rendered := app.renderTerminalPane()

	if !strings.Contains(rendered, "Queued messages (q to edit)") || !strings.Contains(rendered, "session-1: queued work") {
		t.Fatalf("expected terminal pane to include queue preview, got:\n%s", rendered)
	}
	if got := lipglossHeight(rendered); got != 12 {
		t.Fatalf("expected terminal pane height 12 with preview reserved, got %d\n%s", got, rendered)
	}
}

func lipglossHeight(s string) int {
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}
