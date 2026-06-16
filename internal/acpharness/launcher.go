// Package acpharness provides an ACP-backed launcher for am.
package acpharness

import (
	"os"
	"os/exec"
	"strings"

	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/tool"
)

var _ tool.Launcher = (*Launcher)(nil)

// Launcher starts an ACP agent through am's acp-run bridge.
type Launcher struct {
	bin      string
	baseArgs []string
	env      map[string]string
}

func NewLauncher(command string, env map[string]string) *Launcher {
	parts := strings.Fields(command)
	if len(parts) == 0 {
		parts = []string{"acp-agent"}
	}
	return &Launcher{bin: parts[0], baseArgs: parts[1:], env: env}
}

func (l *Launcher) bridgeCmd(mode, sessionID, parentSessionID, workDir string) *exec.Cmd {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		exe = "am"
	}
	args := []string{"acp-run", "--mode", mode, "--session-id", sessionID, "--cwd", workDir}
	if parentSessionID != "" {
		args = append(args, "--parent-session-id", parentSessionID)
	}
	args = append(args, "--", l.bin)
	args = append(args, l.baseArgs...)
	cmd := exec.Command(exe, args...)
	cmd.Dir = workDir
	if len(l.env) > 0 {
		cmd.Env = tool.MergeEnv(os.Environ(), l.env)
	}
	return cmd
}

func (l *Launcher) NewSession(sessionID, workDir string) *exec.Cmd {
	return l.bridgeCmd("new", sessionID, "", workDir)
}

func (l *Launcher) ResumeSession(sessionID, workDir string) *exec.Cmd {
	return l.bridgeCmd("resume", sessionID, "", workDir)
}

func (l *Launcher) ForkSession(parentSessionID, newSessionID, workDir string) *exec.Cmd {
	return l.bridgeCmd("new", newSessionID, parentSessionID, workDir)
}

func (l *Launcher) BuildCmd(node *model.TreeNode, parentNode *model.TreeNode, isNew bool) *exec.Cmd {
	if isNew && parentNode != nil && parentNode.SessionID != "" {
		return l.ForkSession(parentNode.SessionID, node.SessionID, node.WorkDir)
	}
	if isNew || node.SessionID == "" {
		return l.NewSession(node.SessionID, node.WorkDir)
	}
	return l.ResumeSession(node.SessionID, node.WorkDir)
}

func (l *Launcher) BinPath() (string, error) {
	return exec.LookPath(l.bin)
}
