package tui

import (
	"strings"
	"testing"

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

	output := app.treeView.Render()
	if !strings.Contains(output, app.cfg.Style.UnreadIndicator+" inactive") {
		t.Fatalf("expected unread badge in tree, got: %s", output)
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
}

func TestSessionOutputDoesNotMarkActiveNodeUnread(t *testing.T) {
	app, _, active, _ := newNotificationTestApp(t)

	app.handleSessionOutput(SessionOutputMsg{NodeID: active.ID, Text: "new output"})

	if active.Unread || active.NeedsAttention {
		t.Fatalf("expected active output to stay clear, unread=%v attention=%v", active.Unread, active.NeedsAttention)
	}
}

func TestClearNodeNotificationsOnFocus(t *testing.T) {
	app, _, _, inactive := newNotificationTestApp(t)
	inactive.Unread = true
	inactive.NeedsAttention = true
	inactive.LastEventKind = "attention"
	app.treeView.MoveTo(inactive.ID)

	app.autoAttach()

	if inactive.Unread || inactive.NeedsAttention || inactive.LastEventKind != "" {
		t.Fatalf("expected focus to clear notification state, unread=%v attention=%v kind=%q", inactive.Unread, inactive.NeedsAttention, inactive.LastEventKind)
	}
}
