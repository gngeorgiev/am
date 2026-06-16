package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gngeorgiev/am/internal/codex"
	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/pty"
)

func TestDetectClaudeSessionID(t *testing.T) {
	// Create a fake Claude project dir with session files
	tmpDir := t.TempDir()
	projectDir := filepath.Join(tmpDir, ".claude", "projects", "-tmp-test")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create two session files with different mod times
	oldFile := filepath.Join(projectDir, "old-session-id.jsonl")
	newFile := filepath.Join(projectDir, "new-session-id.jsonl")
	os.WriteFile(oldFile, []byte("old"), 0o644)
	time.Sleep(50 * time.Millisecond)
	os.WriteFile(newFile, []byte("new"), 0o644)

	// Also create a non-session file (directory, no .jsonl)
	os.Mkdir(filepath.Join(projectDir, "memory"), 0o755)
	os.WriteFile(filepath.Join(projectDir, "other.txt"), []byte("x"), 0o644)

	// Override home dir by using claudeProjectDir's logic directly
	// We test detectClaudeSessionID by pointing it at our tmpDir
	result := detectSessionIDFromDir(projectDir)
	if result != "new-session-id" {
		t.Errorf("expected 'new-session-id', got %q", result)
	}
}

func legacyCodexConfig() *config.Config {
	cfg := config.DefaultConfig()
	h := cfg.Harnesses[model.ToolCodex]
	h.Provider = model.ProviderCodex
	h.Command = "codex"
	cfg.Harnesses[model.ToolCodex] = h
	return cfg
}

func TestDetectClaudeSessionID_Empty(t *testing.T) {
	tmpDir := t.TempDir()
	result := detectSessionIDFromDir(tmpDir)
	if result != "" {
		t.Errorf("expected empty string for dir with no .jsonl files, got %q", result)
	}
}

func TestDetectClaudeSessionID_NonExistent(t *testing.T) {
	result := detectSessionIDFromDir("/nonexistent/path")
	if result != "" {
		t.Errorf("expected empty string for non-existent dir, got %q", result)
	}
}

func TestClaudeProjectDir(t *testing.T) {
	dir := claudeProjectDir("/Users/foo/bar")
	if dir == "" {
		t.Fatal("expected non-empty dir")
	}
	// Should contain the dash-separated path component
	if !strings.Contains(dir, "-Users-foo-bar") {
		t.Errorf("expected dir to contain '-Users-foo-bar', got %q", dir)
	}
	if !strings.Contains(dir, ".claude/projects") {
		t.Errorf("expected dir to contain '.claude/projects', got %q", dir)
	}
}

func TestDetectSessionIDFromDir_IgnoresDirectories(t *testing.T) {
	tmpDir := t.TempDir()
	// Create a directory with .jsonl suffix — should be ignored
	os.Mkdir(filepath.Join(tmpDir, "fake.jsonl"), 0o755)
	result := detectSessionIDFromDir(tmpDir)
	if result != "" {
		t.Errorf("expected empty string when only dirs exist, got %q", result)
	}
}

func TestDetectSessionIDFromDir_IgnoresNonJsonl(t *testing.T) {
	tmpDir := t.TempDir()
	os.WriteFile(filepath.Join(tmpDir, "notes.txt"), []byte("hello"), 0o644)
	os.WriteFile(filepath.Join(tmpDir, "data.json"), []byte("{}"), 0o644)
	result := detectSessionIDFromDir(tmpDir)
	if result != "" {
		t.Errorf("expected empty string for non-jsonl files, got %q", result)
	}
}

