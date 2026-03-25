package state

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gngeorgiev/agen3/internal/model"
)

func TestStoreRoundTrip(t *testing.T) {
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "test-state.json")

	store := NewStoreWithPath("/tmp/test-project", fp)

	// Create a tree with some nodes
	tree := model.NewTree("/tmp/test-project")
	n1, _ := tree.AddChild("root", "session-1", "uuid-111", "/tmp/test-project")
	tree.AddChild(n1.ID, "fork-1a", "uuid-222", "/tmp/test-project")
	tree.SetActive(n1.ID)

	// Save
	err := store.Save(tree)
	if err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	// Verify file exists
	if !store.Exists() {
		t.Fatal("state file should exist after save")
	}

	// Load
	state, err := store.Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if state == nil {
		t.Fatal("expected non-nil state")
	}
	if state.Version != currentVersion {
		t.Fatalf("expected version %d, got %d", currentVersion, state.Version)
	}
	if state.WorkDir != "/tmp/test-project" {
		t.Fatalf("expected workdir '/tmp/test-project', got %q", state.WorkDir)
	}

	// Verify tree structure survived
	loaded := state.Tree
	if loaded.NodeCount() != 3 {
		t.Fatalf("expected 3 nodes, got %d", loaded.NodeCount())
	}
	if loaded.Active != n1.ID {
		t.Fatalf("expected active %q, got %q", n1.ID, loaded.Active)
	}

	// Verify parent-child relationship
	children := loaded.Children(n1.ID)
	if len(children) != 1 {
		t.Fatalf("expected 1 child of n1, got %d", len(children))
	}
	if children[0].Name != "fork-1a" {
		t.Fatalf("expected child name 'fork-1a', got %q", children[0].Name)
	}
}

func TestLoadNonExistent(t *testing.T) {
	store := NewStoreWithPath("/tmp/test", "/nonexistent/path/state.json")

	state, err := store.Load()
	if err != nil {
		t.Fatalf("Load should not error for missing file: %v", err)
	}
	if state != nil {
		t.Fatal("expected nil state for missing file")
	}
}

func TestLoadOrCreate(t *testing.T) {
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "test-state.json")

	store := NewStoreWithPath("/tmp/test", fp)

	// Should create new tree when no file exists
	tree, err := store.LoadOrCreate()
	if err != nil {
		t.Fatalf("LoadOrCreate failed: %v", err)
	}
	if tree.NodeCount() != 1 {
		t.Fatalf("expected 1 node (root), got %d", tree.NodeCount())
	}

	// Save it, then load again
	tree.AddChild("root", "s1", "u1", "/tmp/test")
	store.Save(tree)

	tree2, err := store.LoadOrCreate()
	if err != nil {
		t.Fatalf("LoadOrCreate (existing) failed: %v", err)
	}
	if tree2.NodeCount() != 2 {
		t.Fatalf("expected 2 nodes, got %d", tree2.NodeCount())
	}
}

func TestSavePreservesCreatedAt(t *testing.T) {
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "test-state.json")

	store := NewStoreWithPath("/tmp/test", fp)
	tree := model.NewTree("/tmp/test")

	// First save
	store.Save(tree)
	state1, _ := store.Load()
	createdAt := state1.CreatedAt

	// Second save
	tree.AddChild("root", "s1", "u1", "/tmp/test")
	store.Save(tree)
	state2, _ := store.Load()

	if state2.CreatedAt != createdAt {
		t.Fatalf("createdAt changed: %d → %d", createdAt, state2.CreatedAt)
	}
	if state2.UpdatedAt < state2.CreatedAt {
		t.Fatal("updatedAt should be >= createdAt")
	}
}

func TestAtomicWrite(t *testing.T) {
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "test-state.json")

	store := NewStoreWithPath("/tmp/test", fp)
	tree := model.NewTree("/tmp/test")

	err := store.Save(tree)
	if err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	// No temp file should remain
	tmpFile := fp + ".tmp"
	if _, err := os.Stat(tmpFile); err == nil {
		t.Fatal("temp file should not remain after save")
	}
}

func TestStateFilePath(t *testing.T) {
	// Verify deterministic path from workdir
	p1, err := StateFilePath("/tmp/test")
	if err != nil {
		t.Fatalf("StateFilePath failed: %v", err)
	}
	p2, err := StateFilePath("/tmp/test")
	if err != nil {
		t.Fatalf("StateFilePath failed: %v", err)
	}
	if p1 != p2 {
		t.Fatalf("expected same path for same workdir, got %q and %q", p1, p2)
	}

	// Different workdir should produce different path
	p3, err := StateFilePath("/tmp/other")
	if err != nil {
		t.Fatalf("StateFilePath failed: %v", err)
	}
	if p1 == p3 {
		t.Fatal("expected different paths for different workdirs")
	}
}
