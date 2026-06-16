package e2e

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gngeorgiev/am/internal/model"
)

func TestGroupMarkReadClearsDescendantBadges(t *testing.T) {
	t.Parallel()
	RequireTmux(t)
	binary := RequireBinary(t)

	projectDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	absBinary, _ := filepath.Abs(binary)

	tree := model.NewTree(projectDir)
	group, _ := tree.AddManualGroup(tree.Root, "Inbox", projectDir)
	first, _ := tree.AddChild(group.ID, "first-needs-attention", "sid-first", projectDir)
	second, _ := tree.AddChild(group.ID, "second-needs-attention", "sid-second", projectDir)
	for _, node := range []*model.TreeNode{first, second} {
		node.NeedsAttention = true
		node.Unread = true
		node.LastEventKind = "attention"
		node.LastEventText = "permission required"
	}
	tree.SetActive(first.ID)
	writeStateTree(t, configDir, projectDir, tree)

	sess := NewTmuxSession(t, "am-group-mark-read", envPrefix(configDir)+absBinary, projectDir)
	defer sess.Kill()

	if !sess.WaitForContent("◉● first-needs-attention", 5*time.Second) {
		t.Fatalf("expected descendant attention badges before mark-read, got:\n%s", sess.CapturePane())
	}
	sess.SendKeys("u")
	time.Sleep(300 * time.Millisecond)
	content := sess.CapturePane()
	if strings.Contains(content, "◉● first-needs-attention") || strings.Contains(content, "◉● second-needs-attention") {
		t.Fatalf("expected group mark-read to clear descendant badges, got:\n%s", content)
	}
	if !strings.Contains(content, "first-needs-attention") || !strings.Contains(content, "second-needs-attention") {
		t.Fatalf("expected descendant sessions to remain visible, got:\n%s", content)
	}
}
