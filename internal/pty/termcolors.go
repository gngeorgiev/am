package pty

import (
	"os"
	"regexp"
	"sync"
	"syscall"
	"time"

	"github.com/charmbracelet/x/term"
)

// TermColors holds the terminal's foreground and background colors
// in X11 rgb:RRRR/GGGG/BBBB format.
type TermColors struct {
	Fg string // e.g. "rgb:ffff/ffff/ffff"
	Bg string // e.g. "rgb:0000/0000/0000"
}

var (
	detectedColors     TermColors
	detectedColorsOnce sync.Once
)

// DetectTermColors queries the parent terminal for its foreground and
// background colors using OSC 10/11 queries. Must be called before
// bubbletea takes over stdin. Results are cached.
// Skips the query if AM_TERM_FG/AM_TERM_BG are already set.
func DetectTermColors() TermColors {
	detectedColorsOnce.Do(func() {
		if v := os.Getenv("AM_TERM_FG"); v != "" {
			detectedColors.Fg = v
		} else {
			detectedColors.Fg = queryOSCColor(10)
		}
		if v := os.Getenv("AM_TERM_BG"); v != "" {
			detectedColors.Bg = v
		} else {
			detectedColors.Bg = queryOSCColor(11)
		}
	})
	return detectedColors
}

// GetTermColors returns previously detected colors, env overrides, or defaults.
// The AM_TERM_FG / AM_TERM_BG environment variables allow the TUI process to
// pass detected colors to the daemon (which has no terminal to query).
func GetTermColors() TermColors {
	c := detectedColors
	// Environment overrides (set by TUI, inherited by daemon).
	if v := os.Getenv("AM_TERM_FG"); v != "" {
		c.Fg = v
	}
	if v := os.Getenv("AM_TERM_BG"); v != "" {
		c.Bg = v
	}
	if c.Fg == "" {
		c.Fg = "rgb:ffff/ffff/ffff"
	}
	if c.Bg == "" {
		c.Bg = "rgb:0000/0000/0000"
	}
	return c
}

// SetTermColorEnv sets AM_TERM_FG/AM_TERM_BG environment variables from
// detected colors so child processes (daemons) inherit them.
func SetTermColorEnv(c TermColors) {
	if c.Fg != "" {
		os.Setenv("AM_TERM_FG", c.Fg)
	}
	if c.Bg != "" {
		os.Setenv("AM_TERM_BG", c.Bg)
	}
}

var colorRe = regexp.MustCompile(`\x1b\]\d+;rgb:([0-9a-fA-F]+/[0-9a-fA-F]+/[0-9a-fA-F]+)`)

// queryOSCColor sends an OSC color query and reads the response.
// Returns the color in "rgb:RRRR/GGGG/BBBB" format, or "" on failure.
// Reads from a dup'd fd so closing it on timeout kills the goroutine
// without leaking a reader on the real stdin.
func queryOSCColor(code int) string {
	fd := os.Stdin.Fd()
	if !term.IsTerminal(fd) {
		return ""
	}

	state, err := term.MakeRaw(fd)
	if err != nil {
		return ""
	}
	defer term.Restore(fd, state)

	dupFD, err := syscall.Dup(int(fd))
	if err != nil {
		return ""
	}
	dupFile := os.NewFile(uintptr(dupFD), "stdin-query")

	// Send query: ESC ] <code> ; ? BEL
	query := []byte{0x1b, ']', byte('0' + code/10), byte('0' + code%10), ';', '?', 0x07}
	os.Stdout.Write(query)

	type result struct {
		data []byte
	}
	ch := make(chan result, 1)
	go func() {
		buf := make([]byte, 256)
		n, _ := dupFile.Read(buf)
		ch <- result{buf[:n]}
	}()

	select {
	case r := <-ch:
		dupFile.Close()
		if sub := colorRe.FindSubmatch(r.data); len(sub) >= 2 {
			return "rgb:" + string(sub[1])
		}
	case <-time.After(200 * time.Millisecond):
		// Close the dup'd fd to unblock the goroutine's Read.
		dupFile.Close()
	}
	return ""
}
