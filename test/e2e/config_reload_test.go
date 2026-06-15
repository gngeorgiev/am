package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDaemonConfigReloadUpdatesTUIHotkeys(t *testing.T) {
	t.Parallel()
	RequireTmux(t)
	binary := RequireBinary(t)

	absBinary, _ := filepath.Abs(binary)
	projectDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	agentPath := writeE2EAgent(t, configDir)
	writeE2EAgentConfig(t, configDir, agentPath)

	sess := NewTmuxSession(t, "am-config-reload", envPrefix(configDir)+absBinary, projectDir)
	defer sess.Kill()

	if !sess.WaitForContent("NORMAL", 5*time.Second) {
		t.Fatalf("TUI did not render before config reload, got:\n%s", sess.CapturePane())
	}

	writeE2EAgentConfigWithNewSessionKey(t, configDir, agentPath, "z")

	// Daemon polls config.toml once per second and then pushes config_changed.
	time.Sleep(2 * time.Second)
	sess.SendKeys("z")

	if !sess.WaitForContent("INSERT", 5*time.Second) {
		t.Fatalf("expected reloaded z binding to create session, got:\n%s", sess.CapturePane())
	}
	if !sess.WaitForContent("AM_E2E_AGENT_READY", 5*time.Second) {
		t.Fatalf("expected session from reloaded hotkey to launch agent, got:\n%s", sess.CapturePane())
	}
}

func writeE2EAgentConfigWithNewSessionKey(t *testing.T, configDir, agentPath, key string) {
	t.Helper()
	amDir := filepath.Join(configDir, "am")
	if err := os.MkdirAll(amDir, 0o700); err != nil {
		t.Fatalf("create e2e config dir: %v", err)
	}
	content := fmt.Sprintf(`
[general]
default_harness = "e2e"

[keys]
prefix = "ctrl+space"

[keys.bindings]
new_session = %q

[harnesses.e2e]
provider = "generic"
command = %q

[harnesses.claude]
provider = "claude"
command = "__am_e2e_missing_claude__"

[harnesses.codex]
provider = "codex"
command = "__am_e2e_missing_codex__"

[harnesses.opencode]
provider = "opencode"
command = "__am_e2e_missing_opencode__"
`, key, agentPath)
	if err := os.WriteFile(filepath.Join(amDir, "config.toml"), []byte(content), 0o600); err != nil {
		t.Fatalf("write e2e config: %v", err)
	}
}
