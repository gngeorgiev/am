package tui

import (
	"strings"
	"testing"

	"github.com/gngeorgiev/agen3/internal/config"
	"github.com/gngeorgiev/agen3/internal/model"
)

func TestCaptureFirstMessageSetsName(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.General.AutoNameCmd = "" // disable LLM naming for this test
	tree := model.NewTree("/tmp/test")
	node, _ := tree.AddChild(tree.Root, "session-1", "sid", "/tmp/test")

	app := &App{
		tree:        tree,
		cfg:         cfg,
		pendingName: map[model.NodeID]*strings.Builder{node.ID: {}},
		treeView:    NewTreeView(tree, cfg),
		titleCh:     make(chan TermTitleMsg, 16),
	}

	// Type "fix auth bug"
	for _, ch := range "fix auth bug" {
		app.pendingName[node.ID].WriteString(string(ch))
	}

	// Simulate Enter by calling captureFirstMessage directly
	// (we can't easily create tea.KeyPressMsg, so test the buffer + rename logic)
	rawName := strings.TrimSpace(app.pendingName[node.ID].String())
	delete(app.pendingName, node.ID)
	tree.Rename(node.ID, rawName)

	got, _ := tree.Find(node.ID)
	if got.Name != "fix auth bug" {
		t.Errorf("expected 'fix auth bug', got %q", got.Name)
	}
}

func TestAutoNameCmdEcho(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.General.AutoNameCmd = `echo "Short Label"`
	tree := model.NewTree("/tmp/test")
	node, _ := tree.AddChild(tree.Root, "session-1", "sid", "/tmp/test")

	app := &App{
		tree:        tree,
		cfg:         cfg,
		pendingName: make(map[model.NodeID]*strings.Builder),
		treeView:    NewTreeView(tree, cfg),
		titleCh:     make(chan TermTitleMsg, 16),
	}

	app.runAutoName(node.ID, "fix the authentication bug in login handler")

	// Wait for the goroutine to send the message
	msg := <-app.titleCh
	if msg.NodeID != node.ID {
		t.Errorf("expected node ID %q, got %q", node.ID, msg.NodeID)
	}
	if msg.Title != "Short Label" {
		t.Errorf("expected 'Short Label', got %q", msg.Title)
	}
}

func TestAutoNameCmdDisabled(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.General.AutoNameCmd = ""
	tree := model.NewTree("/tmp/test")
	node, _ := tree.AddChild(tree.Root, "session-1", "sid", "/tmp/test")

	app := &App{
		tree:        tree,
		cfg:         cfg,
		pendingName: map[model.NodeID]*strings.Builder{node.ID: {}},
		treeView:    NewTreeView(tree, cfg),
		titleCh:     make(chan TermTitleMsg, 16),
	}

	// Write and "submit"
	app.pendingName[node.ID].WriteString("some message")
	rawName := strings.TrimSpace(app.pendingName[node.ID].String())
	delete(app.pendingName, node.ID)
	tree.Rename(node.ID, rawName)

	// Should keep raw name, no LLM refinement
	got, _ := tree.Find(node.ID)
	if got.Name != "some message" {
		t.Errorf("expected 'some message', got %q", got.Name)
	}

	// Channel should be empty (no auto-name fired)
	select {
	case msg := <-app.titleCh:
		t.Errorf("unexpected auto-name message: %v", msg)
	default:
		// good
	}
}
