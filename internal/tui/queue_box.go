package tui

import (
	"fmt"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/gngeorgiev/am/internal/model"
)

type queueBoxEntry struct {
	NodeID      model.NodeID
	Name        string
	Message     string
	ClaimedByID model.NodeID
	ClaimedBy   string
	ClaimedAt   int64
}

type queueBoxResultKind int

const (
	queueBoxResultCancel queueBoxResultKind = iota
	queueBoxResultSave
	queueBoxResultJump
)

type queueBoxResultMsg struct {
	Kind    queueBoxResultKind
	NodeID  model.NodeID
	Message string
}

type queueBoxMode int

const (
	queueBoxModeInput queueBoxMode = iota
	queueBoxModeList
)

type QueueBox struct {
	targetID    model.NodeID
	targetName  string
	entries     []queueBoxEntry
	selected    int
	scroll      int
	input       string
	cursor      int
	editingID   model.NodeID
	editingName string
	mode        queueBoxMode
	active      bool
	width       int
	listHeight  int
}

func NewQueueBox(targetID model.NodeID, targetName string, entries []queueBoxEntry, width, height int) *QueueBox {
	if width <= 0 || width > 84 {
		width = 84
	}
	if width < 46 {
		width = 46
	}
	listHeight := height/2 - 5
	if listHeight < 4 {
		listHeight = 4
	}
	if listHeight > 10 {
		listHeight = 10
	}
	box := &QueueBox{
		targetID:    targetID,
		targetName:  targetName,
		entries:     sortedQueueEntries(entries),
		mode:        queueBoxModeInput,
		active:      true,
		width:       width,
		listHeight:  listHeight,
		editingID:   targetID,
		editingName: targetName,
	}
	return box
}