func TestSessionWatcherPendingIDs(t *testing.T) {
	sw := &sessionWatcher{
		stopCh:     make(chan struct{}),
		pendingIDs: make(map[string]bool),
	}

	// Initially, nothing pending
	ids := sw.PendingIDs()
	if len(ids) != 0 {
		t.Errorf("expected no pending IDs, got %v", ids)
	}

	// Simulate a change
	sw.mu.Lock()
	sw.pendingIDs["new-id-123"] = true
	sw.mu.Unlock()

	// First read should see the change
	ids = sw.PendingIDs()
	if len(ids) != 1 || ids[0] != "new-id-123" {
		t.Errorf("expected [new-id-123], got %v", ids)
	}

	// Second read should be empty (cleared)
	ids = sw.PendingIDs()
	if len(ids) != 0 {
		t.Errorf("expected empty after second read, got %v", ids)
	}
}

func TestSessionWatcherPendingIDs_MultipleUpdates(t *testing.T) {
	sw := &sessionWatcher{
		stopCh:     make(chan struct{}),
		pendingIDs: make(map[string]bool),
	}

	// Simulate multiple rapid changes — all should be seen
	sw.mu.Lock()
	sw.pendingIDs["first"] = true
	sw.mu.Unlock()

	sw.mu.Lock()
	sw.pendingIDs["second"] = true
	sw.mu.Unlock()

	ids := sw.PendingIDs()
	if len(ids) != 2 {
		t.Fatalf("expected 2 pending IDs, got %d: %v", len(ids), ids)
	}
	idSet := make(map[string]bool)
	for _, id := range ids {
		idSet[id] = true
	}
	if !idSet["first"] || !idSet["second"] {
		t.Errorf("expected both 'first' and 'second', got %v", ids)
	}
}

func TestSyncSessionIDs_DoesNotCorruptStoppedSessions(t *testing.T) {
	// Simulate two sessions: one running with a missing file, one stopped.
	// Only the running session with the missing file should be updated.
	tmpDir := t.TempDir()
	claudeBaseDir = tmpDir
	t.Cleanup(func() { claudeBaseDir = "" })

	projectDir := claudeProjectDir("/tmp/test")
	os.MkdirAll(projectDir, 0o755)

	// Create a .jsonl file for session-A (the stopped session's file exists)
	os.WriteFile(filepath.Join(projectDir, "session-A.jsonl"), []byte("data"), 0o644)

	tree := model.NewTree("/tmp/test")
	nodeA, _ := tree.AddChild("root", "stopped", "session-A", "/tmp/test")
	nodeA.HasHistory = true
	nodeB, _ := tree.AddChild("root", "running", "session-B", "/tmp/test")
	nodeB.HasHistory = true

	mgr := pty.NewManager()
	// Only nodeB is "running" — launch a trivial process
	mgr.Launch(nodeB.ID, 80, 24, "sleep", []string{"10"}, "/tmp", nil)
	defer mgr.CloseAll()

	sw := &sessionWatcher{
		stopCh:     make(chan struct{}),
		pendingIDs: make(map[string]bool),
	}
	sw.pendingIDs["session-NEW"] = true

	app := &App{
		tree:           tree,
		sessionWatcher: sw,
		ptyManager:     mgr,
	}

	app.syncSessionIDs()

	// nodeA (stopped) should keep its original ID
	if nodeA.SessionID != "session-A" {
		t.Errorf("stopped session ID was corrupted: expected 'session-A', got %q", nodeA.SessionID)
	}

	// nodeB (running, file missing) should be updated
	if nodeB.SessionID != "session-NEW" {
		t.Errorf("running session with missing file should be updated: expected 'session-NEW', got %q", nodeB.SessionID)
	}
}

