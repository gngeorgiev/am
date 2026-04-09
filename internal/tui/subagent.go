package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/gngeorgiev/am/internal/claude"
	"github.com/gngeorgiev/am/internal/model"
)

// subagentContentCache holds a cached rendering of agent conversation.
type subagentContentCache struct {
	content   string
	lines     []string // pre-split lines for scrolling
	fetchedAt time.Time
}

// subagentContentCacheTTL controls how often agent conversations are re-read.
const subagentContentCacheTTL = 2 * time.Second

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
					MessageUUID: agent.MessageUUID,
					WorkDir:     s.workDir,
				})
			}
			result.PerSession[s.nodeID] = entries
		}
		return result
	}
}

// subagentGracePeriod is how long a subagent stays visible after the last
// detection before being removed. Prevents flickering from scan oscillation.
const subagentGracePeriod = 10 * time.Second

// applySubagentScan processes the result of a background subagent scan.
// Uses hysteresis: agents stay visible for a grace period after last detection.
func (a *App) applySubagentScan(result subagentScanResult) {
	a.subagentScanning = false

	if a.subagentLastSeen == nil {
		a.subagentLastSeen = make(map[string]time.Time)
	}

	now := time.Now()
	changed := false

	for nodeID, entries := range result.PerSession {
		// Update last-seen timestamps and add new nodes.
		for _, e := range entries {
			a.subagentLastSeen[e.ToolUseID] = now

			name := e.Description
			if name == "" {
				name = "agent"
			}

			if _, created, err := a.tree.AddSubagent(nodeID, name, e.MessageUUID, e.WorkDir, e.ToolUseID); err == nil && created {
				changed = true
			}
		}

		// Remove subagents that haven't been seen for the grace period.
		aliveIDs := make(map[string]bool)
		for _, e := range entries {
			aliveIDs[e.ToolUseID] = true
		}
		// Also keep agents within the grace period.
		for _, sa := range a.tree.SubagentNodes() {
			if sa.ParentID != nodeID {
				continue
			}
			if !aliveIDs[sa.SubagentID] {
				if lastSeen, ok := a.subagentLastSeen[sa.SubagentID]; ok && now.Sub(lastSeen) < subagentGracePeriod {
					aliveIDs[sa.SubagentID] = true // keep it alive
				}
			}
		}
		a.tree.RemoveSubagents(nodeID, aliveIDs)
	}

	// Remove subagents for sessions no longer running (no grace period needed).
	runningSet := make(map[model.NodeID]bool)
	for nodeID := range result.PerSession {
		runningSet[nodeID] = true
	}
	for _, sa := range a.tree.SubagentNodes() {
		if !runningSet[sa.ParentID] {
			delete(a.subagentLastSeen, sa.SubagentID)
			a.tree.Remove(sa.ID)
			changed = true
		}
	}

	// Clean up stale lastSeen entries.
	for id, t := range a.subagentLastSeen {
		if now.Sub(t) > 2*subagentGracePeriod {
			delete(a.subagentLastSeen, id)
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
		// Evict cache for removed subagents.
		delete(a.subagentContentCache, node.SessionID)
		a.tree.Remove(node.ID)
	}
	a.treeView.Refresh()
}

// subagentSessionContent reads the agent's conversation from the parent
// session's JSONL file by following the parentUuid chain.
// Results are cached to avoid re-reading large files on every render.
func (a *App) subagentSessionContent(node *model.TreeNode) string {
	agentMsgUUID := node.SessionID // repurposed: stores the message UUID
	if agentMsgUUID == "" {
		return fmt.Sprintf("  \033[1;33m⚡ %s\033[0m\n\n  Agent is running...", node.Name)
	}

	cacheKey := agentMsgUUID
	if cached, ok := a.subagentContentCache[cacheKey]; ok {
		if time.Since(cached.fetchedAt) < subagentContentCacheTTL {
			return cached.content
		}
	}

	// Find the parent session's JSONL file.
	parent, ok := a.tree.Find(node.ParentID)
	if !ok || parent.SessionID == "" {
		return fmt.Sprintf("  \033[1;33m⚡ %s\033[0m\n\n  Agent is running...", node.Name)
	}

	fp := claude.SessionFilePath(parent.SessionID, parent.WorkDir)
	if fp == "" {
		return fmt.Sprintf("  \033[1;33m⚡ %s\033[0m\n\n  Agent is running...", node.Name)
	}

	content := claude.ReadAgentConversation(fp, agentMsgUUID)
	if content == "" {
		content = fmt.Sprintf("  \033[1;33m⚡ %s\033[0m\n\n  Agent is running...", node.Name)
	}

	if a.subagentContentCache == nil {
		a.subagentContentCache = make(map[string]subagentContentCache)
	}
	a.subagentContentCache[cacheKey] = subagentContentCache{
		content:   content,
		lines:     strings.Split(content, "\n"),
		fetchedAt: time.Now(),
	}

	return content
}
