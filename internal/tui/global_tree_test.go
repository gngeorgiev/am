package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/gngeorgiev/am/internal/daemon"
	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/state"
)

func TestBuildGlobalTree_Empty(t *testing.T) {
	result, err := BuildGlobalTree(nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Only root node should exist.
	if result.Tree.NodeCount() != 1 {
		t.Errorf("expected 1 node (root), got %d", result.Tree.NodeCount())
	}
}

func TestBuildGlobalTree_SingleProject(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	statesDir := filepath.Join(tmpDir, "am", "states")
	os.MkdirAll(statesDir, 0o755)

	// Create a project tree with 2 sessions.
	workDir := "/home/user/project-a"
	projTree := model.NewTree(workDir)
	projTree.AddChild(projTree.Root, "session-1", "uuid-1", workDir)
	projTree.AddChild(projTree.Root, "session-2", "uuid-2", workDir)

	hash := "aabbccddee11"
	ps := state.PersistedState{
		Version: 1,
		WorkDir: workDir,
		Tree:    projTree,
	}
	data, _ := json.Marshal(ps)
	os.WriteFile(filepath.Join(statesDir, hash+".json"), data, 0o644)

	projects := []daemon.DiscoveredProject{
		{WorkDir: workDir, SocketPath: "/tmp/fake.sock", StateHash: hash},
	}

	result, err := BuildGlobalTree(projects, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	tree := result.Tree

	// Expected: root + 1 group + 2 sessions = 4 nodes
	if tree.NodeCount() != 4 {
		t.Errorf("expected 4 nodes, got %d", tree.NodeCount())
	}

	// Root should have 1 child (the project group).
	rootChildren := tree.Children(tree.Root)
	if len(rootChildren) != 1 {
		t.Fatalf("expected 1 root child, got %d", len(rootChildren))
	}

	group := rootChildren[0]
	if !group.IsGroup {
		t.Error("expected project node to be a group")
	}
	if group.Name != "project-a" {
		t.Errorf("expected group name %q, got %q", "project-a", group.Name)
	}
	if group.WorkDir != workDir {
		t.Errorf("expected group WorkDir %q, got %q", workDir, group.WorkDir)
	}

	// Group should have 2 children.
	groupChildren := tree.Children(group.ID)
	if len(groupChildren) != 2 {
		t.Fatalf("expected 2 group children, got %d", len(groupChildren))
	}
	if groupChildren[0].SessionID != "uuid-1" {
		t.Errorf("expected first session ID %q, got %q", "uuid-1", groupChildren[0].SessionID)
	}
}

func TestBuildGlobalTree_MultipleProjects(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	statesDir := filepath.Join(tmpDir, "am", "states")
	os.MkdirAll(statesDir, 0o755)

	// Project A: 1 session
	workDirA := "/home/user/alpha"
	treeA := model.NewTree(workDirA)
	treeA.AddChild(treeA.Root, "s1", "uuid-a1", workDirA)
	hashA := "aaa111222333"
	psA := state.PersistedState{Version: 1, WorkDir: workDirA, Tree: treeA}
	dataA, _ := json.Marshal(psA)
	os.WriteFile(filepath.Join(statesDir, hashA+".json"), dataA, 0o644)

	// Project B: 1 session with a child
	workDirB := "/home/user/beta"
	treeB := model.NewTree(workDirB)
	parent, _ := treeB.AddChild(treeB.Root, "s1", "uuid-b1", workDirB)
	treeB.AddChild(parent.ID, "s1-fork", "uuid-b2", workDirB)
	hashB := "bbb444555666"
	psB := state.PersistedState{Version: 1, WorkDir: workDirB, Tree: treeB}
	dataB, _ := json.Marshal(psB)
	os.WriteFile(filepath.Join(statesDir, hashB+".json"), dataB, 0o644)

	projects := []daemon.DiscoveredProject{
		{WorkDir: workDirA, SocketPath: "/tmp/a.sock", StateHash: hashA},
		{WorkDir: workDirB, SocketPath: "/tmp/b.sock", StateHash: hashB},
	}

	result, err := BuildGlobalTree(projects, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	tree := result.Tree

	// root + 2 groups + 1 session (A) + 2 sessions (B) = 6 nodes
	if tree.NodeCount() != 6 {
		t.Errorf("expected 6 nodes, got %d", tree.NodeCount())
	}

	rootChildren := tree.Children(tree.Root)
	if len(rootChildren) != 2 {
		t.Fatalf("expected 2 root children, got %d", len(rootChildren))
	}

	// Sorted by workDir: alpha < beta
	if rootChildren[0].Name != "alpha" {
		t.Errorf("expected first group %q, got %q", "alpha", rootChildren[0].Name)
	}
	if rootChildren[1].Name != "beta" {
		t.Errorf("expected second group %q, got %q", "beta", rootChildren[1].Name)
	}

	// Beta group should have 1 child with its own child (fork).
	betaChildren := tree.Children(rootChildren[1].ID)
	if len(betaChildren) != 1 {
		t.Fatalf("expected 1 beta child, got %d", len(betaChildren))
	}
	forkChildren := tree.Children(betaChildren[0].ID)
	if len(forkChildren) != 1 {
		t.Fatalf("expected 1 fork child, got %d", len(forkChildren))
	}
	if forkChildren[0].Name != "s1-fork" {
		t.Errorf("expected fork name %q, got %q", "s1-fork", forkChildren[0].Name)
	}
}

func TestBuildGlobalTree_MissingStateFile(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	statesDir := filepath.Join(tmpDir, "am", "states")
	os.MkdirAll(statesDir, 0o755)

	// Project with no state file — should still show as empty group.
	projects := []daemon.DiscoveredProject{
		{WorkDir: "/home/user/orphan", SocketPath: "/tmp/orphan.sock", StateHash: "ccc777888999"},
	}

	result, err := BuildGlobalTree(projects, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	tree := result.Tree

	// root + 1 empty group = 2 nodes
	if tree.NodeCount() != 2 {
		t.Errorf("expected 2 nodes, got %d", tree.NodeCount())
	}

	rootChildren := tree.Children(tree.Root)
	if len(rootChildren) != 1 {
		t.Fatalf("expected 1 root child, got %d", len(rootChildren))
	}
	if rootChildren[0].Name != "orphan" {
		t.Errorf("expected group name %q, got %q", "orphan", rootChildren[0].Name)
	}
}

func TestBuildGlobalTree_NodeIDsAreUnique(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	statesDir := filepath.Join(tmpDir, "am", "states")
	os.MkdirAll(statesDir, 0o755)

	// Two projects each with a session node. Since IDs are generated randomly,
	// there's a tiny chance of collision without prefixing.
	for i, hash := range []string{"aaa111222333", "bbb444555666"} {
		workDir := filepath.Join("/home/user", string(rune('a'+i)))
		projTree := model.NewTree(workDir)
		projTree.AddChild(projTree.Root, "sess", "uuid", workDir)
		ps := state.PersistedState{Version: 1, WorkDir: workDir, Tree: projTree}
		data, _ := json.Marshal(ps)
		os.WriteFile(filepath.Join(statesDir, hash+".json"), data, 0o644)
	}

	projects := []daemon.DiscoveredProject{
		{WorkDir: "/home/user/a", StateHash: "aaa111222333"},
		{WorkDir: "/home/user/b", StateHash: "bbb444555666"},
	}

	result, err := BuildGlobalTree(projects, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Count unique IDs.
	ids := make(map[model.NodeID]bool)
	for id := range result.Tree.Nodes {
		if ids[id] {
			t.Errorf("duplicate node ID: %s", id)
		}
		ids[id] = true
	}
}

func TestBuildGlobalTree_ShortStateHash(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	statesDir := filepath.Join(tmpDir, "am", "states")
	os.MkdirAll(statesDir, 0o755)

	// Project with a hash shorter than 6 chars — should not panic.
	projects := []daemon.DiscoveredProject{
		{WorkDir: "/home/user/short", SocketPath: "/tmp/short.sock", StateHash: "abc"},
	}

	result, err := BuildGlobalTree(projects, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should create an empty group for the project.
	if result.Tree.NodeCount() != 2 {
		t.Errorf("expected 2 nodes (root + empty group), got %d", result.Tree.NodeCount())
	}
}

func TestBuildGlobalTree_SubagentsFiltered(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	statesDir := filepath.Join(tmpDir, "am", "states")
	os.MkdirAll(statesDir, 0o755)

	// Create a project tree with a session and a subagent.
	workDir := "/home/user/proj"
	projTree := model.NewTree(workDir)
	session, _ := projTree.AddChild(projTree.Root, "s1", "uuid-1", workDir)
	projTree.AddSubagent(session.ID, "agent", "jsonl-path", workDir, "tool123")

	hash := "aabbccddee11"
	ps := state.PersistedState{Version: 1, WorkDir: workDir, Tree: projTree}
	data, _ := json.Marshal(ps)
	os.WriteFile(filepath.Join(statesDir, hash+".json"), data, 0o644)

	projects := []daemon.DiscoveredProject{
		{WorkDir: workDir, SocketPath: "/tmp/fake.sock", StateHash: hash},
	}

	result, err := BuildGlobalTree(projects, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// root + group + session = 3 (subagent should be filtered out)
	if result.Tree.NodeCount() != 3 {
		t.Errorf("expected 3 nodes (subagent filtered), got %d", result.Tree.NodeCount())
	}
}

func TestBuildGlobalTree_WorktreeGroupsCopied(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	statesDir := filepath.Join(tmpDir, "am", "states")
	os.MkdirAll(statesDir, 0o755)

	// Create a project tree with a worktree group containing a session.
	workDir := "/home/user/proj"
	projTree := model.NewTree(workDir)
	group, _ := projTree.AddGroup(projTree.Root, "feature-branch", "/home/user/proj/.worktrees/feature-branch")
	projTree.AddChild(group.ID, "s1", "uuid-1", group.WorkDir)

	hash := "aabbccddee11"
	ps := state.PersistedState{Version: 1, WorkDir: workDir, Tree: projTree}
	data, _ := json.Marshal(ps)
	os.WriteFile(filepath.Join(statesDir, hash+".json"), data, 0o644)

	projects := []daemon.DiscoveredProject{
		{WorkDir: workDir, SocketPath: "/tmp/fake.sock", StateHash: hash},
	}

	result, err := BuildGlobalTree(projects, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// root + project group + worktree group + session = 4
	if result.Tree.NodeCount() != 4 {
		t.Errorf("expected 4 nodes, got %d", result.Tree.NodeCount())
	}

	// The worktree group should be preserved with IsGroup=true.
	found := false
	for _, node := range result.Tree.Nodes {
		if node.Name == "feature-branch" && node.IsGroup {
			found = true
			if node.WorkDir != "/home/user/proj/.worktrees/feature-branch" {
				t.Errorf("worktree group WorkDir wrong: %q", node.WorkDir)
			}
		}
	}
	if !found {
		t.Error("worktree group node not found in global tree")
	}
}

func TestBuildGlobalTree_PrefixesMap(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	statesDir := filepath.Join(tmpDir, "am", "states")
	os.MkdirAll(statesDir, 0o755)

	workDir := "/home/user/proj"
	projTree := model.NewTree(workDir)
	projTree.AddChild(projTree.Root, "s1", "uuid-1", workDir)

	hash := "aabbccddee11"
	ps := state.PersistedState{Version: 1, WorkDir: workDir, Tree: projTree}
	data, _ := json.Marshal(ps)
	os.WriteFile(filepath.Join(statesDir, hash+".json"), data, 0o644)

	projects := []daemon.DiscoveredProject{
		{WorkDir: workDir, SocketPath: "/tmp/fake.sock", StateHash: hash},
	}

	result, err := BuildGlobalTree(projects, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	prefix := hash[:6]
	proj, ok := result.Prefixes[prefix]
	if !ok {
		t.Fatalf("expected prefix %q in Prefixes map", prefix)
	}
	if proj.WorkDir != workDir {
		t.Errorf("expected WorkDir %q, got %q", workDir, proj.WorkDir)
	}
}

func TestBuildGlobalTree_TmuxDirsWithoutDaemons(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	statesDir := filepath.Join(tmpDir, "am", "states")
	os.MkdirAll(statesDir, 0o755)

	// No daemon projects, but two tmux dirs.
	tmuxDirs := []string{"/home/user/proj-a", "/home/user/proj-b"}

	result, err := BuildGlobalTree(nil, tmuxDirs)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// root + 2 empty groups = 3 nodes
	if result.Tree.NodeCount() != 3 {
		t.Errorf("expected 3 nodes, got %d", result.Tree.NodeCount())
	}

	rootChildren := result.Tree.Children(result.Tree.Root)
	if len(rootChildren) != 2 {
		t.Fatalf("expected 2 root children, got %d", len(rootChildren))
	}
	if rootChildren[0].Name != "proj-a" {
		t.Errorf("expected first group %q, got %q", "proj-a", rootChildren[0].Name)
	}
	if rootChildren[1].Name != "proj-b" {
		t.Errorf("expected second group %q, got %q", "proj-b", rootChildren[1].Name)
	}
}

func TestBuildGlobalTree_TmuxDirsDedupedWithDaemons(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	statesDir := filepath.Join(tmpDir, "am", "states")
	os.MkdirAll(statesDir, 0o755)

	// One daemon project.
	workDir := "/home/user/proj-a"
	projTree := model.NewTree(workDir)
	hash := "aabbccddee11"
	ps := state.PersistedState{Version: 1, WorkDir: workDir, Tree: projTree}
	data, _ := json.Marshal(ps)
	os.WriteFile(filepath.Join(statesDir, hash+".json"), data, 0o644)

	projects := []daemon.DiscoveredProject{
		{WorkDir: workDir, SocketPath: "/tmp/fake.sock", StateHash: hash},
	}

	// Same dir appears in tmux, plus a new one.
	tmuxDirs := []string{workDir, "/home/user/proj-b"}

	result, err := BuildGlobalTree(projects, tmuxDirs)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// root + proj-a group (from daemon) + proj-b group (from tmux) = 3 nodes
	if result.Tree.NodeCount() != 3 {
		t.Errorf("expected 3 nodes (no duplicate for proj-a), got %d", result.Tree.NodeCount())
	}

	rootChildren := result.Tree.Children(result.Tree.Root)
	if len(rootChildren) != 2 {
		t.Fatalf("expected 2 root children, got %d", len(rootChildren))
	}
}
