package tui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateBranchName(t *testing.T) {
	valid := []string{"main", "feature-x", "fix123", "my.branch"}
	for _, b := range valid {
		if err := validateBranchName(b); err != nil {
			t.Errorf("expected %q to be valid, got: %v", b, err)
		}
	}

	invalid := []string{"", "-flag", "--orphan", "../escape", `a\b`, "foo..bar"}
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
	want = "/home/user/projects/myrepo/.worktrees/feature-x"
	if got != want {
		t.Errorf("worktreeDir auto: got %q, want %q", got, want)
	}
}

func TestValidateBranchName_Detailed(t *testing.T) {
	tests := []struct {
		name    string
		branch  string
		wantErr bool
		errMsg  string
	}{
		{"empty", "", true, "cannot be empty"},
		{"dash prefix", "-flag", true, "cannot start with '-'"},
		{"double dash", "--orphan", true, "cannot start with '-'"},
		{"path traversal", "../escape", true, "cannot contain '..'"},
		{"embedded dotdot", "foo..bar", true, "cannot contain '..'"},
		{"forward slash", "feature/login", false, ""},
		{"backslash", `a\b`, true, "cannot contain backslashes"},
		{"valid simple", "main", false, ""},
		{"valid with dots", "v1.0.0", false, ""},
		{"valid with dashes", "feature-x", false, ""},
		{"valid with numbers", "fix123", false, ""},
		{"valid single dot", "my.branch", false, ""},
		// Slash-containing branch names (git-flow style).
		{"feature/foo", "feature/foo", false, ""},
		{"nested slashes", "user/feature/impl", false, ""},
		{"hotfix slash", "hotfix/CVE-2025-1234", false, ""},
		// Slash + dotdot traversal should be rejected.
		{"dotdot with slash prefix", "../foo", true, "cannot contain '..'"},
		{"dotdot with slash mid", "feature/../escape", true, "cannot contain '..'"},
		{"dotdot at end with slash", "feature/foo/..", true, "cannot contain '..'"},
		// Backslash with slashes is still rejected.
		{"backslash with slash", `feature/foo\bar`, true, "cannot contain backslashes"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateBranchName(tt.branch)
			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error for %q", tt.branch)
				}
			} else {
				if err != nil {
					t.Errorf("expected no error for %q, got: %v", tt.branch, err)
				}
			}
		})
	}
}

func TestWorktreeDir_AutoDetect(t *testing.T) {
	// With empty base dir, should use gitRepoRoot-based path.
	// We test inside a git repo to get realistic paths.
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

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

	got := worktreeDir(repoDir, "", "feature")
	// gitRepoRoot resolves symlinks (e.g. /var -> /private/var on macOS),
	// so we just check the suffix pattern rather than exact path.
	wantSuffix := filepath.Base(repoDir) + "/.worktrees/feature"
	if !strings.HasSuffix(got, wantSuffix) {
		t.Errorf("worktreeDir auto: got %q, want suffix %q", got, wantSuffix)
	}
}

func TestGitWorktreeAdd_InvalidBranch(t *testing.T) {
	err := gitWorktreeAdd("/tmp", "/tmp/wt", "")
	if err == nil {
		t.Fatal("expected error for empty branch name")
	}

	err = gitWorktreeAdd("/tmp", "/tmp/wt", "-flag")
	if err == nil {
		t.Fatal("expected error for branch starting with dash")
	}

	err = gitWorktreeAdd("/tmp", "/tmp/wt", "../escape")
	if err == nil {
		t.Fatal("expected error for branch with path traversal")
	}
}

func TestGitWorktreeExists_NonExistent(t *testing.T) {
	if gitWorktreeExists("/nonexistent/path/worktree") {
		t.Fatal("expected false for non-existent worktree path")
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

func TestGitWorktreeBranches(t *testing.T) {
	repoDir, _ := filepath.EvalSymlinks(t.TempDir())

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

	// Create two worktrees.
	wt1 := filepath.Join(t.TempDir(), "wt1")
	wt2 := filepath.Join(t.TempDir(), "wt2")
	gitWorktreeAdd(repoDir, wt1, "branch-a")
	gitWorktreeAdd(repoDir, wt2, "branch-b")

	branches := gitWorktreeBranches(repoDir)
	// Should include the main branch plus the two worktree branches.
	branchSet := make(map[string]bool)
	for _, b := range branches {
		branchSet[b] = true
	}
	if !branchSet["branch-a"] {
		t.Errorf("expected branch-a in %v", branches)
	}
	if !branchSet["branch-b"] {
		t.Errorf("expected branch-b in %v", branches)
	}
}

func TestGitWorktreePathForBranch(t *testing.T) {
	// Resolve symlinks (macOS /tmp → /private/tmp) so paths match git output.
	repoDir, _ := filepath.EvalSymlinks(t.TempDir())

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

	// Create a worktree at a custom path.
	wtDir, _ := filepath.EvalSymlinks(t.TempDir())
	wtPath := filepath.Join(wtDir, "my-worktree")
	err := gitWorktreeAdd(repoDir, wtPath, "test-branch")
	if err != nil {
		t.Fatalf("gitWorktreeAdd: %v", err)
	}

	// Should find the worktree path for the branch.
	found := gitWorktreePathForBranch(repoDir, "test-branch")
	if found != wtPath {
		t.Errorf("expected %q, got %q", wtPath, found)
	}

	// Non-existent branch should return "".
	found = gitWorktreePathForBranch(repoDir, "no-such-branch")
	if found != "" {
		t.Errorf("expected empty for non-existent branch, got %q", found)
	}
}
