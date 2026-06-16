package acpharness

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gngeorgiev/am/internal/model"
)

func TestLauncherBuildsBridgeCommands(t *testing.T) {
	workDir := t.TempDir()
	launcher := NewLauncher("example-agent --flag value", map[string]string{"ACP_TEST_ENV": "set"})

	cmd := launcher.NewSession("session-1", workDir)
	if filepath.Base(cmd.Path) != filepath.Base(os.Args[0]) {
		t.Fatalf("expected bridge to invoke current executable, got %q", cmd.Path)
	}
	if cmd.Dir != workDir {
		t.Fatalf("expected working directory %q, got %q", workDir, cmd.Dir)
	}
	wantArgs := []string{
		"acp-run",
		"--mode", "new",
		"--session-id", "session-1",
		"--cwd", workDir,
		"--",
		"example-agent",
		"--flag",
		"value",
	}
	if got := cmd.Args[1:]; !slices.Equal(got, wantArgs) {
		t.Fatalf("unexpected args:\n got: %#v\nwant: %#v", got, wantArgs)
	}
	if !slices.Contains(cmd.Env, "ACP_TEST_ENV=set") {
		t.Fatalf("expected env override in command environment, got %#v", cmd.Env)
	}
}

func TestLauncherResumeAndForkCommands(t *testing.T) {
	workDir := t.TempDir()
	launcher := NewLauncher("example-agent", nil)

	resume := launcher.ResumeSession("session-1", workDir)
	wantResume := []string{"acp-run", "--mode", "resume", "--session-id", "session-1", "--cwd", workDir, "--", "example-agent"}
	if got := resume.Args[1:]; !slices.Equal(got, wantResume) {
		t.Fatalf("unexpected resume args:\n got: %#v\nwant: %#v", got, wantResume)
	}

	fork := launcher.ForkSession("parent-1", "session-2", workDir)
	wantFork := []string{
		"acp-run",
		"--mode", "new",
		"--session-id", "session-2",
		"--cwd", workDir,
		"--parent-session-id", "parent-1",
		"--",
		"example-agent",
	}
	if got := fork.Args[1:]; !slices.Equal(got, wantFork) {
		t.Fatalf("unexpected fork args:\n got: %#v\nwant: %#v", got, wantFork)
	}
}

func TestLauncherBuildCmdUsesParentForNewSession(t *testing.T) {
	workDir := t.TempDir()
	launcher := NewLauncher("example-agent", nil)
	node := &model.TreeNode{SessionID: "child-session", WorkDir: workDir}
	parent := &model.TreeNode{SessionID: "parent-session"}

	cmd := launcher.BuildCmd(node, parent, true)
	if !slices.Contains(cmd.Args, "--parent-session-id") {
		t.Fatalf("expected fork command to include parent session id, got %#v", cmd.Args)
	}
	if !slices.Contains(cmd.Args, "parent-session") {
		t.Fatalf("expected fork command to include parent session value, got %#v", cmd.Args)
	}
}
