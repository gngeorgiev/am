package tui

import (
	"testing"

	"github.com/gngeorgiev/am/internal/config"
)

func TestMatchActionArrowKeys(t *testing.T) {
	cfg := config.DefaultKeysConfig()
	km := NewKeymap(&cfg)

	tests := []struct {
		keystroke string
		want      config.Action
	}{
		{"up", config.ActionCursorUp},
		{"down", config.ActionCursorDown},
		{"left", config.ActionCollapse},
		{"right", config.ActionExpand},
		{"tab", config.ActionToggleNode},
	}

	for _, tt := range tests {
		t.Run(tt.keystroke, func(t *testing.T) {
			action, ok := km.MatchAction(tt.keystroke)
			if !ok {
				t.Fatalf("expected alias %q to match an action, got no match", tt.keystroke)
			}
			if action != tt.want {
				t.Errorf("expected alias %q to map to %q, got %q", tt.keystroke, tt.want, action)
			}
		})
	}
}

func TestMatchActionVimKeys(t *testing.T) {
	cfg := config.DefaultKeysConfig()
	km := NewKeymap(&cfg)

	tests := []struct {
		keystroke string
		want      config.Action
	}{
		{"k", config.ActionCursorUp},
		{"j", config.ActionCursorDown},
		{"h", config.ActionCollapse},
		{"l", config.ActionExpand},
	}

	for _, tt := range tests {
		t.Run(tt.keystroke, func(t *testing.T) {
			action, ok := km.MatchAction(tt.keystroke)
			if !ok {
				t.Fatalf("expected binding %q to match an action, got no match", tt.keystroke)
			}
			if action != tt.want {
				t.Errorf("expected binding %q to map to %q, got %q", tt.keystroke, tt.want, action)
			}
		})
	}
}

func TestMatchActionBindingsOverrideAliases(t *testing.T) {
	// Build a config where the binding for "quit" uses the key "up",
	// which is also present in the default aliases as cursor_up -> "up".
	// This creates a genuine conflict: both bindings and aliases claim "up".
	// Bindings must take priority, so MatchAction("up") should return ActionQuit.
	cfg := config.KeysConfig{
		Aliases: config.DefaultAliases(), // "up" -> "cursor_up"
		Bindings: map[string]string{
			string(config.ActionQuit): "up", // conflicts with the alias above
		},
	}
	km := NewKeymap(&cfg)

	action, ok := km.MatchAction("up")
	if !ok {
		t.Fatal("expected 'up' to match an action")
	}
	if action != config.ActionQuit {
		t.Errorf("bindings should override aliases: expected %q, got %q", config.ActionQuit, action)
	}
}

func TestMatchActionUnknownKey(t *testing.T) {
	cfg := config.DefaultKeysConfig()
	km := NewKeymap(&cfg)

	_, ok := km.MatchAction("z")
	if ok {
		t.Error("expected unknown key 'z' to not match any action")
	}
}

func TestMatchHoldPrefixAction(t *testing.T) {
	cfg := config.DefaultKeysConfig()
	cfg.HoldPrefix = "ctrl"
	km := NewKeymap(&cfg)

	action, ok := km.MatchHoldPrefixAction("ctrl+c")
	if !ok {
		t.Fatal("expected ctrl+c to match held-prefix action")
	}
	if action != config.ActionNewSession {
		t.Fatalf("expected new_session, got %q", action)
	}

	action, ok = km.MatchHoldPrefixAction("ctrl+shift+c")
	if !ok {
		t.Fatal("expected ctrl+shift+c to match held-prefix action")
	}
	if action != config.ActionNewRootSession {
		t.Fatalf("expected new_root_session, got %q", action)
	}
}

func TestMatchHoldPrefixActionDisabled(t *testing.T) {
	cfg := config.DefaultKeysConfig()
	km := NewKeymap(&cfg)

	if _, ok := km.MatchHoldPrefixAction("ctrl+c"); ok {
		t.Fatal("held prefix should be disabled by default")
	}
}
