package tui

import (
	"os/exec"
	"path/filepath"
	"strings"
)

// gitCurrentBranch returns the current git branch for a working directory.
func gitCurrentBranch(workDir string) string {
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = workDir
	out, err := cmd.Output()
	if err != nil {
		return "main"
	}
	return strings.TrimSpace(string(out))
}

// gitRepoRoot returns the top-level directory of the git repo.
func gitRepoRoot(workDir string) string {
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	cmd.Dir = workDir
	out, err := cmd.Output()
	if err != nil {
		return workDir
	}
	return strings.TrimSpace(string(out))
}

// worktreeDir computes the path for a git worktree.
// If baseDir is set, uses baseDir/branch.
// Otherwise uses {repo-parent}/{repo-name}-worktrees/{branch}.
func worktreeDir(workDir, baseDir, branch string) string {
	if baseDir != "" {
		return filepath.Join(baseDir, branch)
	}
	root := gitRepoRoot(workDir)
	parent := filepath.Dir(root)
	repoName := filepath.Base(root)
	return filepath.Join(parent, repoName+"-worktrees", branch)
}

// gitWorktreeAdd creates a git worktree at the given path for the given branch.
// If the branch doesn't exist locally, it tries to create it.
func gitWorktreeAdd(workDir, wtPath, branch string) error {
	// Try adding worktree for existing branch first.
	cmd := exec.Command("git", "worktree", "add", wtPath, branch)
	cmd.Dir = workDir
	if err := cmd.Run(); err != nil {
		// Branch might not exist — create it.
		cmd = exec.Command("git", "worktree", "add", "-b", branch, wtPath)
		cmd.Dir = workDir
		return cmd.Run()
	}
	return nil
}

// gitWorktreeExists checks if a worktree already exists at the given path.
func gitWorktreeExists(wtPath string) bool {
	cmd := exec.Command("git", "rev-parse", "--git-dir")
	cmd.Dir = wtPath
	return cmd.Run() == nil
}
