package tui

import (
	"testing"

	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/model"
)

// newTestApp creates a minimal App with a tree and tree view for testing
// subagent-related logic. No PTY manager or watcher is needed.
func newTestApp(t *testing.T, workDir string) *App {
	t.Helper()
	tree := model.NewTree(workDir)
	cfg := config.DefaultConfig()
	return &App{
		tree:     tree,
		treeView: NewTreeView(tree, cfg),
		cfg:      cfg,
	}
}

// TestApplySubagentScan_ActiveOnlySurvive verifies that when active agents
// exist, only active ones are kept and inactive ones are pruned.
func TestApplySubagentScan_ActiveOnlySurvive(t *testing.T) {
	app := newTestApp(t, "/tmp/test")
	session, _ := app.tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")

	// Pre-populate with old subagents from a previous batch.
	app.tree.AddSubagent(session.ID, "old-1", "sid-1", "/tmp/test", "old-agent-1")
	app.tree.AddSubagent(session.ID, "old-2", "sid-2", "/tmp/test", "old-agent-2")

	// Scan result has both active and inactive entries.
	result := subagentScanResult{
		PerSession: map[model.NodeID][]subagentEntry{
			session.ID: {
				{AgentID: "old-agent-1", Description: "old 1", JSONLPath: "/tmp/old1.jsonl", WorkDir: "/tmp/test", Active: false},
				{AgentID: "old-agent-2", Description: "old 2", JSONLPath: "/tmp/old2.jsonl", WorkDir: "/tmp/test", Active: false},
				{AgentID: "new-agent-1", Description: "new 1", JSONLPath: "/tmp/new1.jsonl", WorkDir: "/tmp/test", Active: true},
				{AgentID: "new-agent-2", Description: "new 2", JSONLPath: "/tmp/new2.jsonl", WorkDir: "/tmp/test", Active: true},
			},
		},
	}

	app.applySubagentScan(result)

	// Only active agents should survive.
	if _, ok := app.tree.Find(model.SubagentNodeID("old-agent-1")); ok {
		t.Fatal("inactive old-agent-1 should have been removed")
	}
	if _, ok := app.tree.Find(model.SubagentNodeID("old-agent-2")); ok {
		t.Fatal("inactive old-agent-2 should have been removed")
	}
	if _, ok := app.tree.Find(model.SubagentNodeID("new-agent-1")); !ok {
		t.Fatal("active new-agent-1 should exist")
	}
	if _, ok := app.tree.Find(model.SubagentNodeID("new-agent-2")); !ok {
		t.Fatal("active new-agent-2 should exist")
	}

	nodes := app.tree.SubagentNodes()
	if len(nodes) != 2 {
		t.Fatalf("expected 2 subagent nodes, got %d", len(nodes))
	}
}

// TestApplySubagentScan_NoneActiveKeepsAll verifies that when no agents are
// active (current batch finished), all entries are kept visible so the last
// batch stays visible until a new one starts.
func TestApplySubagentScan_NoneActiveKeepsAll(t *testing.T) {
	app := newTestApp(t, "/tmp/test")
	session, _ := app.tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")

	// Scan result with no active entries — all should be kept.
	result := subagentScanResult{
		PerSession: map[model.NodeID][]subagentEntry{
			session.ID: {
				{AgentID: "agent-1", Description: "a1", JSONLPath: "/tmp/a1.jsonl", WorkDir: "/tmp/test", Active: false},
				{AgentID: "agent-2", Description: "a2", JSONLPath: "/tmp/a2.jsonl", WorkDir: "/tmp/test", Active: false},
				{AgentID: "agent-3", Description: "a3", JSONLPath: "/tmp/a3.jsonl", WorkDir: "/tmp/test", Active: false},
			},
		},
	}

	app.applySubagentScan(result)

	nodes := app.tree.SubagentNodes()
	if len(nodes) != 3 {
		t.Fatalf("expected 3 subagent nodes when none active, got %d", len(nodes))
	}
}

