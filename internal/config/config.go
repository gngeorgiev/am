package config

import (
	"errors"
	"os"

	"github.com/BurntSushi/toml"
	"github.com/gngeorgiev/agen3/internal/state"
)

// Config is the top-level configuration structure.
type Config struct {
	General GeneralConfig `toml:"general"`
	Keys    KeysConfig    `toml:"keys"`
	Style   StyleConfig   `toml:"style"`
}

// GeneralConfig holds general application settings.
type GeneralConfig struct {
	TreePaneWidth   int    `toml:"tree_pane_width"`
	TickRateMs      int    `toml:"tick_rate_ms"`
	ClaudeCmd       string `toml:"claude_cmd"`
	PrefixTimeoutMs int    `toml:"prefix_timeout_ms"`
}

// StyleConfig holds visual styling settings.
type StyleConfig struct {
	ActiveIndicator string `toml:"active_indicator"`
	BorderColor     string `toml:"border_color"`
	HelpWidth       int    `toml:"help_width"`
	HelpHeight      int    `toml:"help_height"`
}

// DefaultConfig returns the default configuration.
func DefaultConfig() *Config {
	return &Config{
		General: GeneralConfig{
			TreePaneWidth:   30,
			TickRateMs:      33,
			ClaudeCmd:       "claude",
			PrefixTimeoutMs: 3000,
		},
		Keys: DefaultKeysConfig(),
		Style: StyleConfig{
			ActiveIndicator: "●",
			BorderColor:     "#666666",
			HelpWidth:       60,
			HelpHeight:      20,
		},
	}
}

// Load reads the config from the standard config path.
// Returns default config if the file doesn't exist.
func Load() (*Config, error) {
	fp, err := state.ConfigFilePath()
	if err != nil {
		return DefaultConfig(), nil
	}
	return LoadFrom(fp)
}

// LoadFrom reads config from a specific path.
// Returns default config merged with file contents.
func LoadFrom(path string) (*Config, error) {
	cfg := DefaultConfig()

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return nil, err
	}

	// Decode over defaults so unset fields keep their defaults
	if _, err := toml.Decode(string(data), cfg); err != nil {
		return nil, err
	}

	// Merge default bindings for any actions not specified in config
	defaults := DefaultKeysConfig()
	if cfg.Keys.Bindings == nil {
		cfg.Keys.Bindings = defaults.Bindings
	} else {
		for k, v := range defaults.Bindings {
			if _, ok := cfg.Keys.Bindings[k]; !ok {
				cfg.Keys.Bindings[k] = v
			}
		}
	}

	return cfg, nil
}
