package tui

// Selection represents an active text selection in the terminal pane.
// Coordinates are screen-relative: row 0 = top of visible area,
// col 0 = first column of the terminal pane content.
type Selection struct {
	StartRow, StartCol int
	EndRow, EndCol     int
	Active             bool // true while mouse button is held during drag
	ScrollOffset       int  // scrollOffset at time of selection, for coordinate adjustment
}

// Normalized returns the selection coordinates in forward order
// (start <= end), handling the case where the user dragged upward/leftward.
func (s *Selection) Normalized() (startRow, startCol, endRow, endCol int) {
	sr, sc, er, ec := s.StartRow, s.StartCol, s.EndRow, s.EndCol
	if sr > er || (sr == er && sc > ec) {
		sr, sc, er, ec = er, ec, sr, sc
	}
	return sr, sc, er, ec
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
	return true // middle rows are fully selected
}
