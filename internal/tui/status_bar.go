package tui

import (
	"fmt"

	"github.com/gngeorgiev/agen3/internal/model"
)

// StatusBar renders the bottom status bar.
type StatusBar struct {
	width int
}

// NewStatusBar creates a new status bar.
func NewStatusBar() *StatusBar {
	return &StatusBar{}
}

// SetWidth updates the status bar width.
func (sb *StatusBar) SetWidth(width int) {
	sb.width = width
}

// Render returns the status bar content.
func (sb *StatusBar) Render(mode InputMode, activeNode *model.TreeNode, prefix string) string {
	modeStr := ""
	switch mode {
	case ModeNormal:
		modeStr = statusModeStyle.Render(" NORMAL ")
	case ModePrefix:
		modeStr = statusPrefixStyle.Render(fmt.Sprintf(" PREFIX (%s+…) ", prefix))
	case ModeInsert:
		modeStr = statusModeStyle.Render(" INSERT ")
	case ModeDialog:
		modeStr = statusModeStyle.Render(" DIALOG ")
	}

	nodeName := ""
	if activeNode != nil && !activeNode.IsRoot {
		nodeName = fmt.Sprintf("  %s [%s]", activeNode.Name, activeNode.ID)
	}

	hint := fmt.Sprintf("  %s? help", prefix)

	content := fmt.Sprintf("%s%s%s", modeStr, nodeName, hint)

	return statusBarStyle.Width(sb.width).Render(content)
}