func TestSyncSessionIDs_KeepsRunningSessionWithExistingFile(t *testing.T) {
	// A running session whose .jsonl file exists should NOT be updated.
	tmpDir := t.TempDir()
	claudeBaseDir = tmpDir
	t.Cleanup(func() { claudeBaseDir = "" })

	projectDir := claudeProjectDir("/tmp/test")
	os.MkdirAll(projectDir, 0o755)

	// Create the file for the running session
	os.WriteFile(filepath.Join(projectDir, "session-A.jsonl"), []byte("data"), 0o644)

	tree := model.NewTree("/tmp/test")
	nodeA, _ := tree.AddChild("root", "running", "session-A", "/tmp/test")
	nodeA.HasHistory = true

	mgr := pty.NewManager()
	mgr.Launch(nodeA.ID, 80, 24, "sleep", []string{"10"}, "/tmp", nil)
	defer mgr.CloseAll()

	sw := &sessionWatcher{
		stopCh:     make(chan struct{}),
		pendingIDs: make(map[string]bool),
	}
	sw.pendingIDs["session-OTHER"] = true

	app := &App{
		tree:           tree,
		sessionWatcher: sw,
		ptyManager:     mgr,
	}

	app.syncSessionIDs()

	// nodeA (running, but file exists) should keep its original ID
	if nodeA.SessionID != "session-A" {
		t.Errorf("running session with existing file was corrupted: expected 'session-A', got %q", nodeA.SessionID)
	}
}

func TestSyncSessionIDs_NoDuplicateAssignment(t *testing.T) {
	// Two running sessions with missing files, but only one new ID available.
	// Only one session should be updated; the other keeps its old ID.
	tmpDir := t.TempDir()
	claudeBaseDir = tmpDir
	t.Cleanup(func() { claudeBaseDir = "" })

	projectDir := claudeProjectDir("/tmp/test")
	os.MkdirAll(projectDir, 0o755)

	tree := model.NewTree("/tmp/test")
	nodeA, _ := tree.AddChild("root", "session-A", "sid-A", "/tmp/test")
	nodeA.HasHistory = true
	nodeB, _ := tree.AddChild("root", "session-B", "sid-B", "/tmp/test")
	nodeB.HasHistory = true

	mgr := pty.NewManager()
	mgr.Launch(nodeA.ID, 80, 24, "sleep", []string{"10"}, "/tmp", nil)
	mgr.Launch(nodeB.ID, 80, 24, "sleep", []string{"10"}, "/tmp", nil)
	defer mgr.CloseAll()

	sw := &sessionWatcher{
		stopCh:     make(chan struct{}),
		pendingIDs: make(map[string]bool),
	}
	// Only one new ID available
	sw.pendingIDs["sid-NEW"] = true

	app := &App{
		tree:           tree,
		sessionWatcher: sw,
		ptyManager:     mgr,
	}

	app.syncSessionIDs()

	// Exactly one session should have sid-NEW, the other should keep its old ID.
	aUpdated := nodeA.SessionID == "sid-NEW"
	bUpdated := nodeB.SessionID == "sid-NEW"

	if aUpdated && bUpdated {
		t.Fatal("both sessions got the same new ID — duplicate assignment bug")
	}
	if !aUpdated && !bUpdated {
		t.Fatal("neither session was updated")
	}
}

func TestSyncSessionIDs_TwoSessionsTwoIDs(t *testing.T) {
	// Two running sessions with missing files, two new IDs available.
	// Each session should get a different ID.
	tmpDir := t.TempDir()
	claudeBaseDir = tmpDir
	t.Cleanup(func() { claudeBaseDir = "" })

	projectDir := claudeProjectDir("/tmp/test")
	os.MkdirAll(projectDir, 0o755)

	tree := model.NewTree("/tmp/test")
	nodeA, _ := tree.AddChild("root", "session-A", "sid-A", "/tmp/test")
	nodeA.HasHistory = true
	nodeB, _ := tree.AddChild("root", "session-B", "sid-B", "/tmp/test")
	nodeB.HasHistory = true

	mgr := pty.NewManager()
	mgr.Launch(nodeA.ID, 80, 24, "sleep", []string{"10"}, "/tmp", nil)
	mgr.Launch(nodeB.ID, 80, 24, "sleep", []string{"10"}, "/tmp", nil)
	defer mgr.CloseAll()

	sw := &sessionWatcher{
		stopCh:     make(chan struct{}),
		pendingIDs: make(map[string]bool),
	}
	sw.pendingIDs["sid-NEW-1"] = true
	sw.pendingIDs["sid-NEW-2"] = true

	app := &App{
		tree:           tree,
		sessionWatcher: sw,
		ptyManager:     mgr,
	}

	app.syncSessionIDs()

	// Both should be updated with different IDs.
	if nodeA.SessionID == nodeB.SessionID {
		t.Fatalf("both sessions got the same ID %q — duplicate assignment", nodeA.SessionID)
	}
	validIDs := map[string]bool{"sid-NEW-1": true, "sid-NEW-2": true}
	if !validIDs[nodeA.SessionID] {
		t.Errorf("nodeA got unexpected session ID %q", nodeA.SessionID)
	}
	if !validIDs[nodeB.SessionID] {
		t.Errorf("nodeB got unexpected session ID %q", nodeB.SessionID)
	}
}

