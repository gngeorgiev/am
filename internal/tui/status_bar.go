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
func (sb *StatusBar) Render(mode InputMode, activeNode *model.TreeNode, prefix string, hasQueue bool) string {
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

	barColors := sb.cfg.Style.StatusBar.BarColors
	barTextStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(barColors.Fg)).
		Background(lipgloss.Color(barColors.Bg))

	// Simple replacements (without {mode} — handled separately below).
	queue := ""
	if hasQueue {
		queue = "⏳ queued"
	}

	r := strings.NewReplacer(
		"{name}", name,
		"{id}", id,
		"{session_id}", sessionID,
		"{prefix}", prefix,
		"{workdir}", workDir,
		"{queue}", queue,
	)
	expanded := r.Replace(tmpl)

	// Expand {key:ACTION} and {bind:ACTION} patterns.
	expanded = sb.expandKeyBindings(expanded, prefix)

	// Split on {mode}, style each text segment with bar colors, rejoin
	// with the mode badge. This prevents the badge's ANSI reset from
	// killing the bar background on subsequent text.
	parts := strings.Split(expanded, "{mode}")
	var segments []string
	for i, part := range parts {
		if i > 0 {
			segments = append(segments, styledMode)
		}
		if part != "" {
			segments = append(segments, barTextStyle.Render(part))
		}
	}
	content := strings.Join(segments, "")

	// If no {mode} was in the template, just style the whole thing.
	if !strings.Contains(tmpl, "{mode}") {
		content = barTextStyle.Render(expanded)
	}

	barBgStyle := lipgloss.NewStyle().
		Background(lipgloss.Color(barColors.Bg)).
		Width(sb.width)

	return barBgStyle.Render(content)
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
