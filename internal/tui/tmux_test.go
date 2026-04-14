package tui

import (
	"os"
	"testing"
	"time"
)

func TestInTmux_True(t *testing.T) {
	t.Setenv("TMUX", "/tmp/tmux-501/default,12345,0")
	if !InTmux() {
		t.Error("expected InTmux() to return true when TMUX is set")
	}
}

func TestInTmux_False(t *testing.T) {
	t.Setenv("TMUX", "")
	if InTmux() {
		t.Error("expected InTmux() to return false when TMUX is empty")
	}
}

func TestTmuxSessionForDir_NoTmux(t *testing.T) {
	t.Setenv("TMUX", "")
	oldPath := os.Getenv("PATH")
	t.Setenv("PATH", "")
	defer os.Setenv("PATH", oldPath)

	clearTmuxCache()
	result := TmuxSessionForDir("/tmp/nonexistent")
	if result != "" {
		t.Errorf("expected empty string, got %q", result)
	}
}

func TestTmuxDirCache_HitOnSameWorkDir(t *testing.T) {
	clearTmuxCache()
	seedTmuxCache("/test/project", "cached-session", time.Now())

	result := TmuxSessionForDir("/test/project")
	if result != "cached-session" {
		t.Errorf("expected cached result %q, got %q", "cached-session", result)
	}
}

func TestTmuxDirCache_MissOnDifferentWorkDir(t *testing.T) {
	clearTmuxCache()
	seedTmuxCache("/test/other", "other-session", time.Now())

	// Querying a different dir should not return the cached value.
	result := TmuxSessionForDir("/test/project-miss")
	if result == "other-session" {
		t.Error("cache should not return result for a different workDir")
	}
}

func TestTmuxDirCache_ExpiredEntry(t *testing.T) {
	clearTmuxCache()
	seedTmuxCache("/test/expired", "stale-session", time.Now().Add(-5*time.Second))

	result := TmuxSessionForDir("/test/expired")
	if result == "stale-session" {
		t.Error("expired cache entry should not be returned")
	}
}

func TestTmuxDirCache_MultipleEntries(t *testing.T) {
	clearTmuxCache()
	seedTmuxCache("/test/a", "session-a", time.Now())
	seedTmuxCache("/test/b", "session-b", time.Now())

	// Both entries should be independently cached.
	if r := TmuxSessionForDir("/test/a"); r != "session-a" {
		t.Errorf("expected %q, got %q", "session-a", r)
	}
	if r := TmuxSessionForDir("/test/b"); r != "session-b" {
		t.Errorf("expected %q, got %q", "session-b", r)
	}
}

// helpers

func clearTmuxCache() {
	tmuxDirCache.mu.Lock()
	tmuxDirCache.entries = nil
	tmuxDirCache.mu.Unlock()
}

func seedTmuxCache(workDir, session string, at time.Time) {
	tmuxDirCache.mu.Lock()
	if tmuxDirCache.entries == nil {
		tmuxDirCache.entries = make(map[string]tmuxCacheEntry)
	}
	tmuxDirCache.entries[workDir] = tmuxCacheEntry{session: session, at: at}
	tmuxDirCache.mu.Unlock()
}
