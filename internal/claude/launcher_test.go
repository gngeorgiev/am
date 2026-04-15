package claude

import (
	"testing"

	"github.com/gngeorgiev/am/internal/model"
)

func TestNewSession(t *testing.T) {
	l := NewLauncher("claude")
	cmd := l.NewSession("abc-123", "/tmp/test")

	args := cmd.Args
	if args[0] != "claude" {
		t.Fatalf("expected 'claude', got %q", args[0])
	}
	if args[1] != "--session-id" || args[2] != "abc-123" {
		t.Fatalf("expected '--session-id abc-123', got %v", args[1:])
	}
	if cmd.Dir != "/tmp/test" {
		t.Fatalf("expected dir '/tmp/test', got %q", cmd.Dir)
	}
}

func TestForkSession(t *testing.T) {
	l := NewLauncher("claude")
	cmd := l.ForkSession("parent-id", "new-id", "/tmp/test")

	args := cmd.Args
	expected := []string{"claude", "-r", "parent-id", "--fork-session", "--session-id", "new-id"}
	if len(args) != len(expected) {
		t.Fatalf("expected %d args, got %d: %v", len(expected), len(args), args)
	}
	for i, exp := range expected {
		if args[i] != exp {
			t.Fatalf("arg[%d]: expected %q, got %q", i, exp, args[i])
		}
	}
}

func TestResumeSession(t *testing.T) {
	l := NewLauncher("claude")
	cmd := l.ResumeSession("sess-id", "/tmp/test")

	args := cmd.Args
	if args[1] != "-r" || args[2] != "sess-id" {
		t.Fatalf("expected '-r sess-id', got %v", args[1:])
	}
}

func TestBuildCmdNewWithParent(t *testing.T) {
	l := NewLauncher("claude")

	parent := &model.TreeNode{SessionID: "parent-sess"}
	child := &model.TreeNode{SessionID: "child-sess", WorkDir: "/tmp"}

	cmd := l.BuildCmd(child, parent, true)
	// Should be a fork command
	found := false
	for _, arg := range cmd.Args {
		if arg == "--fork-session" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected --fork-session in args: %v", cmd.Args)
	}
}

func TestBuildCmdNewWithoutParent(t *testing.T) {
	l := NewLauncher("claude")

	node := &model.TreeNode{SessionID: "new-sess", WorkDir: "/tmp"}

	cmd := l.BuildCmd(node, nil, true)
	if cmd.Args[1] != "--session-id" {
		t.Fatalf("expected --session-id, got %v", cmd.Args)
	}
}

func TestBuildCmdResume(t *testing.T) {
	l := NewLauncher("claude")

	node := &model.TreeNode{SessionID: "existing-sess", WorkDir: "/tmp"}

	cmd := l.BuildCmd(node, nil, false)
	if cmd.Args[1] != "-r" {
		t.Fatalf("expected -r, got %v", cmd.Args)
	}
}

func TestNewLauncherEmpty(t *testing.T) {
	l := NewLauncher("")
	cmd := l.NewSession("id", "/tmp")
	if cmd.Args[0] != "claude" {
		t.Fatalf("expected default 'claude', got %q", cmd.Args[0])
	}
}

func TestBuildCmdNewWithEmptySessionIDParent(t *testing.T) {
	l := NewLauncher("claude")

	parent := &model.TreeNode{SessionID: ""} // empty session ID
	child := &model.TreeNode{SessionID: "child-sess", WorkDir: "/tmp"}

	// Should fall through to NewSession (not ForkSession)
	cmd := l.BuildCmd(child, parent, true)
	if cmd.Args[1] != "--session-id" {
		t.Fatalf("expected --session-id (NewSession), got %v", cmd.Args)
	}
}
