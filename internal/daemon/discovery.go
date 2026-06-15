package daemon

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gngeorgiev/am/internal/state"
)

// DiscoveredProject holds information about a project visible to the daemon.
type DiscoveredProject struct {
	WorkDir    string
	SocketPath string
	StateHash  string // 12-char hex hash from the socket filename
}

// DiscoverAll returns projects with readable state files when the singleton
// daemon socket is reachable.
func DiscoverAll() ([]DiscoveredProject, error) {
	sockPath, err := SocketPath("")
	if err != nil {
		return nil, err
	}
	conn, err := net.DialTimeout("unix", sockPath, 500*time.Millisecond)
	if err != nil {
		return nil, nil
	}
	conn.Close()

	statesDir, err := state.StatesDir()
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(statesDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var projects []DiscoveredProject
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".json") {
			continue
		}

		hash := strings.TrimSuffix(name, ".json")
		stateFile := filepath.Join(statesDir, name)
		store := state.NewStoreWithPath("", stateFile)
		ps, err := store.Load()
		if err != nil || ps == nil {
			continue
		}

		projects = append(projects, DiscoveredProject{
			WorkDir:    ps.WorkDir,
			SocketPath: sockPath,
			StateHash:  hash,
		})
	}

	return projects, nil
}
