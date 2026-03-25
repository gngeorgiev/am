package pty

import (
	"fmt"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	gopty "github.com/creack/pty"
	"github.com/charmbracelet/x/vt"
	"github.com/gngeorgiev/agen3/internal/model"
)

// SessionHandle tracks a single terminal session.
type SessionHandle struct {
	NodeID  model.NodeID
	Running bool

	ptmx *os.File
	vte  *vt.Emulator

	// lastWrite tracks when the last PTY data was written to vte.
	// renderLoop waits for a quiet period after lastWrite before rendering.
	lastWrite atomic.Int64 // unix nanoseconds

	cachedContent string
	mu            sync.Mutex // protects vte access and cachedContent
	stopCh        chan struct{}
}

// LaunchOptions holds optional callbacks for a launched session.
type LaunchOptions struct {
	// OnTitle is called when the terminal title changes (via OSC 0/2).
	OnTitle func(title string)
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

func (m *Manager) Launch(nodeID model.NodeID, width, height int, cmd *exec.Cmd, opts *LaunchOptions) (*SessionHandle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if existing, ok := m.sessions[nodeID]; ok {
		m.closeHandle(existing)
	}

	cmd.Env = append(os.Environ(), "TERM=xterm-256color")

	ptmx, err := gopty.StartWithSize(cmd, &gopty.Winsize{
		Rows: uint16(height),
		Cols: uint16(width),
	})
	if err != nil {
		return nil, fmt.Errorf("start with pty: %w", err)
	}

	vte := vt.NewEmulator(width, height)

	if opts != nil && opts.OnTitle != nil {
		vte.SetCallbacks(vt.Callbacks{
			Title: opts.OnTitle,
		})
	}

	handle := &SessionHandle{
		NodeID:  nodeID,
		Running: true,
		ptmx:    ptmx,
		vte:     vte,
		stopCh:  make(chan struct{}),
	}

	m.sessions[nodeID] = handle
	m.everRan[nodeID] = true

	go m.readLoop(handle)
	go m.responseLoop(handle)
	go m.renderLoop(handle)

	go func() {
		cmd.Wait()
		handle.mu.Lock()
		handle.Running = false
		handle.mu.Unlock()
	}()

	return handle, nil
}

// readLoop reads from PTY master and feeds to the vt emulator.
// After writing, it drains any additional buffered data before
// releasing the lock, reducing the chance of mid-frame renders.
func (m *Manager) readLoop(handle *SessionHandle) {
	buf := make([]byte, 32*1024)
	for {
		select {
		case <-handle.stopCh:
			return
		default:
		}

		n, err := handle.ptmx.Read(buf)
		if err != nil {
			return
		}
		if n > 0 {
			handle.mu.Lock()
			handle.vte.Write(buf[:n])
			handle.lastWrite.Store(time.Now().UnixNano())
			handle.mu.Unlock()
		}
	}
}

// responseLoop reads terminal query responses from vte and sends
// them back to the PTY (DA, DSR, cursor position, etc.).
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
// Uses quiet-period detection: only renders when no new PTY data
// has arrived for at least 10ms, ensuring complete screen updates.
func (m *Manager) renderLoop(handle *SessionHandle) {
	const quietPeriod = 10 * time.Millisecond

	ticker := time.NewTicker(16 * time.Millisecond) // ~60fps check rate
	defer ticker.Stop()

	var lastRendered int64

	for {
		select {
		case <-handle.stopCh:
			return
		case <-ticker.C:
			lastWrite := handle.lastWrite.Load()
			if lastWrite == 0 || lastWrite == lastRendered {
				continue
			}

			elapsed := time.Since(time.Unix(0, lastWrite))
			if elapsed < quietPeriod {
				continue
			}

			handle.mu.Lock()
			content := handle.vte.Render()
			handle.cachedContent = content
			handle.mu.Unlock()

			lastRendered = lastWrite
		}
	}
}

// ResizePTY changes the PTY dimensions and updates the vt emulator.
func (m *Manager) ResizePTY(nodeID model.NodeID, width, height int) {
	m.mu.Lock()
	handle, ok := m.sessions[nodeID]
	m.mu.Unlock()
	if !ok || handle.ptmx == nil {
		return
	}

	// Resize the PTY — this sends SIGWINCH to the child process
	gopty.Setsize(handle.ptmx, &gopty.Winsize{
		Rows: uint16(height),
		Cols: uint16(width),
	})

	// Resize the vt emulator to match
	handle.mu.Lock()
	handle.vte.Resize(width, height)
	handle.lastWrite.Store(time.Now().UnixNano())
	handle.mu.Unlock()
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
	handle.mu.Lock()
	defer handle.mu.Unlock()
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
	m.closeHandle(handle)
	delete(m.sessions, nodeID)
	return nil
}

func (m *Manager) CloseAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, handle := range m.sessions {
		m.closeHandle(handle)
		delete(m.sessions, id)
	}
}

func (m *Manager) closeHandle(h *SessionHandle) {
	h.Running = false
	if h.stopCh != nil {
		close(h.stopCh)
		h.stopCh = nil
	}
	if h.ptmx != nil {
		h.ptmx.Close()
	}
}
