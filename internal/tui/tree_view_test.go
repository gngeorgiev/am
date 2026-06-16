package tui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/model"
)

func TestNodeFormatDefault(t *testing.T) {
	cfg := config.DefaultConfig()
	tree := model.NewTree("/tmp/test")
	tree.AddChild(tree.Root, "my-session", "sid-1", "/tmp/test")

	tv := NewTreeView(tree, cfg)
	tv.SetSize(80, 20)

	output := tv.Render()
	if !strings.Contains(output, "my-session") {
		t.Errorf("expected session name in output, got: %s", output)
	}
}

func TestNodeFormatCustom(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Style.NodeFormat.Default = "{name} [{id}]"
	cfg.Style.NodeFormat.Running = "{name} [{id}] {running}"

	tree := model.NewTree("/tmp/test")
	node, _ := tree.AddChild(tree.Root, "test-sess", "sid-1", "/tmp/test")

	tv := NewTreeView(tree, cfg)
	tv.SetSize(80, 20)
	tv.SetRunning(node.ID, true)
	tv.MarkActive(node.ID)

	output := tv.Render()
	if !strings.Contains(output, "test-sess") {
		t.Errorf("expected session name, got: %s", output)
	}
	if !strings.Contains(output, string(node.ID)) {
		t.Errorf("expected node ID in custom format, got: %s", output)
	}
	if !strings.Contains(output, cfg.Style.ActiveIndicator) {
		t.Errorf("expected running indicator, got: %s", output)
	}
}

func TestDefaultTreeRowsRenderCmuxStyleMetadata(t *testing.T) {
	cfg := config.DefaultConfig()
	tree := model.NewTree("/tmp/project")
	group, _ := tree.AddGroup(tree.Root, "feature-api", "/tmp/project-worktrees/feature-api")
	node, _ := tree.AddChild(group.ID, "agent-task", "sid-1", "/tmp/project-worktrees/feature-api")
	node.NeedsAttention = true
	node.Unread = true
	node.LastEventKind = "waiting for input"
	node.LastEventText = "approve command?"
	node.Tool = model.ToolCodex

	tv := NewTreeView(tree, cfg)
	tv.SetSize(120, 20)

	output := tv.Render()
	if !strings.Contains(output, "feature-api") {
		t.Fatalf("expected group title in output, got: %s", output)
	}
	if !strings.Contains(output, "agent-task") {
		t.Fatalf("expected session title in output, got: %s", output)
	}
	if !strings.Contains(output, "◉● agent-task") {
		t.Fatalf("expected cmux-style attention/unread badges, got: %s", output)
	}
	if !strings.Contains(output, "! attention ·  feature-api ·  feature-api ·  approve command?") {
		t.Fatalf("expected pretty cmux-style status/branch/context/notification metadata, got: %s", output)
	}
}

func TestTreeMetaIconsComeFromConfig(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Style.Icons.Attention = "A"
	cfg.Style.Icons.Branch = "B"
	cfg.Style.Icons.Context = "C"
	cfg.Style.Icons.Notification = "N"
	tree := model.NewTree("/tmp/project")
	group, _ := tree.AddGroup(tree.Root, "feature-api", "/tmp/project-worktrees/feature-api")
	node, _ := tree.AddChild(group.ID, "agent-task", "sid-1", "/tmp/project-worktrees/feature-api")
	node.NeedsAttention = true
	node.LastEventText = "approve command?"

	tv := NewTreeView(tree, cfg)
	tv.SetSize(120, 20)

	output := tv.Render()
	if !strings.Contains(output, "A attention · B feature-api · C feature-api · N approve command?") {
		t.Fatalf("expected metadata to use configured icons, got: %s", output)
	}
}

func TestTreeMetaIconsCanBeDisabled(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Style.Icons = config.IconConfig{}
	tree := model.NewTree("/tmp/project")
	group, _ := tree.AddGroup(tree.Root, "feature-api", "/tmp/project-worktrees/feature-api")
	node, _ := tree.AddChild(group.ID, "agent-task", "sid-1", "/tmp/project-worktrees/feature-api")
	node.NeedsAttention = true
	node.LastEventText = "approve command?"

	tv := NewTreeView(tree, cfg)
	tv.SetSize(120, 20)

	output := tv.Render()
	if !strings.Contains(output, "attention · feature-api · feature-api · approve command?") {
		t.Fatalf("expected metadata to render cleanly without icons, got: %s", output)
	}
	if strings.Contains(output, " attention ·  ") {
		t.Fatalf("expected disabled icons to avoid extra spacing, got: %s", output)
	}
}

