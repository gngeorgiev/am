package tui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/model"
)

func TestReloadConfigIfChangedAppliesTUIConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	writeConfig(t, path, `
[general]
tree_pane_width = 30
tick_rate_ms = 33
default_harness = "claude"

[keys]
prefix = "ctrl+space"

[keys.bindings]
new_session = "c"
`)

	cfg, err := config.LoadFrom(path)
	if err != nil {
		t.Fatalf("load initial config: %v", err)
	}
	tree := model.NewTree("/tmp/test")
	app := NewApp(tree, nil, cfg, &NoopSessionManager{})
	app.configPath = path
	app.recordConfigFileState()
	app.width = 120
	app.height = 40
	app.recalculateLayout()

	writeConfig(t, path, `
[general]
tree_pane_width = 44
tick_rate_ms = 77
default_harness = "codex"

[keys]
prefix = "ctrl+a"

[keys.bindings]
new_session = "z"

[style.tree]
divider = "#123456"

[harnesses.codex]
provider = "codex"
command = "codex --dangerously-auto-approve-everything"
env = { AM_TEST = "yes" }
`)
	forceModTime(t, path, time.Now().Add(2*time.Second))

	app.reloadConfigIfChanged(time.Now().Add(2 * configReloadCheckInterval))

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

func TestReloadConfigIfChangedKeepsOldConfigOnParseError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	writeConfig(t, path, `
[general]
default_harness = "claude"
`)

	cfg, err := config.LoadFrom(path)
	if err != nil {
		t.Fatalf("load initial config: %v", err)
	}
	app := NewApp(model.NewTree("/tmp/test"), nil, cfg, &NoopSessionManager{})
	app.configPath = path
	app.recordConfigFileState()

	writeConfig(t, path, `not valid toml = [`)
	forceModTime(t, path, time.Now().Add(2*time.Second))

	app.reloadConfigIfChanged(time.Now().Add(2 * configReloadCheckInterval))

	if app.cfg.General.DefaultHarness != "claude" {
		t.Fatalf("expected old config to remain active, got %q", app.cfg.General.DefaultHarness)
	}
}

func writeConfig(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
}

func forceModTime(t *testing.T, path string, tm time.Time) {
	t.Helper()
	if err := os.Chtimes(path, tm, tm); err != nil {
		t.Fatalf("chtimes config: %v", err)
	}
}
