package tui

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/fsnotify/fsnotify"
	"github.com/gngeorgiev/am/internal/codex"
	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/opencode"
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
//
// TODO: Add a Codex-specific watcher for ~/.codex/sessions/. Currently Codex
// session IDs are discovered via polling in syncCodexSessionIDs.
type sessionWatcher struct {
	watcher *fsnotify.Watcher
	stopCh  chan struct{}
	mu      sync.Mutex
	// pendingIDs accumulates all new/changed session IDs between ticks.
	pendingIDs map[string]bool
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
		watcher:    w,
		stopCh:     make(chan struct{}),
		pendingIDs: make(map[string]bool),
	}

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
			sw.pendingIDs[id] = true
			sw.mu.Unlock()
		case _, ok := <-sw.watcher.Errors:
			if !ok {
				return
			}
		}
	}
}

// PendingIDs returns all new/changed session IDs since the last call and clears the set.
func (sw *sessionWatcher) PendingIDs() []string {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	if len(sw.pendingIDs) == 0 {
		return nil
	}
	ids := make([]string, 0, len(sw.pendingIDs))
	for id := range sw.pendingIDs {
		ids = append(ids, id)
	}
	sw.pendingIDs = make(map[string]bool)
	return ids
}

// AddDir watches an additional Claude project directory (e.g. for a worktree).
func (sw *sessionWatcher) AddDir(workDir string) {
	dir := claudeProjectDir(workDir)
	if dir == "" {
		return
	}
	os.MkdirAll(dir, 0o755)
	sw.watcher.Add(dir) // ignore error: best-effort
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
// Handles both Claude and Codex sessions.
func (a *App) syncSessionIDs() {
	a.syncClaudeSessionIDs()
	a.syncCodexSessionIDs()
	a.syncOpenCodeSessionIDs()
}

// syncClaudeSessionIDs updates stored session IDs when the file watcher detects a change.
// Only runs when the watcher signals new files were written — no work on idle ticks.
//
// When Claude Code resumes a session (claude -r), it may assign a new internal
// conversation ID (different from the one we passed via --session-id). We detect
// this by watching for new .jsonl files and updating ONLY running sessions whose
// current .jsonl file no longer exists — meaning Claude switched to a new ID.
//
// Each new ID is assigned to at most one session to prevent duplicates.
func (a *App) syncClaudeSessionIDs() {
	if a.sessionWatcher == nil {
		return
	}
	newIDs := a.sessionWatcher.PendingIDs()
	if len(newIDs) == 0 {
		return
	}

	// Build set of session IDs already in use.
	sessions := a.tree.SessionNodes()
	claimed := make(map[string]bool)
	for _, node := range sessions {
		claimed[node.SessionID] = true
	}

	// Filter to IDs not already claimed by a session.
	unclaimed := make([]string, 0, len(newIDs))
	for _, id := range newIDs {
		if !claimed[id] {
			unclaimed = append(unclaimed, id)
		}
	}

	for _, node := range sessions {
		if len(unclaimed) == 0 {
			break
		}
		if a.providerForNode(node) != model.ProviderClaude {
			continue
		}
		if !node.HasHistory || !a.ptyManager.IsRunning(node.ID) {
			continue
		}
		// Check for the session file in the node's own WorkDir, not the root's.
		// Worktree sessions store files under their worktree's Claude project dir.
		dir := claudeProjectDir(node.WorkDir)
		if dir == "" {
			continue
		}
		currentFile := filepath.Join(dir, node.SessionID+".jsonl")
		if _, err := os.Stat(currentFile); err != nil {
			node.SessionID = unclaimed[0]
			unclaimed = unclaimed[1:]
			a.dirty = true
		}
	}
}

// codexSyncTick counts ticks for throttled Codex session ID polling.
var codexSyncInterval = 90 // ~3 seconds at 33ms tick rate

// syncCodexSessionIDs discovers session IDs for running Codex sessions.
//
// Codex doesn't accept a pre-assigned session ID for new sessions, so the node
// starts with a placeholder UUID. Once Codex creates its session file in
// ~/.codex/sessions/, we scan for the latest file and update the node.
//
// Callers should treat discovered session IDs as provisional when multiple
// Codex sessions start near-simultaneously; only the latest file is detected
// per scan, and at most one node is updated per invocation.
//
// TODO: Replace this polling approach with a proper file watcher for
// ~/.codex/sessions/ to match the fsnotify-based Claude watcher.
func (a *App) syncCodexSessionIDs() {
	// Throttle: only scan every ~3 seconds.
	a.codexSyncTick++
	if a.codexSyncTick%codexSyncInterval != 0 {
		return
	}

	// Collect running Codex nodes and build claimed set in one pass.
	sessions := a.tree.SessionNodes()
	claimed := make(map[string]bool)
	hasCodex := false
	for _, node := range sessions {
		if a.providerForNode(node) == model.ProviderCodex {
			claimed[node.SessionID] = true
			hasCodex = true
		}
	}
	if !hasCodex {
		return
	}

	sessDir := codex.SessionsDir()
	if sessDir == "" {
		return
	}

	latestID := codex.DetectLatestSession()
	if latestID == "" || claimed[latestID] {
		return
	}

	// Assign the latest unclaimed Codex session ID to the first running Codex
	// node that doesn't yet have a valid session file.
	for _, node := range sessions {
		if a.providerForNode(node) != model.ProviderCodex || !a.ptyManager.IsRunning(node.ID) {
			continue
		}
		// Check if the node's current session ID corresponds to a real
		// Codex session file (nested under ~/.codex/sessions/YYYY/MM/DD/).
		if codex.SessionExists(node.SessionID) {
			continue
		}
		node.SessionID = latestID
		a.dirty = true
		return // assign to at most one node per tick
	}
}

// syncOpenCodeSessionIDs discovers session IDs for running OpenCode sessions.
func (a *App) syncOpenCodeSessionIDs() {
	// Share Codex's throttle so we do not shell out to opencode on every UI tick.
	if a.codexSyncTick%codexSyncInterval != 0 {
		return
	}

	sessions := a.tree.SessionNodes()
	claimed := make(map[string]bool)
	hasOpenCode := false
	for _, node := range sessions {
		if a.providerForNode(node) == model.ProviderOpenCode {
			claimed[node.SessionID] = true
			hasOpenCode = true
		}
	}
	if !hasOpenCode {
		return
	}

	for _, node := range sessions {
		if a.providerForNode(node) != model.ProviderOpenCode || !a.ptyManager.IsRunning(node.ID) {
			continue
		}
		h, ok := a.cfg.Harness(node.ToolOrDefault())
		if !ok {
			continue
		}
		if opencode.SessionExists(h.Command, node.SessionID, h.Env) {
			continue
		}
		latestID := opencode.DetectLatestSession(h.Command, h.Env)
		if latestID == "" || claimed[latestID] {
			return
		}
		node.SessionID = latestID
		a.dirty = true
		return
	}
}
