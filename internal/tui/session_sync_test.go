package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
