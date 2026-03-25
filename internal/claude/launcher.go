package claude

import (
	"os/exec"

	"github.com/gngeorgiev/agen3/internal/model"
)

// Launcher builds exec.Cmd instances for claude-code sessions.
type Launcher struct {
	claudeCmd string
}

// NewLauncher creates a launcher with the given claude command path.
func NewLauncher(claudeCmd string) *Launcher {
	return &Launcher{claudeCmd: claudeCmd}
}

// NewSession returns a command to start a fresh claude session with a specific session ID.
func (l *Launcher) NewSession(sessionID, workDir string) *exec.Cmd {
	cmd := exec.Command(l.claudeCmd, "--session-id", sessionID)
	cmd.Dir = workDir
	return cmd
}

// ForkSession returns a command to fork from a parent session into a new session.
func (l *Launcher) ForkSession(parentSessionID, newSessionID, workDir string) *exec.Cmd {
	cmd := exec.Command(l.claudeCmd,
		"-r", parentSessionID,
		"--fork-session",
		"--session-id", newSessionID,
	)
	cmd.Dir = workDir
	return cmd
}

// ResumeSession returns a command to resume an existing session by ID.
func (l *Launcher) ResumeSession(sessionID, workDir string) *exec.Cmd {
	cmd := exec.Command(l.claudeCmd, "-r", sessionID)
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
