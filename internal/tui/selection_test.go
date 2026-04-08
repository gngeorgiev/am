package tui

import "testing"

func TestSelection_Normalized(t *testing.T) {
	tests := []struct {
		name                           string
		startRow, startCol, endRow, endCol int
		wantSR, wantSC, wantER, wantEC    int
	}{
		{
			name:     "already forward",
			startRow: 1, startCol: 5, endRow: 3, endCol: 10,
			wantSR: 1, wantSC: 5, wantER: 3, wantEC: 10,
		},
		{
			name:     "dragged upward",
			startRow: 3, startCol: 10, endRow: 1, endCol: 5,
			wantSR: 1, wantSC: 5, wantER: 3, wantEC: 10,
		},
		{
			name:     "same row dragged left",
			startRow: 2, startCol: 15, endRow: 2, endCol: 3,
			wantSR: 2, wantSC: 3, wantER: 2, wantEC: 15,
		},
		{
			name:     "same row forward",
			startRow: 2, startCol: 3, endRow: 2, endCol: 15,
			wantSR: 2, wantSC: 3, wantER: 2, wantEC: 15,
		},
		{
			name:     "single cell",
			startRow: 5, startCol: 5, endRow: 5, endCol: 5,
			wantSR: 5, wantSC: 5, wantER: 5, wantEC: 5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &Selection{
				StartRow: tt.startRow, StartCol: tt.startCol,
				EndRow: tt.endRow, EndCol: tt.endCol,
			}
			sr, sc, er, ec := s.Normalized()
			if sr != tt.wantSR || sc != tt.wantSC || er != tt.wantER || ec != tt.wantEC {
				t.Errorf("Normalized() = (%d,%d,%d,%d), want (%d,%d,%d,%d)",
					sr, sc, er, ec, tt.wantSR, tt.wantSC, tt.wantER, tt.wantEC)
			}
		})
	}
}

func TestCellInSelection(t *testing.T) {
	// Selection from (1,5) to (3,10)
	sr, sc, er, ec := 1, 5, 3, 10

	tests := []struct {
		name     string
		row, col int
		want     bool
	}{
		{"before selection", 0, 5, false},
		{"after selection", 4, 0, false},
		{"start row before col", 1, 3, false},
		{"start row at col", 1, 5, true},
		{"start row after col", 1, 20, true},
		{"middle row col 0", 2, 0, true},
		{"middle row col 50", 2, 50, true},
		{"end row before col", 3, 3, true},
		{"end row at col", 3, 10, true},
		{"end row after col", 3, 15, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := cellInSelection(tt.row, tt.col, sr, sc, er, ec)
			if got != tt.want {
				t.Errorf("cellInSelection(%d, %d, %d, %d, %d, %d) = %v, want %v",
					tt.row, tt.col, sr, sc, er, ec, got, tt.want)
			}
		})
	}

	// Single-row selection from (2,5) to (2,10)
	t.Run("single row within", func(t *testing.T) {
		if !cellInSelection(2, 7, 2, 5, 2, 10) {
			t.Error("expected cell (2,7) in selection (2,5)-(2,10)")
		}
	})
	t.Run("single row outside left", func(t *testing.T) {
		if cellInSelection(2, 3, 2, 5, 2, 10) {
			t.Error("expected cell (2,3) outside selection (2,5)-(2,10)")
		}
	})
	t.Run("single row outside right", func(t *testing.T) {
		if cellInSelection(2, 12, 2, 5, 2, 10) {
			t.Error("expected cell (2,12) outside selection (2,5)-(2,10)")
		}
	})
}
