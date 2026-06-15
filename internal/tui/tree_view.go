package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/model"
)

// TreeView renders the tree panel with cursor navigation.
type TreeView struct {
	tree      *model.Tree
	cursor    int
	collapsed map[model.NodeID]bool
	scroll    int
	width     int
	height    int
	flatNodes []model.FlatNode
	cfg       *config.Config

	// globalMode indicates depth-0 groups are project groups (global multi-project view).
	globalMode bool

	// runningNodes tracks which nodes have active terminals.
	runningNodes map[model.NodeID]bool
	spinnerFrame int
}

// NewTreeView creates a new tree view component.
func NewTreeView(tree *model.Tree, cfg *config.Config) *TreeView {
	tv := &TreeView{
		tree:         tree,
		collapsed:    make(map[model.NodeID]bool),
		cfg:          cfg,
		runningNodes: make(map[model.NodeID]bool),
	}
	tv.refreshFlatNodes()
	return tv
}

// SetSize updates the available dimensions.
func (tv *TreeView) SetSize(width, height int) {
	tv.width = width
	tv.height = height
}

// SetRunning marks a node as having a running terminal.
func (tv *TreeView) SetRunning(id model.NodeID, running bool) {
	if running {
		tv.runningNodes[id] = true
	} else {
		delete(tv.runningNodes, id)
	}
}

// AdvanceProgress moves animated provider indicators forward one frame.
func (tv *TreeView) AdvanceProgress() {
	tv.spinnerFrame++
}

// CursorNodeID returns the node ID at the current cursor position.
func (tv *TreeView) CursorNodeID() model.NodeID {
	if tv.cursor >= 0 && tv.cursor < len(tv.flatNodes) {
		return tv.flatNodes[tv.cursor].Node.ID
	}
	return ""
}

// CursorNode returns the node at the current cursor position.
func (tv *TreeView) CursorNode() *model.TreeNode {
	if tv.cursor >= 0 && tv.cursor < len(tv.flatNodes) {
		return tv.flatNodes[tv.cursor].Node
	}
	return nil
}

// MoveUp moves the cursor up.
func (tv *TreeView) MoveUp() {
	if tv.cursor > 0 {
		tv.cursor--
		tv.ensureVisible()
	}
}

// MoveDown moves the cursor down.
func (tv *TreeView) MoveDown() {
	if tv.cursor < len(tv.flatNodes)-1 {
		tv.cursor++
		tv.ensureVisible()
	}
}

// SetCursorRow sets the cursor to the tree node at the given screen row.
// Returns true if the row maps to a valid node.
func (tv *TreeView) SetCursorRow(row int) bool {
	idx := tv.scroll + row
	if idx < 0 || idx >= len(tv.flatNodes) {
		return false
	}
	tv.cursor = idx
	return true
}

// Expand expands the node at the cursor.
func (tv *TreeView) Expand() {
	id := tv.CursorNodeID()
	if id != "" {
		delete(tv.collapsed, id)
		tv.refreshFlatNodes()
	}
}

// Toggle toggles the expanded/collapsed state of the node at the cursor.
// If the node is a leaf (no children), this is a no-op.
func (tv *TreeView) Toggle() {
	id := tv.CursorNodeID()
	if id == "" {
		return
	}
	// After CursorNodeID() returned non-empty, cursor is guaranteed in bounds.
	node := tv.flatNodes[tv.cursor]
	if !node.HasChildren {
		return
	}
	if _, collapsed := tv.collapsed[id]; collapsed {
		tv.Expand()
	} else {
		tv.Collapse()
	}
}

// Collapse collapses the node at the cursor.
func (tv *TreeView) Collapse() {
	id := tv.CursorNodeID()
	if id != "" {
		node := tv.flatNodes[tv.cursor]
		if node.HasChildren && node.Expanded {
			tv.collapsed[id] = true
			tv.refreshFlatNodes()
		} else if !node.Node.IsRoot {
			// If no children or already collapsed, jump to parent
			for i, fn := range tv.flatNodes {
				if fn.Node.ID == node.Node.ParentID {
					tv.cursor = i
					tv.ensureVisible()
					break
				}
			}
		}
	}
}

// MoveTo moves the cursor to a specific node.
func (tv *TreeView) MoveTo(id model.NodeID) {
	for i, fn := range tv.flatNodes {
		if fn.Node.ID == id {
			tv.cursor = i
			tv.ensureVisible()
			return
		}
	}
}

// Refresh re-flattens the tree (call after tree mutations).
// Preserves cursor position by node ID.
func (tv *TreeView) Refresh() {
	// Remember which node the cursor was on.
	var cursorID model.NodeID
	if tv.cursor >= 0 && tv.cursor < len(tv.flatNodes) {
		cursorID = tv.flatNodes[tv.cursor].Node.ID
	}

	tv.refreshFlatNodes()

	// Restore cursor to the same node if it still exists.
	if cursorID != "" {
		for i, fn := range tv.flatNodes {
			if fn.Node.ID == cursorID {
				tv.cursor = i
				return
			}
		}
	}

	// Node was removed — clamp cursor.
	if tv.cursor >= len(tv.flatNodes) {
		tv.cursor = len(tv.flatNodes) - 1
	}
	if tv.cursor < 0 {
		tv.cursor = 0
	}
}

func (tv *TreeView) refreshFlatNodes() {
	all := tv.tree.FlattenVisible(tv.collapsed)
	// Hide root node and adjust depths so root's children become top-level
	tv.flatNodes = make([]model.FlatNode, 0, len(all))
	for _, fn := range all {
		if fn.Node.IsRoot {
			continue
		}
		fn.Depth--
		tv.flatNodes = append(tv.flatNodes, fn)
	}
}

