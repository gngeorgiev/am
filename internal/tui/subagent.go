package tui

import (
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/gngeorgiev/am/internal/claude"
	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/pty"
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
func (a *App) triggerSubagentScan() tea.Cmd {
	a.subagentTick++
	// Scan every ~5 seconds (150 ticks at 33ms tick rate).
	if a.subagentTick%150 != 0 {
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

	// Collect PIDs before launching the goroutine — these calls go to the
	// daemon but are fast RPC (no exec.Command).
	type sessionPID struct {
		nodeID  model.NodeID
		pid     int
		workDir string
	}
	var sessions []sessionPID
	for _, nodeID := range runningIDs {
		pid, ok := a.ptyManager.GetPID(nodeID)
		if !ok {
			continue
		}
		node, ok := a.tree.Find(nodeID)
		if !ok {
			continue
		}
		sessions = append(sessions, sessionPID{nodeID: nodeID, pid: pid, workDir: node.WorkDir})
	}
	if len(sessions) == 0 {
		return nil
	}

	a.subagentScanning = true

	// Build PID list and mapping for a single ps call.
	pidToSession := make(map[int]sessionPID, len(sessions))
	pids := make([]int, 0, len(sessions))
	for _, s := range sessions {
		pids = append(pids, s.pid)
		pidToSession[s.pid] = s
	}

	// Run the expensive ps call in a background goroutine — single call for all sessions.
	return func() tea.Msg {
		detected := pty.DetectSubagentsMulti(pids)

		result := subagentScanResult{
			PerSession: make(map[model.NodeID][]subagentEntry),
		}
		for pid, subagents := range detected {
			s := pidToSession[pid]
			var entries []subagentEntry
			for _, sa := range subagents {
				entries = append(entries, subagentEntry{
					PID:       sa.PID,
					SessionID: sa.SessionID,
					WorkDir:   s.workDir,
				})
			}
			result.PerSession[s.nodeID] = entries
		}
		// Include sessions with no subagents so we can clean up stale nodes.
		for _, s := range sessions {
			if _, ok := result.PerSession[s.nodeID]; !ok {
				result.PerSession[s.nodeID] = nil
			}
		}
		return result
	}
}

// applySubagentScan processes the result of a background subagent scan.
func (a *App) applySubagentScan(result subagentScanResult) {
	a.subagentScanning = false

	changed := false

	// Collect all alive PIDs per parent.
	for nodeID, entries := range result.PerSession {
		alivePIDs := make(map[int]bool)
		for _, e := range entries {
			alivePIDs[e.PID] = true

			name := fmt.Sprintf("subagent %d", e.PID)
			if e.SessionID != "" && len(e.SessionID) >= 8 {
				name = fmt.Sprintf("subagent %s", e.SessionID[:8])
			}

			if _, err := a.tree.AddSubagent(nodeID, name, e.SessionID, e.WorkDir, e.PID); err == nil {
				changed = true
			}
		}
		a.tree.RemoveSubagents(nodeID, alivePIDs)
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
