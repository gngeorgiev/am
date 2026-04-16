package daemon

import (
	"net"
	"testing"
	"time"

	"github.com/gngeorgiev/am/internal/pty"
)

// newTestManager creates a pty.Manager for testing.
func newTestManager() *pty.Manager {
	return pty.NewManager()
}

// listenUnix creates a Unix domain socket listener.
func listenUnix(path string) (net.Listener, error) {
	return net.Listen("unix", path)
}

// waitForSocket polls until a Unix socket accepts connections.
func waitForSocket(t *testing.T, sockPath string) {
	t.Helper()
	for i := 0; i < 100; i++ {
		conn, err := net.Dial("unix", sockPath)
		if err == nil {
			conn.Close()
			return
		}
		time.Sleep(1 * time.Millisecond)
	}
	t.Fatalf("socket %s did not become ready", sockPath)
}