func TestDefaultTreeRowsShowUsefulRootSessionMetadata(t *testing.T) {
	cfg := config.DefaultConfig()
	workDir := initTreeViewGitRepo(t, "feature-ui")
	tree := model.NewTree(workDir)
	node, _ := tree.AddChild(tree.Root, "implement-api", "sid-1", workDir)
	node.Tool = model.ToolCodex

	tv := NewTreeView(tree, cfg)
	tv.SetSize(120, 20)
	tv.SetRunning(node.ID, true)

	output := tv.Render()
	if !strings.Contains(output, "implement-api") {
		t.Fatalf("expected session title, got: %s", output)
	}
	if strings.Contains(output, "implement-api ⠋") || strings.Contains(output, "implement-api ⠙") {
		t.Fatalf("expected no animated spinner after title, got: %s", output)
	}
	if strings.Contains(output, cfg.Style.ActiveIndicator+" implement-api") || strings.Contains(output, "implement-api "+cfg.Style.ActiveIndicator) {
		t.Fatalf("expected idle running process to render without active indicator, got: %s", output)
	}
	if !strings.Contains(output, "◌ idle ·  feature-ui ·  "+filepath.Base(workDir)) {
		t.Fatalf("expected idle metadata for quiet running process, got: %s", output)
	}

	tv.MarkActive(node.ID)
	output = tv.Render()
	if !strings.Contains(output, cfg.Style.ActiveIndicator+" implement-api") {
		t.Fatalf("expected active node to show running indicator, got: %s", output)
	}
	if !strings.Contains(output, "implement-api") || !strings.Contains(output, "▶ running ·  feature-ui ·  "+filepath.Base(workDir)) {
		t.Fatalf("expected useful default metadata for root session, got: %s", output)
	}
}

func TestDefaultTreeRowsIncludeRelativeAge(t *testing.T) {
	cfg := config.DefaultConfig()
	tree := model.NewTree("/tmp/test")
	node, _ := tree.AddChild(tree.Root, "aged-session", "sid-1", "/tmp/test")
	node.CreatedAt = time.Now().Add(-2 * time.Hour).Unix()

	tv := NewTreeView(tree, cfg)
	tv.SetSize(120, 20)

	output := tv.Render()
	if !strings.Contains(output, "aged-session") {
		t.Fatalf("expected session title, got: %s", output)
	}
	if !strings.Contains(output, " · 2h") {
		t.Fatalf("expected default metadata row to include relative age, got: %s", output)
	}
}

func TestTreeRowsExposeLastEventAge(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Style.TreeRows = []config.TreeRowConfig{
		{Format: "{label} age={age} event={last_event_age}"},
	}
	tree := model.NewTree("/tmp/test")
	node, _ := tree.AddChild(tree.Root, "eventful", "sid-1", "/tmp/test")
	node.CreatedAt = time.Now().Add(-3 * time.Hour).Unix()
	node.LastEventAt = time.Now().Add(-4 * time.Minute).Unix()

	tv := NewTreeView(tree, cfg)
	tv.SetSize(120, 20)

	output := tv.Render()
	if !strings.Contains(output, "eventful age=3h event=4m") {
		t.Fatalf("expected age variables in tree row, got: %s", output)
	}
}

func TestRelativeAge(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	tests := []struct {
		name string
		at   time.Time
		want string
	}{
		{"zero", time.Unix(0, 0), ""},
		{"future", now.Add(time.Minute), "now"},
		{"seconds", now.Add(-45 * time.Second), "now"},
		{"minutes", now.Add(-12 * time.Minute), "12m"},
		{"hours", now.Add(-5 * time.Hour), "5h"},
		{"days", now.Add(-3 * 24 * time.Hour), "3d"},
		{"weeks", now.Add(-14 * 24 * time.Hour), "2w"},
		{"months", now.Add(-90 * 24 * time.Hour), "3mo"},
		{"years", now.Add(-730 * 24 * time.Hour), "2y"},
	}
	for _, tt := range tests {
		got := relativeAge(tt.at.Unix(), now)
		if got != tt.want {
			t.Fatalf("%s: expected %q, got %q", tt.name, tt.want, got)
		}
	}
}

