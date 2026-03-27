package tui

import (
	"strings"
	"testing"

	"github.com/gngeorgiev/agen3/internal/config"
	"github.com/gngeorgiev/agen3/internal/model"
)

func TestNodeFormatDefault(t *testing.T) {
	cfg := config.DefaultConfig()
	tree := model.NewTree("/tmp/test")
	tree.AddChild(tree.Root, "my-session", "sid-1", "/tmp/test")

	tv := NewTreeView(tree, cfg)
	tv.SetSize(80, 20)

	output := tv.Render()
	if !strings.Contains(output, "my-session") {
		t.Errorf("expected session name in output, got: %s", output)
	}
}

func TestNodeFormatCustom(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Style.NodeFormat.Default = "{name} [{id}]"
	cfg.Style.NodeFormat.Running = "{name} [{id}] {running}"

	tree := model.NewTree("/tmp/test")
	node, _ := tree.AddChild(tree.Root, "test-sess", "sid-1", "/tmp/test")

	tv := NewTreeView(tree, cfg)
	tv.SetSize(80, 20)
	tv.SetRunning(node.ID, true)

	output := tv.Render()
	if !strings.Contains(output, "test-sess") {
		t.Errorf("expected session name, got: %s", output)
	}
	if !strings.Contains(output, string(node.ID)) {
		t.Errorf("expected node ID in custom format, got: %s", output)
	}
	if !strings.Contains(output, cfg.Style.ActiveIndicator) {
		t.Errorf("expected running indicator, got: %s", output)
	}
}

func TestRootHidden(t *testing.T) {
	cfg := config.DefaultConfig()
	tree := model.NewTree("/tmp/test")
	tv := NewTreeView(tree, cfg)
	tv.SetSize(80, 20)

	output := tv.Render()
	// Root node should be hidden; with no children, tree shows empty state
	if !strings.Contains(output, "No sessions") {
		t.Errorf("expected 'No sessions' when only root exists, got: %s", output)
	}
	if strings.Contains(output, "Root") {
		t.Errorf("root node should be hidden, got: %s", output)
	}
}

func TestRootHiddenWithChildren(t *testing.T) {
	cfg := config.DefaultConfig()
	tree := model.NewTree("/tmp/test")
	tree.AddChild(tree.Root, "child-1", "sid-1", "/tmp/test")
	tree.AddChild(tree.Root, "child-2", "sid-2", "/tmp/test")

	tv := NewTreeView(tree, cfg)
	tv.SetSize(80, 20)

	output := tv.Render()
	// Children should appear at top level without root
	if strings.Contains(output, "Root") {
		t.Errorf("root node should be hidden, got: %s", output)
	}
	if !strings.Contains(output, "child-1") {
		t.Errorf("expected child-1 in output, got: %s", output)
	}
	if !strings.Contains(output, "child-2") {
		t.Errorf("expected child-2 in output, got: %s", output)
	}
}
