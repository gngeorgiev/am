package pty

import "github.com/gngeorgiev/agen3/internal/model"

// SessionManager is the interface for managing terminal sessions.
// Implemented by Manager (local) and daemon.RemoteManager (client).
type SessionManager interface {
	Launch(nodeID model.NodeID, width, height int, command string, args []string, workDir string, opts *LaunchOptions) error
	WriteInput(nodeID model.NodeID, input string)
	GetCachedContent(nodeID model.NodeID) (string, bool)
	// ScrollbackLen returns the number of lines in the scrollback buffer.
	ScrollbackLen(nodeID model.NodeID) int
	// RenderScrollback renders visible lines from scrollback+screen at the given offset.
	// offset=0 means the bottom (current screen), higher values scroll up.
	RenderScrollback(nodeID model.NodeID, offset, height int) (string, bool)
	ResizePTY(nodeID model.NodeID, width, height int)
	IsRunning(nodeID model.NodeID) bool
	HasEverRun(nodeID model.NodeID) bool
	RunningIDs() []model.NodeID
	Close(nodeID model.NodeID) error
	CloseAll()
	Disconnect()
}