func TestSyncClaudeSessionIDs_WorktreeUsesOwnDir(t *testing.T) {
	// A session inside a worktree group should check for its session file
	// in the worktree's Claude project dir, not the root's.
	tmpDir := t.TempDir()
	claudeBaseDir = tmpDir
	t.Cleanup(func() { claudeBaseDir = "" })

	// Root project dir and worktree project dir.
	rootClaudeDir := claudeProjectDir("/tmp/test")
	wtClaudeDir := claudeProjectDir("/tmp/test-branch")
	os.MkdirAll(rootClaudeDir, 0o755)
	os.MkdirAll(wtClaudeDir, 0o755)

	// The worktree session file does NOT exist (Claude assigned a new ID).
	// A new session file was created in the worktree dir.
	os.WriteFile(filepath.Join(wtClaudeDir, "new-wt-session.jsonl"), []byte("data"), 0o644)

	tree := model.NewTree("/tmp/test")
	group, _ := tree.AddGroup("root", "branch", "/tmp/test-branch")
	wtNode, _ := tree.AddChild(group.ID, "wt-session", "old-wt-session", "/tmp/test-branch")
	wtNode.HasHistory = true

	mgr := pty.NewManager()
	mgr.Launch(wtNode.ID, 80, 24, "sleep", []string{"10"}, "/tmp", nil)
	defer mgr.CloseAll()

	sw := &sessionWatcher{
		stopCh:     make(chan struct{}),
		pendingIDs: make(map[string]bool),
	}
	sw.pendingIDs["new-wt-session"] = true

	app := &App{
		tree:           tree,
		sessionWatcher: sw,
		ptyManager:     mgr,
	}

	app.syncClaudeSessionIDs()

	// The worktree session should be updated with the new ID.
	if wtNode.SessionID != "new-wt-session" {
		t.Errorf("worktree session should be updated: expected 'new-wt-session', got %q", wtNode.SessionID)
	}
}

func TestSessionWatcherAddDir(t *testing.T) {
	// Verify that AddDir creates the Claude project directory and doesn't panic.
	tmpDir := t.TempDir()
	claudeBaseDir = tmpDir
	t.Cleanup(func() { claudeBaseDir = "" })

	sw := newSessionWatcher("/tmp/test")
	if sw == nil {
		t.Fatal("expected non-nil session watcher")
	}
	defer sw.Close()

	// AddDir should create the directory for the worktree.
	worktreeDir := "/tmp/test-branch"
	sw.AddDir(worktreeDir)

	// Verify the Claude project directory was created.
	expectedDir := claudeProjectDir(worktreeDir)
	if _, err := os.Stat(expectedDir); err != nil {
		t.Fatalf("expected AddDir to create %q, got error: %v", expectedDir, err)
	}
}

