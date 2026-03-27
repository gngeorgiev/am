package tui

import (
	"charm.land/lipgloss/v2"
	"github.com/gngeorgiev/agen3/internal/config"
)

var (
	// Tree view base style (padding only, colors from config)
	treeStyle = lipgloss.NewStyle().
			PaddingLeft(1).
			PaddingRight(1)
)

// styleFromColorPair builds a lipgloss style from a config ColorPair.
func styleFromColorPair(cp config.ColorPair) lipgloss.Style {
	s := lipgloss.NewStyle()
	if cp.Fg != "" {
		s = s.Foreground(lipgloss.Color(cp.Fg))
	}
	if cp.Bg != "" {
		s = s.Background(lipgloss.Color(cp.Bg))
	}
	if cp.Bold {
		s = s.Bold(true)
	}
	return s
}
