package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.General.TreePaneWidth != 44 {
		t.Fatalf("expected tree_pane_width 44, got %d", cfg.General.TreePaneWidth)
	}
	if cfg.General.TickRateMs != 33 {
		t.Fatalf("expected tick_rate_ms 33, got %d", cfg.General.TickRateMs)
	}
	if cfg.General.DefaultHarness != "claude" {
		t.Fatalf("expected default_harness 'claude', got %q", cfg.General.DefaultHarness)
	}
	if cfg.General.RestoreOnStartup != RestoreOnStartupAll {
		t.Fatalf("expected restore_on_startup %q, got %q", RestoreOnStartupAll, cfg.General.RestoreOnStartup)
	}
	if cfg.Keys.Prefix != "ctrl+space" {
		t.Fatalf("expected prefix 'ctrl+space', got %q", cfg.Keys.Prefix)
	}
	if cfg.Keys.HoldPrefix != "" {
		t.Fatalf("expected hold_prefix disabled by default, got %q", cfg.Keys.HoldPrefix)
	}
	if cfg.Style.ActiveIndicator != "●" {
		t.Fatalf("expected active_indicator '●', got %q", cfg.Style.ActiveIndicator)
	}
	if cfg.Style.PinIndicator != "◆" {
		t.Fatalf("expected pin_indicator '◆', got %q", cfg.Style.PinIndicator)
	}
	if cfg.Style.UnreadIndicator != "●" {
		t.Fatalf("expected unread_indicator '●', got %q", cfg.Style.UnreadIndicator)
	}
	if cfg.Style.AttentionIndicator != "◉" {
		t.Fatalf("expected attention_indicator '◉', got %q", cfg.Style.AttentionIndicator)
	}
	if len(cfg.Style.TreeRows) != 2 {
		t.Fatalf("expected 2 default tree rows, got %d", len(cfg.Style.TreeRows))
	}
	if got := cfg.Style.TreeRows[0].Format; got != "{shortcut}{tree_prefix}{expand}{pin}{badges}{label}" {
		t.Fatalf("expected cmux-style title row, got %q", got)
	}
	if got := cfg.Style.TreeRows[1].Format; got != "{indent}{meta} · {age}" {
		t.Fatalf("expected cmux-style metadata row, got %q", got)
	}
	if cfg.Style.Icons.Branch != "" || cfg.Style.Icons.Context != "" || cfg.Style.Icons.Notification != "" {
		t.Fatalf("expected default metadata icons, got %#v", cfg.Style.Icons)
	}
	if cfg.Style.Icons.Running != "▶" || cfg.Style.Icons.Idle != "◌" {
		t.Fatalf("expected default status icons, got %#v", cfg.Style.Icons)
	}
	if !cfg.Notifications.Enabled {
		t.Fatal("expected notifications enabled by default")
	}
	if !cfg.Notifications.Desktop {
		t.Fatal("expected desktop notifications enabled by default")
	}
	if cfg.Notifications.OnUnread {
		t.Fatal("expected unread desktop notifications disabled by default")
	}
	if !cfg.Notifications.OnAttention {
		t.Fatal("expected attention desktop notifications enabled by default")
	}
	if !cfg.General.AutoAttach {
		t.Fatal("expected auto_attach true by default")
	}
	for _, want := range []string{
		"{key:queue_message}:queue",
		"{key:new_group}:group",
		"{key:toggle_pin}:pin",
		"{key:next_attention}:attention",
		"{key:mark_read}:read",
		"{key:restore_session}:restore",
		"{key:stop_session}:stop",
		"{key:command_palette}:cmds",
	} {
		if !strings.Contains(cfg.Style.StatusBar.Normal, want) {
			t.Fatalf("expected default normal status bar to include %q, got %q", want, cfg.Style.StatusBar.Normal)
		}
	}
}

func TestLoadFromNonExistent(t *testing.T) {
	cfg, err := LoadFrom("/nonexistent/config.toml")
	if err != nil {
		t.Fatalf("LoadFrom should not error for missing file: %v", err)
	}
	// Should return defaults
	if cfg.General.TreePaneWidth != 44 {
		t.Fatalf("expected default tree_pane_width 44, got %d", cfg.General.TreePaneWidth)
	}
}