func (tv *TreeView) ensureVisible() {
	if tv.cursor < tv.scroll {
		tv.scroll = tv.cursor
	}
	if tv.height > 0 && tv.cursor >= tv.scroll+tv.height {
		tv.scroll = tv.cursor - tv.height + 1
	}
}

// Render returns the tree view content as a string.
func (tv *TreeView) Render() string {
	if len(tv.flatNodes) == 0 {
		return "No sessions"
	}

	var b strings.Builder
	end := tv.scroll + tv.height
	if end > len(tv.flatNodes) {
		end = len(tv.flatNodes)
	}

	// Assign shortcuts only to session nodes (not groups).
	// Track max label width for uniform padding.
	shortcuts := make([]string, len(tv.flatNodes))
	maxLabelWidth := 0
	scIdx := 0
	for i, fn := range tv.flatNodes {
		if fn.Node.IsGroup {
			continue
		}
		label, _ := sessionShortcut(scIdx, tv.cfg.General.JumpModifier, tv.cfg.General.JumpAlphabet)
		shortcuts[i] = label
		if len(label) > maxLabelWidth {
			maxLabelWidth = len(label)
		}
		scIdx++
	}

	for i := tv.scroll; i < end; i++ {
		fn := tv.flatNodes[i]
		line := tv.renderNode(fn, i == tv.cursor, shortcuts[i], maxLabelWidth)
		b.WriteString(line)
		if i < end-1 {
			b.WriteString("\n")
		}
	}

	// Pad remaining lines
	rendered := end - tv.scroll
	for j := rendered; j < tv.height; j++ {
		b.WriteString("\n")
	}

	return treeStyle.Width(tv.width).Render(b.String())
}

func (tv *TreeView) renderNode(fn model.FlatNode, isCursor bool, shortcut string, padWidth int) string {
	// Shortcut label prefix, padded to uniform width for alignment.
	shortcutPrefix := strings.Repeat(" ", padWidth+1) // +1 for trailing space
	if shortcut != "" {
		shortcutPrefix = shortcut + strings.Repeat(" ", padWidth-len(shortcut)+1)
	}

	// Build the tree branch characters with proper continuation lines
	var treePrefix string
	if fn.Depth == 0 {
		treePrefix = ""
	} else {
		var prefix strings.Builder
		// Draw continuation lines for each ancestor level
		for d := 0; d < fn.Depth-1; d++ {
			if d < len(fn.AncestorIsLast) && fn.AncestorIsLast[d] {
				prefix.WriteString("  ")
			} else {
				prefix.WriteString("│ ")
			}
		}
		if fn.IsLastChild {
			prefix.WriteString("└─")
		} else {
			prefix.WriteString("├─")
		}
		treePrefix = prefix.String()
	}

	// Expand/collapse indicator
	expand := ""
	if fn.HasChildren {
		if fn.Expanded {
			expand = "▼ "
		} else {
			expand = "▶ "
		}
	} else if fn.Depth > 0 {
		// Align with sibling expand indicators, but not at top level
		expand = "  "
	}

	// Running indicator
	running := ""
	isRunning := tv.runningNodes[fn.Node.ID]
	if isRunning {
		running = tv.runningIndicator(fn.Node)
	}

	// Pick template
	tmpl := tv.cfg.Style.NodeFormat.Default
	if fn.Node.IsRoot {
		tmpl = tv.cfg.Style.NodeFormat.Root
	} else if fn.Node.IsGroup && fn.Depth == 0 && tv.globalMode && tv.cfg.Style.NodeFormat.Project != "" {
		tmpl = tv.cfg.Style.NodeFormat.Project
	} else if fn.Node.IsGroup {
		tmpl = tv.cfg.Style.NodeFormat.Group
	} else if isRunning {
		tmpl = tv.cfg.Style.NodeFormat.Running
	}

	// Expand template
	r := strings.NewReplacer(
		"{name}", fn.Node.Name,
		"{id}", string(fn.Node.ID),
		"{session_id}", fn.Node.SessionID,
		"{workdir}", fn.Node.WorkDir,
		"{running}", running,
	)
	label := r.Replace(tmpl)

	line := shortcutPrefix + treePrefix + expand + label

	// Truncate to width using display width (not byte count)
	maxWidth := tv.width - 1 // account for tree style right padding
	if tv.width > 0 && ansi.StringWidth(line) > maxWidth {
		line = ansi.Truncate(line, maxWidth-1, "…")
	}

	// Apply styling from config based on node status
	tc := tv.cfg.Style.Tree
	if isCursor {
		return styleFromColorPair(tc.Cursor).Width(tv.width - 1).Render(line)
	}
	if fn.Node.IsGroup && fn.Depth == 0 && tv.globalMode && tc.Project.Fg != "" {
		return styleFromColorPair(tc.Project).Render(line)
	}
	if fn.Node.IsGroup {
		return styleFromColorPair(tc.Group).Render(line)
	}
	if isRunning {
		return styleFromColorPair(tc.Running).Render(line)
	}
	if fn.Node.HasHistory {
		return styleFromColorPair(tc.Stopped).Render(line)
	}
	return styleFromColorPair(tc.Dim).Render(line)
}

var providerSpinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func (tv *TreeView) runningIndicator(node *model.TreeNode) string {
	if tv.cfg != nil {
		switch tv.cfg.HarnessProvider(node.ToolOrDefault()) {
		case model.ProviderCodex, model.ProviderOpenCode:
			return providerSpinnerFrames[tv.spinnerFrame%len(providerSpinnerFrames)]
		}
	}
	return tv.cfg.Style.ActiveIndicator
}
