package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// DialogKind identifies the type of dialog.
type DialogKind int

const (
	DialogConfirm DialogKind = iota
	DialogInput
)

// dialogResultMsg is sent when a dialog completes.
type dialogResultMsg struct {
	Kind      DialogKind
	Confirmed bool
	Input     string
}

// Dialog renders a modal dialog overlay.
type Dialog struct {
	kind      DialogKind
	title     string
	message   string
	input     string
	cursor    int
	active    bool
	width     int
	selectAll bool // when true, first keystroke replaces the entire input
}

// NewConfirmDialog creates a Yes/No confirmation dialog.
func NewConfirmDialog(title, message string) *Dialog {
	return &Dialog{
		kind:    DialogConfirm,
		title:   title,
		message: message,
		active:  true,
	}
}

// NewInputDialog creates a text input dialog.
// If defaultValue is non-empty, the first keystroke replaces it.
func NewInputDialog(title, defaultValue string) *Dialog {
	return &Dialog{
		kind:      DialogInput,
		title:     title,
		input:     defaultValue,
		cursor:    len([]rune(defaultValue)),
		active:    true,
		selectAll: defaultValue != "",
	}
}

// Active returns whether the dialog is showing.
func (d *Dialog) Active() bool {
	return d != nil && d.active
}

// SetWidth sets the dialog width.
func (d *Dialog) SetWidth(w int) {
	d.width = w
}

// InsertText inserts text at the cursor position (for paste support).
func (d *Dialog) InsertText(text string) {
	if d.kind != DialogInput {
		return
	}
	// Strip newlines — dialog is single-line input.
	text = strings.ReplaceAll(text, "\n", " ")
	text = strings.ReplaceAll(text, "\r", "")
	runes := []rune(d.input)
	d.input = string(runes[:d.cursor]) + text + string(runes[d.cursor:])
	d.cursor += len([]rune(text))
}

// Update handles input for the dialog.
func (d *Dialog) Update(msg tea.KeyPressMsg) tea.Cmd {
	keystroke := msg.String()

	switch d.kind {
	case DialogConfirm:
		switch keystroke {
		case "y", "Y", "enter":
			d.active = false
			return func() tea.Msg {
				return dialogResultMsg{Kind: DialogConfirm, Confirmed: true}
			}
		case "n", "N", "escape", "esc":
			d.active = false
			return func() tea.Msg {
				return dialogResultMsg{Kind: DialogConfirm, Confirmed: false}
			}
		}

	case DialogInput:
		// If selectAll is set, first printable keystroke replaces the entire input.
		if d.selectAll && keystroke != "enter" && keystroke != "escape" && keystroke != "esc" &&
			keystroke != "left" && keystroke != "right" && keystroke != "backspace" {
			d.selectAll = false
			if keystroke == "space" {
				d.input = " "
				d.cursor = 1
			} else if len(keystroke) >= 1 {
				d.input = keystroke
				d.cursor = len([]rune(keystroke))
			}
			return nil
		}
		d.selectAll = false

		runes := []rune(d.input)
		switch keystroke {
		case "enter":
			d.active = false
			return func() tea.Msg {
				return dialogResultMsg{Kind: DialogInput, Confirmed: true, Input: d.input}
			}
		case "escape", "esc":
			d.active = false
			return func() tea.Msg {
				return dialogResultMsg{Kind: DialogInput, Confirmed: false}
			}
		case "backspace":
			if d.cursor > 0 {
				d.input = string(runes[:d.cursor-1]) + string(runes[d.cursor:])
				d.cursor--
			}
		case "left":
			if d.cursor > 0 {
				d.cursor--
			}
		case "right":
			if d.cursor < len(runes) {
				d.cursor++
			}
		case "space":
			d.input = string(runes[:d.cursor]) + " " + string(runes[d.cursor:])
			d.cursor++
		default:
			// Insert printable character(s)
			if len(keystroke) >= 1 {
				d.input = string(runes[:d.cursor]) + keystroke + string(runes[d.cursor:])
				d.cursor += len([]rune(keystroke))
			}
		}
	}

	return nil
}

// Render returns the dialog overlay content.
func (d *Dialog) Render() string {
	if !d.active {
		return ""
	}

	w := 50
	if d.width > 0 && d.width < w+10 {
		w = d.width - 10
	}
	if w < 20 {
		w = 20
	}

	style := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#5555FF")).
		Padding(1, 2).
		Width(w)

	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FFFFFF"))

	var content strings.Builder
	content.WriteString(titleStyle.Render(d.title))
	content.WriteString("\n\n")

	switch d.kind {
	case DialogConfirm:
		content.WriteString(d.message)
		content.WriteString("\n\n")
		content.WriteString("[y]es  [n]o")
	case DialogInput:
		content.WriteString(d.input)
		content.WriteString("_")
		content.WriteString("\n\n")
		content.WriteString("Enter to confirm, Esc to cancel")
	}

	return style.Render(content.String())
}
