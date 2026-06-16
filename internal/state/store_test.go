package state

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gngeorgiev/am/internal/model"
)

func TestStoreRoundTrip(t *testing.T) {
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "test-state.json")

	store := NewStoreWithPath("/tmp/test-project", fp)

	// Create a tree with some nodes
	tree := model.NewTree("/tmp/test-project")
	n1, _ := tree.AddChild("root", "session-1", "uuid-111", "/tmp/test-project")
	n1.Unread = true
	n1.NeedsAttention = true
	n1.LastEventAt = 12345
	n1.LastEventKind = "attention"
	n1.LastEventText = "permission required"
	n1.Pinned = true
	tree.AddChild(n1.ID, "fork-1a", "uuid-222", "/tmp/test-project")
	group, _ := tree.AddManualGroup(tree.Root, "manual", "/tmp/test-project")
	group.Pinned = true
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
	if loaded.NodeCount() != 4 {
		t.Fatalf("expected 4 nodes, got %d", loaded.NodeCount())
	}
	if loaded.Active != n1.ID {
		t.Fatalf("expected active %q, got %q", n1.ID, loaded.Active)
	}
	loadedN1, ok := loaded.Find(n1.ID)
	if !ok {
		t.Fatalf("expected loaded node %q", n1.ID)
	}
	if !loadedN1.Unread || !loadedN1.NeedsAttention || loadedN1.LastEventAt != 12345 || loadedN1.LastEventKind != "attention" || loadedN1.LastEventText != "permission required" || !loadedN1.Pinned {
		t.Fatalf("expected node state to persist, got unread=%v attention=%v at=%d kind=%q text=%q pinned=%v",
			loadedN1.Unread, loadedN1.NeedsAttention, loadedN1.LastEventAt, loadedN1.LastEventKind, loadedN1.LastEventText, loadedN1.Pinned)
	}
	loadedGroup, ok := loaded.Find(group.ID)
	if !ok {
		t.Fatalf("expected loaded manual group %q", group.ID)
	}
	if !loadedGroup.IsManualGroup || !loadedGroup.Pinned {
		t.Fatalf("expected manual group state to persist, manual=%v pinned=%v", loadedGroup.IsManualGroup, loadedGroup.Pinned)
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

func TestLoadOrCreateIgnoresMismatchedWorkDir(t *testing.T) {
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "test-state.json")

	oldStore := NewStoreWithPath("/tmp/old-project", fp)
	oldTree := model.NewTree("/tmp/old-project")
	oldTree.AddChild(oldTree.Root, "old-session", "u1", "/tmp/old-project")
	if err := oldStore.Save(oldTree); err != nil {
		t.Fatalf("save old state: %v", err)
	}

	newStore := NewStoreWithPath("/tmp/new-project", fp)
	tree, err := newStore.LoadOrCreate()
	if err != nil {
		t.Fatalf("LoadOrCreate failed: %v", err)
	}
	if tree.NodeCount() != 1 {
		t.Fatalf("expected fresh tree for mismatched workdir, got %d nodes", tree.NodeCount())
	}
	if root := tree.Nodes[tree.Root]; root.WorkDir != "/tmp/new-project" {
		t.Fatalf("expected root workdir /tmp/new-project, got %q", root.WorkDir)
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

func TestSaveCachesCreatedAt(t *testing.T) {
	// Verify that createdAt is cached in memory after the first save,
	// so subsequent saves don't need to re-read the file.
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "test-state.json")

	store := NewStoreWithPath("/tmp/test", fp)
	tree := model.NewTree("/tmp/test")

	// First save
	if err := store.Save(tree); err != nil {
		t.Fatalf("first save failed: %v", err)
	}

	state1, _ := store.Load()
	firstCreatedAt := state1.CreatedAt

	// Delete the file to prove the second save uses cached createdAt
	os.Remove(fp)

	// Second save should still succeed and use cached createdAt
	tree.AddChild("root", "s1", "u1", "/tmp/test")
	if err := store.Save(tree); err != nil {
		t.Fatalf("second save failed: %v", err)
	}

	state2, _ := store.Load()
	if state2.CreatedAt != firstCreatedAt {
		t.Fatalf("createdAt changed after cache: %d → %d", firstCreatedAt, state2.CreatedAt)
	}
}

func TestSavePreservesCreatedAtFromExistingFile(t *testing.T) {
	// Test that a brand new Store instance (no cached createdAt) still
	// preserves CreatedAt from an existing file on disk.
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "test-state.json")

	// First store: saves initial state
	store1 := NewStoreWithPath("/tmp/test", fp)
	tree := model.NewTree("/tmp/test")
	store1.Save(tree)

	state1, _ := store1.Load()
	originalCreatedAt := state1.CreatedAt

	// Second store: fresh instance, no cached createdAt
	store2 := NewStoreWithPath("/tmp/test", fp)
	tree.AddChild("root", "s1", "u1", "/tmp/test")
	store2.Save(tree)

	state2, _ := store2.Load()
	if state2.CreatedAt != originalCreatedAt {
		t.Fatalf("new store instance should preserve existing createdAt: %d → %d", originalCreatedAt, state2.CreatedAt)
	}
}

func TestLoadCorruptedFile(t *testing.T) {
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "test-state.json")

	os.WriteFile(fp, []byte("not valid json"), 0o644)

	store := NewStoreWithPath("/tmp/test", fp)
	_, err := store.Load()
	if err == nil {
		t.Fatal("expected error for corrupted file")
	}
}

func TestSaveCreatesDirectory(t *testing.T) {
	tmpDir := t.TempDir()
	fp := filepath.Join(tmpDir, "subdir", "nested", "test-state.json")

	store := NewStoreWithPath("/tmp/test", fp)
	tree := model.NewTree("/tmp/test")

	err := store.Save(tree)
	if err != nil {
		t.Fatalf("Save should create directories: %v", err)
	}
	if !store.Exists() {
		t.Fatal("state file should exist after save")
	}
}

func TestExistsReturnsFalseForMissingFile(t *testing.T) {
	store := NewStoreWithPath("/tmp/test", "/nonexistent/path/state.json")
	if store.Exists() {
		t.Fatal("expected Exists() to return false for missing file")
	}
}
