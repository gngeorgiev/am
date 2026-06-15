package pty

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/vt"
	gopty "github.com/creack/pty"
	"github.com/gngeorgiev/am/internal/model"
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
	cachedCursorX int        // 0-based column from VT emulator
	cachedCursorY int        // 0-based row from VT emulator
	mu            sync.Mutex // protects vte access, cachedContent, cachedCursor
	stopCh        chan struct{}
	onTitle       func(string)
	onOutput      func(string)

	// oscBuf accumulates a partial OSC sequence across reads.
	oscBuf []byte
}

// LaunchOptions holds optional callbacks for a launched session.
type LaunchOptions struct {
	// Env overrides the process environment. When empty, os.Environ is used.
	Env []string
	// OnTitle is called when the terminal title changes (via OSC 0/2).
	OnTitle func(title string)
	// OnOutput is called with terminal output after OSC/title cleanup.
	OnOutput func(content string)
	// OnExit is called when the session process exits.
	// The content parameter is the last rendered terminal content.
	OnExit func(content string)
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

// Verify Manager implements SessionManager.
var _ SessionManager = (*Manager)(nil)

func (m *Manager) Launch(nodeID model.NodeID, width, height int, command string, args []string, workDir string, opts *LaunchOptions) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if existing, ok := m.sessions[nodeID]; ok {
		m.closeHandle(existing)
	}

	cmd := exec.Command(command, args...)
	cmd.Dir = workDir
	cmd.Env = append(launchEnv(opts), "TERM=xterm-256color")

	ptmx, err := gopty.StartWithSize(cmd, &gopty.Winsize{
		Rows: uint16(height),
		Cols: uint16(width),
	})
	if err != nil {
		return fmt.Errorf("start with pty: %w", err)
	}

	vte := vt.NewEmulator(width, height)

	var onTitle func(string)
	var onOutput func(string)
	if opts != nil {
		onTitle = opts.OnTitle
		onOutput = opts.OnOutput
	}

	handle := &SessionHandle{
		NodeID:   nodeID,
		Running:  true,
		ptmx:     ptmx,
		vte:      vte,
		stopCh:   make(chan struct{}),
		onTitle:  onTitle,
		onOutput: onOutput,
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
		content := handle.cachedContent
		handle.mu.Unlock()
		if opts != nil && opts.OnExit != nil {
			opts.OnExit(content)
		}
	}()

	return nil
}

func launchEnv(opts *LaunchOptions) []string {
	if opts != nil && len(opts.Env) > 0 {
		return opts.Env
	}
	return os.Environ()
}

// readLoop reads from PTY master and feeds to the vt emulator.
// It intercepts OSC 0/2 title sequences before they reach the vt
// parser, which mis-parses UTF-8 titles containing C1 bytes (0x80-0x9F).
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
			cleaned := handle.respondToQueries(buf[:n])
			if len(cleaned) == 0 {
				continue
			}
			cleaned = handle.stripOSCTitle(cleaned)
			if len(cleaned) > 0 {
				handle.mu.Lock()
				handle.vte.Write(cleaned)
				handle.lastWrite.Store(time.Now().UnixNano())
				handle.mu.Unlock()
				if handle.onOutput != nil {
					handle.onOutput(string(cleaned))
				}
			}
		}
	}
}

// Terminal query sequences that programs send to detect capabilities.
// We intercept these and send synthetic responses so programs like
// Codex (which block until they receive a response) don't hang.
// Color responses use the real terminal's colors detected at startup.
var staticQueryPatterns = []struct {
	seq      []byte
	response []byte
}{
	// ESC[6n — Cursor Position Report → respond with row 1, col 1
	{[]byte("\x1b[6n"), []byte("\x1b[1;1R")},
	// ESC[c — Device Attributes → respond as VT220
	{[]byte("\x1b[c"), []byte("\x1b[?62;4c")},
	// ESC[?u — Kitty keyboard protocol query → respond "not supported" (mode 0)
	{[]byte("\x1b[?u"), []byte("\x1b[?0u")},
}