func sortedQueueEntries(entries []queueBoxEntry) []queueBoxEntry {
	out := append([]queueBoxEntry(nil), entries...)
	sort.Slice(out, func(i, j int) bool {
		if (out[i].ClaimedAt == 0) != (out[j].ClaimedAt == 0) {
			return out[i].ClaimedAt == 0
		}
		if out[i].ClaimedAt != out[j].ClaimedAt {
			return out[i].ClaimedAt > out[j].ClaimedAt
		}
		if out[i].Name == out[j].Name {
			return out[i].NodeID < out[j].NodeID
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (q *QueueBox) Active() bool {
	return q != nil && q.active
}

func (q *QueueBox) UpdateEntries(entries []queueBoxEntry) {
	q.entries = sortedQueueEntries(entries)
	if q.selected >= len(q.entries) {
		q.selected = len(q.entries) - 1
	}
	if q.selected < 0 {
		q.selected = 0
	}
	q.ensureVisible()
}

func (q *QueueBox) Update(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	if q.mode == queueBoxModeInput {
		return q.updateInput(key)
	}
	return q.updateList(key)
}

func (q *QueueBox) updateInput(key string) tea.Cmd {
	switch key {
	case "escape", "esc":
		q.mode = queueBoxModeList
		return nil
	case "enter":
		msg := strings.TrimSpace(q.input)
		if msg == "" {
			return nil
		}
		q.active = false
		nodeID := q.editingID
		if nodeID == "" {
			nodeID = q.targetID
		}
		return func() tea.Msg {
			return queueBoxResultMsg{Kind: queueBoxResultSave, NodeID: nodeID, Message: msg}
		}
	case "backspace":
		runes := []rune(q.input)
		if q.cursor > 0 {
			q.input = string(runes[:q.cursor-1]) + string(runes[q.cursor:])
			q.cursor--
		}
	case "left":
		if q.cursor > 0 {
			q.cursor--
		}
	case "right":
		if q.cursor < len([]rune(q.input)) {
			q.cursor++
		}
	case "home":
		q.cursor = 0
	case "end":
		q.cursor = len([]rune(q.input))
	case "space":
		q.insertText(" ")
	default:
		if len([]rune(key)) == 1 {
			q.insertText(key)
		}
	}
	return nil
}

func (q *QueueBox) updateList(key string) tea.Cmd {
	switch key {
	case "escape", "esc":
		q.active = false
		return func() tea.Msg { return queueBoxResultMsg{Kind: queueBoxResultCancel} }
	case "enter":
		if len(q.entries) == 0 {
			q.mode = queueBoxModeInput
			return nil
		}
		entry := q.entries[q.selected]
		if entry.ClaimedByID != "" {
			q.active = false
			return func() tea.Msg {
				return queueBoxResultMsg{Kind: queueBoxResultJump, NodeID: entry.ClaimedByID}
			}
		}
		q.editingID = entry.NodeID
		q.editingName = entry.Name
		q.input = entry.Message
		q.cursor = len([]rune(q.input))
		q.mode = queueBoxModeInput
	case "down", "ctrl+n", "j":
		if q.selected < len(q.entries)-1 {
			q.selected++
			q.ensureVisible()
		}
	case "up", "ctrl+p", "k":
		if q.selected > 0 {
			q.selected--
			q.ensureVisible()
		}
	case "n", "i":
		q.editingID = q.targetID
		q.editingName = q.targetName
		q.input = ""
		q.cursor = 0
		q.mode = queueBoxModeInput
	}
	return nil
}

func (q *QueueBox) insertText(text string) {
	runes := []rune(q.input)
	if q.cursor < 0 {
		q.cursor = 0
	}
	if q.cursor > len(runes) {
		q.cursor = len(runes)
	}
	q.input = string(runes[:q.cursor]) + text + string(runes[q.cursor:])
	q.cursor += len([]rune(text))
}

func (q *QueueBox) ensureVisible() {
	if q.selected < q.scroll {
		q.scroll = q.selected
	}
	if q.selected >= q.scroll+q.listHeight {
		q.scroll = q.selected - q.listHeight + 1
	}
	if q.scroll < 0 {
		q.scroll = 0
	}
}

func (q *QueueBox) Render() string {
	if !q.Active() {
		return ""
	}
	width := q.width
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
	focusStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#A6E3A1"))
	selectedStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#10140F")).
		Background(lipgloss.Color("#A6E3A1"))

	var b strings.Builder
	b.WriteString(titleStyle.Render("Queue Messages"))
	b.WriteString("\n")
	target := q.editingName
	if target == "" {
		target = string(q.editingID)
	}
	if q.mode == queueBoxModeInput {
		b.WriteString(focusStyle.Render("Message for " + target))
	} else {
		b.WriteString(dimStyle.Render("Message for " + target))
	}
	b.WriteString("\n")
	b.WriteString(q.renderInput(innerWidth))
	b.WriteString("\n\n")
	if q.mode == queueBoxModeList {
		b.WriteString(focusStyle.Render("Queued messages"))
	} else {
		b.WriteString(dimStyle.Render("Queued messages"))
	}
	b.WriteString("\n")
	b.WriteString(q.renderList(innerWidth, selectedStyle, dimStyle))
	b.WriteString("\n\n")
	if q.mode == queueBoxModeInput {
		b.WriteString(dimStyle.Render("Enter: queue  Esc: list"))
	} else {
		b.WriteString(dimStyle.Render("Enter: edit/open  n/i: new  Esc: close"))
	}

	return border.Render(b.String())
}

func (q *QueueBox) renderInput(width int) string {
	runes := []rune(q.input)
	cursor := q.cursor
	if cursor < 0 {
		cursor = 0
	}
	if cursor > len(runes) {
		cursor = len(runes)
	}
	display := string(runes[:cursor]) + "█" + string(runes[cursor:])
	if q.mode != queueBoxModeInput {
		display = q.input
	}
	return truncateDisplay(display, width)
}

func (q *QueueBox) renderList(width int, selectedStyle, dimStyle lipgloss.Style) string {
	if len(q.entries) == 0 {
		return dimStyle.Render("No queued messages")
	}
	var b strings.Builder
	end := q.scroll + q.listHeight
	if end > len(q.entries) {
		end = len(q.entries)
	}
	for i := q.scroll; i < end; i++ {
		entry := q.entries[i]
		line := fmt.Sprintf("%s  %s", entry.Name, entry.Message)
		if entry.ClaimedBy != "" {
			line = fmt.Sprintf("%s  picked by %s  %s", entry.Name, entry.ClaimedBy, entry.Message)
		}
		line = truncateDisplay(line, width)
		if q.mode == queueBoxModeList && i == q.selected {
			line = selectedStyle.Render(line)
		}
		b.WriteString(line)
		if i < end-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func truncateDisplay(s string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= width {
		return s
	}
	if width == 1 {
		return "…"
	}
	return string(runes[:width-1]) + "…"
}
