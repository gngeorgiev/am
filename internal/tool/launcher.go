// Package tool defines interfaces for coding assistant integrations.
// Implementations exist in the claude and codex sub-packages.
package tool

import (
	"os/exec"

	"github.com/gngeorgiev/am/internal/model"
)

// Launcher builds exec.Cmd instances for coding assistant sessions.
// Implemented by claude.Launcher and codex.Launcher.
type Launcher interface {
	// NewSession returns a command to start a fresh session.
	// The sessionID may be ignored by implementations that don't support
	// pre-assigned session IDs (e.g. Codex). Callers should treat the
	// sessionID as provisional when ignored; the actual session ID may
	// need to be discovered post-launch (see codex.DetectLatestSession).
	NewSession(sessionID, workDir string) *exec.Cmd

	// ResumeSession returns a command to resume an existing session by ID.
	ResumeSession(sessionID, workDir string) *exec.Cmd

	// ForkSession returns a command to fork from a parent session into a new session.
	ForkSession(parentSessionID, newSessionID, workDir string) *exec.Cmd

	// BuildCmd builds the appropriate exec.Cmd for a node based on its state.
	// If isNew is true and parentNode is provided (with a non-empty SessionID),
	// creates a fork; if isNew is true with no parent, creates a new session;
	// otherwise resumes an existing session.
	BuildCmd(node *model.TreeNode, parentNode *model.TreeNode, isNew bool) *exec.Cmd

	// BinPath returns the resolved path to the tool binary (for syscall.Exec).
	BinPath() (string, error)
}
