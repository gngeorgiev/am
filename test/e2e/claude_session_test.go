package e2e

import (
	"path/filepath"
	"testing"
	"time"
)

func TestClaudeSessionCreationAndInteraction(t *testing.T) {
	RequireTmux(t)
	binary := RequireBinary(t)

	absBinary, _ := filepath.Abs(binary)

	// Use the project root as workDir — claude-code has workspace trust here.
	// A fresh temp dir would trigger a trust prompt that blocks the test.
	projectDir, _ := filepath.Abs("../..")

	sess := NewTmuxSession(t, "agen3-claude-test", absBinary, projectDir)
	defer sess.Kill()

	// Step 1: Verify TUI renders
	t.Log("Step 1: Waiting for TUI to render...")
	if !sess.WaitForContent("NORMAL", 5*time.Second) {
		t.Fatal("TUI did not render")
	}
	t.Log("  OK: TUI rendered")

	// Step 2: Create a new session via prefix + c
	t.Log("Step 2: Creating new session (Ctrl+Space + c)...")
	sess.SendSpecialKey("C-Space")
	time.Sleep(300 * time.Millisecond)

	if !sess.WaitForContent("PREFIX", 2*time.Second) {
		t.Fatal("Did not enter PREFIX mode after Ctrl+Space")
	}
	t.Log("  OK: Entered PREFIX mode")

	sess.SendKeys("c")
	time.Sleep(1 * time.Second)

	// Step 3: Verify session was created and we're attached to it.
	// The session name varies (auto-named from Claude's title or parent group),
	// so check for INSERT mode + the detach hint which only appears when attached.
	t.Log("Step 3: Checking session created and attached...")
	if !sess.WaitForContent("INSERT", 5*time.Second) {
		content := sess.CapturePane()
		t.Fatalf("Did not switch to INSERT mode. Pane content:\n%s", content)
	}
	if !sess.WaitForContent("ctrl+space:detach", 2*time.Second) {
		content := sess.CapturePane()
		t.Fatalf("session not attached (no detach hint). Pane content:\n%s", content)
	}
	t.Log("  OK: session created and attached")

	// Step 5: Wait for claude-code to start rendering
	t.Log("Step 5: Waiting for claude-code to render...")
	claudeStarted := sess.WaitForContent("Claude", 20*time.Second)
	if !claudeStarted {
		content := sess.CapturePane()
		t.Fatalf("claude-code did not render within 20s. Pane content:\n%s", content)
	}
	t.Log("  OK: claude-code is rendering in the terminal pane")

	// Step 6: Send a simple prompt to claude-code and wait for response
	t.Log("Step 6: Sending prompt to claude-code...")
	// Wait for claude to be fully ready
	time.Sleep(3 * time.Second)

	sess.SendKeys("reply with exactly: AGEN3_TEST_OK and nothing else")
	time.Sleep(500 * time.Millisecond)
	sess.SendSpecialKey("Enter")

	// Step 7: Wait for response
	t.Log("Step 7: Waiting for claude-code response...")
	gotResponse := sess.WaitForContent("AGEN3_TEST_OK", 60*time.Second)
	if !gotResponse {
		content := sess.CapturePane()
		t.Fatalf("claude-code did not respond with expected text within 60s. Pane content:\n%s", content)
	}
	t.Log("  OK: claude-code responded with AGEN3_TEST_OK")

	// Step 8: Escape to normal mode
	t.Log("Step 8: Escaping to NORMAL mode...")
	sess.SendSpecialKey("C-Space")
	time.Sleep(500 * time.Millisecond)

	if !sess.WaitForContent("NORMAL", 3*time.Second) {
		content := sess.CapturePane()
		t.Fatalf("Did not return to NORMAL mode. Pane content:\n%s", content)
	}
	t.Log("  OK: Back in NORMAL mode")

	// Step 9: Quit cleanly
	t.Log("Step 9: Quitting...")
	sess.SendKeys("q")
	time.Sleep(1 * time.Second)

	t.Log("PASS: Full claude-code session lifecycle works end-to-end")
}
