package daemon

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/state"
	"github.com/gngeorgiev/am/internal/version"
)

const daemonDir = "daemon"

// DaemonDir returns the directory for daemon socket and pid files.
func DaemonDir() (string, error) {
	configDir, err := state.ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, daemonDir), nil
}

// HashForWorkDir returns the 12-char hex hash used for per-project state and
// global-mode prefixes.
func HashForWorkDir(workDir string) string {
	h := sha256.Sum256([]byte(workDir))
	return fmt.Sprintf("%x", h[:6])
}

// SocketPath returns the singleton daemon Unix socket path.
func SocketPath(workDir string) (string, error) {
	dir, err := DaemonDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "am.sock"), nil
}

// PidFilePath returns the singleton daemon pid file path.
func PidFilePath(workDir string) (string, error) {
	dir, err := DaemonDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "am.pid"), nil
}

// LogFilePath returns the singleton daemon log file path.
func LogFilePath(workDir string) (string, error) {
	dir, err := DaemonDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "am.log"), nil
}

// isProcessAlive checks if a process with the given PID is still running.
func isProcessAlive(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = proc.Signal(syscall.Signal(0))
	return err == nil
}

// readPid reads the PID from a pid file. Returns 0 if not found.
func readPid(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return 0
	}
	return pid
}

// IsRunning checks if the singleton daemon is running.
func IsRunning(workDir string) bool {
	if workDir != "" {
		if info, err := os.Stat(workDir); err != nil || !info.IsDir() {
			return false
		}
	}
	pidPath, err := PidFilePath(workDir)
	if err != nil {
		return false
	}
	pid := readPid(pidPath)
	if pid == 0 {
		return false
	}
	return isProcessAlive(pid)
}

// cleanStale removes stale socket and pid files if the daemon isn't running.
func cleanStale(workDir string) {
	if IsRunning(workDir) {
		return
	}
	sockPath, _ := SocketPath(workDir)
	pidPath, _ := PidFilePath(workDir)
	os.Remove(sockPath)
	os.Remove(pidPath)
}

// StartDaemon starts the singleton daemon process.
// It forks the current binary with the "daemon" subcommand.
func StartDaemon(workDir string) error {
	cleanStale(workDir)

	dir, err := DaemonDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create daemon dir: %w", err)
	}

	logPath, err := LogFilePath(workDir)
	if err != nil {
		return err
	}

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find executable: %w", err)
	}

	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open log file: %w", err)
	}

	cmd := exec.Command(exe, "daemon")
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	if err := cmd.Start(); err != nil {
		logFile.Close()
		return fmt.Errorf("start daemon: %w", err)
	}

	// Detach — don't wait for the child.
	cmd.Process.Release()
	logFile.Close()

	return nil
}

// DaemonStatus holds information about a running daemon.
type DaemonStatus struct {
	Running    bool
	PID        int
	SocketPath string
	Sessions   []model.NodeID
}

// Status returns singleton daemon status plus sessions for the given workdir.
func Status(workDir string) DaemonStatus {
	sockPath, _ := SocketPath(workDir)
	pidPath, _ := PidFilePath(workDir)
	pid := readPid(pidPath)

	st := DaemonStatus{
		SocketPath: sockPath,
		PID:        pid,
		Running:    pid != 0 && isProcessAlive(pid),
	}

	if !st.Running {
		return st
	}

	// Query running sessions.
	client, err := Dial(sockPath)
	if err != nil {
		return st
	}
	defer client.Close()

	data, err := client.Call(MethodRunningIDs, ProjectParam{WorkDir: workDir})
	if err != nil {
		return st
	}
	var result RunningIDsData
	json.Unmarshal(data, &result)
	st.Sessions = result.IDs
	return st
}

