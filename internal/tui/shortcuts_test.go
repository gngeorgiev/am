package tui

import "testing"

func TestSessionShortcut(t *testing.T) {
	tests := []struct {
		index     int
		modifier  string
		wantLabel string
		wantKey   string
	}{
		{0, "ctrl", "1", "1"},
		{8, "ctrl", "9", "9"},
		{9, "ctrl", "C-a", "ctrl+a"},
		{10, "ctrl", "C-b", "ctrl+b"},
		{34, "ctrl", "C-z", "ctrl+z"},
		{35, "ctrl", "", ""},  // beyond z
		{9, "alt", "M-a", "alt+a"},
		{10, "alt", "M-b", "alt+b"},
	}

	for _, tt := range tests {
		label, key := sessionShortcut(tt.index, tt.modifier)
		if label != tt.wantLabel {
			t.Errorf("index=%d mod=%s: label=%q, want %q", tt.index, tt.modifier, label, tt.wantLabel)
		}
		if key != tt.wantKey {
			t.Errorf("index=%d mod=%s: key=%q, want %q", tt.index, tt.modifier, key, tt.wantKey)
		}
	}
}
