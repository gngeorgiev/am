package tui

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// claudeProjectDir returns the Claude Code project session directory
// for a given working directory. Claude stores sessions as <uuid>.jsonl
// files in ~/.claude/projects/<path-with-dashes>/.
func claudeProjectDir(workDir string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	// Claude transforms "/Users/foo/bar" → "-Users-foo-bar"
	dirName := strings.ReplaceAll(workDir, string(filepath.Separator), "-")
	return filepath.Join(home, ".claude", "projects", dirName)
}

// detectClaudeSessionID finds the most recently modified .jsonl session
// file in the Claude project directory and returns its UUID.
func detectClaudeSessionID(workDir string) string {
	dir := claudeProjectDir(workDir)
	if dir == "" {
		return ""
	}
	return detectSessionIDFromDir(dir)
}

// detectSessionIDFromDir scans a directory for the most recently modified
// .jsonl file and returns its name without the extension.
func detectSessionIDFromDir(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}

	var bestName string
	var bestTime int64

	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if t := info.ModTime().UnixNano(); t > bestTime {
			bestTime = t
			bestName = strings.TrimSuffix(name, ".jsonl")
		}
	}

	return bestName
}

// syncSessionIDs checks running sessions against Claude's project dir
// and updates stored session IDs if Claude switched sessions (e.g. via /resume).
// Throttled to run at most every 5 seconds to avoid excessive disk reads.
func (a *App) syncSessionIDs() {
	now := time.Now()
	if now.Sub(a.lastSessionSync) < 5*time.Second {
		return
	}
	a.lastSessionSync = now

	for _, node := range a.tree.SessionNodes() {
		if !node.HasHistory || !a.ptyManager.IsRunning(node.ID) {
			continue
		}
		latestID := detectClaudeSessionID(node.WorkDir)
		if latestID != "" && latestID != node.SessionID {
			node.SessionID = latestID
			a.dirty = true
		}
	}
}