// StopDaemon sends a shutdown request to the singleton daemon, or kills it by PID.
func StopDaemon(workDir string) error {
	sockPath, err := SocketPath(workDir)
	if err != nil {
		return err
	}

	stoppedLegacy := stopLegacyDaemons()

	// Try graceful shutdown via socket.
	client, err := Dial(sockPath)
	if err == nil {
		client.Call(MethodShutdown, nil)
		client.Close()

		// Wait for process to exit.
		pidPath, _ := PidFilePath(workDir)
		pid := readPid(pidPath)
		if pid != 0 {
			for range 50 {
				time.Sleep(100 * time.Millisecond)
				if !isProcessAlive(pid) {
					return nil
				}
			}
			// Force kill if still alive.
			if proc, err := os.FindProcess(pid); err == nil {
				proc.Kill()
			}
		}
		return nil
	}

	// No socket — try killing by PID.
	pidPath, _ := PidFilePath(workDir)
	pid := readPid(pidPath)
	if pid == 0 {
		if stoppedLegacy {
			return nil
		}
		return fmt.Errorf("daemon not running")
	}
	if !isProcessAlive(pid) {
		cleanStale(workDir)
		if stoppedLegacy {
			return nil
		}
		return fmt.Errorf("daemon not running (cleaned stale files)")
	}

	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	if err := proc.Signal(syscall.SIGTERM); err != nil {
		return fmt.Errorf("kill daemon: %w", err)
	}
	cleanStale(workDir)
	return nil
}

func stopLegacyDaemons() bool {
	dir, err := DaemonDir()
	if err != nil {
		return false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}

	stopped := false
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".pid") || name == "am.pid" {
			continue
		}

		pidPath := filepath.Join(dir, name)
		pid := readPid(pidPath)
		if pid != 0 && isProcessAlive(pid) {
			if proc, err := os.FindProcess(pid); err == nil {
				if proc.Signal(syscall.SIGTERM) == nil {
					stopped = true
				}
			}
		}

		base := strings.TrimSuffix(name, ".pid")
		os.Remove(pidPath)
		os.Remove(filepath.Join(dir, base+".sock"))
		os.Remove(filepath.Join(dir, base+".log"))
	}
	return stopped
}

// daemonCommit queries the running daemon's build commit via RPC.
func daemonCommit(client *Client) string {
	data, err := client.Call(MethodGetCommit, nil)
	if err != nil {
		return ""
	}
	var result TextData
	json.Unmarshal(data, &result)
	return result.Text
}

// EnsureDaemon connects to an existing daemon or starts a new one.
// If the running daemon was built from a different commit than the current
// binary, it is stopped and restarted automatically.
// Returns a connected Client.
func EnsureDaemon(workDir string) (*Client, error) {
	sockPath, err := SocketPath(workDir)
	if err != nil {
		return nil, err
	}

	// Try connecting to existing daemon.
	client, err := Dial(sockPath)
	if err == nil {
		// Check if the daemon's commit matches this binary's commit.
		if version.Commit != "" {
			if dc := daemonCommit(client); dc != "" && dc != version.Commit {
				log.Printf("daemon commit %s != binary commit %s, restarting daemon", dc, version.Commit)
				client.Close()
				StopDaemon(workDir)
				return startAndConnect(workDir, sockPath)
			}
		}
		return client, nil
	}

	return startAndConnect(workDir, sockPath)
}

// startAndConnect starts a new daemon and returns a connected client.
func startAndConnect(workDir, sockPath string) (*Client, error) {
	if err := StartDaemon(workDir); err != nil {
		return nil, fmt.Errorf("start daemon: %w", err)
	}

	// Wait for socket to appear.
	for i := 0; i < 60; i++ {
		time.Sleep(50 * time.Millisecond)
		conn, err := net.Dial("unix", sockPath)
		if err == nil {
			conn.Close()
			break
		}
	}

	client, err := Dial(sockPath)
	if err != nil {
		return nil, fmt.Errorf("connect after start: %w", err)
	}
	return client, nil
}
