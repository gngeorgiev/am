package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
)

// sgrMouse encodes a mouse event as an SGR escape sequence for forwarding to a PTY.
// Format: ESC [ < Cb ; Cx ; Cy M
func sgrMouse(button tea.MouseButton, x, y int) string {
	var cb int
	switch button {
	case tea.MouseWheelUp:
		cb = 64
	case tea.MouseWheelDown:
		cb = 65
	case tea.MouseLeft:
		cb = 0
	case tea.MouseMiddle:
		cb = 1
	case tea.MouseRight:
		cb = 2
	default:
		return ""
	}
	return fmt.Sprintf("\x1b[<%d;%d;%dM", cb, x+1, y+1) // 1-based coords
}

// keyToInput converts a bubbletea key event to a terminal input string.
// It handles all keys generically rather than whitelisting specific ones,
// so any key the terminal emits is forwarded to the PTY.
func keyToInput(msg tea.KeyMsg) string {
	key := msg.Key()

	// If it has printable text and no ctrl/alt modifier, send it directly.
	if key.Text != "" && key.Mod == 0 {
		return key.Text
	}

	// Ctrl+letter combinations: convert to control character (0x01-0x1a).
	if key.Mod == tea.ModCtrl && key.Code >= 'a' && key.Code <= 'z' {
		return string(rune(key.Code - 'a' + 1))
	}

	// Alt+key: send ESC prefix + key.
	if key.Mod == tea.ModAlt && key.Code > 0 && key.Code < 128 {
		return "\x1b" + string(key.Code)
	}

	// Special keys → ANSI escape sequences.
	switch key.Code {
	case tea.KeyEnter:
		return "\r"
	case tea.KeyTab:
		if key.Mod&tea.ModShift != 0 {
			return "\x1b[Z"
		}
		return "\t"
	case tea.KeyBackspace:
		return "\x7f"
	case tea.KeyDelete:
		return "\x1b[3~"
	case tea.KeyEscape:
		return "\x1b"
	case tea.KeySpace:
		return " "
	case tea.KeyUp:
		return "\x1b[A"
	case tea.KeyDown:
		return "\x1b[B"
	case tea.KeyRight:
		return "\x1b[C"
	case tea.KeyLeft:
		return "\x1b[D"
	case tea.KeyHome:
		return "\x1b[H"
	case tea.KeyEnd:
		return "\x1b[F"
	case tea.KeyPgUp:
		return "\x1b[5~"
	case tea.KeyPgDown:
		return "\x1b[6~"
	case tea.KeyInsert:
		return "\x1b[2~"
	case tea.KeyF1:
		return "\x1bOP"
	case tea.KeyF2:
		return "\x1bOQ"
	case tea.KeyF3:
		return "\x1bOR"
	case tea.KeyF4:
		return "\x1bOS"
	case tea.KeyF5:
		return "\x1b[15~"
	case tea.KeyF6:
		return "\x1b[17~"
	case tea.KeyF7:
		return "\x1b[18~"
	case tea.KeyF8:
		return "\x1b[19~"
	case tea.KeyF9:
		return "\x1b[20~"
	case tea.KeyF10:
		return "\x1b[21~"
	case tea.KeyF11:
		return "\x1b[23~"
	case tea.KeyF12:
		return "\x1b[24~"
	}

	// Printable characters with modifiers (shift, etc.).
	if key.Code > 0 && key.Code < 128 && key.Mod == 0 {
		return string(key.Code)
	}

	// Fallback: use the string representation if it's a single char.
	str := msg.String()
	if len(str) == 1 {
		return str
	}

	// For shifted printable chars (e.g., Shift+A = 'A').
	if key.ShiftedCode > 0 {
		return string(key.ShiftedCode)
	}

	// Unknown key — log for debugging if needed.
	_ = fmt.Sprintf("unhandled key: code=%d mod=%d str=%q", key.Code, key.Mod, str)
	return ""
}
