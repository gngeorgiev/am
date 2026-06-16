package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/model"
)

func newNotificationTestApp(t *testing.T) (*App, *model.Tree, *model.TreeNode, *model.TreeNode) {
	t.Helper()
	cfg := config.DefaultConfig()
	cfg.Notifications.Desktop = false
	tree := model.NewTree(t.TempDir())
	active, _ := tree.AddChild(tree.Root, "active", "sid-active", tree.Nodes[tree.Root].WorkDir)
	inactive, _ := tree.AddChild(tree.Root, "inactive", "sid-inactive", tree.Nodes[tree.Root].WorkDir)
	tree.SetActive(active.ID)
	app := NewApp(tree, nil, cfg, &NoopSessionManager{})
	app.treeView.SetSize(80, 20)
	return app, tree, active, inactive
}

type notificationBackendTestManager struct {
	NoopSessionManager
	nodeID model.NodeID
	kind   string
	title  string
	body   string
}

func (m *notificationBackendTestManager) Notify(nodeID model.NodeID, kind, title, body string) error {
	m.nodeID = nodeID
	m.kind = kind
	m.title = title
	m.body = body
	return nil
}

type statusBackendTestManager struct {
	NoopSessionManager
	statuses map[model.NodeID]string
}

func (m *statusBackendTestManager) SessionStatuses() (map[model.NodeID]string, error) {
	return m.statuses, nil
}

func TestSessionOutputMarksInactiveNodeUnread(t *testing.T) {
	app, _, _, inactive := newNotificationTestApp(t)

	app.handleSessionOutput(SessionOutputMsg{NodeID: inactive.ID, Text: "new output"})

	if !inactive.Unread {
		t.Fatal("expected inactive node to be marked unread")
	}
	if inactive.NeedsAttention {
		t.Fatal("expected ordinary output to not require attention")
	}
	if inactive.LastEventKind != "output" {
		t.Fatalf("expected last event kind output, got %q", inactive.LastEventKind)
	}
	if inactive.LastEventText != "new output" {
		t.Fatalf("expected last event text to summarize output, got %q", inactive.LastEventText)
	}

	output := app.treeView.Render()
	if !strings.Contains(output, app.cfg.Style.UnreadIndicator+" inactive") {
		t.Fatalf("expected unread badge in tree, got: %s", output)
	}
	if !strings.Contains(output, "• unread ·  "+filepath.Base(inactive.WorkDir)+" ·  new output") {
		t.Fatalf("expected unread metadata text in tree, got: %s", output)
	}
}

func TestNewAppLoadsDaemonSessionStatuses(t *testing.T) {
	cfg := config.DefaultConfig()
	tree := model.NewTree(t.TempDir())
	node, _ := tree.AddChild(tree.Root, "codex", "sid", tree.Nodes[tree.Root].WorkDir)
	mgr := &statusBackendTestManager{statuses: map[model.NodeID]string{node.ID: "active"}}

	app := NewApp(tree, nil, cfg, mgr)

	if !app.treeView.isActive(node.ID) {
		t.Fatal("expected daemon status snapshot to mark node active")
	}
}

func TestSessionStatusMsgUpdatesTreeStatus(t *testing.T) {
	app, _, active, _ := newNotificationTestApp(t)

	app.Update(SessionStatusMsg{NodeID: active.ID, Status: "idle"})
	if !app.treeView.runningNodes[active.ID] || app.treeView.isActive(active.ID) {
		t.Fatal("expected idle status to mark running without active indicator")
	}

	app.Update(SessionStatusMsg{NodeID: active.ID, Status: "stopped"})
	if app.treeView.runningNodes[active.ID] {
		t.Fatal("expected stopped status to clear running state")
	}
}

func TestSessionOutputMarksAttentionFromPattern(t *testing.T) {
	app, _, _, inactive := newNotificationTestApp(t)

	app.handleSessionOutput(SessionOutputMsg{NodeID: inactive.ID, Text: "Waiting for your input"})

	if !inactive.Unread {
		t.Fatal("expected attention node to also be unread")
	}
	if !inactive.NeedsAttention {
		t.Fatal("expected attention pattern to mark node as needing attention")
	}
	if inactive.LastEventKind != "attention" {
		t.Fatalf("expected last event kind attention, got %q", inactive.LastEventKind)
	}
	if inactive.LastEventText != "Waiting for your input" {
		t.Fatalf("expected attention text summary, got %q", inactive.LastEventText)
	}
}

func TestSessionOutputUsesDaemonEventMetadata(t *testing.T) {
	app, _, _, inactive := newNotificationTestApp(t)
	app.cfg.Notifications.AttentionPatterns = nil

	app.handleSessionOutput(SessionOutputMsg{
		NodeID:    inactive.ID,
		Text:      "ordinary text",
		EventKind: "attention",
		EventText: "daemon summary",
	})

	if !inactive.NeedsAttention {
		t.Fatal("expected daemon attention metadata to mark node")
	}
	if inactive.LastEventKind != "attention" {
		t.Fatalf("expected daemon event kind, got %q", inactive.LastEventKind)
	}
	if inactive.LastEventText != "daemon summary" {
		t.Fatalf("expected daemon event text, got %q", inactive.LastEventText)
	}
}

