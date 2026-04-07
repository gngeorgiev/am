package tui

import "testing"

func TestCalculateLayout(t *testing.T) {
	l := CalculateLayout(120, 40, 30)

	if l.TreePaneWidth != 30 {
		t.Fatalf("expected tree width 30, got %d", l.TreePaneWidth)
	}
	if l.TermPaneWidth != 89 { // 120 - 30 - 1 (divider)
		t.Fatalf("expected term width 89, got %d", l.TermPaneWidth)
	}
	if l.ContentHeight != 39 { // 40 - 1 (status bar)
		t.Fatalf("expected content height 39, got %d", l.ContentHeight)
	}
	if l.StatusBarHeight != 1 {
		t.Fatalf("expected status bar height 1, got %d", l.StatusBarHeight)
	}
}

func TestCalculateLayoutNoTree(t *testing.T) {
	l := CalculateLayout(120, 40, 0)

	if l.TreePaneWidth != 0 {
		t.Fatalf("expected tree width 0, got %d", l.TreePaneWidth)
	}
	if l.TermPaneWidth != 120 { // 120 - 0 (no divider when tree hidden)
		t.Fatalf("expected term width 120, got %d", l.TermPaneWidth)
	}
}

func TestCalculateLayoutSmall(t *testing.T) {
	l := CalculateLayout(20, 5, 30)

	// Term width should clamp to 0 when tree is wider than total
	if l.TermPaneWidth != 0 {
		t.Fatalf("expected term width 0, got %d", l.TermPaneWidth)
	}
	if l.ContentHeight != 4 {
		t.Fatalf("expected content height 4, got %d", l.ContentHeight)
	}
}
