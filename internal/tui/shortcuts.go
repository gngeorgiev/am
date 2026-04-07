package tui

import "fmt"

// sessionShortcut returns the display label and keystroke for a session
// at the given flat index. Sessions 0-8 get "1"-"9", sessions 9+ get
// modifier+letter (e.g. "C-a" for index 9 with modifier "ctrl").
func sessionShortcut(index int, modifier string) (label string, keystroke string) {
	if index < 9 {
		n := fmt.Sprintf("%d", index+1)
		return n, n
	}

	// index 9 → 'a', 10 → 'b', ...
	letterIdx := index - 9
	if letterIdx >= 26 {
		return "", "" // no shortcut beyond z
	}
	letter := string(rune('a' + letterIdx))

	var prefix string
	switch modifier {
	case "alt":
		prefix = "M-"
		keystroke = "alt+" + letter
	default: // "ctrl"
		prefix = "C-"
		keystroke = "ctrl+" + letter
	}

	return prefix + letter, keystroke
}
