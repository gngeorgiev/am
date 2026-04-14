package daemon

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gngeorgiev/am/internal/state"
)

// DiscoveredProject holds information about a running am project daemon.
type DiscoveredProject struct {
	WorkDir    string
	SocketPath string
	StateHash  string // 12-char hex hash from the socket filename
}

// DiscoverAll scans the daemon directory for live sockets and returns
// projects whose state file is readable and whose socket is reachable.
func DiscoverAll() ([]DiscoveredProject, error) {
	dir, err := DaemonDir()
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	statesDir, err := state.StatesDir()
	if err != nil {
		return nil, err
	}

	// Collect candidates: sockets with valid state files.
	type candidate struct {
		workDir    string
		socketPath string
		hash       string
	}
	var candidates []candidate
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".sock") {
			continue
		}

		hash := strings.TrimSuffix(name, ".sock")
		sockPath := filepath.Join(dir, name)

		stateFile := filepath.Join(statesDir, hash+".json")
		store := state.NewStoreWithPath("", stateFile)
		ps, err := store.Load()
		if err != nil || ps == nil {
			continue
		}

		candidates = append(candidates, candidate{
			workDir:    ps.WorkDir,
			socketPath: sockPath,
			hash:       hash,
		})
	}

	// Probe all sockets in parallel.
	var mu sync.Mutex
	var wg sync.WaitGroup
	var projects []DiscoveredProject

	for _, c := range candidates {
		wg.Add(1)
		go func() {
			defer wg.Done()
			conn, err := net.DialTimeout("unix", c.socketPath, 500*time.Millisecond)
			if err != nil {
				return
			}
			conn.Close()

			mu.Lock()
			projects = append(projects, DiscoveredProject{
				WorkDir:    c.workDir,
				SocketPath: c.socketPath,
				StateHash:  c.hash,
			})
			mu.Unlock()
		}()
	}
	wg.Wait()

	return projects, nil
}
