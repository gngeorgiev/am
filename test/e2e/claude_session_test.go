package e2e

import (
	"path/filepath"
	"testing"
	"time"
)

func TestClaudeSessionCreationAndInteraction(t *testing.T) {
	t.Parallel()
	RequireTmux(t)
	binary := RequireBinary(t)

	absBinary, _ := filepath.Abs(binary)
	configDir := setupIsolatedConfig(t)

	// Use the project root as workDir — claude-code has workspace trust here.
	projectDir, _ := filepath.Abs("../..")

	cmd := envPrefix(configDir) + absBinary
	sess := NewTmuxSession(t, "am-claude-test", cmd, projectDir)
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

	// If multiple tools are available (claude + codex), a tool picker dialog
	// appears. Select the first option (claude) by pressing Enter.
	if sess.WaitForContent("Tool", 2*time.Second) {
		t.Log("  Tool picker dialog appeared, selecting claude...")
		sess.SendSpecialKey("Enter")
	}

	// Step 3: Verify session was created and we're in INSERT mode.
	t.Log("Step 3: Checking session created and attached...")
	if !sess.WaitForContent("INSERT", 5*time.Second) {
		content := sess.CapturePane()
		t.Fatalf("Did not switch to INSERT mode. Pane content:\n%s", content)
	}
	t.Log("  OK: session created and in INSERT mode")

	// Step 4: Wait for claude-code to start rendering
	t.Log("Step 4: Waiting for claude-code to render...")
	claudeStarted := sess.WaitForContent("Claude", 20*time.Second)
	if !claudeStarted {
		content := sess.CapturePane()
		t.Fatalf("claude-code did not render within 20s. Pane content:\n%s", content)
	}
	t.Log("  OK: claude-code is rendering in the terminal pane")

	// Step 5: Send a simple prompt to claude-code and wait for response
	t.Log("Step 5: Sending prompt to claude-code...")
	time.Sleep(3 * time.Second)

	sess.SendKeys("reply with exactly: AGEN3_TEST_OK and nothing else")
	time.Sleep(500 * time.Millisecond)
	sess.SendSpecialKey("Enter")

	// Step 6: Wait for response
	t.Log("Step 6: Waiting for claude-code response...")
	gotResponse := sess.WaitForContent("AGEN3_TEST_OK", 60*time.Second)
	if !gotResponse {
		content := sess.CapturePane()
		t.Fatalf("claude-code did not respond with expected text within 60s. Pane content:\n%s", content)
	}
	t.Log("  OK: claude-code responded with AGEN3_TEST_OK")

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

	t.Log("PASS: Full claude-code session lifecycle works end-to-end")
}
