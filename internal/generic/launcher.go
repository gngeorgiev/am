package generic

import (
	"os"
	"os/exec"
	"strings"

	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/tool"
)

var _ tool.Launcher = (*Launcher)(nil)

// Launcher builds exec.Cmd instances for custom harnesses without native
// session resume/fork semantics.
type Launcher struct {
	bin      string
	baseArgs []string
	env      map[string]string
}

func NewLauncher(command string, env map[string]string) *Launcher {
	parts := strings.Fields(command)
	if len(parts) == 0 {
		parts = []string{"sh"}
	}
	return &Launcher{bin: parts[0], baseArgs: parts[1:], env: env}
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

func (l *Launcher) NewSession(sessionID, workDir string) *exec.Cmd {
	cmd := l.command()
	cmd.Dir = workDir
	return cmd
}

func (l *Launcher) ResumeSession(sessionID, workDir string) *exec.Cmd {
	cmd := l.command()
	cmd.Dir = workDir
	return cmd
}

func (l *Launcher) ForkSession(parentSessionID, newSessionID, workDir string) *exec.Cmd {
	cmd := l.command()
	cmd.Dir = workDir
	return cmd
}

func (l *Launcher) BuildCmd(node *model.TreeNode, parentNode *model.TreeNode, isNew bool) *exec.Cmd {
	if isNew {
		return l.NewSession(node.SessionID, node.WorkDir)
	}
	return l.ResumeSession(node.SessionID, node.WorkDir)
}

func (l *Launcher) BinPath() (string, error) {
	return exec.LookPath(l.bin)
}
