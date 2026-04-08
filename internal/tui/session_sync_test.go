package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gngeorgiev/agen3/internal/model"
	"github.com/gngeorgiev/agen3/internal/pty"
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

func TestSessionWatcherChangedID(t *testing.T) {
	sw := &sessionWatcher{
		stopCh: make(chan struct{}),
	}

	// Initially, nothing changed
	id, changed := sw.ChangedID()
	if changed {
		t.Errorf("expected no change initially, got id=%q", id)
	}

	// Simulate a change
	sw.mu.Lock()
	sw.latestID = "new-id-123"
	sw.changed = true
	sw.mu.Unlock()

	// First read should see the change
	id, changed = sw.ChangedID()
	if !changed {
		t.Fatal("expected change after setting changed=true")
	}
	if id != "new-id-123" {
		t.Errorf("expected id 'new-id-123', got %q", id)
	}

	// Second read should not see any change (flag was reset)
	id, changed = sw.ChangedID()
	if changed {
		t.Errorf("expected no change on second read, got id=%q", id)
	}
}

func TestSessionWatcherChangedID_MultipleUpdates(t *testing.T) {
	sw := &sessionWatcher{
		stopCh: make(chan struct{}),
	}

	// Simulate multiple rapid changes — only last should be seen
	sw.mu.Lock()
	sw.latestID = "first"
	sw.changed = true
	sw.mu.Unlock()

	sw.mu.Lock()
	sw.latestID = "second"
	sw.changed = true
	sw.mu.Unlock()

	id, changed := sw.ChangedID()
	if !changed {
		t.Fatal("expected change")
	}
	if id != "second" {
		t.Errorf("expected 'second', got %q", id)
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

	sw := &sessionWatcher{stopCh: make(chan struct{})}
	sw.mu.Lock()
	sw.latestID = "session-NEW"
	sw.changed = true
	sw.mu.Unlock()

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

	sw := &sessionWatcher{stopCh: make(chan struct{})}
	sw.mu.Lock()
	sw.latestID = "session-OTHER"
	sw.changed = true
	sw.mu.Unlock()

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
