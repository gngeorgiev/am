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

type queueBackendTestManager struct {
	*queueTestManager
	queued map[model.NodeID]string
	pauses []bool
	tree   *model.Tree
}

func newQueueBackendTestManager() *queueBackendTestManager {
	return &queueBackendTestManager{
		queueTestManager: newQueueTestManager(),
		queued:           make(map[model.NodeID]string),
	}
}

func (m *queueBackendTestManager) QueuedMessages() (map[model.NodeID]string, error) {
	out := make(map[model.NodeID]string, len(m.queued))
	for nodeID, msg := range m.queued {
		out[nodeID] = msg
	}
	return out, nil
}

func (m *queueBackendTestManager) SetQueuedMessage(nodeID model.NodeID, message string) error {
	m.queued[nodeID] = message
	return nil
}

func (m *queueBackendTestManager) SetQueuePaused(paused bool) error {
	m.pauses = append(m.pauses, paused)
	return nil
}

func (m *queueBackendTestManager) SetQueueTree(tree *model.Tree) error {
	m.tree = tree
	return nil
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

func newQueueBackendTestApp(t *testing.T) (*App, *model.Tree, *model.TreeNode, *queueBackendTestManager) {
	t.Helper()
	cfg := config.DefaultConfig()
	tree := model.NewTree(t.TempDir())
	node, _ := tree.AddChild(tree.Root, "session-1", "sid-1", tree.Nodes[tree.Root].WorkDir)
	tree.SetActive(node.ID)
	mgr := newQueueBackendTestManager()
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

func TestDeliverQueuedGroupMessageToReadyChild(t *testing.T) {
	app, tree, _, mgr := newQueueTestApp(t)
	group, _ := tree.AddManualGroup(tree.Root, "Inbox", tree.Nodes[tree.Root].WorkDir)
	first, _ := tree.AddChild(group.ID, "first", "sid-1", group.WorkDir)
	nested, _ := tree.AddGroup(group.ID, "worktree", group.WorkDir)
	second, _ := tree.AddChild(nested.ID, "second", "sid-2", nested.WorkDir)
	app.queuedMessages[group.ID] = "queued work"
	app.treeView.SetQueued(group.ID, true)
	mgr.content[first.ID] = "busy"
	mgr.content[second.ID] = "ready ❯"

	app.deliverQueuedMessages()

	if got := mgr.writes[first.ID]; got != "" {
		t.Fatalf("expected first child not to claim without prompt, got %q", got)
	}
	if got := mgr.writes[second.ID]; got != "queued work\r" {
		t.Fatalf("expected nested ready child to claim group message, got %q", got)
	}
	if _, ok := app.queuedMessages[group.ID]; ok {
		t.Fatal("expected group queue to clear after child claimed it")
	}
	if app.treeView.queuedNodes[group.ID] {
		t.Fatal("expected group queued badge cleared")
	}
}

func TestDeliverQueuedGroupFallbackSkipsActiveChild(t *testing.T) {
	app, tree, _, mgr := newQueueTestApp(t)
	group, _ := tree.AddManualGroup(tree.Root, "Inbox", tree.Nodes[tree.Root].WorkDir)
	active, _ := tree.AddChild(group.ID, "active", "sid-1", group.WorkDir)
	idle, _ := tree.AddChild(group.ID, "idle", "sid-2", group.WorkDir)
	app.queuedMessages[group.ID] = "queued work"
	app.treeView.SetQueued(group.ID, true)
	app.treeView.SetHarnessStatus(active.ID, "active")
	app.treeView.SetHarnessStatus(idle.ID, "idle")

	app.deliverQueuedMessages()

	if got := mgr.writes[active.ID]; got != "" {
		t.Fatalf("expected active child not to claim fallback group message, got %q", got)
	}
	if got := mgr.writes[idle.ID]; got != "queued work\r" {
		t.Fatalf("expected idle child to claim fallback group message, got %q", got)
	}
}

func TestQueueMessageUsesDaemonQueueBackend(t *testing.T) {
	app, _, node, mgr := newQueueBackendTestApp(t)

	app.executeAction(config.ActionQueueMessage)
	if !app.queueBoxActive() {
		t.Fatal("expected queue box to open")
	}
	if len(mgr.pauses) != 1 || !mgr.pauses[0] {
		t.Fatalf("expected queue delivery paused on open, got %#v", mgr.pauses)
	}
	if mgr.tree != app.tree {
		t.Fatal("expected queue tree synced before daemon queue edit")
	}

	app.handleQueueBoxResult(queueBoxResultMsg{
		Kind:    queueBoxResultSave,
		NodeID:  node.ID,
		Message: "queued work",
	})

	if got := mgr.queued[node.ID]; got != "queued work" {
		t.Fatalf("expected daemon queued message saved, got %q", got)
	}
	if got := app.queuedMessages[node.ID]; got != "queued work" {
		t.Fatalf("expected local queue cache updated, got %q", got)
	}
	if len(mgr.pauses) != 2 || mgr.pauses[1] {
		t.Fatalf("expected queue delivery resumed after save, got %#v", mgr.pauses)
	}
}

func TestQueueChangedMsgRefreshesTreeBadges(t *testing.T) {
	app, _, node, _ := newQueueTestApp(t)
	app.queuedMessages[node.ID] = "old"
	app.treeView.SetQueued(node.ID, true)

	other := model.NodeID("other")
	app.Update(QueueChangedMsg{Messages: map[model.NodeID]string{other: "new"}})

	if app.treeView.queuedNodes[node.ID] {
		t.Fatal("expected old queued badge cleared")
	}
	if !app.treeView.queuedNodes[other] {
		t.Fatal("expected new queued badge set")
	}
	if got := app.queuedMessages[other]; got != "new" {
		t.Fatalf("expected queue cache updated, got %q", got)
	}
}

func TestQueueChangedMsgRefreshesClaims(t *testing.T) {
	app, _, node, _ := newQueueTestApp(t)

	app.Update(QueueChangedMsg{Claims: []QueueClaimMsg{{
		NodeID:    "group",
		TargetID:  node.ID,
		Message:   "claimed work",
		ClaimedAt: 10,
	}}})

	entries := app.queueEntries()
	if len(entries) != 1 {
		t.Fatalf("expected one claim entry, got %d", len(entries))
	}
	if entries[0].ClaimedByID != node.ID || entries[0].ClaimedBy != node.Name || entries[0].Message != "claimed work" {
		t.Fatalf("unexpected claim entry: %#v", entries[0])
	}
}

func TestQueueJumpMovesToClaimingHarness(t *testing.T) {
	app, tree, _, _ := newQueueTestApp(t)
	child, _ := tree.AddChild(tree.Root, "child", "sid-2", tree.Nodes[tree.Root].WorkDir)

	app.handleQueueBoxResult(queueBoxResultMsg{Kind: queueBoxResultJump, NodeID: child.ID})

	if app.treeView.CursorNodeID() != child.ID {
		t.Fatalf("expected cursor on claiming harness %s, got %s", child.ID, app.treeView.CursorNodeID())
	}
	if tree.Active != child.ID {
		t.Fatalf("expected active node %s, got %s", child.ID, tree.Active)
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

func TestQueuePreviewRendersEmptyQueueHint(t *testing.T) {
	app, _, _, _ := newQueueTestApp(t)

	preview := app.renderQueuePreview(80)

	if !strings.Contains(preview, "No queued messages (q to queue)") {
		t.Fatalf("expected empty queue hint, got:\n%s", preview)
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

func TestTerminalPaneShowsEmptyQueueHint(t *testing.T) {
	app, _, node, mgr := newQueueTestApp(t)
	app.layout.TermPaneWidth = 80
	app.layout.ContentHeight = 12
	mgr.content[node.ID] = strings.Repeat("terminal line\n", 20)

	rendered := app.renderTerminalPane()

	if !strings.Contains(rendered, "No queued messages (q to queue)") {
		t.Fatalf("expected terminal pane to include empty queue hint, got:\n%s", rendered)
	}
	if got := lipglossHeight(rendered); got != 12 {
		t.Fatalf("expected terminal pane height 12 with empty queue hint reserved, got %d\n%s", got, rendered)
	}
}

func lipglossHeight(s string) int {
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}
