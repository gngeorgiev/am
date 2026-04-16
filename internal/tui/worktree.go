package tui

import (
	"fmt"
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

// gitDefaultBranch returns the default branch (e.g. "main" or "master") for the repo.
func gitDefaultBranch(workDir string) string {
	cmd := exec.Command("git", "symbolic-ref", "refs/remotes/origin/HEAD", "--short")
	cmd.Dir = workDir
	out, err := cmd.Output()
	if err != nil {
		return "main"
	}
	// Output is like "origin/main", strip the remote prefix.
	branch := strings.TrimSpace(string(out))
	if i := strings.Index(branch, "/"); i >= 0 {
		branch = branch[i+1:]
	}
	return branch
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
// Otherwise uses {repo}/.worktrees/{branch}.
func worktreeDir(workDir, baseDir, branch string) string {
	if baseDir != "" {
		return filepath.Join(baseDir, branch)
	}
	root := gitRepoRoot(workDir)
	return filepath.Join(root, ".worktrees", branch)
}

// validateBranchName rejects branch names that could cause path traversal or
// be misinterpreted as git flags.
func validateBranchName(branch string) error {
	if branch == "" {
		return fmt.Errorf("branch name cannot be empty")
	}
	if strings.HasPrefix(branch, "-") {
		return fmt.Errorf("branch name cannot start with '-'")
	}
	if strings.Contains(branch, "..") {
		return fmt.Errorf("branch name cannot contain '..'")
	}
	if strings.ContainsAny(branch, "/\\") {
		return fmt.Errorf("branch name cannot contain path separators")
	}
	return nil
}

// gitWorktreeAdd creates a git worktree at the given path for the given branch.
// If the branch doesn't exist locally, it tries to create it.
func gitWorktreeAdd(workDir, wtPath, branch string) error {
	if err := validateBranchName(branch); err != nil {
		return err
	}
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

// gitBranchMerged checks if a branch has been merged into the default branch.
func gitBranchMerged(repoDir, branch string) bool {
	// Get the default branch (main/master).
	cmd := exec.Command("git", "symbolic-ref", "refs/remotes/origin/HEAD", "--short")
	cmd.Dir = repoDir
	out, err := cmd.Output()
	defaultBranch := "origin/main"
	if err == nil {
		defaultBranch = strings.TrimSpace(string(out))
	}

	// Check if branch is an ancestor of the default branch.
	cmd = exec.Command("git", "merge-base", "--is-ancestor", branch, defaultBranch)
	cmd.Dir = repoDir
	return cmd.Run() == nil
}

// gitWorktreeRemove removes a git worktree at the given path.
func gitWorktreeRemove(repoDir, wtPath string) error {
	cmd := exec.Command("git", "worktree", "remove", "--force", wtPath)
	cmd.Dir = repoDir
	return cmd.Run()
}

// gitWorktreeBranches returns the branch names of all existing git worktrees.
func gitWorktreeBranches(repoDir string) []string {
	cmd := exec.Command("git", "worktree", "list", "--porcelain")
	cmd.Dir = repoDir
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var branches []string
	for _, line := range strings.Split(string(out), "\n") {
		if b, ok := strings.CutPrefix(line, "branch refs/heads/"); ok {
			branches = append(branches, b)
		}
	}
	return branches
}

// gitWorktreeExists checks if a worktree already exists at the given path.
func gitWorktreeExists(wtPath string) bool {
	cmd := exec.Command("git", "rev-parse", "--git-dir")
	cmd.Dir = wtPath
	return cmd.Run() == nil
}

// gitWorktreePathForBranch returns the filesystem path of an existing worktree
// for the given branch, or "" if none found. Uses `git worktree list --porcelain`.
func gitWorktreePathForBranch(repoDir, branch string) string {
	cmd := exec.Command("git", "worktree", "list", "--porcelain")
	cmd.Dir = repoDir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}

	var currentPath string
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "worktree ") {
			currentPath = strings.TrimPrefix(line, "worktree ")
		}
		if strings.HasPrefix(line, "branch refs/heads/") {
			b := strings.TrimPrefix(line, "branch refs/heads/")
			if b == branch {
				return currentPath
			}
		}
	}
	return ""
}
