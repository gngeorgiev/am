// Package claude provides Claude Code CLI integration for am,
// including command building, session file reading, and subagent detection.
package claude

import (
	"os"
	"os/exec"
	"strings"

	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/tool"
)

// Compile-time check that Launcher implements tool.Launcher.
var _ tool.Launcher = (*Launcher)(nil)

// Launcher builds exec.Cmd instances for claude-code sessions.
type Launcher struct {
	bin      string   // the binary path
	baseArgs []string // extra args from the harness command (e.g. --dangerously-skip-permissions)
	env      map[string]string
}

// NewLauncher creates a launcher with the given claude command string.
// The command is split on whitespace so that flags like
// "claude --dangerously-skip-permissions" are handled correctly.
func NewLauncher(claudeCmd string, env ...map[string]string) *Launcher {
	parts := strings.Fields(claudeCmd)
	if len(parts) == 0 {
		parts = []string{"claude"}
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

// NewSession returns a command to start a fresh claude session with a specific session ID.
func (l *Launcher) NewSession(sessionID, workDir string) *exec.Cmd {
	cmd := l.command("--session-id", sessionID)
	cmd.Dir = workDir
	return cmd
}

// ForkSession returns a command to fork from a parent session into a new session.
func (l *Launcher) ForkSession(parentSessionID, newSessionID, workDir string) *exec.Cmd {
	cmd := l.command(
		"-r", parentSessionID,
		"--fork-session",
		"--session-id", newSessionID,
	)
	cmd.Dir = workDir
	return cmd
}

// ResumeSession returns a command to resume an existing session by ID.
func (l *Launcher) ResumeSession(sessionID, workDir string) *exec.Cmd {
	cmd := l.command("-r", sessionID)
	cmd.Dir = workDir
	return cmd
}

// BuildCmd builds the appropriate exec.Cmd for a node based on its state.
// If parentNode is provided, creates a fork; otherwise creates new or resumes.
func (l *Launcher) BuildCmd(node *model.TreeNode, parentNode *model.TreeNode, isNew bool) *exec.Cmd {
	if isNew && parentNode != nil && parentNode.SessionID != "" {
		return l.ForkSession(parentNode.SessionID, node.SessionID, node.WorkDir)
	}
	if isNew {
		return l.NewSession(node.SessionID, node.WorkDir)
	}
	return l.ResumeSession(node.SessionID, node.WorkDir)
}

// BinPath returns the resolved path to the claude binary.
func (l *Launcher) BinPath() (string, error) {
	return exec.LookPath(l.bin)
}
