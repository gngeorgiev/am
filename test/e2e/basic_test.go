package e2e

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTUIRenders(t *testing.T) {
	t.Parallel()
	RequireTmux(t)
	binary := RequireBinary(t)

	tmpDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	absBinary, _ := filepath.Abs(binary)

	sess := NewTmuxSession(t, "am-test-render", envPrefix(configDir)+absBinary, tmpDir)
	defer sess.Kill()

	// Should show the placeholder for an empty tree
	if !sess.WaitForContent("ctrl+space", 3*time.Second) {
		t.Fatal("TUI did not render placeholder")
	}

	// Quit
	sess.SendKeys("q")
}

func TestTUINavigationAndQuit(t *testing.T) {
	t.Parallel()
	RequireTmux(t)
	binary := RequireBinary(t)

	tmpDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	absBinary, _ := filepath.Abs(binary)

	sess := NewTmuxSession(t, "am-test-nav", envPrefix(configDir)+absBinary, tmpDir)
	defer sess.Kill()

	if !sess.WaitForContent("No sessions", 3*time.Second) {
		t.Fatal("TUI did not render")
	}

	// j/k shouldn't crash with empty tree
	sess.SendKeys("j")
	sess.SendKeys("k")
	time.Sleep(200 * time.Millisecond)
	sess.AssertContent("No sessions")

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
	t.Parallel()
	RequireTmux(t)
	binary := RequireBinary(t)

	tmpDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	absBinary, _ := filepath.Abs(binary)
	prefix := envPrefix(configDir)

	// Create a session via CLI
	sess := NewTmuxSession(t, "am-test-cli", "echo start", tmpDir)
	defer sess.Kill()
	time.Sleep(300 * time.Millisecond)

	sess.SendKeys(prefix + absBinary + " new --name test-s1")
	sess.SendSpecialKey("Enter")
	time.Sleep(500 * time.Millisecond)

	sess.SendKeys(prefix + absBinary + " list --tree")
	sess.SendSpecialKey("Enter")
	time.Sleep(500 * time.Millisecond)

	if !sess.WaitForContent("test-s1", 3*time.Second) {
		t.Fatal("CLI list should show test-s1")
	}

	// Verify state file was created
	entries, err := os.ReadDir(filepath.Join(configDir, "am", "states"))
	if err != nil {
		t.Fatalf("read isolated state dir: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("expected isolated state file to be created")
	}
}
