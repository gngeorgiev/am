package codex

import (
	"os/exec"
	"strings"

	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/tool"
)

// Compile-time check that Launcher implements tool.Launcher.
var _ tool.Launcher = (*Launcher)(nil)

// Launcher builds exec.Cmd instances for Codex CLI sessions.
type Launcher struct {
	bin      string   // the binary path
	baseArgs []string // extra args from codex_cmd (e.g. --full-auto)
}

// NewLauncher creates a launcher with the given codex command string.
// The command is split on whitespace so that flags like
// "codex --full-auto" are handled correctly.
func NewLauncher(codexCmd string) *Launcher {
	parts := strings.Fields(codexCmd)
	if len(parts) == 0 {
		parts = []string{"codex"}
	}
	return &Launcher{bin: parts[0], baseArgs: parts[1:]}
}

func (l *Launcher) command(args ...string) *exec.Cmd {
	all := make([]string, 0, len(l.baseArgs)+len(args))
	all = append(all, l.baseArgs...)
	all = append(all, args...)
	return exec.Command(l.bin, all...)
}

// NewSession returns a command to start a fresh codex session.
// Codex does not support pre-assigned session IDs, so sessionID is ignored.
// The actual session ID is assigned by Codex and must be discovered afterward.
func (l *Launcher) NewSession(sessionID, workDir string) *exec.Cmd {
	cmd := l.command()
	cmd.Dir = workDir
	return cmd
}

// ResumeSession returns a command to resume an existing session by ID.
func (l *Launcher) ResumeSession(sessionID, workDir string) *exec.Cmd {
	cmd := l.command("resume", sessionID)
	cmd.Dir = workDir
	return cmd
}

// ForkSession returns a command to fork from a parent session.
// Codex fork only takes the parent session ID; the new session ID is assigned by Codex.
func (l *Launcher) ForkSession(parentSessionID, newSessionID, workDir string) *exec.Cmd {
	cmd := l.command("fork", parentSessionID)
	cmd.Dir = workDir
	return cmd
}

// BuildCmd builds the appropriate exec.Cmd for a node based on its state.
// If parentNode is provided, creates a fork; otherwise creates new or resumes.
//
// Unlike Claude (where -r works for both new and resume), Codex requires
// separate subcommands: `codex` for new, `codex resume <ID>` for resume.
// A node without history is always treated as new, regardless of isNew.
func (l *Launcher) BuildCmd(node *model.TreeNode, parentNode *model.TreeNode, isNew bool) *exec.Cmd {
	if isNew && parentNode != nil && parentNode.SessionID != "" {
		return l.ForkSession(parentNode.SessionID, node.SessionID, node.WorkDir)
	}
	if isNew || !node.HasHistory {
		return l.NewSession(node.SessionID, node.WorkDir)
	}
	return l.ResumeSession(node.SessionID, node.WorkDir)
}

// BinPath returns the resolved path to the codex binary.
func (l *Launcher) BinPath() (string, error) {
	return exec.LookPath(l.bin)
}
