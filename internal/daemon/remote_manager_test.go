package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gngeorgiev/am/internal/pty"
)

// startShortServer creates a test server with short socket paths to avoid
// exceeding macOS's 104-byte Unix socket path limit.
func startShortServer(t *testing.T) (*Server, *Client) {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "rm")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })

	workDir := filepath.Join(dir, "p")
	os.MkdirAll(workDir, 0o755)

	sockPath := filepath.Join(dir, "s.sock")
	pidPath := filepath.Join(dir, "s.pid")

	srv := &Server{
		managers:   map[string]*pty.Manager{workDir: newTestManager()},
		socketPath: sockPath,
		pidPath:    pidPath,
		workDir:    workDir,
		clients:    make(map[*clientConn]bool),
	}

	listener, err := listenUnix(sockPath)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv.listener = listener
	os.WriteFile(pidPath, []byte("99999"), 0o644)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		srv.listener.Close()
		os.Remove(sockPath)
		os.Remove(pidPath)
	})

	go srv.Run(ctx)
	waitForSocket(t, sockPath)

	client, err := Dial(sockPath)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { client.Close() })

	return srv, client
}

// startReconnectServer creates a test server whose socket is at the path
// EnsureDaemon would compute for the returned workDir. This lets
// rm.reconnect() find the socket after the first client is closed.
func startReconnectServer(t *testing.T) (*Server, *Client, string) {
	t.Helper()

	// Use a short workDir so the hashed socket path fits in 104 bytes.
	dir, err := os.MkdirTemp("/tmp", "rc")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })

	workDir := filepath.Join(dir, "w")
	os.MkdirAll(workDir, 0o755)

	// Point XDG_CONFIG_HOME to our temp dir so SocketPath and PidFilePath
	// resolve to paths inside dir.
	configDir := filepath.Join(dir, "cfg")
	os.MkdirAll(configDir, 0o755)
	t.Setenv("XDG_CONFIG_HOME", configDir)

	// Ensure daemon dir exists.
	daemonDir, err := DaemonDir()
	if err != nil {
		t.Fatalf("daemon dir: %v", err)
	}
	os.MkdirAll(daemonDir, 0o755)

	sockPath, err := SocketPath(workDir)
	if err != nil {
		t.Fatalf("socket path: %v", err)
	}
	pidPath, err := PidFilePath(workDir)
	if err != nil {
		t.Fatalf("pid path: %v", err)
	}

	srv := &Server{
		managers:   map[string]*pty.Manager{workDir: newTestManager()},
		socketPath: sockPath,
		pidPath:    pidPath,
		workDir:    workDir,
		clients:    make(map[*clientConn]bool),
	}

	listener, err := listenUnix(sockPath)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv.listener = listener
	os.WriteFile(pidPath, fmt.Appendf(nil, "%d", os.Getpid()), 0o644)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		srv.listener.Close()
		os.Remove(sockPath)
		os.Remove(pidPath)
	})

	go srv.Run(ctx)
	waitForSocket(t, sockPath)

	client, err := Dial(sockPath)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { client.Close() })

	return srv, client, workDir
}

// TestRMCall_Success verifies that when the initial call succeeds, no
// reconnection is attempted.
func TestRMCall_Success(t *testing.T) {
	t.Parallel()
	_, client := startShortServer(t)

	rm := &RemoteManager{client: client, workDir: "/tmp/test"}

	data, err := rm.call(MethodPing, nil)
	if err != nil {
		t.Fatalf("expected successful call, got error: %v", err)
	}

	var result BoolData
	json.Unmarshal(data, &result)
	if !result.Result {
		t.Fatal("expected ping to return true")
	}
}

// TestRMCall_RetryAfterReconnect verifies that when the initial call fails
// (e.g. broken connection), call() reconnects once and retries the RPC.
func TestRMCall_RetryAfterReconnect(t *testing.T) {
	srv, client, _ := startReconnectServer(t)

	rm := &RemoteManager{
		client:  client,
		workDir: "/tmp/test",
		reconnectFn: func(_ string) (*Client, error) {
			return Dial(srv.socketPath)
		},
	}

	// Verify initial call works.
	_, err := rm.call(MethodPing, nil)
	if err != nil {
		t.Fatalf("initial call failed: %v", err)
	}

	// Break the connection by closing the client.
	client.Close()

	// rm.call should: (1) try client.Call -> fail, (2) reconnect via Dial,
	// (3) retry client.Call -> succeed.
	data, err := rm.call(MethodPing, nil)
	if err != nil {
		t.Fatalf("expected call to succeed after reconnect, got error: %v", err)
	}

	var result BoolData
	json.Unmarshal(data, &result)
	if !result.Result {
		t.Fatal("expected ping true after reconnect")
	}
}

// TestRMCall_ClientReplaced verifies that after a reconnect, rm.client
// points to a new client instance (not the old broken one).
func TestRMCall_ClientReplaced(t *testing.T) {
	srv, client, _ := startReconnectServer(t)

	rm := &RemoteManager{
		client:  client,
		workDir: "/tmp/test",
		reconnectFn: func(_ string) (*Client, error) {
			return Dial(srv.socketPath)
		},
	}

	_, err := rm.call(MethodPing, nil)
	if err != nil {
		t.Fatalf("initial call failed: %v", err)
	}

	oldClient := rm.client
	client.Close()

	_, err = rm.call(MethodPing, nil)
	if err != nil {
		t.Fatalf("expected call to succeed after reconnect, got: %v", err)
	}

	if rm.client == oldClient {
		t.Fatal("expected rm.client to be replaced after reconnect")
	}
}

