package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"
)

// TmuxSession wraps a tmux session for e2e testing.
type TmuxSession struct {
	Name    string
	Socket  string
	Width   int
	Height  int
	t       *testing.T
	workDir string
}

// NewTmuxSession creates a new tmux session running the given command.
func NewTmuxSession(t *testing.T, name, command, workDir string) *TmuxSession {
	t.Helper()

	s := &TmuxSession{
		Name:    name,
		Socket:  tmuxSocketName(t),
		Width:   120,
		Height:  40,
		t:       t,
		workDir: workDir,
	}
	t.Cleanup(func() {
		tmuxCmd(t, "kill-server").Run()
	})

	// Kill any existing session with this name
	tmuxCmd(t, "kill-session", "-t", name).Run()

	cmd := tmuxCmd(t, "new-session", "-d",
		"-s", name,
		"-x", fmt.Sprintf("%d", s.Width),
		"-y", fmt.Sprintf("%d", s.Height),
	)
	cmd.Dir = workDir
	if err := cmd.Run(); err != nil {
		t.Fatalf("create tmux session: %v", err)
	}

	// Send the command to run
	s.SendKeys(command)
	s.SendSpecialKey("Enter")

	// Wait for it to start
	time.Sleep(500 * time.Millisecond)

	return s
}

// SendKeys sends literal text to the tmux session (no key name interpretation).
func (s *TmuxSession) SendKeys(keys string) {
	s.t.Helper()
	cmd := tmuxCmd(s.t, "send-keys", "-t", s.Name, "-l", keys)
	if err := cmd.Run(); err != nil {
		s.t.Fatalf("send keys %q: %v", keys, err)
	}
	time.Sleep(100 * time.Millisecond)
}

// SendSpecialKey sends a special key combo (e.g. "C-Space", "Enter").
// This uses tmux key name interpretation (no -l flag).
func (s *TmuxSession) SendSpecialKey(key string) {
	s.t.Helper()
	cmd := tmuxCmd(s.t, "send-keys", "-t", s.Name, key)
	if err := cmd.Run(); err != nil {
		s.t.Fatalf("send special key %q: %v", key, err)
	}
	time.Sleep(100 * time.Millisecond)
}

// CapturePane captures the current tmux pane content.
func (s *TmuxSession) CapturePane() string {
	s.t.Helper()
	out, err := tmuxCmd(s.t, "capture-pane", "-t", s.Name, "-p").Output()
	if err != nil {
		s.t.Fatalf("capture pane: %v", err)
	}
	return string(out)
}

// WaitForContent polls until the pane contains the given substring.
func (s *TmuxSession) WaitForContent(substr string, timeout time.Duration) bool {
	s.t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		content := s.CapturePane()
		if strings.Contains(content, substr) {
			return true
		}
		time.Sleep(200 * time.Millisecond)
	}
	return false
}

// AssertContent asserts the pane contains the given substring.
func (s *TmuxSession) AssertContent(substr string) {
	s.t.Helper()
	content := s.CapturePane()
	if !strings.Contains(content, substr) {
		s.t.Errorf("expected pane to contain %q, got:\n%s", substr, content)
	}
}

// AssertNoContent asserts the pane does NOT contain the given substring.
func (s *TmuxSession) AssertNoContent(substr string) {
	s.t.Helper()
	content := s.CapturePane()
	if strings.Contains(content, substr) {
		s.t.Errorf("expected pane to NOT contain %q, got:\n%s", substr, content)
	}
}

// Kill destroys the tmux session.
func (s *TmuxSession) Kill() {
	tmuxCmd(s.t, "kill-session", "-t", s.Name).Run()
}

// RequireTmux skips the test if tmux is not available.
func RequireTmux(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not available, skipping e2e test")
	}
}

// RequireBinary skips the test if the am binary doesn't exist.
func RequireBinary(t *testing.T) string {
	t.Helper()
	// Look for the binary relative to the project root
	binary := os.Getenv("AGEN3_BINARY")
	if binary == "" {
		binary = "../../bin/am"
	}
	if _, err := os.Stat(binary); err != nil {
		t.Skipf("am binary not found at %s, run 'make build' first", binary)
	}
	return binary
}

func tmuxCmd(t *testing.T, args ...string) *exec.Cmd {
	t.Helper()
	allArgs := append([]string{"-L", tmuxSocketName(t)}, args...)
	return exec.Command("tmux", allArgs...)
}

func tmuxSocketName(t *testing.T) string {
	t.Helper()
	name := regexp.MustCompile(`[^A-Za-z0-9_-]+`).ReplaceAllString(t.Name(), "-")
	if len(name) > 48 {
		name = name[:48]
	}
	return fmt.Sprintf("am-e2e-%d-%s", os.Getpid(), name)
}
