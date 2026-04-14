package tui

import (
	"path/filepath"
	"sort"

	"github.com/gngeorgiev/am/internal/daemon"
	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/state"
)

// GlobalTreeResult holds the built tree and metadata needed for wiring.
type GlobalTreeResult struct {
	Tree *model.Tree
	// Prefixes maps each 6-char hash prefix to the DiscoveredProject it came from.
	Prefixes map[string]daemon.DiscoveredProject
}

// BuildGlobalTree creates a unified tree from all discovered projects and
// tmux directories. Each project becomes a group node under root; its session
// nodes are children of that group. Tmux dirs without a running daemon appear
// as empty groups that can have sessions created in them on demand.
func BuildGlobalTree(projects []daemon.DiscoveredProject, tmuxDirs []string) (*GlobalTreeResult, error) {
	tree := model.NewTree("")
	prefixes := make(map[string]daemon.DiscoveredProject)

	// Collect all workdirs from discovered projects.
	projectDirs := make(map[string]bool)
	for _, proj := range projects {
		projectDirs[filepath.Clean(proj.WorkDir)] = true
	}

	// Sort projects by WorkDir for stable ordering.
	sort.Slice(projects, func(i, j int) bool {
		return projects[i].WorkDir < projects[j].WorkDir
	})

	for _, proj := range projects {
		store := state.NewStoreWithPath(proj.WorkDir, stateFileForHash(proj.StateHash))
		ps, err := store.Load()
		if err != nil || ps == nil || ps.Tree == nil {
			tree.AddGroup(tree.Root, filepath.Base(proj.WorkDir), proj.WorkDir)
			continue
		}

		if len(proj.StateHash) < 6 {
			tree.AddGroup(tree.Root, filepath.Base(proj.WorkDir), proj.WorkDir)
			continue
		}
		prefix := proj.StateHash[:6]
		prefixes[prefix] = proj

		groupName := filepath.Base(proj.WorkDir)
		group, err := tree.AddGroup(tree.Root, groupName, proj.WorkDir)
		if err != nil {
			continue
		}

		copyProjectNodes(tree, group.ID, ps.Tree, prefix+"_")
	}

	// Add empty groups for tmux dirs that don't have a running daemon.
	sort.Strings(tmuxDirs)
	for _, dir := range tmuxDirs {
		dir = filepath.Clean(dir)
		if projectDirs[dir] {
			continue // already covered by a discovered daemon
		}
		tree.AddGroup(tree.Root, filepath.Base(dir), dir)
	}

	return &GlobalTreeResult{Tree: tree, Prefixes: prefixes}, nil
}

// stateFileForHash returns the state file path for a given hash.
func stateFileForHash(hash string) string {
	dir, err := state.StatesDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, hash+".json")
}

// copyProjectNodes copies non-root, non-subagent nodes from src into dst
// under the given parent, using prefixed IDs to avoid collisions.
func copyProjectNodes(dst *model.Tree, parentID model.NodeID, src *model.Tree, prefix string) {
	srcRoot, ok := src.Nodes[src.Root]
	if !ok {
		return
	}
	copyChildren(dst, parentID, srcRoot, src, prefix)
}

func copyChildren(dst *model.Tree, dstParentID model.NodeID, srcParent *model.TreeNode, src *model.Tree, prefix string) {
	for _, childID := range srcParent.ChildrenIDs {
		child, ok := src.Nodes[childID]
		if !ok || child.IsSubagent {
			continue
		}

		newID := model.NodeID(prefix + string(child.ID))

		node := &model.TreeNode{
			ID:          newID,
			Name:        child.Name,
			SessionID:   child.SessionID,
			ParentID:    dstParentID,
			ChildrenIDs: []model.NodeID{},
			WorkDir:     child.WorkDir,
			CreatedAt:   child.CreatedAt,
			IsGroup:     child.IsGroup,
			HasHistory:  child.HasHistory,
		}

		dst.Nodes[newID] = node
		dstParent := dst.Nodes[dstParentID]
		dstParent.ChildrenIDs = append(dstParent.ChildrenIDs, newID)

		if len(child.ChildrenIDs) > 0 {
			copyChildren(dst, newID, child, src, prefix)
		}
	}
}
