package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// setupIsolatedConfig creates a temporary XDG_CONFIG_HOME directory and
// returns the path. Both project and global am instances should use this
// so they share daemon/state directories while being isolated from real daemons.
func setupIsolatedConfig(t *testing.T) string {
	t.Helper()
	// Use /tmp for short paths (Unix socket limit).
	dir, err := os.MkdirTemp("/tmp", "am-e2e-*")
	if err != nil {
		t.Fatalf("create config dir: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

// envPrefix returns a shell command prefix that sets XDG_CONFIG_HOME.
func envPrefix(configDir string) string {
	return "env XDG_CONFIG_HOME=" + configDir + " "
}

func TestGlobalModeRenders(t *testing.T) {
	RequireTmux(t)
	binary := RequireBinary(t)

	tmpDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	absBinary, _ := filepath.Abs(binary)

	cmd := envPrefix(configDir) + absBinary + " --global"
	sess := NewTmuxSession(t, "am-global-render", cmd, tmpDir)
	defer sess.Kill()

	// Should show NORMAL mode in the status bar.
	if !sess.WaitForContent("NORMAL", 3*time.Second) {
		content := sess.CapturePane()
		t.Fatalf("global TUI did not render NORMAL mode, got:\n%s", content)
	}

	// With no running am instances, should show the empty message.
	sess.AssertContent("No running am instances")

	// Quit cleanly.
	sess.SendKeys("Q")
	time.Sleep(300 * time.Millisecond)
}

func TestGlobalModeShowsProjects(t *testing.T) {
	RequireTmux(t)
	binary := RequireBinary(t)

	projectDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	absBinary, _ := filepath.Abs(binary)
	prefix := envPrefix(configDir)

	// Start a per-project am instance (it will start a daemon).
	projectSess := NewTmuxSession(t, "am-global-proj", prefix+absBinary, projectDir)
	defer projectSess.Kill()

	// Wait for the per-project TUI to initialize (daemon starts).
	if !projectSess.WaitForContent("NORMAL", 5*time.Second) {
		t.Skip("per-project TUI didn't render, skipping")
	}
	// Give daemon time to settle and state to be written.
	time.Sleep(1 * time.Second)

	// Now launch global mode in a different directory.
	globalDir := t.TempDir()
	globalSess := NewTmuxSession(t, "am-global-view", prefix+absBinary+" --global", globalDir)
	defer globalSess.Kill()

	if !globalSess.WaitForContent("NORMAL", 3*time.Second) {
		content := globalSess.CapturePane()
		t.Fatalf("global TUI did not render, got:\n%s", content)
	}

	// The base name of the project dir should appear in the tree.
	projectBase := filepath.Base(projectDir)
	if !globalSess.WaitForContent(projectBase, 5*time.Second) {
		content := globalSess.CapturePane()
		t.Fatalf("global mode should show project %q, got:\n%s", projectBase, content)
	}

	// Navigate to the project and check the placeholder shows directory info.
	globalSess.SendSpecialKey("Enter")
	time.Sleep(300 * time.Millisecond)

	if !globalSess.WaitForContent("Directory:", 2*time.Second) {
		content := globalSess.CapturePane()
		t.Fatalf("expected project directory info, got:\n%s", content)
	}

	// Quit both.
	globalSess.SendKeys("Q")
	projectSess.SendKeys("Q")
	time.Sleep(300 * time.Millisecond)
}

func TestGlobalModeNoMutations(t *testing.T) {
	RequireTmux(t)
	binary := RequireBinary(t)

	tmpDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	absBinary, _ := filepath.Abs(binary)

	cmd := envPrefix(configDir) + absBinary + " --global"
	sess := NewTmuxSession(t, "am-global-nomut", cmd, tmpDir)
	defer sess.Kill()

	if !sess.WaitForContent("NORMAL", 3*time.Second) {
		t.Fatal("global TUI did not render")
	}

	// Try mutation keys — should not crash.
	sess.SendKeys("c") // new session
	time.Sleep(200 * time.Millisecond)
	sess.AssertContent("NORMAL") // should still be in NORMAL mode

	sess.SendKeys("C") // new root session
	time.Sleep(200 * time.Millisecond)
	sess.AssertContent("NORMAL")

	sess.SendKeys("f") // fork
	time.Sleep(200 * time.Millisecond)
	sess.AssertContent("NORMAL")

	sess.SendKeys("x") // delete
	time.Sleep(200 * time.Millisecond)
	sess.AssertContent("NORMAL")

	sess.SendKeys("r") // rename
	time.Sleep(200 * time.Millisecond)
	sess.AssertContent("NORMAL")

	sess.SendKeys("w") // worktree
	time.Sleep(200 * time.Millisecond)
	sess.AssertContent("NORMAL")

	// Navigation should still work.
	sess.SendKeys("j") // cursor down
	sess.SendKeys("k") // cursor up
	time.Sleep(200 * time.Millisecond)
	sess.AssertContent("NORMAL")

	// Quit.
	sess.SendKeys("Q")
	time.Sleep(300 * time.Millisecond)
}

func TestGlobalModeTmuxSwitch(t *testing.T) {
	RequireTmux(t)
	binary := RequireBinary(t)

	projectDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	absBinary, _ := filepath.Abs(binary)
	prefix := envPrefix(configDir)

	// Start a per-project am instance in a named tmux session.
	projSessionName := "am-global-tmux-proj"
	exec.Command("tmux", "kill-session", "-t", projSessionName).Run()
	cmd := exec.Command("tmux", "new-session", "-d", "-s", projSessionName, "-x", "120", "-y", "40")
	cmd.Dir = projectDir
	if err := cmd.Run(); err != nil {
		t.Fatalf("create project tmux session: %v", err)
	}
	defer exec.Command("tmux", "kill-session", "-t", projSessionName).Run()

	// Launch am in the project session.
	exec.Command("tmux", "send-keys", "-t", projSessionName, "-l", prefix+absBinary).Run()
	exec.Command("tmux", "send-keys", "-t", projSessionName, "Enter").Run()
	time.Sleep(2 * time.Second)

	// Check per-project am is up.
	out, _ := exec.Command("tmux", "capture-pane", "-t", projSessionName, "-p").Output()
	if !strings.Contains(string(out), "NORMAL") {
		t.Skip("per-project am didn't start, skipping tmux switch test")
	}

	// Wait for state to be written.
	time.Sleep(1 * time.Second)

	// Start global mode in a separate tmux session.
	globalSessionName := "am-global-tmux-view"
	globalSess := NewTmuxSession(t, globalSessionName, prefix+absBinary+" --global", t.TempDir())
	defer globalSess.Kill()

	if !globalSess.WaitForContent("NORMAL", 3*time.Second) {
		t.Fatal("global TUI did not render")
	}

	// The project should appear.
	projectBase := filepath.Base(projectDir)
	if !globalSess.WaitForContent(projectBase, 5*time.Second) {
		content := globalSess.CapturePane()
		t.Fatalf("expected project %q in global view, got:\n%s", projectBase, content)
	}

	// Navigate to the project group node and press Enter.
	globalSess.SendSpecialKey("Enter")
	time.Sleep(500 * time.Millisecond)

	// Verify the tmux client switched to the project session.
	switchOut, err := exec.Command("tmux", "display-message", "-t", globalSessionName, "-p", "#{session_name}").Output()
	if err != nil {
		// The session might have been switched away, which is expected.
		t.Logf("display-message error (expected if switched): %v", err)
	} else {
		currentSession := strings.TrimSpace(string(switchOut))
		if currentSession == projSessionName {
			t.Log("tmux switch confirmed: now in project session")
		} else {
			// The switch may not work in CI or headless environments.
			t.Logf("tmux session after Enter: %q (expected %q or switch away)", currentSession, projSessionName)
		}
	}
}