func TestSessionWatcherAddDir_DetectsChanges(t *testing.T) {
	// Verify that after AddDir, writes to the worktree dir produce pending IDs.
	tmpDir := t.TempDir()
	claudeBaseDir = tmpDir
	t.Cleanup(func() { claudeBaseDir = "" })

	sw := newSessionWatcher("/tmp/test")
	if sw == nil {
		t.Fatal("expected non-nil session watcher")
	}
	defer sw.Close()

	// Watch a second directory (worktree).
	worktreeDir := "/tmp/test-branch"
	sw.AddDir(worktreeDir)

	// Write a session file in the worktree dir.
	wtClaudeDir := claudeProjectDir(worktreeDir)
	os.WriteFile(filepath.Join(wtClaudeDir, "wt-session.jsonl"), []byte("data"), 0o644)

	// Give the watcher time to detect the event.
	time.Sleep(200 * time.Millisecond)

	ids := sw.PendingIDs()
	found := false
	for _, id := range ids {
		if id == "wt-session" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected 'wt-session' in pending IDs after AddDir, got %v", ids)
	}
}

func TestSyncClaudeSessionIDs_WorktreeDoesNotCheckRootDir(t *testing.T) {
	// A worktree session whose file does NOT exist in the worktree's Claude dir
	// should be updated, even if a file with the same name exists in the root dir.
	// This verifies per-node WorkDir checking.
	tmpDir := t.TempDir()
	claudeBaseDir = tmpDir
	t.Cleanup(func() { claudeBaseDir = "" })

	rootClaudeDir := claudeProjectDir("/tmp/test")
	wtClaudeDir := claudeProjectDir("/tmp/test-branch")
	os.MkdirAll(rootClaudeDir, 0o755)
	os.MkdirAll(wtClaudeDir, 0o755)

	// Create the session file in ROOT dir but NOT in worktree dir.
	// If the code incorrectly checks root's dir, it would find the file and skip the update.
	os.WriteFile(filepath.Join(rootClaudeDir, "wt-session-id.jsonl"), []byte("data"), 0o644)

	tree := model.NewTree("/tmp/test")
	group, _ := tree.AddGroup("root", "branch", "/tmp/test-branch")
	wtNode, _ := tree.AddChild(group.ID, "wt-sess", "wt-session-id", "/tmp/test-branch")
	wtNode.HasHistory = true

	mgr := pty.NewManager()
	mgr.Launch(wtNode.ID, 80, 24, "sleep", []string{"10"}, "/tmp", nil)
	defer mgr.CloseAll()

	sw := &sessionWatcher{
		stopCh:     make(chan struct{}),
		pendingIDs: make(map[string]bool),
	}
	sw.pendingIDs["new-wt-session"] = true

	app := &App{
		tree:           tree,
		sessionWatcher: sw,
		ptyManager:     mgr,
	}

	app.syncClaudeSessionIDs()

	// The worktree session should be updated because its file is missing from
	// the worktree's Claude dir (even though it exists in root's dir).
	if wtNode.SessionID != "new-wt-session" {
		t.Errorf("worktree session should check its own dir, not root's: expected 'new-wt-session', got %q", wtNode.SessionID)
	}
}

func TestSessionWatcherAddDir_EmptyBaseDir(t *testing.T) {
	// When claudeBaseDir is empty and UserHomeDir would normally work, AddDir
	// should still succeed. But if claudeProjectDir returns "", it's a no-op.
	tmpDir := t.TempDir()
	claudeBaseDir = tmpDir
	t.Cleanup(func() { claudeBaseDir = "" })

	sw := newSessionWatcher("/tmp/test")
	if sw == nil {
		t.Fatal("expected non-nil session watcher")
	}
	defer sw.Close()

	// Temporarily set claudeBaseDir to empty so claudeProjectDir falls back
	// to the user's home. But we restore it immediately to avoid side effects.
	// Instead, verify AddDir handles multiple calls gracefully.
	sw.AddDir("/tmp/another-project")
	sw.AddDir("/tmp/yet-another")

	// Verify no panic and the directories were created.
	dir1 := claudeProjectDir("/tmp/another-project")
	dir2 := claudeProjectDir("/tmp/yet-another")
	if _, err := os.Stat(dir1); err != nil {
		t.Fatalf("expected dir %q to exist: %v", dir1, err)
	}
	if _, err := os.Stat(dir2); err != nil {
		t.Fatalf("expected dir %q to exist: %v", dir2, err)
	}
}

