package tui

import "testing"

func TestSessionShortcut(t *testing.T) {
	defaultAlpha := "bcdefghijklmnoqrstuvwxyz"
	fullAlpha := "abcdefghijklmnopqrstuvwxyz"

	tests := []struct {
		index     int
		modifier  string
		alphabet  string
		wantLabel string
		wantKey   string
	}{
		{0, "ctrl", defaultAlpha, "1", "1"},
		{8, "ctrl", defaultAlpha, "9", "9"},
		{9, "ctrl", defaultAlpha, "C-b", "ctrl+b"}, // 'a' excluded from default
		{9, "ctrl", fullAlpha, "C-a", "ctrl+a"},    // full alphabet
		{10, "ctrl", defaultAlpha, "C-c", "ctrl+c"},
		{23, "ctrl", defaultAlpha, "C-q", "ctrl+q"}, // ctrl+p reserved for command palette
		{9, "alt", defaultAlpha, "M-b", "alt+b"},
		{9 + len(defaultAlpha), "ctrl", defaultAlpha, "", ""}, // beyond alphabet
		{0, "ctrl", "xyz", "1", "1"},                          // custom short alphabet
		{9, "ctrl", "xyz", "C-x", "ctrl+x"},
		{11, "ctrl", "xyz", "C-z", "ctrl+z"},
		{12, "ctrl", "xyz", "", ""}, // beyond custom alphabet
	}

	for _, tt := range tests {
		label, key := sessionShortcut(tt.index, tt.modifier, tt.alphabet)
		if label != tt.wantLabel {
			t.Errorf("index=%d mod=%s alpha=%q: label=%q, want %q", tt.index, tt.modifier, tt.alphabet, label, tt.wantLabel)
		}
		if key != tt.wantKey {
			t.Errorf("index=%d mod=%s alpha=%q: key=%q, want %q", tt.index, tt.modifier, tt.alphabet, key, tt.wantKey)
		}
	}
}
