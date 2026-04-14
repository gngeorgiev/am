package daemon

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHashForWorkDir(t *testing.T) {
	h1 := HashForWorkDir("/home/user/project-a")
	h2 := HashForWorkDir("/home/user/project-b")
	h3 := HashForWorkDir("/home/user/project-a")

	if h1 == h2 {
		t.Fatal("different workdirs should have different hashes")
	}
	if h1 != h3 {
		t.Fatal("same workdir should produce same hash")
	}
	if len(h1) != 12 {
		t.Fatalf("expected 12 hex chars, got %d: %q", len(h1), h1)
	}
}

func TestSocketAndPidPaths(t *testing.T) {
	sockPath, err := SocketPath("/tmp/test-project")
	if err != nil {
		t.Fatalf("SocketPath: %v", err)
	}
	if filepath.Ext(sockPath) != ".sock" {
		t.Errorf("expected .sock extension, got %q", sockPath)
	}

	pidPath, err := PidFilePath("/tmp/test-project")
	if err != nil {
		t.Fatalf("PidFilePath: %v", err)
	}
	if filepath.Ext(pidPath) != ".pid" {
		t.Errorf("expected .pid extension, got %q", pidPath)
	}

	// Same workdir should produce paths in the same directory with same base name
	sockBase := filepath.Base(sockPath)
	pidBase := filepath.Base(pidPath)
	sockName := sockBase[:len(sockBase)-5] // trim .sock
	pidName := pidBase[:len(pidBase)-4]    // trim .pid
	if sockName != pidName {
		t.Errorf("socket and pid should share base name: %q vs %q", sockName, pidName)
	}
}

func TestReadPidMissingFile(t *testing.T) {
	pid := readPid("/nonexistent/path/to/pid")
	if pid != 0 {
		t.Fatalf("expected 0 for missing file, got %d", pid)
	}
}

func TestReadPidValidFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.pid")
	os.WriteFile(path, []byte("12345\n"), 0o644)

	pid := readPid(path)
	if pid != 12345 {
		t.Fatalf("expected 12345, got %d", pid)
	}
}

func TestReadPidInvalidContent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.pid")
	os.WriteFile(path, []byte("not-a-number"), 0o644)

	pid := readPid(path)
	if pid != 0 {
		t.Fatalf("expected 0 for invalid content, got %d", pid)
	}
}

func TestIsProcessAlive(t *testing.T) {
	// Current process should be alive
	if !isProcessAlive(os.Getpid()) {
		t.Fatal("current process should be alive")
	}

	// PID 0 or very large PID should not be alive
	if isProcessAlive(99999999) {
		t.Fatal("PID 99999999 should not be alive")
	}
}

func TestIsRunningNoDaemon(t *testing.T) {
	if IsRunning("/nonexistent/workdir/that/doesnt/exist") {
		t.Fatal("should not be running for nonexistent workdir")
	}
}
