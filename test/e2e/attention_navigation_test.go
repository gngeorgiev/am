package e2e

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/gngeorgiev/am/internal/model"
)

func TestNextAttentionNavigation(t *testing.T) {
	t.Parallel()
	RequireTmux(t)
	binary := RequireBinary(t)

	projectDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	absBinary, _ := filepath.Abs(binary)

	tree := model.NewTree(projectDir)
	active, _ := tree.AddChild(tree.Root, "active-session", "sid-active", projectDir)
	attention, _ := tree.AddChild(tree.Root, "needs-attention", "sid-attention", projectDir)
	attention.NeedsAttention = true
	attention.Unread = true
	attention.LastEventKind = "attention"
	attention.LastEventText = "permission required"
	tree.SetActive(active.ID)
	writeStateTree(t, configDir, projectDir, tree)

	sess := NewTmuxSession(t, "am-next-attention", envPrefix(configDir)+absBinary, projectDir)
	defer sess.Kill()

	if !sess.WaitForContent("active-session", 5*time.Second) {
		t.Fatalf("TUI did not start on active session, got:\n%s", sess.CapturePane())
	}
	sess.SendKeys("a")
	if !sess.WaitForContent("needs-attention  k/j:nav", 5*time.Second) {
		t.Fatalf("expected next attention action to focus needs-attention, got:\n%s", sess.CapturePane())
	}
}
