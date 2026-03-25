package pty

import (
	"fmt"
	"os"
	"os/exec"
	"sync"
	"time"

	gopty "github.com/creack/pty"
	"github.com/charmbracelet/x/vt"
	"github.com/gngeorgiev/agen3/internal/model"
)

// SessionHandle tracks a single terminal session.
type SessionHandle struct {
	NodeID  model.NodeID
	Running bool

	ptmx *os.File    // PTY master for input writes
	vte  *vt.Emulator // terminal emulator for output rendering

	cachedContent string
	contentMu     sync.Mutex
	stopPoll      chan struct{}
}

// Manager manages the lifecycle of terminal sessions.
type Manager struct {
	sessions map[model.NodeID]*SessionHandle
	everRan  map[model.NodeID]bool
	mu       sync.Mutex
}

func NewManager() *Manager {
	return &Manager{
		sessions: make(map[model.NodeID]*SessionHandle),
		everRan:  make(map[model.NodeID]bool),
	}
}

func (m *Manager) Launch(nodeID model.NodeID, width, height int, cmd *exec.Cmd) (*SessionHandle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if existing, ok := m.sessions[nodeID]; ok {
		if existing.stopPoll != nil {
			close(existing.stopPoll)
		}
		if existing.ptmx != nil {
			existing.ptmx.Close()
		}
	}

	cmd.Env = append(os.Environ(), "TERM=xterm-256color")

	ptmx, err := gopty.StartWithSize(cmd, &gopty.Winsize{
		Rows: uint16(height),
		Cols: uint16(width),
	})
	if err != nil {
		return nil, fmt.Errorf("start with pty: %w", err)
	}

	// Create a vt emulator for rendering output
	vte := vt.NewEmulator(width, height)

	handle := &SessionHandle{
		NodeID:   nodeID,
		Running:  true,
		ptmx:     ptmx,
		vte:      vte,
		stopPoll: make(chan struct{}),
	}

	m.sessions[nodeID] = handle
	m.everRan[nodeID] = true

	// Read PTY output and feed to vt emulator
	go m.readLoop(handle)

	// Read terminal responses from vt emulator and send back to PTY.
	// The vt emulator generates responses for terminal queries (DA, DSR, etc.)
	// via an internal pipe. If these aren't drained, the pipe fills and
	// blocks vte.Write(), freezing the readLoop.
	go m.responseLoop(handle)

	// Periodically render the screen
	go m.renderLoop(handle)

	// Monitor process exit
	go func() {
		cmd.Wait()
		handle.contentMu.Lock()
		handle.Running = false
		handle.contentMu.Unlock()
	}()

	return handle, nil
}

// readLoop reads from PTY master and feeds to the vt emulator.
// The vt emulator is NOT protected by a mutex — it's only accessed
// from this goroutine for writes and from renderLoop for reads.
// We use a channel to coordinate access.
func (m *Manager) readLoop(handle *SessionHandle) {
	buf := make([]byte, 32*1024)
	for {
		select {
		case <-handle.stopPoll:
			return
		default:
		}

		n, err := handle.ptmx.Read(buf)
		if err != nil {
			return
		}
		if n > 0 {
			handle.contentMu.Lock()
			handle.vte.Write(buf[:n])
			handle.contentMu.Unlock()
		}
	}
}

// responseLoop reads terminal responses from the vt emulator and
// writes them back to the PTY master (so the child process receives them).
func (m *Manager) responseLoop(handle *SessionHandle) {
	buf := make([]byte, 4096)
	for {
		n, err := handle.vte.Read(buf)
		if err != nil {
			return
		}
		if n > 0 && handle.ptmx != nil {
			handle.ptmx.Write(buf[:n])
		}
	}
}

// renderLoop periodically renders the vt screen and caches it.
func (m *Manager) renderLoop(handle *SessionHandle) {
	ticker := time.NewTicker(33 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-handle.stopPoll:
			return
		case <-ticker.C:
			handle.contentMu.Lock()
			content := handle.vte.Render()
			handle.contentMu.Unlock()

			// Store rendered content (no lock needed — atomic swap)
			handle.contentMu.Lock()
			handle.cachedContent = content
			handle.contentMu.Unlock()
		}
	}
}

// WriteInput writes directly to the PTY master fd.
func (m *Manager) WriteInput(nodeID model.NodeID, input string) {
	m.mu.Lock()
	handle, ok := m.sessions[nodeID]
	m.mu.Unlock()
	if !ok || handle.ptmx == nil {
		return
	}
	handle.ptmx.Write([]byte(input))
}

func (m *Manager) GetCachedContent(nodeID model.NodeID) (string, bool) {
	m.mu.Lock()
	handle, ok := m.sessions[nodeID]
	m.mu.Unlock()
	if !ok {
		return "", false
	}
	handle.contentMu.Lock()
	defer handle.contentMu.Unlock()
	return handle.cachedContent, true
}

func (m *Manager) Get(nodeID model.NodeID) (*SessionHandle, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	handle, ok := m.sessions[nodeID]
	if !ok || !handle.Running {
		return nil, false
	}
	return handle, true
}

func (m *Manager) HasEverRun(nodeID model.NodeID) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.everRan[nodeID]
}

func (m *Manager) MarkExited(nodeID model.NodeID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if handle, ok := m.sessions[nodeID]; ok {
		handle.Running = false
	}
}

func (m *Manager) RunningIDs() []model.NodeID {
	m.mu.Lock()
	defer m.mu.Unlock()
	var ids []model.NodeID
	for id, handle := range m.sessions {
		if handle.Running {
			ids = append(ids, id)
		}
	}
	return ids
}

func (m *Manager) Close(nodeID model.NodeID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	handle, ok := m.sessions[nodeID]
	if !ok {
		return nil
	}
	handle.Running = false
	if handle.stopPoll != nil {
		close(handle.stopPoll)
		handle.stopPoll = nil
	}
	if handle.ptmx != nil {
		handle.ptmx.Close()
	}
	delete(m.sessions, nodeID)
	return nil
}

func (m *Manager) CloseAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, handle := range m.sessions {
		if handle.stopPoll != nil {
			close(handle.stopPoll)
		}
		if handle.ptmx != nil {
			handle.ptmx.Close()
		}
		delete(m.sessions, id)
	}
}
