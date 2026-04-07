package tui

import "fmt"

// sessionShortcut returns the display label and keystroke for a session
// at the given flat index. Sessions 0-8 get "1"-"9", sessions 9+ use
// modifier+letter from the configured alphabet.
func sessionShortcut(index int, modifier, alphabet string) (label string, keystroke string) {
	if index < 9 {
		n := fmt.Sprintf("%d", index+1)
		return n, n
	}

	letterIdx := index - 9
	if letterIdx >= len(alphabet) {
		return "", ""
	}
	letter := string(alphabet[letterIdx])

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
