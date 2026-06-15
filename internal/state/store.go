package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/gngeorgiev/am/internal/model"
)

const currentVersion = 1

// PersistedState is the serialized form of the application state.
type PersistedState struct {
	Version   int         `json:"version"`
	WorkDir   string      `json:"work_dir"`
	Tree      *model.Tree `json:"tree"`
	CreatedAt int64       `json:"created_at"`
	UpdatedAt int64       `json:"updated_at"`
}

// Store manages loading and saving state to disk.
type Store struct {
	workDir   string
	filePath  string
	createdAt int64 // cached from first load/save to avoid re-reading the file
}

// NewStore creates a store for the given working directory.
func NewStore(workDir string) (*Store, error) {
	fp, err := StateFilePath(workDir)
	if err != nil {
		return nil, fmt.Errorf("resolve state path: %w", err)
	}
	return &Store{workDir: workDir, filePath: fp}, nil
}

// NewStoreWithPath creates a store with an explicit file path (useful for testing).
func NewStoreWithPath(workDir, filePath string) *Store {
	return &Store{workDir: workDir, filePath: filePath}
}

// FilePath returns the state file path.
func (s *Store) FilePath() string {
	return s.filePath
}

// Load reads the state from disk. Returns nil if the file doesn't exist.
func (s *Store) Load() (*PersistedState, error) {
	data, err := os.ReadFile(s.filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read state file: %w", err)
	}

	var state PersistedState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("parse state file: %w", err)
	}

	if state.Version > currentVersion {
		return nil, fmt.Errorf("state file version %d is newer than supported version %d", state.Version, currentVersion)
	}

	return &state, nil
}

// Save writes the tree state to disk.
func (s *Store) Save(tree *model.Tree) error {
	now := time.Now().Unix()

	createdAt := s.createdAt
	if createdAt == 0 {
		// First save — check if there's an existing file to preserve its timestamp.
		if existing, _ := s.Load(); existing != nil {
			createdAt = existing.CreatedAt
		} else {
			createdAt = now
		}
		s.createdAt = createdAt
	}

	state := &PersistedState{
		Version:   currentVersion,
		WorkDir:   s.workDir,
		Tree:      tree,
		CreatedAt: createdAt,
		UpdatedAt: now,
	}

	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal state: %w", err)
	}

	// Ensure directory exists
	dir := filepath.Dir(s.filePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}

	// Write atomically via temp file
	tmpFile := s.filePath + ".tmp"
	if err := os.WriteFile(tmpFile, data, 0o644); err != nil {
		return fmt.Errorf("write temp state file: %w", err)
	}
	if err := os.Rename(tmpFile, s.filePath); err != nil {
		os.Remove(tmpFile)
		return fmt.Errorf("rename temp state file: %w", err)
	}

	return nil
}

// Exists returns true if a state file exists for this store.
func (s *Store) Exists() bool {
	_, err := os.Stat(s.filePath)
	return err == nil
}

// LoadOrCreate loads existing state or creates a new tree.
func (s *Store) LoadOrCreate() (*model.Tree, error) {
	state, err := s.Load()
	if err != nil {
		return nil, err
	}
	if state != nil && state.Tree != nil {
		if state.WorkDir != "" && state.WorkDir != s.workDir {
			return model.NewTree(s.workDir), nil
		}
		return state.Tree, nil
	}
	return model.NewTree(s.workDir), nil
}
