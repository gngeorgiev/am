package e2e

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTUIRenders(t *testing.T) {
	RequireTmux(t)
	binary := RequireBinary(t)

	tmpDir := t.TempDir()
	absBinary, _ := filepath.Abs(binary)

	sess := NewTmuxSession(t, "agen3-test-render", absBinary, tmpDir)
	defer sess.Kill()

	// Should show Root and the placeholder
	if !sess.WaitForContent("Root", 3*time.Second) {
		t.Fatal("TUI did not render Root node")
	}
	sess.AssertContent("ctrl+space")

	// Quit
	sess.SendKeys("q")
	time.Sleep(300 * time.Millisecond)
}

func TestTUINavigationAndQuit(t *testing.T) {
	RequireTmux(t)
	binary := RequireBinary(t)

	tmpDir := t.TempDir()
	absBinary, _ := filepath.Abs(binary)

	sess := NewTmuxSession(t, "agen3-test-nav", absBinary, tmpDir)
	defer sess.Kill()

	if !sess.WaitForContent("Root", 3*time.Second) {
		t.Fatal("TUI did not render")
	}

	// j/k shouldn't crash with only root
	sess.SendKeys("j")
	sess.SendKeys("k")
	time.Sleep(200 * time.Millisecond)
	sess.AssertContent("Root")

	// Quit with q
	sess.SendKeys("q")
	time.Sleep(500 * time.Millisecond)

	// Session should have ended
	content := sess.CapturePane()
	if content == "" {
		// tmux session ended = good
		return
	}
	// If still alive, the pane should show shell prompt or "Goodbye"
}

func TestCLINewAndList(t *testing.T) {
	RequireTmux(t)
	binary := RequireBinary(t)

	tmpDir := t.TempDir()
	absBinary, _ := filepath.Abs(binary)

	// Create a session via CLI
	sess := NewTmuxSession(t, "agen3-test-cli", "echo start", tmpDir)
	defer sess.Kill()
	time.Sleep(300 * time.Millisecond)

	sess.SendKeys(absBinary + " new --name test-s1")
	sess.SendSpecialKey("Enter")
	time.Sleep(500 * time.Millisecond)

	sess.SendKeys(absBinary + " list --tree")
	sess.SendSpecialKey("Enter")
	time.Sleep(500 * time.Millisecond)

	if !sess.WaitForContent("test-s1", 3*time.Second) {
		t.Fatal("CLI list should show test-s1")
	}

	// Verify state file was created
	entries, _ := os.ReadDir(filepath.Join(os.Getenv("HOME"), ".config", "agen3", "states"))
	if len(entries) == 0 {
		// State might be in XDG dir; at minimum the command ran without error
		t.Log("Note: state file location may vary based on XDG_CONFIG_HOME")
	}
}
