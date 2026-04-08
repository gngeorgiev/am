package pty

import (
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/vt"
	"github.com/gngeorgiev/agen3/internal/model"
)

// setupTestSession creates a Manager with a fake session containing the given
// text written to a VT emulator. This avoids needing a real PTY.
func setupTestSession(t *testing.T, width, height int, text string) (*Manager, model.NodeID) {
	t.Helper()
	m := NewManager()
	id := model.NodeID("test-sel")

	vte := vt.NewEmulator(width, height)
	vte.Write([]byte(text))

	handle := &SessionHandle{
		NodeID:  id,
		Running: true,
		vte:     vte,
		stopCh:  make(chan struct{}),
	}
	m.sessions[id] = handle
	m.everRan[id] = true
	return m, id
}

func TestCellInSelection(t *testing.T) {
	tests := []struct {
		name                               string
		row, col, sr, sc, er, ec int
		want                               bool
	}{
		{"before start row", 0, 5, 1, 3, 3, 10, false},
		{"after end row", 4, 5, 1, 3, 3, 10, false},
		{"start row before col", 1, 2, 1, 3, 3, 10, false},
		{"start row at col", 1, 3, 1, 3, 3, 10, true},
		{"start row past col", 1, 50, 1, 3, 3, 10, true},
		{"middle row", 2, 0, 1, 3, 3, 10, true},
		{"end row at col", 3, 10, 1, 3, 3, 10, true},
		{"end row past col", 3, 11, 1, 3, 3, 10, false},
		{"single row in range", 2, 5, 2, 3, 2, 8, true},
		{"single row before", 2, 1, 2, 3, 2, 8, false},
		{"single row after", 2, 10, 2, 3, 2, 8, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := cellInSelection(tt.row, tt.col, tt.sr, tt.sc, tt.er, tt.ec)
			if got != tt.want {
				t.Errorf("cellInSelection(%d,%d, %d,%d,%d,%d) = %v, want %v",
					tt.row, tt.col, tt.sr, tt.sc, tt.er, tt.ec, got, tt.want)
			}
		})
	}
}

func TestBuildScreenLine(t *testing.T) {
	vte := vt.NewEmulator(10, 3)
	vte.Write([]byte("hello"))

	line := buildScreenLine(vte, 0, 10)
	if len(line) != 10 {
		t.Fatalf("expected line length 10, got %d", len(line))
	}
	// First 5 cells should spell "hello"
	got := line.String()
	if !strings.HasPrefix(got, "hello") {
		t.Errorf("expected line to start with %q, got %q", "hello", got)
	}
}

func TestCloneLine(t *testing.T) {
	src := uv.Line{
		{Content: "a", Width: 1},
		{Content: "b", Width: 1},
	}
	cloned := cloneLine(src, 5)
	if len(cloned) != 5 {
		t.Fatalf("expected length 5, got %d", len(cloned))
	}
	if cloned[0].Content != "a" || cloned[1].Content != "b" {
		t.Error("cloned content doesn't match source")
	}
	// Padding should be EmptyCell
	if cloned[2].Content != " " || cloned[2].Width != 1 {
		t.Error("padding cells should be EmptyCell")
	}
}

func TestApplySelectionToLine(t *testing.T) {
	line := uv.Line{
		{Content: "a", Width: 1, Style: uv.Style{}},
		{Content: "b", Width: 1, Style: uv.Style{}},
		{Content: "c", Width: 1, Style: uv.Style{}},
		{Content: "d", Width: 1, Style: uv.Style{}},
	}
	// Select columns 1-2 on row 0 (single-row selection on row 0)
	applySelectionToLine(line, 0, 0, 1, 0, 2)

	if line[0].Style.Attrs&uv.AttrReverse != 0 {
		t.Error("cell 0 should not have reverse")
	}
	if line[1].Style.Attrs&uv.AttrReverse == 0 {
		t.Error("cell 1 should have reverse")
	}
	if line[2].Style.Attrs&uv.AttrReverse == 0 {
		t.Error("cell 2 should have reverse")
	}
	if line[3].Style.Attrs&uv.AttrReverse != 0 {
		t.Error("cell 3 should not have reverse")
	}
}

func TestExtractText(t *testing.T) {
	// Write two lines of text to a 20x5 emulator
	m, id := setupTestSession(t, 20, 5, "Hello, World!\r\nSecond line here")

	// Select "World" on first line (cols 7-11, row 0)
	text := m.ExtractText(id, 0, 5, 0, 7, 0, 11)
	if text != "World" {
		t.Errorf("expected %q, got %q", "World", text)
	}

	// Select across two lines
	text = m.ExtractText(id, 0, 5, 0, 7, 1, 5)
	lines := strings.Split(text, "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d: %q", len(lines), text)
	}
	if !strings.HasPrefix(lines[0], "World") {
		t.Errorf("first line should start with %q, got %q", "World", lines[0])
	}
	if !strings.HasPrefix(lines[1], "Second") {
		t.Errorf("second line should start with %q, got %q", "Second", lines[1])
	}
}

func TestRenderWithSelection(t *testing.T) {
	m, id := setupTestSession(t, 20, 5, "ABCDE\r\nFGHIJ")

	// Select "BCD" on first row (cols 1-3)
	content, ok := m.RenderWithSelection(id, 0, 5, 0, 1, 0, 3)
	if !ok {
		t.Fatal("expected ok=true")
	}
	if content == "" {
		t.Fatal("expected non-empty content")
	}

	// The rendered content should contain reverse video escape sequence
	// \x1b[7m enables reverse video
	if !strings.Contains(content, "\x1b[7m") {
		t.Error("expected reverse video escape sequence in highlighted content")
	}
}

func TestExtractTextTrimsTrailingSpaces(t *testing.T) {
	m, id := setupTestSession(t, 20, 3, "Hi")

	// Select the entire first row (cols 0-19)
	text := m.ExtractText(id, 0, 3, 0, 0, 0, 19)
	if strings.HasSuffix(text, " ") {
		t.Errorf("expected trailing spaces trimmed, got %q", text)
	}
	if text != "Hi" {
		t.Errorf("expected %q, got %q", "Hi", text)
	}
}
