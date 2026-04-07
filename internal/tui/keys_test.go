package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestKeyToInput_PrintableText(t *testing.T) {
	msg := tea.KeyPressMsg(tea.Key{
		Code: 'a',
		Text: "a",
		Mod:  0,
	})
	got := keyToInput(msg)
	if got != "a" {
		t.Errorf("expected 'a', got %q", got)
	}
}

func TestKeyToInput_CtrlLetter(t *testing.T) {
	tests := []struct {
		code rune
		want string
	}{
		{'a', "\x01"}, // Ctrl+A
		{'c', "\x03"}, // Ctrl+C
		{'z', "\x1a"}, // Ctrl+Z
		{'d', "\x04"}, // Ctrl+D
		{'l', "\x0c"}, // Ctrl+L
	}

	for _, tt := range tests {
		msg := tea.KeyPressMsg(tea.Key{
			Code: tt.code,
			Mod:  tea.ModCtrl,
		})
		got := keyToInput(msg)
		if got != tt.want {
			t.Errorf("Ctrl+%c: expected %q, got %q", tt.code, tt.want, got)
		}
	}
}

func TestKeyToInput_AltKey(t *testing.T) {
	msg := tea.KeyPressMsg(tea.Key{
		Code: 'x',
		Mod:  tea.ModAlt,
	})
	got := keyToInput(msg)
	want := "\x1bx"
	if got != want {
		t.Errorf("Alt+x: expected %q, got %q", want, got)
	}
}

func TestKeyToInput_SpecialKeys(t *testing.T) {
	tests := []struct {
		name string
		code rune
		mod  tea.KeyMod
		want string
	}{
		{"Enter", tea.KeyEnter, 0, "\r"},
		{"Tab", tea.KeyTab, 0, "\t"},
		{"ShiftTab", tea.KeyTab, tea.ModShift, "\x1b[Z"},
		{"Backspace", tea.KeyBackspace, 0, "\x7f"},
		{"Delete", tea.KeyDelete, 0, "\x1b[3~"},
		{"Escape", tea.KeyEscape, 0, "\x1b"},
		{"Space", tea.KeySpace, 0, " "},
		{"Up", tea.KeyUp, 0, "\x1b[A"},
		{"Down", tea.KeyDown, 0, "\x1b[B"},
		{"Right", tea.KeyRight, 0, "\x1b[C"},
		{"Left", tea.KeyLeft, 0, "\x1b[D"},
		{"Home", tea.KeyHome, 0, "\x1b[H"},
		{"End", tea.KeyEnd, 0, "\x1b[F"},
		{"PgUp", tea.KeyPgUp, 0, "\x1b[5~"},
		{"PgDown", tea.KeyPgDown, 0, "\x1b[6~"},
		{"Insert", tea.KeyInsert, 0, "\x1b[2~"},
		{"F1", tea.KeyF1, 0, "\x1bOP"},
		{"F2", tea.KeyF2, 0, "\x1bOQ"},
		{"F3", tea.KeyF3, 0, "\x1bOR"},
		{"F4", tea.KeyF4, 0, "\x1bOS"},
		{"F5", tea.KeyF5, 0, "\x1b[15~"},
		{"F6", tea.KeyF6, 0, "\x1b[17~"},
		{"F7", tea.KeyF7, 0, "\x1b[18~"},
		{"F8", tea.KeyF8, 0, "\x1b[19~"},
		{"F9", tea.KeyF9, 0, "\x1b[20~"},
		{"F10", tea.KeyF10, 0, "\x1b[21~"},
		{"F11", tea.KeyF11, 0, "\x1b[23~"},
		{"F12", tea.KeyF12, 0, "\x1b[24~"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := tea.KeyPressMsg(tea.Key{
				Code: tt.code,
				Mod:  tt.mod,
			})
			got := keyToInput(msg)
			if got != tt.want {
				t.Errorf("%s: expected %q, got %q", tt.name, tt.want, got)
			}
		})
	}
}

func TestKeyToInput_PrintableCodeNoMod(t *testing.T) {
	// A printable code with no text and no modifier should return the char
	msg := tea.KeyPressMsg(tea.Key{
		Code: '5',
		Mod:  0,
	})
	got := keyToInput(msg)
	if got != "5" {
		t.Errorf("expected '5', got %q", got)
	}
}
