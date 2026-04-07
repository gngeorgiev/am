package tui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestValidateBranchName(t *testing.T) {
	valid := []string{"main", "feature-x", "fix123", "my.branch"}
	for _, b := range valid {
		if err := validateBranchName(b); err != nil {
			t.Errorf("expected %q to be valid, got: %v", b, err)
		}
	}

	invalid := []string{"", "-flag", "--orphan", "../escape", "a/b", `a\b`, "foo..bar"}
	for _, b := range invalid {
		if err := validateBranchName(b); err == nil {
			t.Errorf("expected %q to be invalid", b)
		}
	}
}

func TestWorktreeDir(t *testing.T) {
	// With explicit base dir
	got := worktreeDir("/repo", "/custom/base", "feature-x")
	want := "/custom/base/feature-x"
	if got != want {
		t.Errorf("worktreeDir with base: got %q, want %q", got, want)
	}

	// Auto-detect (empty base dir)
	got = worktreeDir("/home/user/projects/myrepo", "", "feature-x")
	want = "/home/user/projects/myrepo-worktrees/feature-x"
	if got != want {
		t.Errorf("worktreeDir auto: got %q, want %q", got, want)
	}
}

func TestGitWorktreeAdd(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	// Create a temp git repo
	repoDir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repoDir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@test", "GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@test")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	run("init")
	run("commit", "--allow-empty", "-m", "init")

	// Add a worktree
	wtPath := filepath.Join(t.TempDir(), "feature-branch")
	err := gitWorktreeAdd(repoDir, wtPath, "feature-branch")
	if err != nil {
		t.Fatalf("gitWorktreeAdd: %v", err)
	}

	// Verify worktree exists
	if !gitWorktreeExists(wtPath) {
		t.Fatal("worktree should exist after creation")
	}

	// Verify branch
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = wtPath
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("check branch: %v", err)
	}
	branch := string(out)
	if branch != "feature-branch\n" {
		t.Errorf("expected branch 'feature-branch', got %q", branch)
	}
}