// buildQueryPatterns returns all query patterns including color responses
// derived from the actual terminal colors detected at startup.
func buildQueryPatterns() []struct {
	seq      []byte
	response []byte
} {
	colors := GetTermColors()

	patterns := make([]struct {
		seq      []byte
		response []byte
	}, len(staticQueryPatterns)+4)
	copy(patterns, staticQueryPatterns)

	fgResp := []byte("\x1b]10;" + colors.Fg + "\x1b\\")
	bgResp := []byte("\x1b]11;" + colors.Bg + "\x1b\\")

	i := len(staticQueryPatterns)
	patterns[i] = struct {
		seq      []byte
		response []byte
	}{[]byte("\x1b]10;?\x1b\\"), fgResp}
	patterns[i+1] = struct {
		seq      []byte
		response []byte
	}{[]byte("\x1b]10;?\x07"), append([]byte("\x1b]10;"+colors.Fg), 0x07)}
	patterns[i+2] = struct {
		seq      []byte
		response []byte
	}{[]byte("\x1b]11;?\x1b\\"), bgResp}
	patterns[i+3] = struct {
		seq      []byte
		response []byte
	}{[]byte("\x1b]11;?\x07"), append([]byte("\x1b]11;"+colors.Bg), 0x07)}

	return patterns
}

var queryPatternsOnce sync.Once
var queryPatterns []struct {
	seq      []byte
	response []byte
}

func getQueryPatterns() []struct {
	seq      []byte
	response []byte
} {
	queryPatternsOnce.Do(func() {
		queryPatterns = buildQueryPatterns()
	})
	return queryPatterns
}

// respondToQueries intercepts terminal query sequences in PTY output,
// sends synthetic responses back to the PTY, and strips the queries
// from the data before it reaches the VT emulator.
func (h *SessionHandle) respondToQueries(data []byte) []byte {
	changed := false
	for _, q := range getQueryPatterns() {
		if bytes.Contains(data, q.seq) {
			if h.ptmx != nil {
				h.ptmx.Write(q.response)
			}
			data = bytes.ReplaceAll(data, q.seq, nil)
			changed = true
		}
	}
	if changed && len(data) == 0 {
		return nil
	}
	return data
}

// oscStart is the ESC ] byte pair that begins an OSC sequence.
var oscStart = []byte{0x1b, ']'}

// stripOSCTitle intercepts OSC 0/1/2 (set title) sequences from raw
// terminal output. The charmbracelet/x/vt parser treats bytes 0x80-0x9F
// as C1 control characters even inside UTF-8 multibyte sequences, which
// causes titles containing characters like ✳ (\xe2\x9c\xb3) to be
// truncated — the \x9c byte is misread as ST (String Terminator).
// We strip these sequences entirely and call the title callback ourselves.
func (h *SessionHandle) stripOSCTitle(data []byte) []byte {
	// Continue accumulating a partial OSC from a previous read.
	if h.oscBuf != nil {
		return h.continueOSC(data)
	}

	idx := bytes.Index(data, oscStart)
	if idx == -1 {
		return data
	}

	// Check if the OSC command is 0, 1, or 2 (title-setting).
	// Format: ESC ] <cmd> ; <title> BEL
	// Must verify the command is a single digit followed by ';' to avoid
	// matching OSC 10 (fg color), OSC 11 (bg color), etc.
	after := data[idx+2:]
	if len(after) == 0 {
		// ESC ] at very end of buffer — start accumulating.
		h.oscBuf = append(h.oscBuf, data[idx:]...)
		return data[:idx]
	}

	cmd := after[0]
	if cmd != '0' && cmd != '1' && cmd != '2' {
		// Not a title OSC — leave it for the vt parser.
		return data
	}
	// Ensure it's a single-digit command (e.g. "0;" not "10;").
	if len(after) > 1 && after[1] != ';' {
		return data
	}

	// Find BEL terminator in the remaining data.
	seqStart := idx
	belIdx := bytes.IndexByte(after, 0x07)
	if belIdx == -1 {
		// Partial sequence — buffer it and strip from output.
		h.oscBuf = append(h.oscBuf, data[seqStart:]...)
		return data[:seqStart]
	}

	// Complete sequence found: ESC ] <cmd> ; <title> BEL
	payload := after[2:belIdx] // skip "<cmd>;"
	if len(payload) > 0 && payload[0] == ';' {
		payload = payload[1:]
	}
	if h.onTitle != nil {
		h.onTitle(string(payload))
	}

	// Remove the OSC sequence from data and continue scanning the rest.
	rest := after[belIdx+1:]
	result := make([]byte, 0, len(data[:seqStart])+len(rest))
	result = append(result, data[:seqStart]...)
	result = append(result, rest...)

	// Recursively handle any additional OSC sequences in the remainder.
	return h.stripOSCTitle(result)
}

