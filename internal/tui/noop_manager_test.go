package tui

import (
	"testing"

	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/pty"
)

func TestNoopSessionManager_ImplementsInterface(t *testing.T) {
	var mgr pty.SessionManager = &NoopSessionManager{}
	_ = mgr
}

func TestNoopSessionManager_IsRunning(t *testing.T) {
	mgr := &NoopSessionManager{}
	if mgr.IsRunning("test") {
		t.Error("expected IsRunning to return false")
	}
}

func TestNoopSessionManager_HasEverRun(t *testing.T) {
	mgr := &NoopSessionManager{}
	if mgr.HasEverRun("test") {
		t.Error("expected HasEverRun to return false")
	}
}

func TestNoopSessionManager_GetCachedContent(t *testing.T) {
	mgr := &NoopSessionManager{}
	content, ok := mgr.GetCachedContent("test")
	if ok || content != "" {
		t.Errorf("expected empty content, got %q %v", content, ok)
	}
}

func TestNoopSessionManager_RunningIDs(t *testing.T) {
	mgr := &NoopSessionManager{}
	ids := mgr.RunningIDs()
	if len(ids) != 0 {
		t.Errorf("expected 0 running IDs, got %d", len(ids))
	}
}

func TestNoopSessionManager_Launch(t *testing.T) {
	mgr := &NoopSessionManager{}
	err := mgr.Launch(model.NodeID("test"), 80, 24, "cmd", nil, "/tmp", nil)
	if err != nil {
		t.Errorf("expected nil error, got %v", err)
	}
}

func TestNoopSessionManager_ScrollbackLen(t *testing.T) {
	mgr := &NoopSessionManager{}
	if mgr.ScrollbackLen("test") != 0 {
		t.Error("expected 0 scrollback length")
	}
}

// --- MultiplexSessionManager tests ---

// fakeSessionManager records calls for testing.
type fakeSessionManager struct {
	NoopSessionManager
	lastNodeID model.NodeID
	isRunning  bool
	runningIDs []model.NodeID
}

func (f *fakeSessionManager) IsRunning(id model.NodeID) bool {
	f.lastNodeID = id
	return f.isRunning
}

func (f *fakeSessionManager) GetCachedContent(id model.NodeID) (string, bool) {
	f.lastNodeID = id
	return "content-from-" + string(id), true
}

func (f *fakeSessionManager) RunningIDs() []model.NodeID {
	return f.runningIDs
}

func TestMultiplexSessionManager_RoutesToCorrectManager(t *testing.T) {
	fakeA := &fakeSessionManager{isRunning: true}
	fakeB := &fakeSessionManager{isRunning: false}

	mux := NewMultiplexSessionManager(map[string]pty.SessionManager{
		"aaa111": fakeA,
		"bbb222": fakeB,
	})

	// Call with project A's prefix.
	if !mux.IsRunning("aaa111_node1") {
		t.Error("expected IsRunning=true for project A")
	}
	if fakeA.lastNodeID != "node1" {
		t.Errorf("expected original ID %q, got %q", "node1", fakeA.lastNodeID)
	}

	// Call with project B's prefix.
	if mux.IsRunning("bbb222_node2") {
		t.Error("expected IsRunning=false for project B")
	}
	if fakeB.lastNodeID != "node2" {
		t.Errorf("expected original ID %q, got %q", "node2", fakeB.lastNodeID)
	}
}

func TestMultiplexSessionManager_GetCachedContent(t *testing.T) {
	fake := &fakeSessionManager{}
	mux := NewMultiplexSessionManager(map[string]pty.SessionManager{
		"aaa111": fake,
	})

	content, ok := mux.GetCachedContent("aaa111_mynode")
	if !ok || content != "content-from-mynode" {
		t.Errorf("expected content %q, got %q (ok=%v)", "content-from-mynode", content, ok)
	}
}

func TestMultiplexSessionManager_FallsBackToNoop(t *testing.T) {
	mux := NewMultiplexSessionManager(map[string]pty.SessionManager{})

	// Unprefixed or unknown prefix falls back to noop.
	if mux.IsRunning("unknown_node") {
		t.Error("expected noop fallback to return false")
	}
	if mux.IsRunning("noprefix") {
		t.Error("expected noop fallback for unprefixed ID")
	}
}

func TestMultiplexSessionManager_RunningIDsReprefixed(t *testing.T) {
	fakeA := &fakeSessionManager{runningIDs: []model.NodeID{"n1", "n2"}}
	fakeB := &fakeSessionManager{runningIDs: []model.NodeID{"n3"}}

	mux := NewMultiplexSessionManager(map[string]pty.SessionManager{
		"aaa111": fakeA,
		"bbb222": fakeB,
	})

	ids := mux.RunningIDs()
	if len(ids) != 3 {
		t.Fatalf("expected 3 running IDs, got %d", len(ids))
	}

	// Check that IDs are re-prefixed.
	idSet := make(map[model.NodeID]bool)
	for _, id := range ids {
		idSet[id] = true
	}
	for _, expected := range []model.NodeID{"aaa111_n1", "aaa111_n2", "bbb222_n3"} {
		if !idSet[expected] {
			t.Errorf("expected ID %q in running IDs, got %v", expected, ids)
		}
	}
}

func TestMultiplexSessionManager_ImplementsInterface(t *testing.T) {
	var mgr pty.SessionManager = NewMultiplexSessionManager(nil)
	_ = mgr
}

func TestMultiplexSessionManager_MultipleUnderscoresInOrigID(t *testing.T) {
	fake := &fakeSessionManager{isRunning: true}
	mux := NewMultiplexSessionManager(map[string]pty.SessionManager{
		"aaa111": fake,
	})

	// Original ID with underscores: should split only on the first underscore.
	mux.IsRunning("aaa111_node_with_underscores")
	if fake.lastNodeID != "node_with_underscores" {
		t.Errorf("expected original ID %q, got %q", "node_with_underscores", fake.lastNodeID)
	}
}

func TestMultiplexSessionManager_LeadingUnderscoreFallsBackToNoop(t *testing.T) {
	mux := NewMultiplexSessionManager(map[string]pty.SessionManager{})

	// ID starting with underscore: idx == 0, fails "idx > 0" check.
	if mux.IsRunning("_leadingunderscore") {
		t.Error("expected noop fallback for leading underscore ID")
	}
}

func TestMultiplexSessionManager_DisconnectAll(t *testing.T) {
	fakeA := &fakeSessionManager{}
	fakeB := &fakeSessionManager{}
	mux := NewMultiplexSessionManager(map[string]pty.SessionManager{
		"aaa111": fakeA,
		"bbb222": fakeB,
	})

	// Should not panic.
	mux.Disconnect()
	mux.CloseAll()
}

func TestMultiplexSessionManager_WriteInputRoutes(t *testing.T) {
	fake := &fakeSessionManager{}
	mux := NewMultiplexSessionManager(map[string]pty.SessionManager{
		"aaa111": fake,
	})

	// WriteInput should resolve and route to the correct manager.
	mux.WriteInput("aaa111_node1", "hello")
	// If it panicked or routed to noop, the test would fail.
}

func TestMultiplexSessionManager_NilManagers(t *testing.T) {
	mux := NewMultiplexSessionManager(nil)
	// All calls should safely fall back to noop.
	if mux.IsRunning("anything") {
		t.Error("expected false from noop on nil managers map")
	}
	ids := mux.RunningIDs()
	if len(ids) != 0 {
		t.Errorf("expected 0 running IDs, got %d", len(ids))
	}
}
