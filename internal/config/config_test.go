package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.General.TreePaneWidth != 30 {
		t.Fatalf("expected tree_pane_width 30, got %d", cfg.General.TreePaneWidth)
	}
	if cfg.General.TickRateMs != 33 {
		t.Fatalf("expected tick_rate_ms 33, got %d", cfg.General.TickRateMs)
	}
	if cfg.General.ClaudeCmd != "claude" {
		t.Fatalf("expected claude_cmd 'claude', got %q", cfg.General.ClaudeCmd)
	}
	if cfg.Keys.Prefix != "ctrl+space" {
		t.Fatalf("expected prefix 'ctrl+space', got %q", cfg.Keys.Prefix)
	}
	if cfg.Style.ActiveIndicator != "●" {
		t.Fatalf("expected active_indicator '●', got %q", cfg.Style.ActiveIndicator)
	}
	if !cfg.General.AutoAttach {
		t.Fatal("expected auto_attach true by default")
	}
}

func TestLoadFromNonExistent(t *testing.T) {
	cfg, err := LoadFrom("/nonexistent/config.toml")
	if err != nil {
		t.Fatalf("LoadFrom should not error for missing file: %v", err)
	}
	// Should return defaults
	if cfg.General.TreePaneWidth != 30 {
		t.Fatalf("expected default tree_pane_width 30, got %d", cfg.General.TreePaneWidth)
	}
}

func TestLoadFromPartialConfig(t *testing.T) {
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "config.toml")

	// Write a partial config that only overrides some values
	content := `
[general]
tree_pane_width = 40
claude_cmd = "/usr/local/bin/claude"

[keys]
prefix = "ctrl+b"

[keys.bindings]
quit = "Q"
`
	os.WriteFile(fp, []byte(content), 0o644)

	cfg, err := LoadFrom(fp)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}

	// Overridden values
	if cfg.General.TreePaneWidth != 40 {
		t.Fatalf("expected tree_pane_width 40, got %d", cfg.General.TreePaneWidth)
	}
	if cfg.General.ClaudeCmd != "/usr/local/bin/claude" {
		t.Fatalf("expected claude_cmd '/usr/local/bin/claude', got %q", cfg.General.ClaudeCmd)
	}
	if cfg.Keys.Prefix != "ctrl+b" {
		t.Fatalf("expected prefix 'ctrl+b', got %q", cfg.Keys.Prefix)
	}

	// Overridden binding
	if cfg.Keys.GetBinding(ActionQuit) != "Q" {
		t.Fatalf("expected quit binding 'Q', got %q", cfg.Keys.GetBinding(ActionQuit))
	}

	// Default bindings should still be present for unspecified actions
	if cfg.Keys.GetBinding(ActionNewSession) != "c" {
		t.Fatalf("expected default new_session binding 'c', got %q", cfg.Keys.GetBinding(ActionNewSession))
	}

	// Default values for unspecified fields
	if cfg.General.TickRateMs != 33 {
		t.Fatalf("expected default tick_rate_ms 33, got %d", cfg.General.TickRateMs)
	}
	if cfg.Style.ActiveIndicator != "●" {
		t.Fatalf("expected default active_indicator, got %q", cfg.Style.ActiveIndicator)
	}
}

func TestAutoAttachDisabled(t *testing.T) {
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "config.toml")

	content := `
[general]
auto_attach = false
`
	os.WriteFile(fp, []byte(content), 0o644)

	cfg, err := LoadFrom(fp)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if cfg.General.AutoAttach {
		t.Fatal("expected auto_attach false when explicitly set")
	}
}

func TestGetBinding(t *testing.T) {
	keys := DefaultKeysConfig()

	if keys.GetBinding(ActionNewSession) != "c" {
		t.Fatalf("expected 'c', got %q", keys.GetBinding(ActionNewSession))
	}
	if keys.GetBinding(Action("nonexistent")) != "" {
		t.Fatal("expected empty string for nonexistent action")
	}
}
