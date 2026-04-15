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
		// When active agents exist, only they are "alive" — this prunes
		// completed agents from previous batches that still linger on disk.
		// When no agents are active (current batch finished), keep all so
		// the last batch stays visible until a new one starts.
		var activeEntries []subagentEntry
		for _, e := range entries {
			if e.Active {
				activeEntries = append(activeEntries, e)
			}
		}
		visible := entries
		if len(activeEntries) > 0 {
			visible = activeEntries
		}

		if len(visible) > 0 {
			aliveIDs := make(map[string]bool)
			for _, e := range visible {
				aliveIDs[e.AgentID] = true
			}
			before := len(a.tree.SubagentNodes())
			a.tree.RemoveSubagents(nodeID, aliveIDs)
			if len(a.tree.SubagentNodes()) != before {
				changed = true
			}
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
