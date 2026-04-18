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
// Detection works by scanning the subagents/ directory under each running
// session's project dir. Each subagent has its own .meta.json and .jsonl
// files written by Claude Code. Active = .jsonl modified within 10 seconds.
//
// TODO: Codex does not have a subagent model. This scan only applies to
// Claude sessions. If Codex adds similar functionality, extend this.
func (a *App) triggerSubagentScan() tea.Cmd {
	a.subagentTick++
	// Scan every ~3 seconds (90 ticks at 33ms tick rate).
	if a.subagentTick%90 != 0 {
		return nil
	}
	if a.subagentScanning {
		return nil
	}

	runningIDs := a.ptyManager.RunningIDs()
	if len(runningIDs) == 0 {
		a.removeAllSubagentNodes()
		return nil
	}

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
		// Subagent detection is Claude-specific; skip other tools.
		if node.ToolOrDefault() != model.ToolClaude {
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

	return func() tea.Msg {
		result := subagentScanResult{
			PerSession: make(map[model.NodeID][]subagentEntry),
		}
		for _, s := range sessions {
			agents := claude.DetectSubagents(s.sessionID, s.workDir)
			var entries []subagentEntry
			for _, agent := range agents {
				entries = append(entries, subagentEntry{
					AgentID:     agent.AgentID,
					Description: agent.Description,
					JSONLPath:   agent.JSONLPath,
					WorkDir:     s.workDir,
					Active:      agent.Active,
					CreatedAt:   agent.CreatedAt,
				})
			}
			result.PerSession[s.nodeID] = entries
		}
		return result
	}
}

// latestBatch returns only the agents from the most recent batch.
// Agents in the same batch have .meta.json files created within a short
// window. We find the newest creation time and keep all agents created
// within 60 seconds of it, filtering out older batches.
func latestBatch(entries []subagentEntry) []subagentEntry {
	if len(entries) == 0 {
		return entries
	}

	// Find the newest creation time.
	var newest time.Time
	for _, e := range entries {
		if e.CreatedAt.After(newest) {
			newest = e.CreatedAt
		}
	}

	// Keep agents created within 60 seconds of the newest.
	var batch []subagentEntry
	for _, e := range entries {
		if newest.Sub(e.CreatedAt) <= 60*time.Second {
			batch = append(batch, e)
		}
	}
	return batch
}

// applySubagentScan processes the result of a background subagent scan.
func (a *App) applySubagentScan(result subagentScanResult) {
	a.subagentScanning = false

	changed := false

	for nodeID, entries := range result.PerSession {
		// Only show agents from the most recent batch. Agents in the same
		// batch have .meta.json files created within seconds of each other.
		// Old batches linger on disk but should not accumulate in the tree.
		visible := latestBatch(entries)

		aliveIDs := make(map[string]bool)
		for _, e := range visible {
			aliveIDs[e.AgentID] = true
		}
		countBefore := len(a.tree.SubagentNodes())
		a.tree.RemoveSubagents(nodeID, aliveIDs)
		if countAfter := len(a.tree.SubagentNodes()); countAfter != countBefore {
			changed = true
		}

		for _, e := range visible {
			name := e.Description
			if name == "" {
				name = "agent"
			}

			// SessionID stores the JSONL path for content rendering.
			if _, created, err := a.tree.AddSubagent(nodeID, name, e.JSONLPath, e.WorkDir, e.AgentID); err == nil && created {
				changed = true
			}
			a.treeView.SetRunning(model.SubagentNodeID(e.AgentID), e.Active)
		}
	}

	// Remove subagents for sessions no longer in scan results.
	runningSet := make(map[model.NodeID]bool)
	for nodeID := range result.PerSession {
		runningSet[nodeID] = true
	}
	allSubagents := a.tree.SubagentNodes()
	for _, sa := range allSubagents {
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
		delete(a.subagentContentCache, node.SessionID)
		a.tree.Remove(node.ID)
	}
	a.treeView.Refresh()
}

// subagentSessionContent reads the subagent's own JSONL conversation file.
// Results are cached to avoid re-reading on every render frame.
func (a *App) subagentSessionContent(node *model.TreeNode) string {
	jsonlPath := node.SessionID // repurposed: stores the JSONL path
	if jsonlPath == "" {
		return fmt.Sprintf("  \033[1;33m⚡ %s\033[0m\n\n  Agent is running...", node.Name)
	}

	cacheKey := jsonlPath
	if cached, ok := a.subagentContentCache[cacheKey]; ok {
		if time.Since(cached.fetchedAt) < subagentContentCacheTTL {
			return cached.content
		}
	}

	content := claude.ReadAgentSessionFile(jsonlPath)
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
