package pty

import (
	"testing"
)

func TestStripOSCTitle(t *testing.T) {
	var gotTitle string
	h := &SessionHandle{
		onTitle: func(title string) {
			gotTitle = title
		},
	}

	// Exact bytes Claude Code sends: ESC ] 0 ; ✳ Claude Code BEL
	input := []byte("\x1b[?25l\x1b]0;\xe2\x9c\xb3 Claude Code\x07\x1b[?2026h")
	cleaned := h.stripOSCTitle(input)

	t.Logf("Title: %q", gotTitle)
	t.Logf("Cleaned: %q", string(cleaned))

	if gotTitle != "✳ Claude Code" {
		t.Errorf("expected title %q, got %q", "✳ Claude Code", gotTitle)
	}

	// The OSC sequence should be stripped; surrounding bytes preserved
	expected := "\x1b[?25l\x1b[?2026h"
	if string(cleaned) != expected {
		t.Errorf("expected cleaned %q, got %q", expected, string(cleaned))
	}
}