func TestSessionWatcherAddDir_DuplicateDir(t *testing.T) {
	// Adding the same directory twice should not cause errors.
	tmpDir := t.TempDir()
	claudeBaseDir = tmpDir
	t.Cleanup(func() { claudeBaseDir = "" })

	sw := newSessionWatcher("/tmp/test")
	if sw == nil {
		t.Fatal("expected non-nil session watcher")
	}
	defer sw.Close()

	sw.AddDir("/tmp/test-branch")
	sw.AddDir("/tmp/test-branch") // duplicate — should not panic or error
}

func TestSyncClaudeSessionIDs_SkipsCodexNodes(t *testing.T) {
	// A running Codex node with a missing Claude session file should NOT be
	// updated by syncClaudeSessionIDs. This was a real bug.
	tmpDir := t.TempDir()
	claudeBaseDir = tmpDir
	t.Cleanup(func() { claudeBaseDir = "" })

	projectDir := claudeProjectDir("/tmp/test")
	os.MkdirAll(projectDir, 0o755)

	tree := model.NewTree("/tmp/test")
	codexNode, _ := tree.AddChild("root", "codex-session", "codex-placeholder-id", "/tmp/test")
	codexNode.HasHistory = true
	codexNode.Tool = model.ToolCodex

	mgr := pty.NewManager()
	mgr.Launch(codexNode.ID, 80, 24, "sleep", []string{"10"}, "/tmp", nil)
	defer mgr.CloseAll()

	sw := &sessionWatcher{
		stopCh:     make(chan struct{}),
		pendingIDs: make(map[string]bool),
	}
	sw.pendingIDs["claude-new-id"] = true

	app := &App{
		tree:           tree,
		sessionWatcher: sw,
		ptyManager:     mgr,
	}

	app.syncClaudeSessionIDs()

	// Codex node should NOT have been reassigned a Claude session ID.
	if codexNode.SessionID != "codex-placeholder-id" {
		t.Errorf("Codex node was incorrectly updated by Claude sync: got %q", codexNode.SessionID)
	}
}

func TestSyncCodexSessionIDs_Throttle(t *testing.T) {
	// syncCodexSessionIDs should be a no-op when not at the right tick.
	tree := model.NewTree("/tmp/test")
	node, _ := tree.AddChild("root", "codex-sess", "placeholder", "/tmp/test")
	node.Tool = model.ToolCodex

	app := &App{
		tree:       tree,
		ptyManager: pty.NewManager(),
		cfg:        legacyCodexConfig(),
	}

	// Set tick to non-interval value
	app.codexSyncTick = 5
	app.syncCodexSessionIDs()
	// Should have incremented tick but done no work
	if app.codexSyncTick != 6 {
		t.Errorf("expected codexSyncTick=6, got %d", app.codexSyncTick)
	}
	if app.dirty {
		t.Error("expected dirty=false after throttled no-op")
	}
}

func TestSyncCodexSessionIDs_NoCodexNodes(t *testing.T) {
	// When there are no Codex nodes, syncCodexSessionIDs should return early
	// even at the right tick interval.
	tree := model.NewTree("/tmp/test")
	node, _ := tree.AddChild("root", "claude-sess", "sid-1", "/tmp/test")
	node.Tool = model.ToolClaude

	app := &App{
		tree:       tree,
		ptyManager: pty.NewManager(),
		cfg:        legacyCodexConfig(),
	}

	// Force tick to hit the interval
	app.codexSyncTick = codexSyncInterval - 1
	app.syncCodexSessionIDs()

	if app.dirty {
		t.Error("expected dirty=false when no Codex nodes exist")
	}
}

