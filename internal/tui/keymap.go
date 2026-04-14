package tui

import (
	"github.com/gngeorgiev/am/internal/config"
)

// Keymap maps actions to their configured key strings.
type Keymap struct {
	cfg *config.KeysConfig
}

// NewKeymap creates a keymap from the config.
func NewKeymap(cfg *config.KeysConfig) *Keymap {
	return &Keymap{cfg: cfg}
}

// Prefix returns the prefix key string (e.g. "ctrl+space").
func (k *Keymap) Prefix() string {
	return k.cfg.Prefix
}

// Binding returns the key string for an action.
func (k *Keymap) Binding(action config.Action) string {
	return k.cfg.GetBinding(action)
}

// IsPrefix checks if a keystroke matches the prefix key.
func (k *Keymap) IsPrefix(keystroke string) bool {
	return keystroke == k.cfg.Prefix
}

// MatchAction returns the action for a keystroke, if any.
// It checks configured bindings first, then non-configurable aliases.
func (k *Keymap) MatchAction(keystroke string) (config.Action, bool) {
	for actionStr, key := range k.cfg.Bindings {
		if key == keystroke {
			return config.Action(actionStr), true
		}
	}
	if k.cfg.Aliases != nil {
		if actionStr, ok := k.cfg.Aliases[keystroke]; ok {
			return config.Action(actionStr), true
		}
	}
	return "", false
}