// continueOSC handles data when we're in the middle of accumulating
// a partial OSC title sequence from a previous read.
func (h *SessionHandle) continueOSC(data []byte) []byte {
	belIdx := bytes.IndexByte(data, 0x07)
	if belIdx == -1 {
		// Still no terminator — keep accumulating.
		h.oscBuf = append(h.oscBuf, data...)
		return nil
	}

	// Complete the buffered sequence.
	h.oscBuf = append(h.oscBuf, data[:belIdx]...)

	// Parse: oscBuf = ESC ] <cmd> ; <title>
	seq := h.oscBuf
	if len(seq) > 3 && seq[0] == 0x1b && seq[1] == ']' {
		payload := seq[3:] // skip "ESC ] <cmd>"
		if len(payload) > 0 && payload[0] == ';' {
			payload = payload[1:]
		}
		if h.onTitle != nil {
			h.onTitle(string(payload))
		}
	}

	h.oscBuf = nil

	// Process the remainder after BEL.
	rest := data[belIdx+1:]
	return h.stripOSCTitle(rest)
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
			pos := handle.vte.CursorPosition()
			handle.cachedCursorX = pos.X
			handle.cachedCursorY = pos.Y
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

func (m *Manager) CursorPosition(nodeID model.NodeID) (x, y int, ok bool) {
	m.mu.Lock()
	handle, has := m.sessions[nodeID]
	m.mu.Unlock()
	if !has {
		return 0, 0, false
	}
	handle.mu.Lock()
	defer handle.mu.Unlock()
	return handle.cachedCursorX, handle.cachedCursorY, true
}

func (m *Manager) ScrollbackLen(nodeID model.NodeID) int {
	m.mu.Lock()
	handle, ok := m.sessions[nodeID]
	m.mu.Unlock()
	if !ok {
		return 0
	}
	handle.mu.Lock()
	defer handle.mu.Unlock()
	return handle.vte.ScrollbackLen()
}

// buildScreenLine reads cells from the emulator to construct a uv.Line.
func buildScreenLine(vte *vt.Emulator, row, width int) uv.Line {
	line := make(uv.Line, width)
	for x := 0; x < width; x++ {
		if cell := vte.CellAt(x, row); cell != nil {
			line[x] = *cell
		} else {
			line[x] = uv.EmptyCell
		}
	}
	return line
}

// cloneLine copies a scrollback line and pads it to the given width.
func cloneLine(src uv.Line, width int) uv.Line {
	line := make(uv.Line, width)
	copy(line, src)
	for i := len(src); i < width; i++ {
		line[i] = uv.EmptyCell
	}
	return line
}

// applySelectionToLine toggles AttrReverse on cells within the selection range.
func applySelectionToLine(line uv.Line, row, startRow, startCol, endRow, endCol int) {
	for x := range line {
		if cellInSelection(row, x, startRow, startCol, endRow, endCol) {
			line[x].Style.Attrs ^= uv.AttrReverse
		}
	}
}

// cellInSelection returns whether a cell at (row, col) is within a stream
// selection defined by the given normalized coordinates.
func cellInSelection(row, col, startRow, startCol, endRow, endCol int) bool {
	if row < startRow || row > endRow {
		return false
	}
	if startRow == endRow {
		return col >= startCol && col <= endCol
	}
	if row == startRow {
		return col >= startCol
	}
	if row == endRow {
		return col <= endCol
	}
	return true
}

// visibleLineRange calculates the virtual line range for the visible area.
// Returns startLine, endLine (exclusive), sbLen, screenWidth.
func (m *Manager) visibleLineRange(handle *SessionHandle, scrollOffset, height int) (startLine, endLine, sbLen, screenWidth int) {
	sb := handle.vte.Scrollback()
	if sb != nil {
		sbLen = sb.Len()
	}
	screenHeight := handle.vte.Height()
	screenWidth = handle.vte.Width()

	totalLines := sbLen + screenHeight
	endLine = totalLines - scrollOffset
	startLine = endLine - height
	if startLine < 0 {
		startLine = 0
	}
	if scrollOffset > sbLen {
		endLine = totalLines - sbLen
		startLine = endLine - height
		if startLine < 0 {
			startLine = 0
		}
	}
	return
}

func (m *Manager) RenderWithSelection(nodeID model.NodeID, scrollOffset, height, startRow, startCol, endRow, endCol int) (string, bool) {
	m.mu.Lock()
	handle, ok := m.sessions[nodeID]
	m.mu.Unlock()
	if !ok {
		return "", false
	}
	handle.mu.Lock()
	defer handle.mu.Unlock()

	startLine, endLine, sbLen, screenWidth := m.visibleLineRange(handle, scrollOffset, height)
	sb := handle.vte.Scrollback()

	var b strings.Builder

	for row := 0; row < height; row++ {
		virtualIdx := startLine + row
		if virtualIdx >= endLine {
			break
		}

		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString("\x1b[0m")

		var line uv.Line
		if virtualIdx < sbLen && sb != nil {
			srcLine := sb.Line(virtualIdx)
			if srcLine != nil {
				line = cloneLine(srcLine, screenWidth)
			} else {
				line = make(uv.Line, screenWidth)
				for i := range line {
					line[i] = uv.EmptyCell
				}
			}
		} else {
			screenRow := virtualIdx - sbLen
			line = buildScreenLine(handle.vte, screenRow, screenWidth)
		}

		applySelectionToLine(line, row, startRow, startCol, endRow, endCol)
		b.WriteString(line.Render())
	}

	return b.String(), true
}

func (m *Manager) ExtractText(nodeID model.NodeID, scrollOffset, height, startRow, startCol, endRow, endCol int) string {
	m.mu.Lock()
	handle, ok := m.sessions[nodeID]
	m.mu.Unlock()
	if !ok {
		return ""
	}
	handle.mu.Lock()
	defer handle.mu.Unlock()

	startLine, endLine, sbLen, screenWidth := m.visibleLineRange(handle, scrollOffset, height)
	sb := handle.vte.Scrollback()

	var lines []string

	for row := startRow; row <= endRow && row < height; row++ {
		virtualIdx := startLine + row
		if virtualIdx >= endLine {
			break
		}

		colStart := 0
		colEnd := screenWidth - 1
		if row == startRow {
			colStart = startCol
		}
		if row == endRow {
			colEnd = endCol
		}

		var lineText strings.Builder
		for x := colStart; x <= colEnd; x++ {
			var cell *uv.Cell
			if virtualIdx < sbLen && sb != nil {
				cell = sb.CellAt(x, virtualIdx)
			} else {
				cell = handle.vte.CellAt(x, virtualIdx-sbLen)
			}
			if cell == nil || cell.Width == 0 {
				continue
			}
			if cell.Content == "" || cell.Content == " " {
				lineText.WriteString(" ")
			} else {
				lineText.WriteString(cell.Content)
			}
		}

		lines = append(lines, strings.TrimRight(lineText.String(), " "))
	}

	return strings.Join(lines, "\n")
}

func (m *Manager) RenderScrollback(nodeID model.NodeID, offset, height int) (string, bool) {
	m.mu.Lock()
	handle, ok := m.sessions[nodeID]
	m.mu.Unlock()
	if !ok {
		return "", false
	}
	handle.mu.Lock()
	defer handle.mu.Unlock()

	sb := handle.vte.Scrollback()
	if sb == nil || offset <= 0 {
		return handle.cachedContent, true
	}

	startLine, endLine, sbLen, _ := m.visibleLineRange(handle, offset, height)

	screenLines := strings.Split(handle.vte.Render(), "\n")

	var b strings.Builder

	for i := startLine; i < endLine && i < sbLen; i++ {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString("\x1b[0m")
		if line := sb.Line(i); line != nil {
			b.WriteString(line.Render())
		}
	}

	screenStart := 0
	if startLine > sbLen {
		screenStart = startLine - sbLen
	}
	screenEnd := endLine - sbLen
	if screenEnd > len(screenLines) {
		screenEnd = len(screenLines)
	}
	if screenStart < screenEnd {
		if b.Len() > 0 {
			b.WriteString("\n\x1b[0m")
		}
		b.WriteString(strings.Join(screenLines[screenStart:screenEnd], "\n"))
	}

	return b.String(), true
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

func (m *Manager) IsRunning(nodeID model.NodeID) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	handle, ok := m.sessions[nodeID]
	return ok && handle.Running
}

// Disconnect is a no-op for the local manager.
func (m *Manager) Disconnect() {}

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
