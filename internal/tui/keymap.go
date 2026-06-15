package tui

import (
	"strings"
	"unicode"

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

// HoldPrefix returns the optional held modifier prefix (e.g. "ctrl").
func (k *Keymap) HoldPrefix() string {
	return k.cfg.HoldPrefix
}

// IsPrefix checks if a keystroke matches the prefix key.
func (k *Keymap) IsPrefix(keystroke string) bool {
	return keystroke == k.cfg.Prefix
}

// MatchHoldPrefixAction maps a held modifier chord like "ctrl+c" to the same
// action as the unmodified binding "c".
func (k *Keymap) MatchHoldPrefixAction(keystroke string) (config.Action, bool) {
	key, ok := k.stripHoldPrefix(keystroke)
	if !ok {
		return "", false
	}
	return k.MatchAction(key)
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

func (k *Keymap) stripHoldPrefix(keystroke string) (string, bool) {
	modifier := strings.ToLower(strings.TrimSpace(k.cfg.HoldPrefix))
	if modifier == "" {
		return "", false
	}
	parts := strings.Split(strings.ToLower(keystroke), "+")
	if len(parts) < 2 || parts[0] != modifier {
		return "", false
	}
	key := strings.Join(parts[1:], "+")
	if strings.HasPrefix(key, "shift+") {
		letter := strings.TrimPrefix(key, "shift+")
		if len([]rune(letter)) == 1 {
			r := []rune(letter)[0]
			if unicode.IsLetter(r) {
				return string(unicode.ToUpper(r)), true
			}
		}
	}
	return key, true
}
