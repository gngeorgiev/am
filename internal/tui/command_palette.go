package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/gngeorgiev/am/internal/config"
)

type commandPaletteEntry struct {
	Action      config.Action
	Title       string
	Key         string
	Description string
}

type commandPaletteResultMsg struct {
	Confirmed bool
	Action    config.Action
}

type CommandPalette struct {
	entries    []commandPaletteEntry
	filtered   []int
	query      string
	selected   int
	scroll     int
	active     bool
	width      int
	listHeight int
}

func NewCommandPalette(keys *config.KeysConfig, width, height int) *CommandPalette {
	entries := buildCommandPaletteEntries(keys)
	filtered := make([]int, len(entries))
	for i := range entries {
		filtered[i] = i
	}
	listHeight := height / 2
	if listHeight < 6 {
		listHeight = 6
	}
	if listHeight > 12 {
		listHeight = 12
	}
	if len(entries) < listHeight {
		listHeight = len(entries)
	}
	return &CommandPalette{
		entries:    entries,
		filtered:   filtered,
		active:     true,
		width:      width,
		listHeight: listHeight,
	}
}

func buildCommandPaletteEntries(keys *config.KeysConfig) []commandPaletteEntry {
	entries := make([]commandPaletteEntry, 0, len(actionCatalog()))
	for _, item := range actionCatalog() {
		key := ""
		if keys != nil {
			key = keys.GetBinding(item.Action)
		}
		entries = append(entries, commandPaletteEntry{
			Action:      item.Action,
			Title:       item.Description,
			Key:         key,
			Description: string(item.Action),
		})
	}
	return entries
}

func (p *CommandPalette) Active() bool {
	return p != nil && p.active
}

func (p *CommandPalette) SetEntries(keys *config.KeysConfig) {
	p.entries = buildCommandPaletteEntries(keys)
	p.applyFilter()
}

func (p *CommandPalette) Update(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	switch key {
	case "escape", "esc":
		p.active = false
		return func() tea.Msg { return commandPaletteResultMsg{Confirmed: false} }
	case "enter":
		p.active = false
		action := config.Action("")
		if idx := p.selectedOriginalIdx(); idx >= 0 && idx < len(p.entries) {
			action = p.entries[idx].Action
		}
		return func() tea.Msg {
			return commandPaletteResultMsg{Confirmed: action != "", Action: action}
		}
	case "down", "ctrl+n", "j":
		if p.selected < len(p.filtered)-1 {
			p.selected++
			p.ensureVisible()
		}
	case "up", "ctrl+p", "k":
		if p.selected > 0 {
			p.selected--
			p.ensureVisible()
		}
	case "backspace":
		if runes := []rune(p.query); len(runes) > 0 {
			p.query = string(runes[:len(runes)-1])
			p.applyFilter()
		}
	case "space":
		p.query += " "
		p.applyFilter()
	default:
		if len([]rune(key)) == 1 {
			p.query += key
			p.applyFilter()
		}
	}
	return nil
}

func (p *CommandPalette) applyFilter() {
	p.filtered = p.filtered[:0]
	q := strings.ToLower(strings.TrimSpace(p.query))
	for i, entry := range p.entries {
		if q == "" || commandPaletteMatches(entry, q) {
			p.filtered = append(p.filtered, i)
		}
	}
	p.selected = 0
	p.scroll = 0
}

func commandPaletteMatches(entry commandPaletteEntry, query string) bool {
	haystack := strings.ToLower(entry.Title + " " + entry.Description + " " + entry.Key)
	parts := strings.Fields(query)
	for _, part := range parts {
		if !strings.Contains(haystack, part) {
			return false
		}
	}
	return true
}

func (p *CommandPalette) selectedOriginalIdx() int {
	if p.selected >= 0 && p.selected < len(p.filtered) {
		return p.filtered[p.selected]
	}
	return -1
}

func (p *CommandPalette) ensureVisible() {
	if p.selected < p.scroll {
		p.scroll = p.selected
	}
	if p.selected >= p.scroll+p.listHeight {
		p.scroll = p.selected - p.listHeight + 1
	}
}

func (p *CommandPalette) Render() string {
	if !p.Active() {
		return ""
	}
	width := p.width
	if width <= 0 || width > 76 {
		width = 76
	}
	if width < 42 {
		width = 42
	}
	innerWidth := width - 6

	border := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#3A3F35")).
		Padding(1, 2).
		Width(width)
	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#E8ECE2"))
	dimStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#7D8575"))
	selectedStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#10140F")).
		Background(lipgloss.Color("#A6E3A1"))

	var b strings.Builder
	b.WriteString(titleStyle.Render("Command Palette"))
	b.WriteString("\n")
	b.WriteString(dimStyle.Render("> "))
	b.WriteString(p.query)
	b.WriteString("█")
	b.WriteString("\n\n")

	if len(p.filtered) == 0 {
		b.WriteString(dimStyle.Render("No matching commands"))
	} else {
		end := p.scroll + p.listHeight
		if end > len(p.filtered) {
			end = len(p.filtered)
		}
		for i := p.scroll; i < end; i++ {
			entry := p.entries[p.filtered[i]]
			line := commandPaletteLine(entry, innerWidth)
			if i == p.selected {
				line = selectedStyle.Render(line)
			}
			b.WriteString(line)
			if i < end-1 {
				b.WriteString("\n")
			}
		}
	}
	b.WriteString("\n\n")
	b.WriteString(dimStyle.Render("type to search  ↑/↓:navigate  Enter:run  Esc:cancel"))

	return border.Render(b.String())
}

func commandPaletteLine(entry commandPaletteEntry, width int) string {
	key := entry.Key
	if key == "" {
		key = "unbound"
	}
	right := fmt.Sprintf("  %s", key)
	available := width - len([]rune(right))
	if available < 10 {
		available = width
		right = ""
	}
	title := entry.Title
	if len([]rune(title)) > available {
		runes := []rune(title)
		title = string(runes[:available-1]) + "…"
	}
	line := fmt.Sprintf("%-*s%s", available, title, right)
	return line
}