func TestSessionOutputDoesNotMarkActiveNodeUnread(t *testing.T) {
	app, _, active, _ := newNotificationTestApp(t)

	app.handleSessionOutput(SessionOutputMsg{NodeID: active.ID, Text: "new output"})

	if active.Unread || active.NeedsAttention {
		t.Fatalf("expected active output to stay clear, unread=%v attention=%v", active.Unread, active.NeedsAttention)
	}
}

func TestLocalEchoDoesNotMarkActiveSessionRunning(t *testing.T) {
	app, _, active, _ := newNotificationTestApp(t)
	app.treeView.SetRunning(active.ID, true)
	app.recordLocalInput(active.ID, "h")

	app.handleSessionOutput(SessionOutputMsg{NodeID: active.ID, Text: "h"})

	if app.treeView.isActive(active.ID) {
		t.Fatal("expected local input echo to not mark active session as running")
	}

	app.recordLocalInput(active.ID, "\r")
	app.handleSessionOutput(SessionOutputMsg{NodeID: active.ID, Text: "assistant output"})

	if !app.treeView.isActive(active.ID) {
		t.Fatal("expected non-echo output to mark active session as running")
	}
}

func TestSessionOutputUsesDaemonHarnessActivity(t *testing.T) {
	app, _, active, _ := newNotificationTestApp(t)
	app.treeView.SetRunning(active.ID, true)
	app.recordLocalInput(active.ID, "h")

	app.handleSessionOutput(SessionOutputMsg{
		NodeID:               active.ID,
		Text:                 "assistant output",
		HarnessActive:        true,
		HarnessActivityKnown: true,
	})

	if !app.treeView.isActive(active.ID) {
		t.Fatal("expected daemon harness activity to mark active session running")
	}

	app.treeView.activeUntil = make(map[model.NodeID]time.Time)
	app.handleSessionOutput(SessionOutputMsg{
		NodeID:               active.ID,
		Text:                 "assistant output",
		HarnessActive:        false,
		HarnessActivityKnown: true,
	})

	if app.treeView.isActive(active.ID) {
		t.Fatal("expected daemon idle signal to suppress active running indicator")
	}
}

func TestClearNodeNotificationsOnFocus(t *testing.T) {
	app, _, _, inactive := newNotificationTestApp(t)
	inactive.Unread = true
	inactive.NeedsAttention = true
	inactive.LastEventKind = "attention"
	inactive.LastEventText = "permission required"
	app.treeView.MoveTo(inactive.ID)

	app.autoAttach()

	if inactive.Unread || inactive.NeedsAttention || inactive.LastEventKind != "" || inactive.LastEventText != "" {
		t.Fatalf("expected focus to clear notification state, unread=%v attention=%v kind=%q text=%q",
			inactive.Unread, inactive.NeedsAttention, inactive.LastEventKind, inactive.LastEventText)
	}
}

func TestNextAttentionJumpsAndClearsFocusedNode(t *testing.T) {
	app, tree, active, inactive := newNotificationTestApp(t)
	other, _ := tree.AddChild(tree.Root, "other", "sid-other", tree.Nodes[tree.Root].WorkDir)
	inactive.NeedsAttention = true
	inactive.Unread = true
	inactive.LastEventKind = "attention"
	inactive.LastEventText = "permission required"
	other.NeedsAttention = true
	app.treeView.Refresh()
	app.treeView.MoveTo(active.ID)

	app.executeAction(config.ActionNextAttention)

	if app.treeView.CursorNodeID() != inactive.ID {
		t.Fatalf("expected cursor to jump to inactive, got %s", app.treeView.CursorNodeID())
	}
	if tree.Active != inactive.ID {
		t.Fatalf("expected active node to follow attention jump, got %s", tree.Active)
	}
	if inactive.NeedsAttention || inactive.Unread || inactive.LastEventKind != "" || inactive.LastEventText != "" {
		t.Fatalf("expected focused attention node to be marked read, unread=%v attention=%v kind=%q text=%q",
			inactive.Unread, inactive.NeedsAttention, inactive.LastEventKind, inactive.LastEventText)
	}

	app.executeAction(config.ActionNextAttention)
	if app.treeView.CursorNodeID() != other.ID {
		t.Fatalf("expected second jump to wrap to other attention node, got %s", app.treeView.CursorNodeID())
	}
}