func TestGitBranchForDisplayEmptyOutsideGit(t *testing.T) {
	if got := gitBranchForDisplay(t.TempDir()); got != "" {
		t.Fatalf("expected no display branch outside git repo, got %q", got)
	}
}

func initTreeViewGitRepo(t *testing.T, branch string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir := t.TempDir()
	runGit(t, dir, "init", "-q", "-b", branch)
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("test\n"), 0o644); err != nil {
		t.Fatalf("write readme: %v", err)
	}
	runGit(t, dir, "add", "README.md")
	runGit(t, dir, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-q", "-m", "init")
	return dir
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
}

func TestTreeRowsRenderMetadata(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Style.TreeRows = []config.TreeRowConfig{
		{Format: "{shortcut}{tree_prefix}{expand}{label}"},
		{Format: "{indent}{status} {type} {tool}/{provider} {branch} {workdir_base} children={children_count} depth={depth}"},
	}

	tree := model.NewTree("/tmp/project")
	group, _ := tree.AddGroup(tree.Root, "feature-api", "/tmp/project-worktrees/feature-api")
	node, _ := tree.AddChild(group.ID, "implement-api", "sid-1", "/tmp/project-worktrees/feature-api")
	node.Tool = model.ToolCodex

	tv := NewTreeView(tree, cfg)
	tv.SetSize(160, 20)
	tv.SetRunning(node.ID, true)
	tv.MarkActive(node.ID)

	output := tv.Render()
	if !strings.Contains(output, "implement-api") {
		t.Fatalf("expected session label, got: %s", output)
	}
	if !strings.Contains(output, "running session codex/codex feature-api feature-api children=0 depth=1") {
		t.Fatalf("expected expanded metadata row, got: %s", output)
	}
	if !strings.Contains(output, "group group") {
		t.Fatalf("expected group metadata row, got: %s", output)
	}
}

func TestTreeRowsQueueStatus(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Style.TreeRows = []config.TreeRowConfig{
		{Format: "{label} {status} {queued}"},
	}

	tree := model.NewTree("/tmp/test")
	node, _ := tree.AddChild(tree.Root, "queued-session", "sid-1", "/tmp/test")

	tv := NewTreeView(tree, cfg)
	tv.SetSize(80, 20)
	tv.SetQueued(node.ID, true)

	output := tv.Render()
	if !strings.Contains(output, "queued-session queued queued") {
		t.Fatalf("expected queued metadata in output, got: %s", output)
	}
}

func TestTreeRowsUnreadAndAttentionBadges(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Style.UnreadIndicator = "U"
	cfg.Style.AttentionIndicator = "A"
	cfg.Style.TreeRows = []config.TreeRowConfig{
		{Format: "{badges}{label} {status} {unread} {attention} {last_event_kind}"},
	}

	tree := model.NewTree("/tmp/test")
	node, _ := tree.AddChild(tree.Root, "needs-review", "sid-1", "/tmp/test")
	node.Unread = true
	node.NeedsAttention = true
	node.LastEventKind = "attention"

	tv := NewTreeView(tree, cfg)
	tv.SetSize(80, 20)

	output := tv.Render()
	if !strings.Contains(output, "AU needs-review attention U A attention") {
		t.Fatalf("expected unread/attention badges in output, got: %s", output)
	}
}

func TestTreeRowsPinAndManualGroupMetadata(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Style.PinIndicator = "^"
	cfg.Style.TreeRows = []config.TreeRowConfig{
		{Format: "{pin}{label} {pinned} {manual_group} {type}"},
	}

	tree := model.NewTree("/tmp/test")
	group, _ := tree.AddManualGroup(tree.Root, "Inbox", "/tmp/test")
	group.Pinned = true

	tv := NewTreeView(tree, cfg)
	tv.SetSize(80, 20)

	output := tv.Render()
	if !strings.Contains(output, "^ Inbox pinned manual manual_group") {
		t.Fatalf("expected pin/manual metadata in output, got: %s", output)
	}
}