// TestApplySubagentScan_EmptyResultRemovesSubagents verifies that when a
// scan returns empty entries for a session, existing subagents are removed.
func TestApplySubagentScan_EmptyResultRemovesSubagents(t *testing.T) {
	app := newTestApp(t, "/tmp/test")
	session, _ := app.tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")

	// Pre-populate with existing subagents.
	app.tree.AddSubagent(session.ID, "existing-1", "sid-1", "/tmp/test", "agent-1")
	app.tree.AddSubagent(session.ID, "existing-2", "sid-2", "/tmp/test", "agent-2")

	if len(app.tree.SubagentNodes()) != 2 {
		t.Fatal("expected 2 pre-existing subagent nodes")
	}

	// Scan result with empty entries for the session.
	result := subagentScanResult{
		PerSession: map[model.NodeID][]subagentEntry{
			session.ID: {},
		},
	}

	app.applySubagentScan(result)

	nodes := app.tree.SubagentNodes()
	if len(nodes) != 0 {
		t.Fatalf("expected 0 subagent nodes after empty scan result, got %d", len(nodes))
	}
}

// TestApplySubagentScan_SessionNotInResultRemovesOrphans verifies that
// subagents belonging to sessions no longer in the scan result are removed.
func TestApplySubagentScan_SessionNotInResultRemovesOrphans(t *testing.T) {
	app := newTestApp(t, "/tmp/test")
	sessionA, _ := app.tree.AddChild("root", "session-A", "uuid-A", "/tmp/test")
	sessionB, _ := app.tree.AddChild("root", "session-B", "uuid-B", "/tmp/test")

	// Add subagents to both sessions.
	app.tree.AddSubagent(sessionA.ID, "sa-A", "sid-A", "/tmp/test", "agent-A")
	app.tree.AddSubagent(sessionB.ID, "sa-B", "sid-B", "/tmp/test", "agent-B")

	// Scan result only includes session A — session B's subagents are orphaned.
	result := subagentScanResult{
		PerSession: map[model.NodeID][]subagentEntry{
			sessionA.ID: {
				{AgentID: "agent-A", Description: "sa-A", JSONLPath: "/tmp/a.jsonl", WorkDir: "/tmp/test", Active: true},
			},
		},
	}

	app.applySubagentScan(result)

	// Session A's subagent should still exist.
	if _, ok := app.tree.Find(model.SubagentNodeID("agent-A")); !ok {
		t.Fatal("agent-A should still exist")
	}
	// Session B's subagent should be removed as orphan.
	if _, ok := app.tree.Find(model.SubagentNodeID("agent-B")); ok {
		t.Fatal("agent-B should have been removed as orphan")
	}
}

// TestApplySubagentScan_ClearsScanningSflag verifies that the scanning flag
// is reset after processing a scan result.
func TestApplySubagentScan_ClearsScanningFlag(t *testing.T) {
	app := newTestApp(t, "/tmp/test")
	app.subagentScanning = true

	result := subagentScanResult{
		PerSession: make(map[model.NodeID][]subagentEntry),
	}

	app.applySubagentScan(result)

	if app.subagentScanning {
		t.Fatal("expected subagentScanning to be false after applySubagentScan")
	}
}

// TestApplySubagentScan_EmptyDescription verifies that a subagent with no
// description gets the default "agent" name.
func TestApplySubagentScan_EmptyDescription(t *testing.T) {
	app := newTestApp(t, "/tmp/test")
	session, _ := app.tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")

	result := subagentScanResult{
		PerSession: map[model.NodeID][]subagentEntry{
			session.ID: {
				{AgentID: "agent-no-desc", Description: "", JSONLPath: "/tmp/a.jsonl", WorkDir: "/tmp/test", Active: true},
			},
		},
	}

	app.applySubagentScan(result)

	sa, ok := app.tree.Find(model.SubagentNodeID("agent-no-desc"))
	if !ok {
		t.Fatal("expected subagent to be created")
	}
	if sa.Name != "agent" {
		t.Fatalf("expected default name 'agent', got %q", sa.Name)
	}
}