func TestNextAttentionRevealsCollapsedGroup(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Notifications.Desktop = false
	tree := model.NewTree(t.TempDir())
	group, _ := tree.AddManualGroup(tree.Root, "Inbox", tree.Nodes[tree.Root].WorkDir)
	hidden, _ := tree.AddChild(group.ID, "hidden-attention", "sid-hidden", group.WorkDir)
	hidden.NeedsAttention = true
	active, _ := tree.AddChild(tree.Root, "active", "sid-active", tree.Nodes[tree.Root].WorkDir)
	tree.SetActive(active.ID)
	app := NewApp(tree, nil, cfg, &NoopSessionManager{})
	app.treeView.SetSize(100, 20)
	app.treeView.MoveTo(group.ID)
	app.treeView.Collapse()
	app.treeView.MoveTo(active.ID)

	app.executeAction(config.ActionNextAttention)

	if app.treeView.CursorNodeID() != hidden.ID {
		t.Fatalf("expected hidden attention node to be revealed and selected, got %s", app.treeView.CursorNodeID())
	}
	output := app.treeView.Render()
	if !strings.Contains(output, "hidden-attention") {
		t.Fatalf("expected hidden attention node to be visible after jump, got: %s", output)
	}
}

func TestSessionOutputSendsUnreadDesktopNotificationWhenEnabled(t *testing.T) {
	app, tree, _, inactive := newNotificationTestApp(t)
	app.cfg.Notifications.Desktop = true
	app.cfg.Notifications.OnUnread = true
	app.cfg.Notifications.OnAttention = false
	app.cfg.Notifications.Command = "am-notify"
	app.cfg.Notifications.CooldownSeconds = 0

	var calls [][]string
	oldRunner := runNotificationCommand
	runNotificationCommand = func(ctx context.Context, name string, args ...string) error {
		calls = append(calls, append([]string{name}, args...))
		return nil
	}
	t.Cleanup(func() { runNotificationCommand = oldRunner })

	app.handleSessionOutput(SessionOutputMsg{NodeID: inactive.ID, Text: "new output"})

	if len(calls) != 1 {
		t.Fatalf("expected one notification call, got %d", len(calls))
	}
	want := []string{"am-notify", "am: inactive", "new output"}
	if strings.Join(calls[0], "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("expected notification call %v, got %v", want, calls[0])
	}

	other, _ := tree.AddChild(tree.Root, "other", "sid-other", tree.Nodes[tree.Root].WorkDir)
	app.handleSessionOutput(SessionOutputMsg{NodeID: other.ID, Text: "permission required"})

	if len(calls) != 1 {
		t.Fatalf("expected attention notification disabled, got calls %v", calls)
	}
}

func TestNotifyNodeDelegatesToDaemonBackend(t *testing.T) {
	cfg := config.DefaultConfig()
	tree := model.NewTree(t.TempDir())
	node, _ := tree.AddChild(tree.Root, "inactive", "sid-inactive", tree.Nodes[tree.Root].WorkDir)
	mgr := &notificationBackendTestManager{}
	app := NewApp(tree, nil, cfg, mgr)

	app.notifyNode(node, "attention", "needs attention")

	if mgr.nodeID != node.ID || mgr.kind != "attention" {
		t.Fatalf("expected backend notification for node/kind, got node=%s kind=%q", mgr.nodeID, mgr.kind)
	}
	if mgr.title != "am: inactive" || mgr.body != "needs attention" {
		t.Fatalf("unexpected backend notification title/body: %q %q", mgr.title, mgr.body)
	}
}

func TestConfigChangedMsgUpdatesNotificationDispatch(t *testing.T) {
	app, tree, _, inactive := newNotificationTestApp(t)
	app.cfg.Notifications.Desktop = true
	app.cfg.Notifications.OnUnread = false
	app.cfg.Notifications.Command = "am-notify"
	app.cfg.Notifications.CooldownSeconds = 0

	var calls [][]string
	oldRunner := runNotificationCommand
	runNotificationCommand = func(ctx context.Context, name string, args ...string) error {
		calls = append(calls, append([]string{name}, args...))
		return nil
	}
	t.Cleanup(func() { runNotificationCommand = oldRunner })

	app.handleSessionOutput(SessionOutputMsg{NodeID: inactive.ID, Text: "first output"})
	if len(calls) != 0 {
		t.Fatalf("expected unread notifications disabled, got calls %v", calls)
	}

	next := config.DefaultConfig()
	next.Notifications.Desktop = true
	next.Notifications.OnUnread = true
	next.Notifications.Command = "am-notify"
	next.Notifications.CooldownSeconds = 0
	app.Update(ConfigChangedMsg{Config: next})

	other, _ := tree.AddChild(tree.Root, "other", "sid-other", tree.Nodes[tree.Root].WorkDir)
	app.handleSessionOutput(SessionOutputMsg{NodeID: other.ID, Text: "second output"})

	if len(calls) != 1 {
		t.Fatalf("expected unread notification after config update, got %d", len(calls))
	}
	want := []string{"am-notify", "am: other", "new output"}
	if strings.Join(calls[0], "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("expected notification call %v, got %v", want, calls[0])
	}
}