func TestLoadFromPartialConfig(t *testing.T) {
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "config.toml")

	// Write a partial config that only overrides some values
	content := `
[general]
tree_pane_width = 40
default_harness = "claude"

[keys]
prefix = "ctrl+b"
hold_prefix = "ctrl"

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
	if cfg.Keys.Prefix != "ctrl+b" {
		t.Fatalf("expected prefix 'ctrl+b', got %q", cfg.Keys.Prefix)
	}
	if cfg.Keys.HoldPrefix != "ctrl" {
		t.Fatalf("expected hold_prefix 'ctrl', got %q", cfg.Keys.HoldPrefix)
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
	if cfg.General.RestoreOnStartup != RestoreOnStartupAll {
		t.Fatalf("expected default restore_on_startup %q, got %q", RestoreOnStartupAll, cfg.General.RestoreOnStartup)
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

	if cfg.General.DefaultHarness != "claude" {
		t.Fatalf("expected default_harness 'claude', got %q", cfg.General.DefaultHarness)
	}
	if cfg.Harnesses["codex"].Provider != "acp" {
		t.Fatalf("expected codex provider 'acp', got %q", cfg.Harnesses["codex"].Provider)
	}
	if cfg.Harnesses["codex"].Command != "npx --yes @zed-industries/codex-acp" {
		t.Fatalf("expected codex command to use npx codex-acp, got %q", cfg.Harnesses["codex"].Command)
	}
	if cfg.Harnesses["opencode"].Command != "opencode" {
		t.Fatalf("expected opencode command 'opencode', got %q", cfg.Harnesses["opencode"].Command)
	}
	if cfg.Harnesses["opencode"].Provider != "opencode" {
		t.Fatalf("expected opencode provider 'opencode', got %q", cfg.Harnesses["opencode"].Provider)
	}
	if cfg.Harnesses["claude"].AutoNameCmd == "" {
		t.Fatal("expected claude auto-name command by default")
	}
	if cfg.Harnesses["claude"].AutoNameFor != "fork" {
		t.Fatalf("expected claude auto_name_for 'fork', got %q", cfg.Harnesses["claude"].AutoNameFor)
	}
	if cfg.Harnesses["codex"].AutoNameCmd == "" {
		t.Fatal("expected codex auto-name command by default")
	}
	if cfg.Harnesses["codex"].AutoNameFor != "fork" {
		t.Fatalf("expected codex auto_name_for 'fork', got %q", cfg.Harnesses["codex"].AutoNameFor)
	}
	if cfg.Harnesses["opencode"].AutoNameCmd == "" {
		t.Fatal("expected opencode auto-name command by default")
	}
	if cfg.Harnesses["opencode"].AutoNameFor != "fork" {
		t.Fatalf("expected opencode auto_name_for 'fork', got %q", cfg.Harnesses["opencode"].AutoNameFor)
	}
}

func TestLoadFromToolConfig(t *testing.T) {
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "config.toml")

	content := `
[general]
default_harness = "codex-local"

[harnesses.claude-opus]
provider = "claude"
command = "/usr/local/bin/claude --model opus"
env = { ANTHROPIC_BASE_URL = "http://localhost:4000" }
auto_name_cmd = "claude -p 'name it'"
auto_name_for = "all"

[harnesses.codex-local]
provider = "codex"
command = "/usr/local/bin/codex --full-auto"
env = { OPENAI_BASE_URL = "http://localhost:5000", RUST_LOG = "debug" }
auto_name_cmd = "codex exec 'name it'"
auto_name_for = "fork"

[harnesses.codex-acp-alt]
command = "codex-acp"

[harnesses.pi]
provider = "generic"
command = "pi-agent"
env = { PI_ENV = "dev" }

[harnesses.opencode-work]
provider = "opencode"
command = "opencode --model anthropic/claude-sonnet-4-5"
env = { OPENCODE_CONFIG_DIR = "/tmp/opencode" }

