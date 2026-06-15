package tui

import (
	"strings"
	"testing"

	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/model"
)

func TestCaptureFirstMessageSetsName(t *testing.T) {
	cfg := config.DefaultConfig()
	h := cfg.Harnesses[model.ToolClaude]
	h.AutoNameCmd = ""
	cfg.Harnesses[model.ToolClaude] = h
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
	h := cfg.Harnesses[model.ToolClaude]
	h.AutoNameCmd = `echo "Short Label"`
	cfg.Harnesses[model.ToolClaude] = h
	tree := model.NewTree("/tmp/test")
	node, _ := tree.AddChild(tree.Root, "session-1", "sid", "/tmp/test")

	app := &App{
		tree:        tree,
		cfg:         cfg,
		pendingName: make(map[model.NodeID]*pendingNameState),
		treeView:    NewTreeView(tree, cfg),
		titleCh:     make(chan TermTitleMsg, 16),
	}

	app.runAutoName(node.ID, "fix the authentication bug in login handler", h)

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
	h := cfg.Harnesses[model.ToolClaude]
	h.AutoNameCmd = ""
	cfg.Harnesses[model.ToolClaude] = h
	tree := model.NewTree("/tmp/test")
	node, _ := tree.AddChild(tree.Root, "session-1", "sid", "/tmp/test")

	app := &App{
		tree:        tree,
		cfg:         cfg,
		pendingName: make(map[model.NodeID]*pendingNameState),
		treeView:    NewTreeView(tree, cfg),
		titleCh:     make(chan TermTitleMsg, 16),
	}

	if _, ok := app.autoNameHarness(model.ToolClaude, true); ok {
		t.Error("should not auto-name when cmd is empty")
	}
	if _, ok := app.autoNameHarness(model.ToolClaude, false); ok {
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
	cfg := config.DefaultConfig() // claude auto_name_for = "fork"

	app := &App{cfg: cfg}

	if _, ok := app.autoNameHarness(model.ToolClaude, true); !ok {
		t.Error("should auto-name forks")
	}
	if _, ok := app.autoNameHarness(model.ToolClaude, false); ok {
		t.Error("should not auto-name non-forks when set to 'fork'")
	}
}

func TestShouldAutoNameAll(t *testing.T) {
	cfg := config.DefaultConfig()
	h := cfg.Harnesses[model.ToolClaude]
	h.AutoNameFor = "all"
	cfg.Harnesses[model.ToolClaude] = h

	app := &App{cfg: cfg}

	if _, ok := app.autoNameHarness(model.ToolClaude, true); !ok {
		t.Error("should auto-name forks when 'all'")
	}
	if _, ok := app.autoNameHarness(model.ToolClaude, false); !ok {
		t.Error("should auto-name non-forks when 'all'")
	}
}

func TestShouldAutoNameNone(t *testing.T) {
	cfg := config.DefaultConfig()
	h := cfg.Harnesses[model.ToolClaude]
	h.AutoNameFor = "none"
	cfg.Harnesses[model.ToolClaude] = h

	app := &App{cfg: cfg}

	if _, ok := app.autoNameHarness(model.ToolClaude, true); ok {
		t.Error("should not auto-name forks when 'none'")
	}
	if _, ok := app.autoNameHarness(model.ToolClaude, false); ok {
		t.Error("should not auto-name non-forks when 'none'")
	}
}

func TestAutoNamePerHarness(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Harnesses["codex-local"] = config.HarnessConfig{
		Provider:    model.ProviderCodex,
		Command:     "codex",
		AutoNameCmd: `echo "Codex Label"`,
		AutoNameFor: "all",
	}

	app := &App{cfg: cfg}

	h, ok := app.autoNameHarness("codex-local", false)
	if !ok {
		t.Fatal("expected codex-local to auto-name non-forks")
	}
	if h.AutoNameCmd != `echo "Codex Label"` {
		t.Fatalf("expected codex-local auto-name command, got %q", h.AutoNameCmd)
	}
	if _, ok := app.autoNameHarness(model.ToolCodex, true); !ok {
		t.Fatal("expected default codex harness auto-name to run for forks")
	}
}

func TestAutoNameUsesHarnessEnv(t *testing.T) {
	cfg := config.DefaultConfig()
	tree := model.NewTree("/tmp/test")
	node, _ := tree.AddChild(tree.Root, "session-1", "sid", "/tmp/test")
	h := config.HarnessConfig{
		AutoNameCmd: `printf "$AM_TEST_LABEL"`,
		AutoNameFor: "all",
		Env:         map[string]string{"AM_TEST_LABEL": "Env Label"},
	}

	app := &App{
		tree:    tree,
		cfg:     cfg,
		titleCh: make(chan TermTitleMsg, 16),
	}

	app.runAutoName(node.ID, "message", h)

	msg := <-app.titleCh
	if msg.Title != "Env Label" {
		t.Fatalf("expected auto-name command to use harness env, got %q", msg.Title)
	}
}
