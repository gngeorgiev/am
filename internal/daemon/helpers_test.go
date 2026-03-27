package daemon

import (
	"net"

	"github.com/gngeorgiev/agen3/internal/pty"
)

// newTestManager creates a pty.Manager for testing.
func newTestManager() *pty.Manager {
	return pty.NewManager()
}

// listenUnix creates a Unix domain socket listener.
func listenUnix(path string) (net.Listener, error) {
	return net.Listen("unix", path)
}
