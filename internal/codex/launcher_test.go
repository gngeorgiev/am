package codex

import (
	"strings"
	"testing"

	"github.com/gngeorgiev/am/internal/model"
)

func TestNewSession(t *testing.T) {
	l := NewLauncher("codex")
	cmd := l.NewSession("ignored-uuid", "/tmp/test")

	args := cmd.Args
	if len(args) != 1 {
		t.Fatalf("expected 1 arg (just binary), got %d: %v", len(args), args)
	}
	if args[0] != "codex" {
		t.Fatalf("expected 'codex', got %q", args[0])
	}
	if cmd.Dir != "/tmp/test" {
		t.Fatalf("expected dir '/tmp/test', got %q", cmd.Dir)
	}
}

func TestNewSessionWithBaseArgs(t *testing.T) {
	l := NewLauncher("codex --full-auto")
	cmd := l.NewSession("ignored", "/tmp/test")

	args := cmd.Args
	if len(args) != 2 {
		t.Fatalf("expected 2 args, got %d: %v", len(args), args)
	}
	if args[0] != "codex" || args[1] != "--full-auto" {
		t.Fatalf("expected 'codex --full-auto', got %v", args)
	}
}

func TestResumeSession(t *testing.T) {
	l := NewLauncher("codex")
	cmd := l.ResumeSession("sess-123", "/tmp/test")

	args := cmd.Args
	expected := []string{"codex", "resume", "sess-123"}
	if len(args) != len(expected) {
		t.Fatalf("expected %d args, got %d: %v", len(expected), len(args), args)
	}
	for i, exp := range expected {
		if args[i] != exp {
			t.Fatalf("arg[%d]: expected %q, got %q", i, exp, args[i])
		}
	}
	if cmd.Dir != "/tmp/test" {
		t.Fatalf("expected dir '/tmp/test', got %q", cmd.Dir)
	}
}

func TestForkSession(t *testing.T) {
	l := NewLauncher("codex")
	cmd := l.ForkSession("parent-id", "new-id-ignored", "/tmp/test")

	args := cmd.Args
	expected := []string{"codex", "fork", "parent-id"}
	if len(args) != len(expected) {
		t.Fatalf("expected %d args, got %d: %v", len(expected), len(args), args)
	}
	for i, exp := range expected {
		if args[i] != exp {
			t.Fatalf("arg[%d]: expected %q, got %q", i, exp, args[i])
		}
	}
}

func TestBuildCmdNewWithParent(t *testing.T) {
	l := NewLauncher("codex")

	parent := &model.TreeNode{SessionID: "parent-sess"}
	child := &model.TreeNode{SessionID: "child-sess", WorkDir: "/tmp"}

	cmd := l.BuildCmd(child, parent, true)
	// Should be a fork command
	if len(cmd.Args) < 2 || cmd.Args[1] != "fork" {
		t.Fatalf("expected fork subcommand, got %v", cmd.Args)
	}
	if cmd.Args[2] != "parent-sess" {
		t.Fatalf("expected parent session ID, got %v", cmd.Args)
	}
}

func TestBuildCmdNewWithoutParent(t *testing.T) {
	l := NewLauncher("codex")

	node := &model.TreeNode{SessionID: "new-sess", WorkDir: "/tmp"}

	cmd := l.BuildCmd(node, nil, true)
	// Should be a plain codex command with no subcommand
	if len(cmd.Args) != 1 {
		t.Fatalf("expected only binary name, got %v", cmd.Args)
	}
}

func TestBuildCmdResume(t *testing.T) {
	l := NewLauncher("codex")

	node := &model.TreeNode{SessionID: "existing-sess", WorkDir: "/tmp", HasHistory: true}

	cmd := l.BuildCmd(node, nil, false)
	if len(cmd.Args) < 2 || cmd.Args[1] != "resume" {
		t.Fatalf("expected resume subcommand, got %v", cmd.Args)
	}
}

