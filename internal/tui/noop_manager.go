package tui

import (
	"strings"
	"sync"

	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/pty"
)

// NoopSessionManager is a read-only SessionManager fallback.
// All write operations are silently ignored; all read operations return empty/false.
type NoopSessionManager struct{}

var _ pty.SessionManager = (*NoopSessionManager)(nil)

func (n *NoopSessionManager) Launch(model.NodeID, int, int, string, []string, string, *pty.LaunchOptions) error {
	return nil
}
func (n *NoopSessionManager) WriteInput(model.NodeID, string)                      {}
func (n *NoopSessionManager) GetCachedContent(model.NodeID) (string, bool)         { return "", false }
func (n *NoopSessionManager) CursorPosition(model.NodeID) (int, int, bool)        { return 0, 0, false }
func (n *NoopSessionManager) ScrollbackLen(model.NodeID) int                       { return 0 }
func (n *NoopSessionManager) RenderScrollback(model.NodeID, int, int) (string, bool) {
	return "", false
}
func (n *NoopSessionManager) RenderWithSelection(model.NodeID, int, int, int, int, int, int) (string, bool) {
	return "", false
}
func (n *NoopSessionManager) ExtractText(model.NodeID, int, int, int, int, int, int) string {
	return ""
}
func (n *NoopSessionManager) ResizePTY(model.NodeID, int, int) {}
func (n *NoopSessionManager) IsRunning(model.NodeID) bool      { return false }
func (n *NoopSessionManager) HasEverRun(model.NodeID) bool     { return false }
func (n *NoopSessionManager) RunningIDs() []model.NodeID       { return nil }
func (n *NoopSessionManager) Close(model.NodeID) error         { return nil }
func (n *NoopSessionManager) CloseAll()                        {}
func (n *NoopSessionManager) Disconnect()                      {}

// MultiplexSessionManager routes PTY calls to the correct per-project daemon.
// Global tree node IDs are prefixed with "{hash6}_" — this manager strips the
// prefix, finds the matching RemoteManager, and forwards the call with the
// original node ID.
type MultiplexSessionManager struct {
	// managers maps a 6-char hash prefix to the project's SessionManager.
	managers map[string]pty.SessionManager
	mu       sync.RWMutex
	noop     NoopSessionManager
}

var _ pty.SessionManager = (*MultiplexSessionManager)(nil)

// NewMultiplexSessionManager creates a multiplexer from prefix→manager mappings.
func NewMultiplexSessionManager(managers map[string]pty.SessionManager) *MultiplexSessionManager {
	return &MultiplexSessionManager{managers: managers}
}

// AddManager registers a new prefix→manager mapping, used when a daemon is
// started lazily for a tmux directory that didn't have one at startup.
func (m *MultiplexSessionManager) AddManager(prefix string, mgr pty.SessionManager) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.managers == nil {
		m.managers = make(map[string]pty.SessionManager)
	}
	m.managers[prefix] = mgr
}

// resolve splits a global nodeID into (manager, originalID).
// Global IDs have the form "hash6_origID". If no prefix matches, returns the
// noop fallback.
func (m *MultiplexSessionManager) resolve(globalID model.NodeID) (pty.SessionManager, model.NodeID) {
	s := string(globalID)
	if idx := strings.Index(s, "_"); idx > 0 {
		prefix := s[:idx]
		origID := model.NodeID(s[idx+1:])
		m.mu.RLock()
		mgr, ok := m.managers[prefix]
		m.mu.RUnlock()
		if ok {
			return mgr, origID
		}
	}
	return &m.noop, globalID
}

func (m *MultiplexSessionManager) Launch(nodeID model.NodeID, w, h int, cmd string, args []string, workDir string, opts *pty.LaunchOptions) error {
	mgr, origID := m.resolve(nodeID)
	return mgr.Launch(origID, w, h, cmd, args, workDir, opts)
}

func (m *MultiplexSessionManager) WriteInput(nodeID model.NodeID, input string) {
	mgr, origID := m.resolve(nodeID)
	mgr.WriteInput(origID, input)
}

func (m *MultiplexSessionManager) GetCachedContent(nodeID model.NodeID) (string, bool) {
	mgr, origID := m.resolve(nodeID)
	return mgr.GetCachedContent(origID)
}

func (m *MultiplexSessionManager) CursorPosition(nodeID model.NodeID) (int, int, bool) {
	mgr, origID := m.resolve(nodeID)
	return mgr.CursorPosition(origID)
}

func (m *MultiplexSessionManager) ScrollbackLen(nodeID model.NodeID) int {
	mgr, origID := m.resolve(nodeID)
	return mgr.ScrollbackLen(origID)
}

func (m *MultiplexSessionManager) RenderScrollback(nodeID model.NodeID, offset, height int) (string, bool) {
	mgr, origID := m.resolve(nodeID)
	return mgr.RenderScrollback(origID, offset, height)
}

func (m *MultiplexSessionManager) RenderWithSelection(nodeID model.NodeID, scrollOffset, height, startRow, startCol, endRow, endCol int) (string, bool) {
	mgr, origID := m.resolve(nodeID)
	return mgr.RenderWithSelection(origID, scrollOffset, height, startRow, startCol, endRow, endCol)
}

func (m *MultiplexSessionManager) ExtractText(nodeID model.NodeID, scrollOffset, height, startRow, startCol, endRow, endCol int) string {
	mgr, origID := m.resolve(nodeID)
	return mgr.ExtractText(origID, scrollOffset, height, startRow, startCol, endRow, endCol)
}

func (m *MultiplexSessionManager) ResizePTY(nodeID model.NodeID, w, h int) {
	mgr, origID := m.resolve(nodeID)
	mgr.ResizePTY(origID, w, h)
}

func (m *MultiplexSessionManager) IsRunning(nodeID model.NodeID) bool {
	mgr, origID := m.resolve(nodeID)
	return mgr.IsRunning(origID)
}

func (m *MultiplexSessionManager) HasEverRun(nodeID model.NodeID) bool {
	mgr, origID := m.resolve(nodeID)
	return mgr.HasEverRun(origID)
}

func (m *MultiplexSessionManager) RunningIDs() []model.NodeID {
	// Copy the managers map under lock, then release before making RPC calls.
	m.mu.RLock()
	snapshot := make(map[string]pty.SessionManager, len(m.managers))
	for k, v := range m.managers {
		snapshot[k] = v
	}
	m.mu.RUnlock()

	var all []model.NodeID
	for prefix, mgr := range snapshot {
		for _, id := range mgr.RunningIDs() {
			all = append(all, model.NodeID(prefix+"_"+string(id)))
		}
	}
	return all
}

func (m *MultiplexSessionManager) Close(nodeID model.NodeID) error {
	mgr, origID := m.resolve(nodeID)
	return mgr.Close(origID)
}

func (m *MultiplexSessionManager) CloseAll() {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, mgr := range m.managers {
		mgr.CloseAll()
	}
}

func (m *MultiplexSessionManager) Disconnect() {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, mgr := range m.managers {
		mgr.Disconnect()
	}
}
