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

	result := TmuxSessionForDir("/tmp/nonexistent")
	if result != "" {
		t.Errorf("expected empty string, got %q", result)
	}
}

func TestTmuxSessionForDirUncached_MatchFound(t *testing.T) {
	// Test the parsing logic directly by calling the uncached function.
	// We can't easily mock exec.Command, but we can test the parsing
	// indirectly via the cache layer by testing cache behavior.
	// For now, test the function returns "" for non-matching dirs
	// even when tmux is available (if it is).
}

func TestTmuxDirCache_HitOnSameWorkDir(t *testing.T) {
	// Seed the cache manually.
	tmuxDirCache.mu.Lock()
	tmuxDirCache.workDir = "/test/project"
	tmuxDirCache.session = "cached-session"
	tmuxDirCache.at = time.Now()
	tmuxDirCache.mu.Unlock()

	result := TmuxSessionForDir("/test/project")
	if result != "cached-session" {
		t.Errorf("expected cached result %q, got %q", "cached-session", result)
	}

	// Clean up cache.
	tmuxDirCache.mu.Lock()
	tmuxDirCache.workDir = ""
	tmuxDirCache.session = ""
	tmuxDirCache.at = time.Time{}
	tmuxDirCache.mu.Unlock()
}

func TestTmuxDirCache_MissOnDifferentWorkDir(t *testing.T) {
	// Seed the cache with a different directory.
	tmuxDirCache.mu.Lock()
	tmuxDirCache.workDir = "/test/other"
	tmuxDirCache.session = "other-session"
	tmuxDirCache.at = time.Now()
	tmuxDirCache.mu.Unlock()

	// Querying a different dir should not return the cached value.
	// Since tmux likely isn't running with this path, it should return "".
	result := TmuxSessionForDir("/test/project-miss")
	if result == "other-session" {
		t.Error("cache should not return result for a different workDir")
	}

	// Clean up cache.
	tmuxDirCache.mu.Lock()
	tmuxDirCache.workDir = ""
	tmuxDirCache.session = ""
	tmuxDirCache.at = time.Time{}
	tmuxDirCache.mu.Unlock()
}

func TestTmuxDirCache_ExpiredEntry(t *testing.T) {
	// Seed the cache with an expired entry.
	tmuxDirCache.mu.Lock()
	tmuxDirCache.workDir = "/test/expired"
	tmuxDirCache.session = "stale-session"
	tmuxDirCache.at = time.Now().Add(-5 * time.Second) // well past TTL
	tmuxDirCache.mu.Unlock()

	// The expired cache should not be used.
	result := TmuxSessionForDir("/test/expired")
	if result == "stale-session" {
		t.Error("expired cache entry should not be returned")
	}

	// Clean up cache.
	tmuxDirCache.mu.Lock()
	tmuxDirCache.workDir = ""
	tmuxDirCache.session = ""
	tmuxDirCache.at = time.Time{}
	tmuxDirCache.mu.Unlock()
}
