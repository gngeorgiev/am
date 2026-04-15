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

func TestDefaultConfigToolFields(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.General.DefaultTool != "claude" {
		t.Fatalf("expected default_tool 'claude', got %q", cfg.General.DefaultTool)
	}
	if cfg.General.CodexCmd != "codex" {
		t.Fatalf("expected codex_cmd 'codex', got %q", cfg.General.CodexCmd)
	}
}

func TestLoadFromToolConfig(t *testing.T) {
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "config.toml")

	content := `
[general]
default_tool = "codex"
codex_cmd = "/usr/local/bin/codex --full-auto"
`
	os.WriteFile(fp, []byte(content), 0o644)

	cfg, err := LoadFrom(fp)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if cfg.General.DefaultTool != "codex" {
		t.Fatalf("expected default_tool 'codex', got %q", cfg.General.DefaultTool)
	}
	if cfg.General.CodexCmd != "/usr/local/bin/codex --full-auto" {
		t.Fatalf("expected codex_cmd '/usr/local/bin/codex --full-auto', got %q", cfg.General.CodexCmd)
	}
	// Other defaults should be preserved.
	if cfg.General.ClaudeCmd != "claude" {
		t.Fatalf("expected default claude_cmd 'claude', got %q", cfg.General.ClaudeCmd)
	}
}

func TestDefaultConfigNewFields(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.General.JumpModifier != "ctrl" {
		t.Fatalf("expected jump_modifier 'ctrl', got %q", cfg.General.JumpModifier)
	}
	if cfg.General.JumpAlphabet != "bcdefghijklmnopqrstuvwxyz" {
		t.Fatalf("expected default jump_alphabet, got %q", cfg.General.JumpAlphabet)
	}
	if cfg.General.QueuePromptPattern != "❯" {
		t.Fatalf("expected queue_prompt_pattern '❯', got %q", cfg.General.QueuePromptPattern)
	}
	if cfg.General.WorktreeDir != "" {
		t.Fatalf("expected empty worktree_dir by default, got %q", cfg.General.WorktreeDir)
	}
	if cfg.General.AutoNameFor != "fork" {
		t.Fatalf("expected auto_name_for 'fork', got %q", cfg.General.AutoNameFor)
	}
	if cfg.General.PrefixTimeoutMs != 3000 {
		t.Fatalf("expected prefix_timeout_ms 3000, got %d", cfg.General.PrefixTimeoutMs)
	}
}

func TestLoadFromJumpSettings(t *testing.T) {
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "config.toml")

	content := `
[general]
jump_modifier = "alt"
jump_alphabet = "abcdef"
worktree_dir = "/tmp/worktrees"
queue_prompt_pattern = ">>>"
`
	os.WriteFile(fp, []byte(content), 0o644)

	cfg, err := LoadFrom(fp)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if cfg.General.JumpModifier != "alt" {
		t.Fatalf("expected jump_modifier 'alt', got %q", cfg.General.JumpModifier)
	}
	if cfg.General.JumpAlphabet != "abcdef" {
		t.Fatalf("expected jump_alphabet 'abcdef', got %q", cfg.General.JumpAlphabet)
	}
	if cfg.General.WorktreeDir != "/tmp/worktrees" {
		t.Fatalf("expected worktree_dir '/tmp/worktrees', got %q", cfg.General.WorktreeDir)
	}
	if cfg.General.QueuePromptPattern != ">>>" {
		t.Fatalf("expected queue_prompt_pattern '>>>', got %q", cfg.General.QueuePromptPattern)
	}
}

func TestLoadFromAliasesPersist(t *testing.T) {
	// Verify that aliases are populated after LoadFrom with default (no file).
	cfg, err := LoadFrom("/nonexistent/config.toml")
	if err != nil {
		t.Fatalf("LoadFrom should not error for missing file: %v", err)
	}
	if cfg.Keys.Aliases == nil {
		t.Fatal("expected Aliases to be non-nil after LoadFrom with missing file")
	}
	if got, ok := cfg.Keys.Aliases["up"]; !ok || got != string(ActionCursorUp) {
		t.Errorf("expected alias 'up' -> %q, got %q (ok=%v)", ActionCursorUp, got, ok)
	}
	if got, ok := cfg.Keys.Aliases["down"]; !ok || got != string(ActionCursorDown) {
		t.Errorf("expected alias 'down' -> %q, got %q (ok=%v)", ActionCursorDown, got, ok)
	}

	// Verify aliases also survive a partial config load.
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "config.toml")
	content := `
[general]
tree_pane_width = 50

[keys]
prefix = "ctrl+a"
`
	os.WriteFile(fp, []byte(content), 0o644)

	cfg2, err := LoadFrom(fp)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if cfg2.Keys.Aliases == nil {
		t.Fatal("expected Aliases to be non-nil after partial config LoadFrom")
	}
	expected := DefaultAliases()
	for key, wantAction := range expected {
		got, ok := cfg2.Keys.Aliases[key]
		if !ok {
			t.Errorf("expected alias %q to be present after partial load, but missing", key)
		} else if got != wantAction {
			t.Errorf("expected alias %q -> %q, got %q", key, wantAction, got)
		}
	}
}

func TestLoadFromInvalidToml(t *testing.T) {
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "config.toml")

	os.WriteFile(fp, []byte("this is not [valid toml"), 0o644)

	_, err := LoadFrom(fp)
	if err == nil {
		t.Fatal("expected error for invalid TOML")
	}
}

func TestDefaultKeysConfigNewBindings(t *testing.T) {
	keys := DefaultKeysConfig()

	if keys.GetBinding(ActionScrollUp) != "ctrl+u" {
		t.Fatalf("expected scroll_up 'ctrl+u', got %q", keys.GetBinding(ActionScrollUp))
	}
	if keys.GetBinding(ActionScrollDown) != "ctrl+d" {
		t.Fatalf("expected scroll_down 'ctrl+d', got %q", keys.GetBinding(ActionScrollDown))
	}
	if keys.GetBinding(ActionWorktreeSession) != "w" {
		t.Fatalf("expected worktree_session 'w', got %q", keys.GetBinding(ActionWorktreeSession))
	}
	if keys.GetBinding(ActionWorktreeRootSession) != "W" {
		t.Fatalf("expected worktree_root_session 'W', got %q", keys.GetBinding(ActionWorktreeRootSession))
	}
	if keys.GetBinding(ActionQueueMessage) != "q" {
		t.Fatalf("expected queue_message 'q', got %q", keys.GetBinding(ActionQueueMessage))
	}
	if keys.GetBinding(ActionCopySelection) != "y" {
		t.Fatalf("expected copy_selection 'y', got %q", keys.GetBinding(ActionCopySelection))
	}
	if keys.GetBinding(ActionInsertMode) != "i" {
		t.Fatalf("expected insert_mode 'i', got %q", keys.GetBinding(ActionInsertMode))
	}
}
