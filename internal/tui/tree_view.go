package tui

import (
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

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
	statusNodes  map[model.NodeID]string
	queuedNodes  map[model.NodeID]bool
	activeUntil  map[model.NodeID]time.Time
}

// NewTreeView creates a new tree view component.
func NewTreeView(tree *model.Tree, cfg *config.Config) *TreeView {
	tv := &TreeView{
		tree:         tree,
		collapsed:    make(map[model.NodeID]bool),
		cfg:          cfg,
		runningNodes: make(map[model.NodeID]bool),
		statusNodes:  make(map[model.NodeID]string),
		queuedNodes:  make(map[model.NodeID]bool),
		activeUntil:  make(map[model.NodeID]time.Time),
	}
	tv.refreshFlatNodes()
	return tv
}

// SetQueued marks a node as having a queued message.
func (tv *TreeView) SetQueued(id model.NodeID, queued bool) {
	if queued {
		tv.queuedNodes[id] = true
	} else {
		delete(tv.queuedNodes, id)
	}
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
		if tv.statusNodes[id] == "" || tv.statusNodes[id] == "stopped" {
			tv.statusNodes[id] = "idle"
		}
	} else {
		delete(tv.runningNodes, id)
		tv.statusNodes[id] = "stopped"
		delete(tv.activeUntil, id)
	}
}

func (tv *TreeView) SetHarnessStatus(id model.NodeID, status string) {
	switch status {
	case "active":
		tv.runningNodes[id] = true
		tv.statusNodes[id] = status
		delete(tv.activeUntil, id)
	case "idle":
		tv.runningNodes[id] = true
		tv.statusNodes[id] = status
		delete(tv.activeUntil, id)
	case "stopped":
		delete(tv.runningNodes, id)
		tv.statusNodes[id] = status
		delete(tv.activeUntil, id)
	default:
		if status != "" {
			tv.statusNodes[id] = status
		}
	}
}

// AdvanceProgress is retained for tick-driven visual state.
func (tv *TreeView) AdvanceProgress() {
}

const activeIndicatorDuration = 2 * time.Second

// MarkActive records recent terminal activity for a running node. A PTY can
// stay alive while the agent is idle at a prompt; this separates activity from
// process lifetime for tree status/indicator rendering.
func (tv *TreeView) MarkActive(id model.NodeID) {
	if !tv.runningNodes[id] {
		return
	}
	tv.statusNodes[id] = "active"
	tv.activeUntil[id] = time.Now().Add(activeIndicatorDuration)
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
	if row < 0 {
		return false
	}
	idx := tv.scroll
	for idx < len(tv.flatNodes) {
		rows := tv.rowsPerNode()
		if row < rows {
			tv.cursor = idx
			return true
		}
		row -= rows
		idx++
	}
	return false
}

