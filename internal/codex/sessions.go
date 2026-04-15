// Package codex provides Codex CLI integration for am.
//
// Currently implemented:
//   - Launcher: build exec.Cmd for new/resume/fork sessions
//   - Session discovery: detect the latest session ID from ~/.codex/sessions/
//
// TODO: Implement ReadSession to parse Codex session files for offline history view.
// TODO: File watcher for ~/.codex/sessions/ — see syncCodexSessionIDs in tui/session_sync.go.
package codex

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// codexBaseDir overrides the sessions directory for tests.
// Empty = use default (~/.codex/sessions/).
var codexBaseDir string

// SetBaseDir overrides the sessions directory. Use in tests only.
// Pass "" to reset to the default.
func SetBaseDir(dir string) {
	codexBaseDir = dir
}

// SessionsDir returns the Codex CLI sessions directory (~/.codex/sessions/).
func SessionsDir() string {
	if codexBaseDir != "" {
		return codexBaseDir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".codex", "sessions")
}

// uuidRe matches a UUID at the end of a filename (before extension).
// Codex session files are named: rollout-<timestamp>-<uuid>.jsonl
var uuidRe = regexp.MustCompile(`([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})`)

// DetectLatestSession scans the Codex sessions directory for the most recently
// modified .jsonl file and returns the session UUID extracted from its filename.
// Returns "" if the directory doesn't exist or contains no session files.
//
// Codex stores sessions in a nested directory structure:
//
//	~/.codex/sessions/YYYY/MM/DD/rollout-<timestamp>-<uuid>.jsonl
//
// Note: if multiple sessions are created near-simultaneously, this returns
// only the latest one. The caller (syncCodexSessionIDs) handles this by
// assigning at most one session per scan cycle.
func DetectLatestSession() string {
	dir := SessionsDir()
	if dir == "" {
		return ""
	}

	var bestName string
	var bestTime int64

	filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if t := info.ModTime().UnixNano(); t > bestTime {
			bestTime = t
			bestName = extractSessionID(d.Name())
		}
		return nil
	})

	return bestName
}

// SessionExists checks whether a session with the given ID exists in the
// Codex sessions directory. It walks the nested directory structure looking
// for a .jsonl file whose name contains the session ID.
func SessionExists(sessionID string) bool {
	dir := SessionsDir()
	if dir == "" || sessionID == "" {
		return false
	}

	found := false
	filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.Contains(d.Name(), sessionID) {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

// extractSessionID extracts the UUID from a Codex session filename.
// For "rollout-2026-03-09T10-13-18-019cd1a8-6034-7530-b4eb-883982aa7d4d.jsonl"
// it returns "019cd1a8-6034-7530-b4eb-883982aa7d4d".
// Falls back to the filename without extension if no UUID is found.
func extractSessionID(filename string) string {
	// Try to extract UUID from the filename.
	matches := uuidRe.FindAllString(filename, -1)
	if len(matches) > 0 {
		// Return the last UUID match (the session ID, not parts of the timestamp).
		return matches[len(matches)-1]
	}
	// Fallback: strip extension.
	name := filename
	if ext := filepath.Ext(name); ext != "" {
		name = strings.TrimSuffix(name, ext)
	}
	return name
}