func TestSetCursorRowWithMultiRowNodes(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Style.TreeRows = []config.TreeRowConfig{
		{Format: "{label}"},
		{Format: "{indent}{status}"},
	}

	tree := model.NewTree("/tmp/test")
	first, _ := tree.AddChild(tree.Root, "first", "sid-1", "/tmp/test")
	second, _ := tree.AddChild(tree.Root, "second", "sid-2", "/tmp/test")

	tv := NewTreeView(tree, cfg)
	tv.SetSize(80, 20)

	if !tv.SetCursorRow(1) {
		t.Fatal("expected row 1 to select first node's second rendered row")
	}
	if got := tv.CursorNodeID(); got != first.ID {
		t.Fatalf("expected first node from row 1, got %q", got)
	}
	if !tv.SetCursorRow(2) {
		t.Fatal("expected row 2 to select second node's first rendered row")
	}
	if got := tv.CursorNodeID(); got != second.ID {
		t.Fatalf("expected second node from row 2, got %q", got)
	}
}

func TestProviderRunningIndicators(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Style.NodeFormat.Running = "{name} {running}"
	tree := model.NewTree("/tmp/test")
	claudeNode, _ := tree.AddChild(tree.Root, "claude-sess", "claude-id", "/tmp/test")
	claudeNode.Tool = model.ToolClaude
	codexNode, _ := tree.AddChild(tree.Root, "codex-sess", "codex-id", "/tmp/test")
	codexNode.Tool = model.ToolCodex
	openCodeNode, _ := tree.AddChild(tree.Root, "opencode-sess", "opencode-id", "/tmp/test")
	openCodeNode.Tool = model.ToolOpenCode

	tv := NewTreeView(tree, cfg)
	tv.SetSize(100, 20)
	tv.SetRunning(claudeNode.ID, true)
	tv.SetRunning(codexNode.ID, true)
	tv.SetRunning(openCodeNode.ID, true)
	tv.MarkActive(claudeNode.ID)
	tv.MarkActive(codexNode.ID)
	tv.MarkActive(openCodeNode.ID)

	output := tv.Render()
	beforeAdvance := output
	if !strings.Contains(output, "claude-sess "+cfg.Style.ActiveIndicator) {
		t.Fatalf("expected Claude to use static running indicator, got: %s", output)
	}
	if !strings.Contains(output, "codex-sess "+cfg.Style.ActiveIndicator) {
		t.Fatalf("expected Codex to use static running indicator, got: %s", output)
	}
	if !strings.Contains(output, "opencode-sess "+cfg.Style.ActiveIndicator) {
		t.Fatalf("expected OpenCode to use static running indicator, got: %s", output)
	}

	tv.AdvanceProgress()
	output = tv.Render()
	if output != beforeAdvance {
		t.Fatalf("expected provider indicators to remain static after advancing progress, before=%q after=%q", beforeAdvance, output)
	}
}

func TestTreeRowsUseHarnessStatus(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Style.NodeFormat.Running = "{running} {name}"
	tree := model.NewTree("/tmp/test")
	node, _ := tree.AddChild(tree.Root, "codex-sess", "codex-id", "/tmp/test")
	node.Tool = model.ToolCodex

	tv := NewTreeView(tree, cfg)
	tv.SetSize(100, 20)
	tv.SetHarnessStatus(node.ID, "idle")
	output := tv.Render()
	if !strings.Contains(output, "◌ idle") {
		t.Fatalf("expected idle status metadata, got: %s", output)
	}
	if strings.Contains(output, cfg.Style.ActiveIndicator+" codex-sess") {
		t.Fatalf("expected idle status not to render active indicator, got: %s", output)
	}

	tv.SetHarnessStatus(node.ID, "active")
	output = tv.Render()
	if !strings.Contains(output, cfg.Style.ActiveIndicator+" codex-sess") || !strings.Contains(output, "▶ running") {
		t.Fatalf("expected active status to render running indicator and metadata, got: %s", output)
	}

	tv.SetHarnessStatus(node.ID, "stopped")
	output = tv.Render()
	if !strings.Contains(output, "■ stopped") {
		t.Fatalf("expected stopped status metadata, got: %s", output)
	}
}

func TestRootHidden(t *testing.T) {
	cfg := config.DefaultConfig()
	tree := model.NewTree("/tmp/test")
	tv := NewTreeView(tree, cfg)
	tv.SetSize(80, 20)

	output := tv.Render()
	// Root node should be hidden; with no children, tree shows empty state
	if !strings.Contains(output, "No sessions") {
		t.Errorf("expected 'No sessions' when only root exists, got: %s", output)
	}
	if strings.Contains(output, "Root") {
		t.Errorf("root node should be hidden, got: %s", output)
	}
}

