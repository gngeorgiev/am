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

func TestStripOSCTitleNoOSC(t *testing.T) {
	h := &SessionHandle{}
	input := []byte("hello world\x1b[1m")
	cleaned := h.stripOSCTitle(input)

	if string(cleaned) != string(input) {
		t.Errorf("data without OSC should pass through unchanged: %q vs %q", cleaned, input)
	}
}

func TestStripOSCTitleNonTitleOSC(t *testing.T) {
	h := &SessionHandle{}
	// OSC 7 (working directory) should NOT be stripped
	input := []byte("\x1b]7;file:///tmp\x07rest")
	cleaned := h.stripOSCTitle(input)

	if string(cleaned) != string(input) {
		t.Errorf("non-title OSC should pass through: %q vs %q", cleaned, input)
	}
}

func TestStripOSCTitleASCIITitle(t *testing.T) {
	var gotTitle string
	h := &SessionHandle{
		onTitle: func(title string) {
			gotTitle = title
		},
	}

	input := []byte("\x1b]0;Simple Title\x07")
	cleaned := h.stripOSCTitle(input)

	if gotTitle != "Simple Title" {
		t.Errorf("expected 'Simple Title', got %q", gotTitle)
	}
	if len(cleaned) != 0 {
		t.Errorf("expected empty cleaned data, got %q", cleaned)
	}
}

func TestStripOSCTitleMultipleSequences(t *testing.T) {
	titles := []string{}
	h := &SessionHandle{
		onTitle: func(title string) {
			titles = append(titles, title)
		},
	}

	input := []byte("before\x1b]0;Title One\x07middle\x1b]2;Title Two\x07after")
	cleaned := h.stripOSCTitle(input)

	if len(titles) != 2 {
		t.Fatalf("expected 2 titles, got %d: %v", len(titles), titles)
	}
	if titles[0] != "Title One" {
		t.Errorf("first title: expected 'Title One', got %q", titles[0])
	}
	if titles[1] != "Title Two" {
		t.Errorf("second title: expected 'Title Two', got %q", titles[1])
	}
	if string(cleaned) != "beforemiddleafter" {
		t.Errorf("expected 'beforemiddleafter', got %q", cleaned)
	}
}

func TestStripOSCTitlePartialSequence(t *testing.T) {
	var gotTitle string
	h := &SessionHandle{
		onTitle: func(title string) {
			gotTitle = title
		},
	}

	// First chunk: OSC starts but no BEL yet
	cleaned1 := h.stripOSCTitle([]byte("before\x1b]0;Partial"))
	if string(cleaned1) != "before" {
		t.Errorf("first chunk should return 'before', got %q", cleaned1)
	}
	if gotTitle != "" {
		t.Errorf("title should not fire yet, got %q", gotTitle)
	}

	// Second chunk: BEL arrives
	cleaned2 := h.stripOSCTitle([]byte(" Title\x07after"))
	if gotTitle != "Partial Title" {
		t.Errorf("expected 'Partial Title', got %q", gotTitle)
	}
	if string(cleaned2) != "after" {
		t.Errorf("second chunk should return 'after', got %q", cleaned2)
	}
}

func TestStripOSCTitleNoCallback(t *testing.T) {
	h := &SessionHandle{} // no onTitle set

	// Should not panic
	input := []byte("\x1b]0;Title\x07rest")
	cleaned := h.stripOSCTitle(input)

	if string(cleaned) != "rest" {
		t.Errorf("expected 'rest', got %q", cleaned)
	}
}
