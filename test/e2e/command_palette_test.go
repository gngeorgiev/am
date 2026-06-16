package e2e

import (
	"path/filepath"
	"testing"
	"time"
)

func TestCommandPaletteCreatesGroup(t *testing.T) {
	t.Parallel()
	RequireTmux(t)
	binary := RequireBinary(t)

	projectDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	absBinary, _ := filepath.Abs(binary)

	sess := NewTmuxSession(t, "am-command-palette", envPrefix(configDir)+absBinary, projectDir)
	defer sess.Kill()

	if !sess.WaitForContent("NORMAL", 5*time.Second) {
		t.Fatalf("TUI did not render before palette test, got:\n%s", sess.CapturePane())
	}

	sess.SendSpecialKey("C-p")
	if !sess.WaitForContent("Command Palette", 3*time.Second) {
		t.Fatalf("expected command palette to open, got:\n%s", sess.CapturePane())
	}

	sess.SendKeys("new group")
	if !sess.WaitForContent("New group", 3*time.Second) {
		t.Fatalf("expected filtered New group command, got:\n%s", sess.CapturePane())
	}
	sess.SendSpecialKey("Enter")
	if !sess.WaitForContent("New group", 3*time.Second) {
		t.Fatalf("expected New group dialog after palette enter, got:\n%s", sess.CapturePane())
	}

	sess.SendKeys("PaletteGroup")
	sess.SendSpecialKey("Enter")
	if !sess.WaitForContent("PaletteGroup", 3*time.Second) {
		t.Fatalf("expected palette-created group in tree, got:\n%s", sess.CapturePane())
	}
}
