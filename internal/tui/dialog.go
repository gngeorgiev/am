package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/gngeorgiev/am/internal/config"
)

// DialogKind identifies the type of dialog.
type DialogKind int

const (
	DialogConfirm DialogKind = iota
	DialogInput
	DialogSelect
	DialogInputSelect // text input with filterable option list
)

// dialogResultMsg is sent when a dialog completes.
type dialogResultMsg struct {
	Kind        DialogKind
	Confirmed   bool
	Input       string
	SelectedIdx int // index of selected option for DialogSelect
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
	dcfg      *config.DialogConfig // nil uses hardcoded defaults

	// DialogSelect fields
	options       []string // all options for DialogSelect
	filtered      []int    // indices into options matching the current filter
	filter        string   // search text for filtering options
	selected      int      // index into filtered list
	listScroll    int      // scroll offset for the visible list
	listHeight    int      // visible option count
	userNavigated bool     // true after user presses up/down in InputSelect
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

// NewSelectDialog creates a list selection dialog with search filtering.
func NewSelectDialog(title string, options []string) *Dialog {
	filtered := make([]int, len(options))
	for i := range options {
		filtered[i] = i
	}
	h := 10
	if len(options) < h {
		h = len(options)
	}
	return &Dialog{
		kind:       DialogSelect,
		title:      title,
		options:    options,
		filtered:   filtered,
		active:     true,
		listHeight: h,
	}
}

// NewInputSelectDialog creates a dialog with a text input and a filterable
// option list. Enter submits the input text — whether it matches a listed
// option or is a new value.
func NewInputSelectDialog(title, defaultValue string, options []string) *Dialog {
	filtered := make([]int, len(options))
	for i := range options {
		filtered[i] = i
	}
	h := 10
	if len(options) < h {
		h = len(options)
	}
	return &Dialog{
		kind:       DialogInputSelect,
		title:      title,
		input:      defaultValue,
		cursor:     len([]rune(defaultValue)),
		options:    options,
		filtered:   filtered,
		active:     true,
		selectAll:  defaultValue != "",
		listHeight: h,
	}
}

// SelectedOriginalIdx returns the original index into the options slice
// for the currently highlighted filtered entry, or -1 if none.
func (d *Dialog) SelectedOriginalIdx() int {
	if d.selected >= 0 && d.selected < len(d.filtered) {
		return d.filtered[d.selected]
	}
	return -1
}

// SelectedOption returns the currently highlighted option text.
func (d *Dialog) SelectedOption() string {
	idx := d.SelectedOriginalIdx()
	if idx >= 0 && idx < len(d.options) {
		return d.options[idx]
	}
	return ""
}

// refilter updates the filtered index list based on the current filter text.
func (d *Dialog) refilter() {
	d.filtered = d.filtered[:0]
	lower := strings.ToLower(d.filter)
	for i, opt := range d.options {
		if strings.Contains(strings.ToLower(opt), lower) {
			d.filtered = append(d.filtered, i)
		}
	}
	d.selected = 0
	d.listScroll = 0
}

// Active returns whether the dialog is showing.
func (d *Dialog) Active() bool {
	return d != nil && d.active
}

// SetWidth sets the dialog width.
func (d *Dialog) SetWidth(w int) {
	d.width = w
}

// SetConfig sets the dialog style configuration.
func (d *Dialog) SetConfig(cfg *config.DialogConfig) {
	d.dcfg = cfg
	if cfg != nil && (d.kind == DialogSelect || d.kind == DialogInputSelect) && cfg.SelectHeight > 0 {
		d.listHeight = cfg.SelectHeight
		if d.listHeight > len(d.options) {
			d.listHeight = len(d.options)
		}
	}
}

// InsertText inserts text at the cursor position (for paste support).
func (d *Dialog) InsertText(text string) {
	if d.kind != DialogInput && d.kind != DialogInputSelect {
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

	case DialogInputSelect:
		// First printable keystroke replaces entire input when selectAll is set.
		if d.selectAll && keystroke != "enter" && keystroke != "escape" && keystroke != "esc" &&
			keystroke != "left" && keystroke != "right" && keystroke != "backspace" &&
			keystroke != "up" && keystroke != "down" {
			d.selectAll = false
			ch := keystroke
			if ch == "space" {
				ch = " "
			}
			if len([]rune(ch)) != 1 {
				return nil // ignore multi-char key names (tab, etc.)
			}
			d.input = ch
			d.cursor = 1
			d.filter = d.input
			d.refilter()
			return nil
		}
		d.selectAll = false

		runes := []rune(d.input)
		switch keystroke {
		case "enter":
			d.active = false
			// Use the highlighted option if the user navigated to it, or if
			// typing narrowed the list to a single match. Otherwise return the
			// raw input text so the user can create new entries.
			result := d.input
			if sel := d.SelectedOption(); sel != "" && (d.userNavigated || len(d.filtered) == 1) {
				result = sel
			}
			inp := result
			return func() tea.Msg {
				return dialogResultMsg{Kind: DialogInputSelect, Confirmed: true, Input: inp}
			}
		case "escape", "esc":
			d.active = false
			return func() tea.Msg {
				return dialogResultMsg{Kind: DialogInputSelect, Confirmed: false}
			}
		case "down":
			d.userNavigated = true
			if d.selected < len(d.filtered)-1 {
				d.selected++
				if d.selected >= d.listScroll+d.listHeight {
					d.listScroll = d.selected - d.listHeight + 1
				}
			}
		case "up":
			d.userNavigated = true
			if d.selected > 0 {
				d.selected--
				if d.selected < d.listScroll {
					d.listScroll = d.selected
				}
			}
		case "backspace":
			if d.cursor > 0 {
				d.input = string(runes[:d.cursor-1]) + string(runes[d.cursor:])
				d.cursor--
				d.filter = d.input
				d.refilter()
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
			d.filter = d.input
			d.refilter()
		default:
			if len(keystroke) >= 1 {
				d.input = string(runes[:d.cursor]) + keystroke + string(runes[d.cursor:])
				d.cursor += len([]rune(keystroke))
				d.filter = d.input
				d.refilter()
			}
		}

	case DialogSelect:
		switch keystroke {
		case "enter":
			d.active = false
			origIdx := d.SelectedOriginalIdx()
			return func() tea.Msg {
				return dialogResultMsg{Kind: DialogSelect, Confirmed: true, Input: d.SelectedOption(), SelectedIdx: origIdx}
			}
		case "escape", "esc":
			d.active = false
			return func() tea.Msg {
				return dialogResultMsg{Kind: DialogSelect, Confirmed: false}
			}
		case "j", "down":
			if d.selected < len(d.filtered)-1 {
				d.selected++
				if d.selected >= d.listScroll+d.listHeight {
					d.listScroll = d.selected - d.listHeight + 1
				}
			}
		case "k", "up":
			if d.selected > 0 {
				d.selected--
				if d.selected < d.listScroll {
					d.listScroll = d.selected
				}
			}
		case "backspace":
			runes := []rune(d.filter)
			if len(runes) > 0 {
				d.filter = string(runes[:len(runes)-1])
				d.refilter()
			}
		default:
			// Printable characters update the search filter.
			ch := keystroke
			if ch == "space" {
				ch = " "
			}
			if len([]rune(ch)) == 1 {
				d.filter += ch
				d.refilter()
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

	// Resolve dialog config with defaults.
	borderColor := "#5555FF"
	titleColor := "#FFFFFF"
	selFg := "#FFFFFF"
	selBg := "#5555FF"
	w := 50
	if d.kind == DialogSelect || d.kind == DialogInputSelect {
		w = 70
	}
	if d.dcfg != nil {
		if d.dcfg.Border != "" {
			borderColor = d.dcfg.Border
		}
		if d.dcfg.Title != "" {
			titleColor = d.dcfg.Title
		}
		if d.dcfg.SelectFg != "" {
			selFg = d.dcfg.SelectFg
		}
		if d.dcfg.SelectBg != "" {
			selBg = d.dcfg.SelectBg
		}
		if (d.kind == DialogSelect || d.kind == DialogInputSelect) && d.dcfg.SelectWidth > 0 {
			w = d.dcfg.SelectWidth
		} else if d.dcfg.Width > 0 {
			w = d.dcfg.Width
		}
	}
	if d.width > 0 && d.width < w+10 {
		w = d.width - 10
	}
	if w < 20 {
		w = 20
	}

	style := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(borderColor)).
		Padding(1, 2).
		Width(w)

	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(titleColor))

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
	case DialogSelect:
		// Search filter input
		if d.filter != "" {
			content.WriteString("/" + d.filter + "_\n\n")
		}

		selectedStyle := lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(selFg)).
			Background(lipgloss.Color(selBg))
		end := d.listScroll + d.listHeight
		if end > len(d.filtered) {
			end = len(d.filtered)
		}
		if len(d.filtered) == 0 {
			content.WriteString("  (no matches)")
		}
		maxOptLen := w - 6 // account for prefix "▸ " and padding
		for i := d.listScroll; i < end; i++ {
			optIdx := d.filtered[i]
			text := d.options[optIdx]
			runes := []rune(text)
			if len(runes) > maxOptLen {
				text = string(runes[:maxOptLen-1]) + "…"
			}
			if i == d.selected {
				content.WriteString(selectedStyle.Render("▸ " + text))
			} else {
				content.WriteString("  " + text)
			}
			if i < end-1 {
				content.WriteString("\n")
			}
		}
		content.WriteString("\n\n")
		content.WriteString("j/k:nav  type:filter  Enter:select  Esc:cancel")
	case DialogInputSelect:
		// Input line
		content.WriteString(d.input)
		content.WriteString("_\n\n")

		selectedStyle := lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(selFg)).
			Background(lipgloss.Color(selBg))
		end := d.listScroll + d.listHeight
		if end > len(d.filtered) {
			end = len(d.filtered)
		}
		if len(d.filtered) == 0 {
			content.WriteString("  (no matches — Enter to create)")
		}
		maxOptLen := w - 6
		for i := d.listScroll; i < end; i++ {
			optIdx := d.filtered[i]
			text := d.options[optIdx]
			runes := []rune(text)
			if len(runes) > maxOptLen {
				text = string(runes[:maxOptLen-1]) + "…"
			}
			if i == d.selected {
				content.WriteString(selectedStyle.Render("▸ " + text))
			} else {
				content.WriteString("  " + text)
			}
			if i < end-1 {
				content.WriteString("\n")
			}
		}
		content.WriteString("\n\n")
		content.WriteString("↑/↓:nav  Enter:select/create  Esc:cancel")
	}

	return style.Render(content.String())
}
