package daemon

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/state"
)

// shortTempDir creates a temp dir under /tmp to keep socket paths under
// the 104-char Unix socket limit on macOS.
func shortTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "am-test-*")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func TestDiscoverAll_NoDaemonDir(t *testing.T) {
	tmpDir := shortTempDir(t)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpDir, "nonexistent"))

	projects, err := DiscoverAll()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(projects) != 0 {
		t.Errorf("expected 0 projects, got %d", len(projects))
	}
}

func TestDiscoverAll_FindsLiveProject(t *testing.T) {
	tmpDir := shortTempDir(t)
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	daemonDir := filepath.Join(tmpDir, "am", "daemon")
	statesDir := filepath.Join(tmpDir, "am", "states")
	os.MkdirAll(daemonDir, 0o755)
	os.MkdirAll(statesDir, 0o755)

	// Create a fake state file.
	workDir := "/tmp/test-project"
	hash := hashForWorkDir(workDir)
	stateData := state.PersistedState{
		Version: 1,
		WorkDir: workDir,
		Tree:    model.NewTree(workDir),
	}
	data, err := json.Marshal(stateData)
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	os.WriteFile(filepath.Join(statesDir, hash+".json"), data, 0o644)

	// Start a fake Unix socket listener.
	sockPath := filepath.Join(daemonDir, hash+".sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	projects, err := DiscoverAll()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(projects) != 1 {
		t.Fatalf("expected 1 project, got %d", len(projects))
	}
	if projects[0].WorkDir != workDir {
		t.Errorf("expected WorkDir %q, got %q", workDir, projects[0].WorkDir)
	}
	if projects[0].StateHash != hash {
		t.Errorf("expected StateHash %q, got %q", hash, projects[0].StateHash)
	}
	if projects[0].SocketPath != sockPath {
		t.Errorf("expected SocketPath %q, got %q", sockPath, projects[0].SocketPath)
	}
}

func TestDiscoverAll_SkipsDeadSocket(t *testing.T) {
	tmpDir := shortTempDir(t)
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	daemonDir := filepath.Join(tmpDir, "am", "daemon")
	statesDir := filepath.Join(tmpDir, "am", "states")
	os.MkdirAll(daemonDir, 0o755)
	os.MkdirAll(statesDir, 0o755)

	// Create state file but no live listener.
	workDir := "/tmp/dead-project"
	hash := hashForWorkDir(workDir)
	stateData := state.PersistedState{
		Version: 1,
		WorkDir: workDir,
		Tree:    model.NewTree(workDir),
	}
	data, _ := json.Marshal(stateData)
	os.WriteFile(filepath.Join(statesDir, hash+".json"), data, 0o644)

	// Create a stale socket file (no listener).
	os.WriteFile(filepath.Join(daemonDir, hash+".sock"), []byte{}, 0o644)

	projects, err := DiscoverAll()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(projects) != 0 {
		t.Errorf("expected 0 projects (dead socket), got %d", len(projects))
	}
}

func TestDiscoverAll_SkipsMissingState(t *testing.T) {
	tmpDir := shortTempDir(t)
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	daemonDir := filepath.Join(tmpDir, "am", "daemon")
	statesDir := filepath.Join(tmpDir, "am", "states")
	os.MkdirAll(daemonDir, 0o755)
	os.MkdirAll(statesDir, 0o755)

	// Create a live socket but no state file.
	hash := "abcdef012345"
	sockPath := filepath.Join(daemonDir, hash+".sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	projects, err := DiscoverAll()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(projects) != 0 {
		t.Errorf("expected 0 projects (no state), got %d", len(projects))
	}
}

func TestDiscoverAll_SkipsNonSocketEntries(t *testing.T) {
	tmpDir := shortTempDir(t)
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	daemonDir := filepath.Join(tmpDir, "am", "daemon")
	statesDir := filepath.Join(tmpDir, "am", "states")
	os.MkdirAll(daemonDir, 0o755)
	os.MkdirAll(statesDir, 0o755)

	// Create non-.sock files and a subdirectory — should all be ignored.
	os.WriteFile(filepath.Join(daemonDir, "readme.txt"), []byte("not a socket"), 0o644)
	os.WriteFile(filepath.Join(daemonDir, "something.pid"), []byte("12345"), 0o644)
	os.MkdirAll(filepath.Join(daemonDir, "subdir.sock"), 0o755) // directory with .sock suffix

	projects, err := DiscoverAll()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(projects) != 0 {
		t.Errorf("expected 0 projects (non-socket entries), got %d", len(projects))
	}
}

func TestDiscoverAll_SkipsCorruptStateFile(t *testing.T) {
	tmpDir := shortTempDir(t)
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	daemonDir := filepath.Join(tmpDir, "am", "daemon")
	statesDir := filepath.Join(tmpDir, "am", "states")
	os.MkdirAll(daemonDir, 0o755)
	os.MkdirAll(statesDir, 0o755)

	hash := "abcdef012345"

	// Create a corrupt state file.
	os.WriteFile(filepath.Join(statesDir, hash+".json"), []byte("not valid json"), 0o644)

	// Create a live socket.
	sockPath := filepath.Join(daemonDir, hash+".sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	projects, err := DiscoverAll()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(projects) != 0 {
		t.Errorf("expected 0 projects (corrupt state), got %d", len(projects))
	}
}