// TestApplySubagentScan_SetsRunningStatus verifies that the treeView's
// running status is updated for each visible subagent.
func TestApplySubagentScan_SetsRunningStatus(t *testing.T) {
	app := newTestApp(t, "/tmp/test")
	session, _ := app.tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")

	result := subagentScanResult{
		PerSession: map[model.NodeID][]subagentEntry{
			session.ID: {
				{AgentID: "active-agent", Description: "active", JSONLPath: "/tmp/a.jsonl", WorkDir: "/tmp/test", Active: true},
			},
		},
	}

	app.applySubagentScan(result)

	// Check that the treeView has the running status set.
	nodeID := model.SubagentNodeID("active-agent")
	if !app.treeView.runningNodes[nodeID] {
		t.Fatal("expected active subagent to be marked as running in treeView")
	}
}

// TestApplySubagentScan_MultipleSessions verifies that subagent scan results
// for multiple sessions are all processed correctly.
func TestApplySubagentScan_MultipleSessions(t *testing.T) {
	app := newTestApp(t, "/tmp/test")
	sessionA, _ := app.tree.AddChild("root", "session-A", "uuid-A", "/tmp/test")
	sessionB, _ := app.tree.AddChild("root", "session-B", "uuid-B", "/tmp/test")

	result := subagentScanResult{
		PerSession: map[model.NodeID][]subagentEntry{
			sessionA.ID: {
				{AgentID: "sa-1", Description: "sa 1", JSONLPath: "/tmp/1.jsonl", WorkDir: "/tmp/test", Active: true},
			},
			sessionB.ID: {
				{AgentID: "sa-2", Description: "sa 2", JSONLPath: "/tmp/2.jsonl", WorkDir: "/tmp/test", Active: true},
				{AgentID: "sa-3", Description: "sa 3", JSONLPath: "/tmp/3.jsonl", WorkDir: "/tmp/test", Active: true},
			},
		},
	}

	app.applySubagentScan(result)

	nodes := app.tree.SubagentNodes()
	if len(nodes) != 3 {
		t.Fatalf("expected 3 subagent nodes across 2 sessions, got %d", len(nodes))
	}
}

// TestRemoveAllSubagentNodes verifies that removeAllSubagentNodes clears all
// subagent nodes and their content caches.
func TestRemoveAllSubagentNodes(t *testing.T) {
	app := newTestApp(t, "/tmp/test")
	session, _ := app.tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")

	sa1, _, _ := app.tree.AddSubagent(session.ID, "sa-1", "path1.jsonl", "/tmp/test", "agent-1")
	app.tree.AddSubagent(session.ID, "sa-2", "path2.jsonl", "/tmp/test", "agent-2")

	// Add content cache for one subagent.
	app.subagentContentCache = map[string]subagentContentCache{
		sa1.SessionID: {content: "cached content"},
	}

	app.removeAllSubagentNodes()

	nodes := app.tree.SubagentNodes()
	if len(nodes) != 0 {
		t.Fatalf("expected 0 subagent nodes after removeAll, got %d", len(nodes))
	}

	if len(app.subagentContentCache) != 0 {
		t.Fatalf("expected empty content cache after removeAll, got %d entries", len(app.subagentContentCache))
	}
}

// TestRemoveAllSubagentNodes_NoSubagents verifies that removeAllSubagentNodes
// is a no-op when there are no subagent nodes.
func TestRemoveAllSubagentNodes_NoSubagents(t *testing.T) {
	app := newTestApp(t, "/tmp/test")
	app.tree.AddChild("root", "session-1", "uuid-1", "/tmp/test")

	// Should not panic or change anything.
	app.removeAllSubagentNodes()

	if len(app.tree.SubagentNodes()) != 0 {
		t.Fatal("expected 0 subagent nodes")
	}
}
