package state

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
)

const (
	appName   = "agen3"
	statesDir = "states"
)

// ConfigDir returns the base config directory for agen3.
// Uses XDG_CONFIG_HOME if set, otherwise ~/.config/agen3.
func ConfigDir() (string, error) {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("get home dir: %w", err)
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, appName), nil
}

// StatesDir returns the directory where per-project state files are stored.
func StatesDir() (string, error) {
	configDir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, statesDir), nil
}

// StateFilePath returns the state file path for a given working directory.
// The filename is derived from a SHA256 hash of the workdir path (first 12 chars).
func StateFilePath(workDir string) (string, error) {
	dir, err := StatesDir()
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256([]byte(workDir))
	name := fmt.Sprintf("%x", hash[:6]) // 12 hex chars
	return filepath.Join(dir, name+".json"), nil
}

// ConfigFilePath returns the path to the config.toml file.
func ConfigFilePath() (string, error) {
	configDir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, "config.toml"), nil
}