// TestRMCall_ReconnectFailure verifies that when both the initial call and
// the reconnection attempt fail, an error is returned without hanging.
func TestRMCall_ReconnectFailure(t *testing.T) {
	t.Parallel()
	_, client := startShortServer(t)

	rm := &RemoteManager{
		client:  client,
		workDir: "/nonexistent/path",
		reconnectFn: func(_ string) (*Client, error) {
			return nil, fmt.Errorf("no daemon available")
		},
	}

	client.Close()

	_, err := rm.call(MethodPing, nil)
	if err == nil {
		t.Fatal("expected error when both call and reconnect fail")
	}
}

// TestRMCall_MethodError verifies that an RPC error (e.g. unknown method)
// is returned without triggering a reconnect.
func TestRMCall_MethodError(t *testing.T) {
	t.Parallel()
	_, client := startShortServer(t)

	rm := NewRemoteManager(client, "/tmp/test")

	_, err := rm.call("bogus_method", nil)
	if err == nil {
		t.Fatal("expected error for unknown method")
	}
	if err.Error() != "daemon: unknown method: bogus_method" {
		t.Fatalf("expected daemon error, got %q", err.Error())
	}
}

func TestRMLaunchScopesToProjectWorkDir(t *testing.T) {
	srv, client, projectDir := startReconnectServer(t)
	processDir := filepath.Join(filepath.Dir(projectDir), "worktree")
	if err := os.MkdirAll(processDir, 0o755); err != nil {
		t.Fatalf("mkdir process dir: %v", err)
	}

	rm := NewRemoteManager(client, projectDir)
	if err := rm.Launch("node-1", 80, 24, "pwd", nil, processDir, nil); err != nil {
		t.Fatalf("launch: %v", err)
	}
	t.Cleanup(func() {
		if mgr := srv.managerIfExists(projectDir); mgr != nil {
			mgr.Close("node-1")
		}
	})

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		content, ok := srv.managerFor(projectDir).GetCachedContent("node-1")
		if ok && content != "" {
			if !strings.Contains(content, processDir) {
				t.Fatalf("expected process dir %q in output, got %q", processDir, content)
			}
			if srv.managerIfExists(processDir) != nil {
				t.Fatalf("expected no daemon manager for process dir %q", processDir)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for launch output")
}

// TestRMIsRunning verifies the IsRunning proxy method.
func TestRMIsRunning(t *testing.T) {
	t.Parallel()
	_, client := startShortServer(t)

	rm := NewRemoteManager(client, "/tmp/test")

	if rm.IsRunning("nonexistent") {
		t.Fatal("expected nonexistent session to not be running")
	}
}

// TestRMRunningIDs verifies the RunningIDs proxy method.
func TestRMRunningIDs(t *testing.T) {
	t.Parallel()
	_, client := startShortServer(t)

	rm := NewRemoteManager(client, "/tmp/test")

	ids := rm.RunningIDs()
	if len(ids) != 0 {
		t.Fatalf("expected 0 running IDs, got %d", len(ids))
	}
}

// TestRMGetCachedContent verifies the GetCachedContent proxy method.
func TestRMGetCachedContent(t *testing.T) {
	t.Parallel()
	_, client := startShortServer(t)

	rm := NewRemoteManager(client, "/tmp/test")

	content, found := rm.GetCachedContent("nonexistent")
	if found {
		t.Fatal("expected not found for nonexistent session")
	}
	if content != "" {
		t.Fatalf("expected empty content, got %q", content)
	}
}

// TestRMHasEverRun verifies the HasEverRun proxy method.
func TestRMHasEverRun(t *testing.T) {
	t.Parallel()
	_, client := startShortServer(t)

	rm := NewRemoteManager(client, "/tmp/test")

	if rm.HasEverRun("nonexistent") {
		t.Fatal("expected nonexistent session to never have run")
	}
}

// TestRMScrollbackLen verifies the ScrollbackLen proxy method.
func TestRMScrollbackLen(t *testing.T) {
	t.Parallel()
	_, client := startShortServer(t)

	rm := NewRemoteManager(client, "/tmp/test")

	length := rm.ScrollbackLen("nonexistent")
	if length != 0 {
		t.Fatalf("expected scrollback length 0, got %d", length)
	}
}

// TestRMEvents verifies the Events channel proxy.
func TestRMEvents(t *testing.T) {
	t.Parallel()
	_, client := startShortServer(t)

	rm := NewRemoteManager(client, "/tmp/test")

	ch := rm.Events()
	if ch == nil {
		t.Fatal("expected non-nil events channel")
	}
}

func TestEventMatchesWorkDirSessionOutput(t *testing.T) {
	t.Parallel()
	evt := Event{
		Type: EventSessionOutput,
		Data: mustMarshal(SessionOutputData{WorkDir: "/tmp/work", NodeID: "n1", Text: "hello"}),
	}

	if !eventMatchesWorkDir(evt, "/tmp/work") {
		t.Fatal("expected session_output event to match its workdir")
	}
	if eventMatchesWorkDir(evt, "/tmp/other") {
		t.Fatal("expected session_output event to not match another workdir")
	}
}

// TestRMNewRemoteManager verifies the constructor.
func TestRMNewRemoteManager(t *testing.T) {
	t.Parallel()
	_, client := startShortServer(t)

	rm := NewRemoteManager(client, "/tmp/work")
	if rm.client != client {
		t.Fatal("expected client to be set")
	}
	if rm.workDir != "/tmp/work" {
		t.Fatalf("expected workDir '/tmp/work', got %q", rm.workDir)
	}
}