func (tv *TreeView) rowsPerNode() int {
	rows := len(tv.cfg.Style.TreeRows)
	if rows == 0 {
		return 1
	}
	return rows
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

// RevealAndMoveTo expands ancestors of a node, refreshes visibility, and moves
// the cursor to it.
func (tv *TreeView) RevealAndMoveTo(id model.NodeID) {
	for node, ok := tv.tree.Find(id); ok && node.ParentID != ""; node, ok = tv.tree.Find(node.ParentID) {
		delete(tv.collapsed, node.ParentID)
	}
	tv.refreshFlatNodes()
	tv.MoveTo(id)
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
	if tv.cursor < 0 {
		tv.cursor = 0
	}
	if tv.cursor >= len(tv.flatNodes) {
		tv.cursor = len(tv.flatNodes) - 1
	}
	if tv.cursor < 0 {
		tv.scroll = 0
		return
	}
	if tv.cursor < tv.scroll {
		tv.scroll = tv.cursor
	}
	if tv.height <= 0 {
		return
	}
	for tv.scroll < tv.cursor && tv.renderedRowsBetween(tv.scroll, tv.cursor+1) > tv.height {
		tv.scroll++
	}
	if tv.scroll > tv.cursor {
		tv.scroll = tv.cursor
	}
}

// Render returns the tree view content as a string.
func (tv *TreeView) Render() string {
	if len(tv.flatNodes) == 0 {
		return "No sessions"
	}

	var b strings.Builder
	end := tv.scroll + tv.visibleNodeCountFromScroll()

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

	rendered := 0
	for i := tv.scroll; i < end && rendered < tv.height; i++ {
		fn := tv.flatNodes[i]
		lines := tv.renderNode(fn, i == tv.cursor, shortcuts[i], maxLabelWidth)
		for j, line := range lines {
			if rendered >= tv.height {
				break
			}
			b.WriteString(line)
			rendered++
			if j < len(lines)-1 {
				b.WriteString("\n")
			}
		}
		if i < end-1 && b.Len() > 0 && rendered < tv.height {
			b.WriteString("\n")
		}
	}

	// Pad remaining lines
	for j := rendered; j < tv.height; j++ {
		b.WriteString("\n")
	}

	return treeStyle.Width(tv.width).Render(b.String())
}

func (tv *TreeView) renderNode(fn model.FlatNode, isCursor bool, shortcut string, padWidth int) []string {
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
	isActive := tv.isActive(fn.Node.ID)
	if tv.statusNodes[fn.Node.ID] == "active" {
		isActive = true
	}
	if isActive {
		running = tv.runningIndicator(fn.Node)
	}

	label := tv.renderNodeLabel(fn, running, isActive)
	vars := tv.nodeTemplateVars(fn, shortcutPrefix, shortcut, running, label, treePrefix, expand, isRunning)

	rows := tv.cfg.Style.TreeRows
	if len(rows) == 0 {
		rows = []config.TreeRowConfig{{Format: "{shortcut}{tree_prefix}{expand}{pin}{badges}{label}"}}
	}

	lines := make([]string, 0, len(rows))
	for idx, row := range rows {
		format := row.Format
		if format == "" {
			continue
		}
		line := expandTreeTemplate(format, vars)
		if idx > 0 {
			line = strings.TrimRight(line, " ")
		}
		line = tv.truncateTreeLine(line)
		lines = append(lines, tv.styleNodeLine(line, fn, isCursor, isRunning))
	}
	if len(lines) == 0 {
		line := tv.truncateTreeLine(shortcutPrefix + treePrefix + expand + label)
		lines = append(lines, tv.styleNodeLine(line, fn, isCursor, isRunning))
	}
	return lines
}

func (tv *TreeView) renderNodeLabel(fn model.FlatNode, running string, isRunning bool) string {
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

	r := strings.NewReplacer(
		"{name}", fn.Node.Name,
		"{id}", string(fn.Node.ID),
		"{session_id}", fn.Node.SessionID,
		"{workdir}", fn.Node.WorkDir,
		"{running}", running,
	)
	return r.Replace(tmpl)
}

func (tv *TreeView) truncateTreeLine(line string) string {
	// Truncate to width using display width (not byte count)
	maxWidth := tv.width - 1 // account for tree style right padding
	if tv.width > 0 && ansi.StringWidth(line) > maxWidth {
		line = ansi.Truncate(line, maxWidth-1, "…")
	}
	return line
}

func (tv *TreeView) styleNodeLine(line string, fn model.FlatNode, isCursor, isRunning bool) string {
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

func (tv *TreeView) renderedRowsBetween(start, end int) int {
	if start < 0 {
		start = 0
	}
	if end > len(tv.flatNodes) {
		end = len(tv.flatNodes)
	}
	if start >= end {
		return 0
	}
	return (end - start) * tv.rowsPerNode()
}

func (tv *TreeView) visibleNodeCountFromScroll() int {
	if tv.height <= 0 {
		return 0
	}
	rows := 0
	count := 0
	for i := tv.scroll; i < len(tv.flatNodes); i++ {
		rows += tv.rowsPerNode()
		if rows > tv.height {
			break
		}
		count++
	}
	if count == 0 && tv.scroll < len(tv.flatNodes) {
		return 1
	}
	return count
}

func (tv *TreeView) nodeTemplateVars(fn model.FlatNode, shortcutPrefix, shortcut, running, label, treePrefix, expand string, isRunning bool) map[string]string {
	node := fn.Node
	status := tv.nodeStatus(fn, isRunning)
	nodeType := tv.nodeType(fn)
	unread := ""
	if node.Unread {
		unread = tv.cfg.Style.UnreadIndicator
	}
	attention := ""
	if node.NeedsAttention {
		attention = tv.cfg.Style.AttentionIndicator
	}
	badges := attention + unread
	if badges != "" {
		badges += " "
	}
	pin := ""
	pinned := ""
	if node.Pinned {
		pin = tv.cfg.Style.PinIndicator + " "
		pinned = "pinned"
	}
	manualGroup := ""
	if node.IsManualGroup {
		manualGroup = "manual"
	}
	queued := ""
	if tv.queuedNodes[node.ID] {
		queued = "queued"
	}
	history := ""
	if node.HasHistory {
		history = "history"
	}
	manualStopped := ""
	if node.ManualStopped {
		manualStopped = "manual_stopped"
	}
	provider := ""
	tool := ""
	if node.IsRunnable() {
		tool = node.ToolOrDefault()
		provider = tv.cfg.HarnessProvider(tool)
	}
	groupBranch := ""
	if node.IsGroup {
		groupBranch = node.Name
	} else if group := tv.tree.FindEnclosingGroup(node.ID); group != nil {
		groupBranch = group.Name
	}
	gitBranch := gitBranchForDisplay(node.WorkDir)
	branch := groupBranch
	if branch == "" {
		branch = gitBranch
	}
	context := groupBranch
	if context == "" {
		context = filepath.Base(node.WorkDir)
	}
	parentName := ""
	if parent, ok := tv.tree.Parent(node.ID); ok && !parent.IsRoot {
		parentName = parent.Name
	}
	notification := node.LastEventText
	if notification == "" {
		notification = node.LastEventKind
	}
	age := relativeAge(node.CreatedAt, time.Now())
	lastEventAge := relativeAge(node.LastEventAt, time.Now())
	statusIcon := tv.statusIcon(status)
	typeIcon := tv.typeIcon(nodeType)
	meta := tv.nodeMeta(fn, status, statusIcon, nodeType, typeIcon, branch, context, notification)

	return map[string]string{
		"label":             label,
		"name":              node.Name,
		"id":                string(node.ID),
		"session_id":        node.SessionID,
		"workdir":           node.WorkDir,
		"workdir_base":      filepath.Base(node.WorkDir),
		"running":           running,
		"shortcut":          shortcutPrefix,
		"shortcut_key":      shortcut,
		"expand":            expand,
		"tree_prefix":       treePrefix,
		"indent":            strings.Repeat(" ", ansi.StringWidth(shortcutPrefix)+ansi.StringWidth(treePrefix)+ansi.StringWidth(expand)),
		"tool":              tool,
		"provider":          provider,
		"status":            status,
		"type":              nodeType,
		"status_icon":       statusIcon,
		"type_icon":         typeIcon,
		"branch_icon":       tv.cfg.Style.Icons.Branch,
		"context_icon":      tv.cfg.Style.Icons.Context,
		"notification_icon": tv.cfg.Style.Icons.Notification,
		"history":           history,
		"manual_stopped":    manualStopped,
		"queued":            queued,
		"unread":            unread,
		"attention":         attention,
		"badges":            badges,
		"pin":               pin,
		"pinned":            pinned,
		"manual_group":      manualGroup,
		"last_event_kind":   node.LastEventKind,
		"last_event_text":   node.LastEventText,
		"last_event_age":    lastEventAge,
		"notification":      notification,
		"branch":            branch,
		"group_branch":      groupBranch,
		"git_branch":        gitBranch,
		"context":           context,
		"meta":              meta,
		"age":               age,
		"parent_name":       parentName,
		"children_count":    strconv.Itoa(len(node.ChildrenIDs)),
		"depth":             strconv.Itoa(fn.Depth),
	}
}

func relativeAge(unixSeconds int64, now time.Time) string {
	if unixSeconds <= 0 {
		return ""
	}
	d := now.Sub(time.Unix(unixSeconds, 0))
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return strconv.Itoa(int(d/time.Minute)) + "m"
	case d < 24*time.Hour:
		return strconv.Itoa(int(d/time.Hour)) + "h"
	case d < 7*24*time.Hour:
		return strconv.Itoa(int(d/(24*time.Hour))) + "d"
	case d < 30*24*time.Hour:
		return strconv.Itoa(int(d/(7*24*time.Hour))) + "w"
	case d < 365*24*time.Hour:
		return strconv.Itoa(int(d/(30*24*time.Hour))) + "mo"
	default:
		return strconv.Itoa(int(d/(365*24*time.Hour))) + "y"
	}
}

func (tv *TreeView) nodeMeta(fn model.FlatNode, status, statusIcon, nodeType, typeIcon, branch, context, notification string) string {
	parts := make([]string, 0, 4)
	if fn.Node.IsRunnable() {
		parts = append(parts, prefixedMeta(statusIcon, status))
	} else {
		parts = append(parts, prefixedMeta(typeIcon, nodeType))
	}
	if branch != "" {
		parts = append(parts, prefixedMeta(tv.cfg.Style.Icons.Branch, branch))
	}
	if context != "" && context != "." {
		parts = append(parts, prefixedMeta(tv.cfg.Style.Icons.Context, context))
	}
	if notification != "" {
		parts = append(parts, prefixedMeta(tv.cfg.Style.Icons.Notification, notification))
	}
	return strings.Join(parts, " · ")
}

func prefixedMeta(icon, text string) string {
	if icon == "" {
		return text
	}
	return icon + " " + text
}

func (tv *TreeView) statusIcon(status string) string {
	switch status {
	case "running":
		return tv.cfg.Style.Icons.Running
	case "idle":
		return tv.cfg.Style.Icons.Idle
	case "attention":
		return tv.cfg.Style.Icons.Attention
	case "unread":
		return tv.cfg.Style.Icons.Unread
	case "queued":
		return tv.cfg.Style.Icons.Queued
	case "stopped":
		return tv.cfg.Style.Icons.Stopped
	case "new":
		return tv.cfg.Style.Icons.New
	default:
		return tv.cfg.Style.Icons.Default
	}
}

func (tv *TreeView) typeIcon(nodeType string) string {
	switch nodeType {
	case "project":
		return tv.cfg.Style.Icons.Project
	case "manual_group":
		return tv.cfg.Style.Icons.ManualGroup
	case "group":
		return tv.cfg.Style.Icons.Group
	default:
		return tv.cfg.Style.Icons.Default
	}
}

func gitBranchForDisplay(workDir string) string {
	if workDir == "" {
		return ""
	}
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = workDir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	branch := strings.TrimSpace(string(out))
	if branch == "" || branch == "HEAD" {
		return ""
	}
	return branch
}

func (tv *TreeView) nodeStatus(fn model.FlatNode, isRunning bool) string {
	switch {
	case fn.Node.IsRoot:
		return "root"
	case fn.Node.IsGroup && fn.Depth == 0 && tv.globalMode:
		return "project"
	case fn.Node.IsManualGroup:
		return "manual_group"
	case fn.Node.IsGroup:
		return "group"
	case fn.Node.NeedsAttention:
		return "attention"
	case fn.Node.Unread:
		return "unread"
	case tv.queuedNodes[fn.Node.ID]:
		return "queued"
	case tv.statusNodes[fn.Node.ID] == "active" || tv.isActive(fn.Node.ID):
		return "running"
	case tv.statusNodes[fn.Node.ID] == "idle" || isRunning:
		return "idle"
	case tv.statusNodes[fn.Node.ID] == "stopped":
		return "stopped"
	case fn.Node.HasHistory:
		return "stopped"
	default:
		return "new"
	}
}

func (tv *TreeView) isActive(id model.NodeID) bool {
	if tv.statusNodes[id] == "active" {
		return true
	}
	until, ok := tv.activeUntil[id]
	if !ok {
		return false
	}
	if time.Now().After(until) {
		delete(tv.activeUntil, id)
		return false
	}
	return true
}

func (tv *TreeView) nodeType(fn model.FlatNode) string {
	switch {
	case fn.Node.IsRoot:
		return "root"
	case fn.Node.IsGroup && fn.Depth == 0 && tv.globalMode:
		return "project"
	case fn.Node.IsManualGroup:
		return "manual_group"
	case fn.Node.IsGroup:
		return "group"
	default:
		return "session"
	}
}

func expandTreeTemplate(format string, vars map[string]string) string {
	out := format
	for k, v := range vars {
		out = strings.ReplaceAll(out, "{"+k+"}", v)
	}
	return out
}

func (tv *TreeView) runningIndicator(node *model.TreeNode) string {
	return tv.cfg.Style.ActiveIndicator
}
