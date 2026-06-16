package tui

import (
	"slices"
	"testing"

	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/model"
)

func TestConfigChangedMsgAppliesTUIConfig(t *testing.T) {
	cfg := config.DefaultConfig()
	tree := model.NewTree("/tmp/test")
	app := NewApp(tree, nil, cfg, &NoopSessionManager{})
	app.width = 120
	app.height = 40
	app.recalculateLayout()

	next := config.DefaultConfig()
	next.General.TreePaneWidth = 44
	next.General.TickRateMs = 77
	next.General.DefaultHarness = "codex"
	next.Keys.Prefix = "ctrl+a"
	next.Keys.Bindings[string(config.ActionNewSession)] = "z"
	next.Style.Tree.Divider = "#123456"
	h := next.Harnesses["codex"]
	h.Env = map[string]string{"AM_TEST": "yes"}
	next.Harnesses["codex"] = h

	app.Update(ConfigChangedMsg{Config: next})

	if app.cfg.General.DefaultHarness != "codex" {
		t.Fatalf("expected default harness to reload, got %q", app.cfg.General.DefaultHarness)
	}
	if app.cfg.General.TickRateMs != 77 {
		t.Fatalf("expected tick rate to reload, got %d", app.cfg.General.TickRateMs)
	}
	if app.keymap.Prefix() != "ctrl+a" {
		t.Fatalf("expected keymap prefix to reload, got %q", app.keymap.Prefix())
	}
	if got := app.keymap.Binding(config.ActionNewSession); got != "z" {
		t.Fatalf("expected new_session binding z, got %q", got)
	}
	if app.layout.TreePaneWidth != 44 {
		t.Fatalf("expected layout tree width 44, got %d", app.layout.TreePaneWidth)
	}
	if app.treeView.cfg != app.cfg {
		t.Fatal("expected tree view to use reloaded config")
	}
	if app.statusBar.cfg != app.cfg {
		t.Fatal("expected status bar to use reloaded config")
	}
	h, ok := app.cfg.Harness("codex")
	if !ok || h.Env["AM_TEST"] != "yes" {
		t.Fatalf("expected codex harness env to reload, got %#v", h)
	}
}

func TestConfigChangedMsgIgnoresNilConfig(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.General.DefaultHarness = "claude"
	app := NewApp(model.NewTree("/tmp/test"), nil, cfg, &NoopSessionManager{})

	app.Update(ConfigChangedMsg{})

	if app.cfg.General.DefaultHarness != "claude" {
		t.Fatalf("expected old config to remain active, got %q", app.cfg.General.DefaultHarness)
	}
}

func TestAvailableToolsIncludesConfiguredHarnessesWithoutExistingBinary(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.General.DefaultHarness = "codex"
	cfg.ExplicitHarnesses = map[string]bool{"codex-yolo": true, "missing-tool": true}
	cfg.Harnesses["codex-yolo"] = config.HarnessConfig{
		Provider: model.ProviderACP,
		Command:  "npx --yes @zed-industries/codex-acp -c approval_policy=never -c sandbox_mode=danger-full-access",
	}
	cfg.Harnesses["missing-tool"] = config.HarnessConfig{
		Provider: model.ProviderGeneric,
		Command:  "__am_missing_tool_for_picker__ --flag",
	}
	cfg.NormalizeHarnesses()

	app := NewApp(model.NewTree(t.TempDir()), nil, cfg, &NoopSessionManager{})
	tools := app.availableTools()

	want := []string{"codex", "codex-yolo", "missing-tool"}
	if !slices.Equal(tools, want) {
		t.Fatalf("expected configured harnesses without PATH filtering:\n got: %#v\nwant: %#v", tools, want)
	}
}
