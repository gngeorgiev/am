package tui

import (
	"charm.land/lipgloss/v2"
)

var (
	// Tree view styles
	treeStyle = lipgloss.NewStyle().
			PaddingLeft(1).
			PaddingRight(1)

	treeCursorStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(lipgloss.Color("#5555FF"))

	treeActiveStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#00FF00"))

	treeDimStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#666666"))

	// Divider
	dividerStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#444444"))

	// Status bar
	statusBarStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("#333333")).
			Foreground(lipgloss.Color("#CCCCCC")).
			PaddingLeft(1).
			PaddingRight(1)

	statusModeStyle = lipgloss.NewStyle().
			Bold(true).
			Background(lipgloss.Color("#5555FF")).
			Foreground(lipgloss.Color("#FFFFFF")).
			PaddingLeft(1).
			PaddingRight(1)

	statusPrefixStyle = lipgloss.NewStyle().
				Bold(true).
				Background(lipgloss.Color("#FF8800")).
				Foreground(lipgloss.Color("#FFFFFF")).
				PaddingLeft(1).
				PaddingRight(1)

	// Terminal placeholder
	termPlaceholderStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#666666")).
				Align(lipgloss.Center)
)
