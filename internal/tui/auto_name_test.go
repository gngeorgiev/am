package tui

import (
	"strings"
	"testing"

	"github.com/gngeorgiev/agen3/internal/config"
	"github.com/gngeorgiev/agen3/internal/model"
)

func TestCaptureFirstMessageSetsName(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.General.AutoNameCmd = ""
	tree := model.NewTree("/tmp/test")
	node, _ := tree.AddChild(tree.Root, "session-1", "sid", "/tmp/test")

	pn := &pendingNameState{isFork: false}
	pn.buf.WriteString("fix auth bug")

	rawName := strings.TrimSpace(pn.buf.String())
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
		pendingName: make(map[model.NodeID]*pendingNameState),
		treeView:    NewTreeView(tree, cfg),
		titleCh:     make(chan TermTitleMsg, 16),
	}

	app.runAutoName(node.ID, "fix the authentication bug in login handler")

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
		pendingName: make(map[model.NodeID]*pendingNameState),
		treeView:    NewTreeView(tree, cfg),
		titleCh:     make(chan TermTitleMsg, 16),
	}

	if app.shouldAutoName(true) {
		t.Error("should not auto-name when cmd is empty")
	}
	if app.shouldAutoName(false) {
		t.Error("should not auto-name when cmd is empty")
	}

	pn := &pendingNameState{isFork: false}
	pn.buf.WriteString("some message")
	rawName := strings.TrimSpace(pn.buf.String())
	tree.Rename(node.ID, rawName)

	got, _ := tree.Find(node.ID)
	if got.Name != "some message" {
		t.Errorf("expected 'some message', got %q", got.Name)
	}

	select {
	case msg := <-app.titleCh:
		t.Errorf("unexpected auto-name message: %v", msg)
	default:
	}
}

func TestShouldAutoNameForkOnly(t *testing.T) {
	cfg := config.DefaultConfig() // auto_name_for = "fork"

	app := &App{cfg: cfg}

	if !app.shouldAutoName(true) {
		t.Error("should auto-name forks")
	}
	if app.shouldAutoName(false) {
		t.Error("should not auto-name non-forks when set to 'fork'")
	}
}

func TestShouldAutoNameAll(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.General.AutoNameFor = "all"

	app := &App{cfg: cfg}

	if !app.shouldAutoName(true) {
		t.Error("should auto-name forks when 'all'")
	}
	if !app.shouldAutoName(false) {
		t.Error("should auto-name non-forks when 'all'")
	}
}

func TestShouldAutoNameNone(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.General.AutoNameFor = "none"

	app := &App{cfg: cfg}

	if app.shouldAutoName(true) {
		t.Error("should not auto-name forks when 'none'")
	}
	if app.shouldAutoName(false) {
		t.Error("should not auto-name non-forks when 'none'")
	}
}
