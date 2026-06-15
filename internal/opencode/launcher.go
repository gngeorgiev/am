// Package opencode provides OpenCode CLI integration for am.
package opencode

import (
	"os"
	"os/exec"
	"strings"

	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/tool"
)

var _ tool.Launcher = (*Launcher)(nil)

// Launcher builds exec.Cmd instances for OpenCode CLI sessions.
type Launcher struct {
	bin      string
	baseArgs []string
	env      map[string]string
}

// NewLauncher creates a launcher with the given opencode command string.
func NewLauncher(command string, env ...map[string]string) *Launcher {
	parts := strings.Fields(command)
	if len(parts) == 0 {
		parts = []string{"opencode"}
	}
	var extraEnv map[string]string
	if len(env) > 0 {
		extraEnv = env[0]
	}
	return &Launcher{bin: parts[0], baseArgs: parts[1:], env: extraEnv}
}

func (l *Launcher) command(args ...string) *exec.Cmd {
	all := make([]string, 0, len(l.baseArgs)+len(args))
	all = append(all, l.baseArgs...)
	all = append(all, args...)
	cmd := exec.Command(l.bin, all...)
	if len(l.env) > 0 {
		cmd.Env = tool.MergeEnv(os.Environ(), l.env)
	}
	return cmd
}

// NewSession starts a fresh OpenCode TUI. OpenCode assigns the session ID.
func (l *Launcher) NewSession(sessionID, workDir string) *exec.Cmd {
	cmd := l.command()
	cmd.Dir = workDir
	return cmd
}

// ResumeSession resumes an existing OpenCode session by ID.
func (l *Launcher) ResumeSession(sessionID, workDir string) *exec.Cmd {
	cmd := l.command("--session", sessionID)
	cmd.Dir = workDir
	return cmd
}

// ForkSession forks from an existing OpenCode session. OpenCode assigns the new session ID.
func (l *Launcher) ForkSession(parentSessionID, newSessionID, workDir string) *exec.Cmd {
	cmd := l.command("--session", parentSessionID, "--fork")
	cmd.Dir = workDir
	return cmd
}

// BuildCmd builds the appropriate exec.Cmd for a node based on its state.
func (l *Launcher) BuildCmd(node *model.TreeNode, parentNode *model.TreeNode, isNew bool) *exec.Cmd {
	if isNew && parentNode != nil && parentNode.SessionID != "" {
		return l.ForkSession(parentNode.SessionID, node.SessionID, node.WorkDir)
	}
	if isNew || !node.HasHistory {
		return l.NewSession(node.SessionID, node.WorkDir)
	}
	return l.ResumeSession(node.SessionID, node.WorkDir)
}

// BinPath returns the resolved path to the opencode binary.
func (l *Launcher) BinPath() (string, error) {
	return exec.LookPath(l.bin)
}