[harnesses.acp-example]
command = "example-acp-agent"
`
	os.WriteFile(fp, []byte(content), 0o644)

	cfg, err := LoadFrom(fp)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if cfg.General.DefaultHarness != "codex-local" {
		t.Fatalf("expected default_harness 'codex-local', got %q", cfg.General.DefaultHarness)
	}
	codexLocal := cfg.Harnesses["codex-local"]
	if codexLocal.Provider != "codex" {
		t.Fatalf("expected codex-local provider 'codex', got %q", codexLocal.Provider)
	}
	if cfg.Harnesses["codex-acp-alt"].Provider != "acp" {
		t.Fatalf("expected codex-acp-alt provider 'acp', got %q", cfg.Harnesses["codex-acp-alt"].Provider)
	}
	if codexLocal.Command != "/usr/local/bin/codex --full-auto" {
		t.Fatalf("expected codex-local command, got %q", codexLocal.Command)
	}
	if codexLocal.Env["OPENAI_BASE_URL"] != "http://localhost:5000" || codexLocal.Env["RUST_LOG"] != "debug" {
		t.Fatalf("expected codex-local env to load, got %v", codexLocal.Env)
	}
	if cfg.Harnesses["claude-opus"].Env["ANTHROPIC_BASE_URL"] != "http://localhost:4000" {
		t.Fatalf("expected claude-opus env to load, got %v", cfg.Harnesses["claude-opus"].Env)
	}
	if cfg.Harnesses["claude-opus"].AutoNameFor != "all" {
		t.Fatalf("expected claude-opus auto_name_for all, got %q", cfg.Harnesses["claude-opus"].AutoNameFor)
	}
	if cfg.Harnesses["codex-local"].AutoNameCmd != "codex exec 'name it'" {
		t.Fatalf("expected codex-local auto_name_cmd to load, got %q", cfg.Harnesses["codex-local"].AutoNameCmd)
	}
	if cfg.Harnesses["pi"].Provider != "generic" {
		t.Fatalf("expected pi generic provider, got %q", cfg.Harnesses["pi"].Provider)
	}
	if cfg.Harnesses["opencode-work"].Provider != "opencode" {
		t.Fatalf("expected opencode-work provider opencode, got %q", cfg.Harnesses["opencode-work"].Provider)
	}
	if cfg.Harnesses["opencode-work"].Env["OPENCODE_CONFIG_DIR"] != "/tmp/opencode" {
		t.Fatalf("expected opencode env to load, got %v", cfg.Harnesses["opencode-work"].Env)
	}
	if cfg.Harnesses["acp-example"].Provider != "acp" {
		t.Fatalf("expected acp-example provider acp, got %q", cfg.Harnesses["acp-example"].Provider)
	}
}

func TestLoadFromIncludesCodexYoloHarness(t *testing.T) {
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "config.toml")
	content := `
[harnesses.codex-yolo]
provider = "acp"
command = "npx --yes @zed-industries/codex-acp -c approval_policy=never -c sandbox_mode=danger-full-access"
env = {}
`
	if err := os.WriteFile(fp, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadFrom(fp)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	h, ok := cfg.Harnesses["codex-yolo"]
	if !ok {
		t.Fatalf("expected codex-yolo harness in effective config, got %#v", cfg.Harnesses)
	}
	if h.Provider != "acp" {
		t.Fatalf("expected codex-yolo provider acp, got %q", h.Provider)
	}
	if h.Command != "npx --yes @zed-industries/codex-acp -c approval_policy=never -c sandbox_mode=danger-full-access" {
		t.Fatalf("unexpected codex-yolo command: %q", h.Command)
	}
	if !cfg.ExplicitHarnesses["codex-yolo"] {
		t.Fatalf("expected codex-yolo to be tracked as explicit, got %#v", cfg.ExplicitHarnesses)
	}
}

func TestDefaultConfigNewFields(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.General.JumpModifier != "ctrl" {
		t.Fatalf("expected jump_modifier 'ctrl', got %q", cfg.General.JumpModifier)
	}
	if cfg.General.JumpAlphabet != "bcdefghijklmnoqrstuvwxyz" {
		t.Fatalf("expected default jump_alphabet, got %q", cfg.General.JumpAlphabet)
	}
	if cfg.General.QueuePromptPattern != "❯" {
		t.Fatalf("expected queue_prompt_pattern '❯', got %q", cfg.General.QueuePromptPattern)
	}
	if cfg.General.WorktreeDir != "" {
		t.Fatalf("expected empty worktree_dir by default, got %q", cfg.General.WorktreeDir)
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

func TestLoadFromNotificationsConfig(t *testing.T) {
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "config.toml")

	content := `
[notifications]
enabled = false
desktop = false
on_unread = true
on_attention = false
command = "am-notify --urgency low"
cooldown_seconds = 5
attention_patterns = ["ship it?", "blocked"]