func TestToggle(t *testing.T) {
	cfg := config.DefaultConfig()
	tree := model.NewTree("/tmp/test")
	group, _ := tree.AddChild(tree.Root, "group", "sid-g", "/tmp/test")
	tree.AddChild(group.ID, "child", "sid-c", "/tmp/test")

	tv := NewTreeView(tree, cfg)
	tv.SetSize(80, 20)

	// Cursor starts on "group" (first visible node, root is hidden).
	// Initially expanded — child should be visible.
	output := tv.Render()
	if !strings.Contains(output, "child") {
		t.Fatalf("expected child visible before toggle, got: %s", output)
	}

	// Toggle should collapse.
	tv.Toggle()
	output = tv.Render()
	if strings.Contains(output, "child") {
		t.Fatalf("expected child hidden after first toggle, got: %s", output)
	}

	// Toggle again should expand.
	tv.Toggle()
	output = tv.Render()
	if !strings.Contains(output, "child") {
		t.Fatalf("expected child visible after second toggle, got: %s", output)
	}
}

func TestToggleLeafNodeIsNoop(t *testing.T) {
	cfg := config.DefaultConfig()
	tree := model.NewTree("/tmp/test")
	// Create a parent with a child leaf node.
	group, _ := tree.AddChild(tree.Root, "group", "sid-g", "/tmp/test")
	tree.AddChild(group.ID, "leaf", "sid-l", "/tmp/test")

	tv := NewTreeView(tree, cfg)
	tv.SetSize(80, 20)

	// Move cursor to the leaf node (index 1, after "group").
	tv.MoveDown()
	cursorBefore := tv.cursor
	cursorNodeBefore := tv.CursorNodeID()

	// Toggle on a leaf should be a no-op — cursor should not move.
	tv.Toggle()

	if tv.cursor != cursorBefore {
		t.Errorf("expected cursor to stay at %d after toggle on leaf, got %d", cursorBefore, tv.cursor)
	}
	if tv.CursorNodeID() != cursorNodeBefore {
		t.Errorf("expected cursor node to remain %q after toggle on leaf, got %q", cursorNodeBefore, tv.CursorNodeID())
	}
}

func TestWorktreeGroupNotStyledAsProject(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Style.NodeFormat.Group = "group:{name}"
	cfg.Style.NodeFormat.Project = "project:{name}"
	tree := model.NewTree("/tmp/test")
	tree.AddGroup(tree.Root, "my-branch", "/tmp/test-my-branch")

	// Single-project mode: globalMode is false (default).
	tv := NewTreeView(tree, cfg)
	tv.SetSize(80, 20)

	output := tv.Render()
	// Should use Group format, not Project format.
	if strings.Contains(output, "project:") {
		t.Errorf("worktree group should not use project format in single-project mode, got: %s", output)
	}
	if !strings.Contains(output, "group:my-branch") {
		t.Errorf("worktree group should use group format, got: %s", output)
	}
}

func TestProjectGroupStyledInGlobalMode(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Style.NodeFormat.Group = "group:{name}"
	cfg.Style.NodeFormat.Project = "project:{name}"
	tree := model.NewTree("/tmp/test")
	tree.AddGroup(tree.Root, "project-a", "/tmp/project-a")

	tv := NewTreeView(tree, cfg)
	tv.globalMode = true
	tv.SetSize(80, 20)

	output := tv.Render()
	// Global mode: depth-0 groups should use Project format.
	if !strings.Contains(output, "project:project-a") {
		t.Errorf("depth-0 group in global mode should use project format, got: %s", output)
	}
}

func TestRootHiddenWithChildren(t *testing.T) {
	cfg := config.DefaultConfig()
	tree := model.NewTree("/tmp/test")
	tree.AddChild(tree.Root, "child-1", "sid-1", "/tmp/test")
	tree.AddChild(tree.Root, "child-2", "sid-2", "/tmp/test")

	tv := NewTreeView(tree, cfg)
	tv.SetSize(80, 20)

	output := tv.Render()
	// Children should appear at top level without root
	if strings.Contains(output, "Root") {
		t.Errorf("root node should be hidden, got: %s", output)
	}
	if !strings.Contains(output, "child-1") {
		t.Errorf("expected child-1 in output, got: %s", output)
	}
	if !strings.Contains(output, "child-2") {
		t.Errorf("expected child-2 in output, got: %s", output)
	}
}
