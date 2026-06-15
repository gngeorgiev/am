package opencode

import (
	"strings"
	"testing"

	"github.com/gngeorgiev/am/internal/model"
)

func TestNewSession(t *testing.T) {
	l := NewLauncher("opencode")
	cmd := l.NewSession("ignored", "/tmp/test")

	want := []string{"opencode"}
	assertArgs(t, cmd.Args, want)
	if cmd.Dir != "/tmp/test" {
		t.Fatalf("expected dir /tmp/test, got %q", cmd.Dir)
	}
}

func TestResumeSession(t *testing.T) {
	l := NewLauncher("opencode")
	cmd := l.ResumeSession("ses_123", "/tmp/test")

	assertArgs(t, cmd.Args, []string{"opencode", "--session", "ses_123"})
}

func TestForkSession(t *testing.T) {
	l := NewLauncher("opencode")
	cmd := l.ForkSession("ses_parent", "ignored", "/tmp/test")

	assertArgs(t, cmd.Args, []string{"opencode", "--session", "ses_parent", "--fork"})
}

func TestBaseArgs(t *testing.T) {
	l := NewLauncher("opencode --model anthropic/claude-sonnet-4-5")
	cmd := l.ResumeSession("ses_123", "/tmp/test")

	assertArgs(t, cmd.Args, []string{"opencode", "--model", "anthropic/claude-sonnet-4-5", "--session", "ses_123"})
}

func TestBuildCmdResumeWithoutHistoryStartsNew(t *testing.T) {
	l := NewLauncher("opencode")
	node := &model.TreeNode{SessionID: "placeholder", WorkDir: "/tmp", HasHistory: false}

	cmd := l.BuildCmd(node, nil, false)
	assertArgs(t, cmd.Args, []string{"opencode"})
}

func TestNewLauncherWithEnv(t *testing.T) {
	t.Setenv("AM_TEST_EXISTING", "old")

	l := NewLauncher("opencode", map[string]string{
		"AM_TEST_EXISTING": "new",
		"AM_TEST_EXTRA":    "yes",
	})
	cmd := l.NewSession("ignored", "/tmp/test")

	if !hasEnv(cmd.Env, "AM_TEST_EXISTING", "new") {
		t.Fatalf("expected AM_TEST_EXISTING override in env, got %v", cmd.Env)
	}
	if !hasEnv(cmd.Env, "AM_TEST_EXTRA", "yes") {
		t.Fatalf("expected AM_TEST_EXTRA in env, got %v", cmd.Env)
	}
}

func assertArgs(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("expected %d args, got %d: %v", len(want), len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("arg[%d]: expected %q, got %q", i, want[i], got[i])
		}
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
