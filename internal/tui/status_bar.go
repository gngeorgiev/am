package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/gngeorgiev/agen3/internal/config"
	"github.com/gngeorgiev/agen3/internal/model"
)

// StatusBar renders the bottom status bar.
type StatusBar struct {
	width int
	cfg   *config.Config
}

// NewStatusBar creates a new status bar.
func NewStatusBar(cfg *config.Config) *StatusBar {
	return &StatusBar{cfg: cfg}
}

// SetWidth updates the status bar width.
func (sb *StatusBar) SetWidth(width int) {
	sb.width = width
}

// Render returns the status bar content.
func (sb *StatusBar) Render(mode InputMode, activeNode *model.TreeNode, prefix string) string {
	// Pick the template for the current mode.
	tmpl := ""
	switch mode {
	case ModeNormal:
		tmpl = sb.cfg.Style.StatusBar.Normal
	case ModeInsert:
		tmpl = sb.cfg.Style.StatusBar.Insert
	case ModePrefix:
		tmpl = sb.cfg.Style.StatusBar.Prefix
	case ModeDialog:
		tmpl = sb.cfg.Style.StatusBar.Dialog
	}

	// Build replacement values.
	name := ""
	id := ""
	sessionID := ""
	workDir := ""
	if activeNode != nil && !activeNode.IsRoot {
		name = activeNode.Name
		id = string(activeNode.ID)
		sessionID = activeNode.SessionID
		workDir = activeNode.WorkDir
	}

	modeName := ""
	switch mode {
	case ModeNormal:
		modeName = "NORMAL"
	case ModeInsert:
		modeName = "INSERT"
	case ModePrefix:
		modeName = "PREFIX"
	case ModeDialog:
		modeName = "DIALOG"
	}

	// Pick mode badge colors from config.
	var modeColors config.ColorPair
	switch mode {
	case ModeNormal:
		modeColors = sb.cfg.Style.StatusBar.NormalColors
	case ModeInsert:
		modeColors = sb.cfg.Style.StatusBar.InsertColors
	case ModePrefix:
		modeColors = sb.cfg.Style.StatusBar.PrefixColors
	case ModeDialog:
		modeColors = sb.cfg.Style.StatusBar.DialogColors
	}

	modeStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(modeColors.Fg)).
		Background(lipgloss.Color(modeColors.Bg))
	styledMode := modeStyle.Render(" " + modeName + " ")

	// Simple replacements.
	r := strings.NewReplacer(
		"{mode}", styledMode,
		"{name}", name,
		"{id}", id,
		"{session_id}", sessionID,
		"{prefix}", prefix,
		"{workdir}", workDir,
	)
	content := r.Replace(tmpl)

	// Expand {key:ACTION} and {bind:ACTION} patterns.
	content = sb.expandKeyBindings(content, prefix)

	barColors := sb.cfg.Style.StatusBar.BarColors
	barStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(barColors.Fg)).
		Background(lipgloss.Color(barColors.Bg)).
		PaddingLeft(1).
		PaddingRight(1)

	return barStyle.Width(sb.width).Render(content)
}

// expandKeyBindings replaces {key:action} and {bind:action} with actual bindings.
func (sb *StatusBar) expandKeyBindings(s string, prefix string) string {
	for {
		// Find {key:...} or {bind:...}
		keyIdx := strings.Index(s, "{key:")
		bindIdx := strings.Index(s, "{bind:")

		idx := -1
		isBind := false
		if keyIdx >= 0 && (bindIdx < 0 || keyIdx < bindIdx) {
			idx = keyIdx
		} else if bindIdx >= 0 {
			idx = bindIdx
			isBind = true
		}

		if idx < 0 {
			break
		}

		end := strings.Index(s[idx:], "}")
		if end < 0 {
			break
		}
		end += idx

		// Extract action name.
		var action string
		if isBind {
			action = s[idx+6 : end] // len("{bind:") = 6
		} else {
			action = s[idx+5 : end] // len("{key:") = 5
		}

		key := sb.cfg.Keys.GetBinding(config.Action(action))
		replacement := key
		if isBind && key != "" {
			replacement = prefix + " → " + key
		}

		s = s[:idx] + replacement + s[end+1:]
	}

	return s
}
