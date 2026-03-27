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

func TestNodeFormatRoot(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Style.NodeFormat.Root = "ROOT: {name}"

	tree := model.NewTree("/tmp/test")
	tv := NewTreeView(tree, cfg)
	tv.SetSize(80, 20)

	output := tv.Render()
	if !strings.Contains(output, "ROOT: Root") {
		t.Errorf("expected 'ROOT: Root' from root template, got: %s", output)
	}
}