func TestBuildCmdResumeWithoutHistory(t *testing.T) {
	l := NewLauncher("codex")

	// A node that was created (e.g. via CLI `am new`) but never launched
	// should get NewSession, not ResumeSession — because Codex doesn't
	// know about the placeholder UUID.
	node := &model.TreeNode{SessionID: "placeholder-uuid", WorkDir: "/tmp", HasHistory: false}

	cmd := l.BuildCmd(node, nil, false)
	// Should be plain codex (NewSession), not resume
	if len(cmd.Args) != 1 {
		t.Fatalf("expected plain codex (NewSession) for node without history, got %v", cmd.Args)
	}
}

func TestNewLauncherEmpty(t *testing.T) {
	l := NewLauncher("")
	cmd := l.NewSession("id", "/tmp")
	if cmd.Args[0] != "codex" {
		t.Fatalf("expected default 'codex', got %q", cmd.Args[0])
	}
}

func TestResumeSessionWithBaseArgs(t *testing.T) {
	l := NewLauncher("codex --full-auto")
	cmd := l.ResumeSession("sess-123", "/tmp")

	expected := []string{"codex", "--full-auto", "resume", "sess-123"}
	if len(cmd.Args) != len(expected) {
		t.Fatalf("expected %d args, got %d: %v", len(expected), len(cmd.Args), cmd.Args)
	}
	for i, exp := range expected {
		if cmd.Args[i] != exp {
			t.Fatalf("arg[%d]: expected %q, got %q", i, exp, cmd.Args[i])
		}
	}
}

func TestForkSessionWithBaseArgs(t *testing.T) {
	l := NewLauncher("codex --full-auto")
	cmd := l.ForkSession("parent-id", "new-id", "/tmp")

	expected := []string{"codex", "--full-auto", "fork", "parent-id"}
	if len(cmd.Args) != len(expected) {
		t.Fatalf("expected %d args, got %d: %v", len(expected), len(cmd.Args), cmd.Args)
	}
	for i, exp := range expected {
		if cmd.Args[i] != exp {
			t.Fatalf("arg[%d]: expected %q, got %q", i, exp, cmd.Args[i])
		}
	}
}

func TestBuildCmdNewWithEmptySessionIDParent(t *testing.T) {
	l := NewLauncher("codex")

	parent := &model.TreeNode{SessionID: ""} // empty session ID
	child := &model.TreeNode{SessionID: "child-sess", WorkDir: "/tmp"}

	// Should fall through to NewSession, not ForkSession
	cmd := l.BuildCmd(child, parent, true)
	if len(cmd.Args) != 1 {
		t.Fatalf("expected plain codex (NewSession), got %v", cmd.Args)
	}
}

func TestNewLauncherMultipleBaseArgs(t *testing.T) {
	l := NewLauncher("codex --full-auto --model gpt-4")
	cmd := l.NewSession("id", "/tmp")

	expected := []string{"codex", "--full-auto", "--model", "gpt-4"}
	if len(cmd.Args) != len(expected) {
		t.Fatalf("expected %d args, got %d: %v", len(expected), len(cmd.Args), cmd.Args)
	}
	for i, exp := range expected {
		if cmd.Args[i] != exp {
			t.Fatalf("arg[%d]: expected %q, got %q", i, exp, cmd.Args[i])
		}
	}
}

func TestNewLauncherWithEnv(t *testing.T) {
	t.Setenv("AM_TEST_EXISTING", "old")

	l := NewLauncher("codex --full-auto", map[string]string{
		"AM_TEST_EXISTING": "new",
		"AM_TEST_EXTRA":    "yes",
	})
	cmd := l.ResumeSession("sess-123", "/tmp")

	if !hasEnv(cmd.Env, "AM_TEST_EXISTING", "new") {
		t.Fatalf("expected AM_TEST_EXISTING override in env, got %v", cmd.Env)
	}
	if !hasEnv(cmd.Env, "AM_TEST_EXTRA", "yes") {
		t.Fatalf("expected AM_TEST_EXTRA in env, got %v", cmd.Env)
	}
	if !hasEnv(cmd.Env, "PATH", "") {
		t.Fatalf("expected base environment to be preserved, got %v", cmd.Env)
	}
}

func hasEnv(env []string, key, value string) bool {
	prefix := key + "="
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			return value == "" || strings.TrimPrefix(entry, prefix) == value
		}
	}
	return false
}
