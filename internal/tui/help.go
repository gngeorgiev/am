package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/gngeorgiev/am/internal/config"
)

// helpEntry is a single keybinding row.
type helpEntry struct {
	Key         string
	Description string
}

// HelpPopup is a searchable keybinding reference overlay.
type HelpPopup struct {
	entries  []helpEntry
	filtered []helpEntry
	query    string
	cursor   int
	scroll   int
	active   bool
	width    int
	height   int
}

// NewHelpPopup creates a help popup from the current keymap config.
func NewHelpPopup(keys *config.KeysConfig, width, height int) *HelpPopup {
	entries := buildHelpEntries(keys)
	return &HelpPopup{
		entries:  entries,
		filtered: entries,
		active:   true,
		width:    width,
		height:   height,
	}
}

func buildHelpEntries(keys *config.KeysConfig) []helpEntry {
	// Ordered list of actions with human-readable descriptions.
	actions := []struct {
		action config.Action
		desc   string
	}{
		{config.ActionEnterSession, "Attach to session (insert mode)"},
		{config.ActionInsertMode, "Attach to session (insert mode)"},
		{config.ActionNewSession, "New session (in worktree or root)"},
		{config.ActionNewRootSession, "New session under root"},
		{config.ActionForkSession, "Fork session (child of cursor)"},
		{config.ActionDeleteSession, "Delete session"},
		{config.ActionRenameSession, "Rename session"},
		{config.ActionNewGroup, "New group"},
		{config.ActionMoveNode, "Move node to group"},
		{config.ActionTogglePin, "Pin/unpin node"},
		{config.ActionCursorUp, "Move cursor up"},
		{config.ActionCursorDown, "Move cursor down"},
		{config.ActionExpand, "Expand node"},
		{config.ActionCollapse, "Collapse node"},
		{config.ActionToggleNode, "Toggle expand/collapse node"},
		{config.ActionToggleTree, "Toggle tree pane"},
		{config.ActionNextSession, "Next session"},
		{config.ActionPrevSession, "Previous session"},
		{config.ActionWorktreeSession, "New worktree (from current branch)"},
		{config.ActionWorktreeRootSession, "New worktree from main under root"},
		{config.ActionOpenProject, "Open project in tmux"},
		{config.ActionQueueMessage, "Queue message for session"},
		{config.ActionCopySelection, "Copy selection to clipboard"},
		{config.ActionScrollUp, "Scroll terminal up"},
		{config.ActionScrollDown, "Scroll terminal down"},
		{config.ActionQuit, "Quit"},
		{config.ActionHelp, "Show this help"},
	}

	var entries []helpEntry
	for _, a := range actions {
		key := keys.GetBinding(a.action)
		if key == "" {
			continue
		}
		entries = append(entries, helpEntry{Key: key, Description: a.desc})
	}

	// Extra static entries.
	entries = append(entries,
		helpEntry{Key: keys.Prefix, Description: "Exit insert mode → normal mode"},
	)
	if keys.HoldPrefix != "" {
		entries = append(entries,
			helpEntry{Key: keys.HoldPrefix + "+key", Description: "Run prefix action while holding modifier"},
		)
	}

	return entries
}

// Active returns whether the popup is visible.
func (h *HelpPopup) Active() bool {
	return h != nil && h.active
}

// Update handles input for the help popup.
func (h *HelpPopup) Update(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()

	switch key {
	case "escape", "esc":
		h.active = false
		return func() tea.Msg { return dialogResultMsg{Kind: DialogConfirm, Confirmed: false} }
	case "up", "k":
		if h.cursor > 0 {
			h.cursor--
			h.ensureVisible()
		}
	case "down", "j":
		if h.cursor < len(h.filtered)-1 {
			h.cursor++
			h.ensureVisible()
		}
	case "backspace":
		if runes := []rune(h.query); len(runes) > 0 {
			h.query = string(runes[:len(runes)-1])
			h.applyFilter()
		}
	default:
		if len(key) == 1 || key == "space" {
			ch := key
			if key == "space" {
				ch = " "
			}
			h.query += ch
			h.applyFilter()
		}
	}

	return nil
}

func (h *HelpPopup) applyFilter() {
	if h.query == "" {
		h.filtered = h.entries
	} else {
		q := strings.ToLower(h.query)
		h.filtered = nil
		for _, e := range h.entries {
			if strings.Contains(strings.ToLower(e.Description), q) ||
				strings.Contains(strings.ToLower(e.Key), q) {
				h.filtered = append(h.filtered, e)
			}
		}
	}
	h.cursor = 0
	h.scroll = 0
}

func (h *HelpPopup) ensureVisible() {
	visibleRows := h.visibleRows()
	if h.cursor < h.scroll {
		h.scroll = h.cursor
	}
	if h.cursor >= h.scroll+visibleRows {
		h.scroll = h.cursor - visibleRows + 1
	}
}

// visibleRows returns how many entry rows fit in the popup body.
// Accounts for title (1), blank line (1), search bar (1), blank line (1), column header (1), bottom border padding.
func (h *HelpPopup) visibleRows() int {
	rows := h.height - 7 // border(2) + padding(2) + title + search + header
	if rows < 1 {
		rows = 1
	}
	return rows
}

// Render returns the popup content.
func (h *HelpPopup) Render() string {
	if !h.active {
		return ""
	}

	innerWidth := h.width - 6 // border(2) + padding(2*2)

	border := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#5555FF")).
		Padding(1, 2).
		Width(h.width - 2) // minus border

	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FFFFFF"))

	dimStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#888888"))

	keyStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#00CCFF")).
		Bold(true)

	highlightStyle := lipgloss.NewStyle().
		Background(lipgloss.Color("#333355"))

	var b strings.Builder

	b.WriteString(titleStyle.Render("Keybindings"))
	b.WriteString("\n")

	// Search bar
	searchPrefix := dimStyle.Render("search: ")
	b.WriteString(searchPrefix + h.query + "█")
	b.WriteString("\n\n")

	// Column header
	keyCol := 24
	header := fmt.Sprintf("%-*s  %s", keyCol, "Key", "Action")
	b.WriteString(dimStyle.Render(header))
	b.WriteString("\n")

	// Entries
	visRows := h.visibleRows()
	end := h.scroll + visRows
	if end > len(h.filtered) {
		end = len(h.filtered)
	}

	for i := h.scroll; i < end; i++ {
		e := h.filtered[i]
		keyStr := keyStyle.Render(fmt.Sprintf("%-*s", keyCol, e.Key))
		line := fmt.Sprintf("%s  %s", keyStr, e.Description)
		// Truncate to inner width (rough)
		if len(line) > innerWidth+20 { // account for ANSI codes
			line = line[:innerWidth+20]
		}
		if i == h.cursor {
			line = highlightStyle.Render(line)
		}
		b.WriteString(line)
		if i < end-1 {
			b.WriteString("\n")
		}
	}

	if len(h.filtered) == 0 {
		b.WriteString(dimStyle.Render("  no matches"))
	}

	return border.Render(b.String())
}
