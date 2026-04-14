package tui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// InTmux returns true if the current process is running inside a tmux session.
func InTmux() bool {
	return os.Getenv("TMUX") != ""
}

// tmuxCacheEntry holds a cached tmux session lookup result.
type tmuxCacheEntry struct {
	session string
	at      time.Time
}

// tmuxDirCache caches TmuxSessionForDir results keyed by workDir to avoid
// forking a subprocess on every render frame. Entries expire after 2 seconds.
var tmuxDirCache struct {
	mu      sync.Mutex
	entries map[string]tmuxCacheEntry
}

const tmuxCacheTTL = 2 * time.Second

// TmuxSessionForDir returns the tmux session name that has a pane whose
// current path matches the given directory, or "" if not found.
// Results are cached for 2 seconds to avoid repeated subprocess calls.
func TmuxSessionForDir(workDir string) string {
	tmuxDirCache.mu.Lock()
	defer tmuxDirCache.mu.Unlock()

	if tmuxDirCache.entries == nil {
		tmuxDirCache.entries = make(map[string]tmuxCacheEntry)
	}

	if entry, ok := tmuxDirCache.entries[workDir]; ok && time.Since(entry.at) < tmuxCacheTTL {
		return entry.session
	}

	session := tmuxSessionForDirUncached(workDir)
	tmuxDirCache.entries[workDir] = tmuxCacheEntry{session: session, at: time.Now()}
	return session
}

func tmuxSessionForDirUncached(workDir string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	out, err := exec.CommandContext(ctx, "tmux", "list-panes", "-a", "-F", "#{session_name} #{pane_current_path}").Output()
	if err != nil {
		return ""
	}

	workDir = filepath.Clean(workDir)

	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, " ", 2)
		if len(parts) != 2 {
			continue
		}
		sessionName := parts[0]
		panePath := filepath.Clean(parts[1])
		if panePath == workDir || strings.HasPrefix(panePath, workDir+"/") {
			return sessionName
		}
	}
	return ""
}

// TmuxPane holds a tmux session name and its pane working directory.
type TmuxPane struct {
	Session string
	WorkDir string
}

// TmuxProjectDirs returns all unique pane working directories from tmux
// along with their session names. Returns nil if not inside tmux.
func TmuxProjectDirs() []TmuxPane {
	if !InTmux() {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	out, err := exec.CommandContext(ctx, "tmux", "list-panes", "-a", "-F", "#{session_name} #{pane_current_path}").Output()
	if err != nil {
		return nil
	}

	seen := make(map[string]bool)
	var panes []TmuxPane
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, " ", 2)
		if len(parts) != 2 {
			continue
		}
		dir := filepath.Clean(parts[1])
		if dir == "" || dir == "." || seen[dir] {
			continue
		}
		seen[dir] = true
		panes = append(panes, TmuxPane{Session: parts[0], WorkDir: dir})
	}
	return panes
}

// SwitchTmuxSession switches the tmux client to the named session.
// Uses "=" prefix for exact session name matching to prevent tmux target
// syntax interpretation (e.g., ":" for window, "." for pane addressing).
func SwitchTmuxSession(session string) error {
	return exec.Command("tmux", "switch-client", "-t", "="+session).Run()
}