[style]
unread_indicator = "U"
attention_indicator = "A"
`
	os.WriteFile(fp, []byte(content), 0o644)

	cfg, err := LoadFrom(fp)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if cfg.Notifications.Enabled {
		t.Fatal("expected notifications disabled")
	}
	if cfg.Notifications.Desktop {
		t.Fatal("expected desktop notifications disabled")
	}
	if !cfg.Notifications.OnUnread {
		t.Fatal("expected unread notifications enabled")
	}
	if cfg.Notifications.OnAttention {
		t.Fatal("expected attention notifications disabled")
	}
	if cfg.Notifications.Command != "am-notify --urgency low" {
		t.Fatalf("expected custom command, got %q", cfg.Notifications.Command)
	}
	if cfg.Notifications.CooldownSeconds != 5 {
		t.Fatalf("expected cooldown 5, got %d", cfg.Notifications.CooldownSeconds)
	}
	if len(cfg.Notifications.AttentionPatterns) != 2 || cfg.Notifications.AttentionPatterns[1] != "blocked" {
		t.Fatalf("expected custom attention patterns, got %v", cfg.Notifications.AttentionPatterns)
	}
	if cfg.Style.UnreadIndicator != "U" || cfg.Style.AttentionIndicator != "A" {
		t.Fatalf("expected custom indicators, got unread=%q attention=%q", cfg.Style.UnreadIndicator, cfg.Style.AttentionIndicator)
	}
}

func TestLoadFromTreeRows(t *testing.T) {
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "config.toml")

	content := `
[[style.tree_rows]]
format = "{shortcut} {tree_prefix}{expand}{label}"

[[style.tree_rows]]
format = "{indent}{status} {tool}/{provider} {branch} {workdir_base}"
`
	os.WriteFile(fp, []byte(content), 0o644)

	cfg, err := LoadFrom(fp)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if len(cfg.Style.TreeRows) != 2 {
		t.Fatalf("expected 2 tree rows, got %d", len(cfg.Style.TreeRows))
	}
	if got := cfg.Style.TreeRows[1].Format; got != "{indent}{status} {tool}/{provider} {branch} {workdir_base}" {
		t.Fatalf("expected second tree row format to load, got %q", got)
	}
}

func TestLoadFromStyleIcons(t *testing.T) {
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "config.toml")

	content := `
[style.icons]
running = "R"
idle = ""
branch = "B"
context = ""
notification = "N"
`
	os.WriteFile(fp, []byte(content), 0o644)

	cfg, err := LoadFrom(fp)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if cfg.Style.Icons.Running != "R" {
		t.Fatalf("expected custom running icon, got %q", cfg.Style.Icons.Running)
	}
	if cfg.Style.Icons.Idle != "" {
		t.Fatalf("expected empty idle icon override, got %q", cfg.Style.Icons.Idle)
	}
	if cfg.Style.Icons.Branch != "B" || cfg.Style.Icons.Context != "" || cfg.Style.Icons.Notification != "N" {
		t.Fatalf("expected custom metadata icons, got %#v", cfg.Style.Icons)
	}
	if cfg.Style.Icons.Unread != "•" {
		t.Fatalf("expected unspecified icons to keep defaults, got %#v", cfg.Style.Icons)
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
	if keys.GetBinding(ActionNewGroup) != "g" {
		t.Fatalf("expected new_group 'g', got %q", keys.GetBinding(ActionNewGroup))
	}
	if keys.GetBinding(ActionMoveNode) != "m" {
		t.Fatalf("expected move_node 'm', got %q", keys.GetBinding(ActionMoveNode))
	}
	if keys.GetBinding(ActionTogglePin) != "P" {
		t.Fatalf("expected toggle_pin 'P', got %q", keys.GetBinding(ActionTogglePin))
	}
	if keys.GetBinding(ActionNextAttention) != "a" {
		t.Fatalf("expected next_attention 'a', got %q", keys.GetBinding(ActionNextAttention))
	}
	if keys.GetBinding(ActionMarkRead) != "u" {
		t.Fatalf("expected mark_read 'u', got %q", keys.GetBinding(ActionMarkRead))
	}
	if keys.GetBinding(ActionRestoreSession) != "R" {
		t.Fatalf("expected restore_session 'R', got %q", keys.GetBinding(ActionRestoreSession))
	}
	if keys.GetBinding(ActionRestoreAll) != "A" {
		t.Fatalf("expected restore_all 'A', got %q", keys.GetBinding(ActionRestoreAll))
	}
	if keys.GetBinding(ActionStopSession) != "S" {
		t.Fatalf("expected stop_session 'S', got %q", keys.GetBinding(ActionStopSession))
	}
	if keys.GetBinding(ActionStopSession) == "s" {
		t.Fatal("expected lowercase s to remain unbound by default for stop_session")
	}
	if keys.GetBinding(ActionCommandPalette) != "ctrl+p" {
		t.Fatalf("expected command_palette 'ctrl+p', got %q", keys.GetBinding(ActionCommandPalette))
	}
}