func TestSyncCodexSessionIDs_AssignsLatestSession(t *testing.T) {
	// When a running Codex node has a placeholder session ID, and a new
	// session file appears in ~/.codex/sessions/, the node should be updated.
	sessDir := t.TempDir()
	codex.SetBaseDir(sessDir)
	t.Cleanup(func() { codex.SetBaseDir("") })

	// Create a session file that represents Codex's actual session.
	os.WriteFile(filepath.Join(sessDir, "real-codex-session.jsonl"), []byte("{}"), 0o644)

	tree := model.NewTree("/tmp/test")
	node, _ := tree.AddChild("root", "codex-sess", "placeholder-uuid", "/tmp/test")
	node.HasHistory = true
	node.Tool = model.ToolCodex

	mgr := pty.NewManager()
	mgr.Launch(node.ID, 80, 24, "sleep", []string{"10"}, "/tmp", nil)
	defer mgr.CloseAll()

	app := &App{
		tree:       tree,
		ptyManager: mgr,
		cfg:        legacyCodexConfig(),
	}

	// Force tick to hit the interval
	app.codexSyncTick = codexSyncInterval - 1
	app.syncCodexSessionIDs()

	if node.SessionID != "real-codex-session" {
		t.Errorf("expected session ID 'real-codex-session', got %q", node.SessionID)
	}
	if !app.dirty {
		t.Error("expected dirty=true after session ID update")
	}
}

func TestSyncCodexSessionIDs_SkipsAlreadyClaimed(t *testing.T) {
	// If the latest session is already claimed by a Codex node, don't reassign it.
	sessDir := t.TempDir()
	codex.SetBaseDir(sessDir)
	t.Cleanup(func() { codex.SetBaseDir("") })

	os.WriteFile(filepath.Join(sessDir, "already-claimed.jsonl"), []byte("{}"), 0o644)

	tree := model.NewTree("/tmp/test")
	// This node already has the correct session ID.
	node, _ := tree.AddChild("root", "codex-sess", "already-claimed", "/tmp/test")
	node.Tool = model.ToolCodex

	app := &App{
		tree:       tree,
		ptyManager: pty.NewManager(),
		cfg:        legacyCodexConfig(),
	}

	app.codexSyncTick = codexSyncInterval - 1
	app.syncCodexSessionIDs()

	if app.dirty {
		t.Error("expected dirty=false when latest session is already claimed")
	}
}

func TestSyncCodexSessionIDs_SkipsClaudeNodes(t *testing.T) {
	// Claude nodes should not be affected by Codex session sync.
	sessDir := t.TempDir()
	codex.SetBaseDir(sessDir)
	t.Cleanup(func() { codex.SetBaseDir("") })

	os.WriteFile(filepath.Join(sessDir, "codex-session.jsonl"), []byte("{}"), 0o644)

	tree := model.NewTree("/tmp/test")
	claudeNode, _ := tree.AddChild("root", "claude-sess", "claude-placeholder", "/tmp/test")
	claudeNode.HasHistory = true
	claudeNode.Tool = model.ToolClaude

	mgr := pty.NewManager()
	mgr.Launch(claudeNode.ID, 80, 24, "sleep", []string{"10"}, "/tmp", nil)
	defer mgr.CloseAll()

	app := &App{
		tree:       tree,
		ptyManager: mgr,
		cfg:        legacyCodexConfig(),
	}

	app.codexSyncTick = codexSyncInterval - 1
	app.syncCodexSessionIDs()

	if claudeNode.SessionID != "claude-placeholder" {
		t.Errorf("Claude node was incorrectly updated by Codex sync: got %q", claudeNode.SessionID)
	}
}
