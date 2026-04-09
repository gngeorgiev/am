package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/gngeorgiev/am/internal/claude"
	"github.com/gngeorgiev/am/internal/model"
)

// subagentContentCache holds a cached rendering of a session file.
type subagentContentCache struct {
	content   string
	fetchedAt time.Time
}

// subagentContentCacheTTL controls how often session files are re-read.
const subagentContentCacheTTL = 3 * time.Second

// triggerSubagentScan checks whether it's time to start a background scan
// and returns a tea.Cmd if so. Called from handleTick.
//
// Detection works by parsing each running session's JSONL file for Agent
// tool_use blocks that have no corresponding tool_result (i.e. still running).
func (a *App) triggerSubagentScan() tea.Cmd {
	a.subagentTick++
	// Scan every ~3 seconds (90 ticks at 33ms tick rate).
	if a.subagentTick%90 != 0 {
		return nil
	}
	// Don't start another scan if one is already in flight.
	if a.subagentScanning {
		return nil
	}

	runningIDs := a.ptyManager.RunningIDs()
	if len(runningIDs) == 0 {
		a.removeAllSubagentNodes()
		return nil
	}

	// Collect session info before launching the goroutine.
	type sessionInfo struct {
		nodeID    model.NodeID
		sessionID string
		workDir   string
	}
	var sessions []sessionInfo
	for _, nodeID := range runningIDs {
		node, ok := a.tree.Find(nodeID)
		if !ok || node.SessionID == "" {
			continue
		}
		sessions = append(sessions, sessionInfo{
			nodeID:    nodeID,
			sessionID: node.SessionID,
			workDir:   node.WorkDir,
		})
	}
	if len(sessions) == 0 {
		return nil
	}

	a.subagentScanning = true

	// Parse JSONL files in a background goroutine.
	return func() tea.Msg {
		result := subagentScanResult{
			PerSession: make(map[model.NodeID][]subagentEntry),
		}
		for _, s := range sessions {
			fp := claude.SessionFilePath(s.sessionID, s.workDir)
			if fp == "" {
				result.PerSession[s.nodeID] = nil
				continue
			}
			agents := claude.DetectActiveAgents(fp)
			var entries []subagentEntry
			for _, agent := range agents {
				entries = append(entries, subagentEntry{
					ToolUseID:   agent.ToolUseID,
					Description: agent.Description,
					SessionID:   s.sessionID,
					WorkDir:     s.workDir,
				})
			}
			result.PerSession[s.nodeID] = entries
		}
		return result
	}
}

// applySubagentScan processes the result of a background subagent scan.
func (a *App) applySubagentScan(result subagentScanResult) {
	a.subagentScanning = false

	changed := false

	for nodeID, entries := range result.PerSession {
		aliveIDs := make(map[string]bool)
		for _, e := range entries {
			aliveIDs[e.ToolUseID] = true

			name := e.Description
			if name == "" {
				name = "agent"
			}

			if _, err := a.tree.AddSubagent(nodeID, name, e.SessionID, e.WorkDir, e.ToolUseID); err == nil {
				changed = true
			}
		}
		a.tree.RemoveSubagents(nodeID, aliveIDs)
	}

	// Also remove subagents for sessions that are no longer running.
	runningSet := make(map[model.NodeID]bool)
	for nodeID := range result.PerSession {
		runningSet[nodeID] = true
	}
	for _, sa := range a.tree.SubagentNodes() {
		if !runningSet[sa.ParentID] {
			a.tree.Remove(sa.ID)
			changed = true
		}
	}

	if changed {
		a.treeView.Refresh()
	}
}

// removeAllSubagentNodes removes all subagent nodes from the tree.
func (a *App) removeAllSubagentNodes() {
	nodes := a.tree.SubagentNodes()
	if len(nodes) == 0 {
		return
	}
	for _, node := range nodes {
		a.tree.Remove(node.ID)
	}
	a.treeView.Refresh()
}

// subagentSessionContent reads and formats a subagent's session file for display.
// Results are cached to avoid re-reading large JSONL files on every render frame.
func (a *App) subagentSessionContent(node *model.TreeNode) string {
	if node.SessionID == "" {
		return "  Subagent has no session ID"
	}

	cacheKey := node.SessionID
	if cached, ok := a.subagentContentCache[cacheKey]; ok {
		if time.Since(cached.fetchedAt) < subagentContentCacheTTL {
			return cached.content
		}
	}

	content := claude.ReadSession(node.SessionID, node.WorkDir)

	if a.subagentContentCache == nil {
		a.subagentContentCache = make(map[string]subagentContentCache)
	}
	a.subagentContentCache[cacheKey] = subagentContentCache{
		content:   content,
		fetchedAt: time.Now(),
	}

	return content
}
