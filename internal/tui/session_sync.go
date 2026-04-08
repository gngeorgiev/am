package tui

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/fsnotify/fsnotify"
)

// claudeBaseDir overrides the base directory for Claude's project sessions.
// Empty means use the default (~/.claude/projects). Set in tests.
var claudeBaseDir string

func getClaudeBaseDir() string {
	if claudeBaseDir != "" {
		return claudeBaseDir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".claude", "projects")
}

// claudeProjectDir returns the Claude Code project session directory
// for a given working directory. Claude stores sessions as <uuid>.jsonl
// files in ~/.claude/projects/<path-with-dashes>/.
func claudeProjectDir(workDir string) string {
	base := getClaudeBaseDir()
	if base == "" {
		return ""
	}
	// Claude transforms "/Users/foo/bar" → "-Users-foo-bar"
	dirName := strings.ReplaceAll(workDir, string(filepath.Separator), "-")
	return filepath.Join(base, dirName)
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

// sessionWatcher watches Claude's project session directory for changes
// and updates stored session IDs when Claude switches sessions.
type sessionWatcher struct {
	watcher *fsnotify.Watcher
	stopCh  chan struct{}
	mu      sync.Mutex
	// latestID is updated on file events; read by the TUI on tick.
	latestID string
	changed  bool // true when latestID was updated since last read
}

func newSessionWatcher(workDir string) *sessionWatcher {
	dir := claudeProjectDir(workDir)
	if dir == "" {
		return nil
	}

	// Ensure the directory exists (Claude may not have created it yet).
	os.MkdirAll(dir, 0o755)

	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil
	}
	if err := w.Add(dir); err != nil {
		w.Close()
		return nil
	}

	sw := &sessionWatcher{
		watcher: w,
		stopCh:  make(chan struct{}),
	}

	// Seed with current latest.
	sw.latestID = detectSessionIDFromDir(dir)

	go sw.run()
	return sw
}

func (sw *sessionWatcher) run() {
	for {
		select {
		case <-sw.stopCh:
			return
		case event, ok := <-sw.watcher.Events:
			if !ok {
				return
			}
			if event.Op&(fsnotify.Write|fsnotify.Create) == 0 {
				continue
			}
			name := filepath.Base(event.Name)
			if !strings.HasSuffix(name, ".jsonl") {
				continue
			}
			id := strings.TrimSuffix(name, ".jsonl")
			sw.mu.Lock()
			sw.latestID = id
			sw.changed = true
			sw.mu.Unlock()
		case _, ok := <-sw.watcher.Errors:
			if !ok {
				return
			}
		}
	}
}

// ChangedID returns the latest ID if it changed since the last call.
// Returns ("", false) if nothing changed.
func (sw *sessionWatcher) ChangedID() (string, bool) {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	if !sw.changed {
		return "", false
	}
	sw.changed = false
	return sw.latestID, true
}

func (sw *sessionWatcher) Close() {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	select {
	case <-sw.stopCh:
		// already closed
	default:
		close(sw.stopCh)
	}
	sw.watcher.Close()
}

// syncSessionIDs updates stored session IDs when the file watcher detects a change.
// Only runs when the watcher signals a new file was written — no work on idle ticks.
//
// When Claude Code resumes a session (claude -r), it may assign a new internal
// conversation ID (different from the one we passed via --session-id). We detect
// this by watching for new .jsonl files and updating ONLY running sessions whose
// current .jsonl file no longer exists — meaning Claude switched to a new ID.
func (a *App) syncSessionIDs() {
	if a.sessionWatcher == nil {
		return
	}
	latestID, changed := a.sessionWatcher.ChangedID()
	if !changed {
		return
	}
	dir := claudeProjectDir(a.tree.Nodes[a.tree.Root].WorkDir)
	for _, node := range a.tree.SessionNodes() {
		if !node.HasHistory || !a.ptyManager.IsRunning(node.ID) {
			continue
		}
		// Only update if the node's current session file is missing —
		// meaning Claude used a different conversation ID.
		currentFile := filepath.Join(dir, node.SessionID+".jsonl")
		if _, err := os.Stat(currentFile); err != nil && node.SessionID != latestID {
			node.SessionID = latestID
			a.dirty = true
		}
	}
}
