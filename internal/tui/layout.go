package tui

// Layout holds calculated dimensions for the TUI panes.
type Layout struct {
	TotalWidth      int
	TotalHeight     int
	TreePaneWidth   int
	TermPaneWidth   int
	ContentHeight   int // TotalHeight - status bar
	StatusBarHeight int
}

const statusBarHeight = 1

// CalculateLayout computes pane dimensions from total size and tree width.
func CalculateLayout(totalWidth, totalHeight, treePaneWidth int) Layout {
	dividerWidth := 0
	if treePaneWidth > 0 {
		dividerWidth = 1
	}
	termWidth := totalWidth - treePaneWidth - dividerWidth
	if termWidth < 0 {
		termWidth = 0
	}
	contentHeight := totalHeight - statusBarHeight
	if contentHeight < 0 {
		contentHeight = 0
	}
	return Layout{
		TotalWidth:      totalWidth,
		TotalHeight:     totalHeight,
		TreePaneWidth:   treePaneWidth,
		TermPaneWidth:   termWidth,
		ContentHeight:   contentHeight,
		StatusBarHeight: statusBarHeight,
	}
}
