package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSessionCreationAndInteraction(t *testing.T) {
	t.Parallel()
	RequireTmux(t)
	binary := RequireBinary(t)

	absBinary, _ := filepath.Abs(binary)
	configDir := setupIsolatedConfig(t)
	agentPath := writeE2EAgent(t, configDir)
	writeE2EAgentConfig(t, configDir, agentPath)

	// Use the project root as workDir so the app runs in a realistic workspace.
	projectDir, _ := filepath.Abs("../..")

	cmd := envPrefix(configDir) + absBinary
	sess := NewTmuxSession(t, "am-agent-test", cmd, projectDir)
	defer sess.Kill()

	// Step 1: Verify TUI renders
	t.Log("Step 1: Waiting for TUI to render...")
	if !sess.WaitForContent("NORMAL", 5*time.Second) {
		content := sess.CapturePane()
		t.Fatalf("TUI did not render. Pane:\n%s", content)
	}
	t.Log("  OK: TUI rendered")

	// Step 2: Create a new session via 'c' key in NORMAL mode
	t.Log("Step 2: Creating new session (c key)...")
	time.Sleep(500 * time.Millisecond)
	sess.SendKeys("c")

	// Step 3: Verify session was created and we're in INSERT mode.
	t.Log("Step 3: Checking session created and attached...")
	if !sess.WaitForContent("INSERT", 5*time.Second) {
		content := sess.CapturePane()
		t.Fatalf("Did not switch to INSERT mode. Pane content:\n%s", content)
	}
	t.Log("  OK: session created and in INSERT mode")

	// Step 4: Wait for the deterministic test agent to start rendering.
	t.Log("Step 4: Waiting for test agent to render...")
	agentStarted := sess.WaitForContent("AM_E2E_AGENT_READY", 20*time.Second)
	if !agentStarted {
		content := sess.CapturePane()
		t.Fatalf("test agent did not render within 20s. Pane content:\n%s", content)
	}
	t.Log("  OK: test agent is rendering in the terminal pane")

	// Step 5: Send a simple prompt to the test agent and wait for response.
	t.Log("Step 5: Sending prompt to test agent...")
	time.Sleep(500 * time.Millisecond)

	sess.SendKeys("reply to AM_E2E_TRIGGER")
	time.Sleep(500 * time.Millisecond)
	sess.SendSpecialKey("Enter")

	// Step 6: Wait for response
	t.Log("Step 6: Waiting for test agent response...")
	gotResponse := sess.WaitForContent("AM_E2E_AGENT_RESPONSE: AGEN3_TEST_OK", 60*time.Second)
	if !gotResponse {
		content := sess.CapturePane()
		t.Fatalf("test agent did not respond with expected text within 60s. Pane content:\n%s", content)
	}
	t.Log("  OK: test agent responded with AGEN3_TEST_OK")

	// Step 7: Escape to normal mode
	t.Log("Step 7: Escaping to NORMAL mode...")
	sess.SendSpecialKey("C-Space")
	time.Sleep(500 * time.Millisecond)

	if !sess.WaitForContent("NORMAL", 3*time.Second) {
		content := sess.CapturePane()
		t.Fatalf("Did not return to NORMAL mode. Pane content:\n%s", content)
	}
	t.Log("  OK: Back in NORMAL mode")

	// Step 8: Quit cleanly
	t.Log("Step 8: Quitting...")
	sess.SendKeys("q")
	time.Sleep(1 * time.Second)

	t.Log("PASS: Full session lifecycle works end-to-end")
}

func writeE2EAgent(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "am-e2e-agent")
	script := `#!/bin/sh
printf 'AM_E2E_AGENT_READY\n'
while IFS= read -r line; do
	case "$line" in
		*AM_E2E_TRIGGER*) printf 'AM_E2E_AGENT_RESPONSE: AGEN3_TEST_OK\n' ;;
		*) printf 'AM_E2E_AGENT_ECHO: %s\n' "$line" ;;
	esac
done
`
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatalf("write e2e agent: %v", err)
	}
	return path
}

func writeE2EAgentConfig(t *testing.T, configDir, agentPath string) {
	t.Helper()
	amDir := filepath.Join(configDir, "am")
	if err := os.MkdirAll(amDir, 0o700); err != nil {
		t.Fatalf("create e2e config dir: %v", err)
	}
	content := fmt.Sprintf(`
[general]
default_harness = "e2e"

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
`, agentPath)
	if err := os.WriteFile(filepath.Join(amDir, "config.toml"), []byte(content), 0o600); err != nil {
		t.Fatalf("write e2e config: %v", err)
	}
}
