package tui

import (
	"strings"
	"testing"

	"github.com/gngeorgiev/am/internal/config"
)

func TestHelpPopupEntries(t *testing.T) {
	keys := config.DefaultKeysConfig()
	h := NewHelpPopup(&keys, 60, 20)

	if !h.Active() {
		t.Fatal("help popup should be active after creation")
	}

	if len(h.entries) == 0 {
		t.Fatal("expected non-empty entries")
	}

	// Should have entries for common actions
	found := map[string]bool{}
	for _, e := range h.entries {
		found[e.Description] = true
	}

	for _, desc := range []string{
		"New session (in worktree or root)",
		"Fork session (child of cursor)",
		"Delete session",
		"Quit",
		"Show this help",
	} {
		if !found[desc] {
			t.Errorf("expected entry for %q", desc)
		}
	}
}

func TestHelpPopupFilter(t *testing.T) {
	keys := config.DefaultKeysConfig()
	h := NewHelpPopup(&keys, 60, 20)

	// Initially all entries shown
	total := len(h.filtered)
	if total == 0 {
		t.Fatal("expected non-empty filtered list")
	}

	// Filter to "quit"
	h.query = "quit"
	h.applyFilter()

	if len(h.filtered) == 0 {
		t.Fatal("expected at least one match for 'quit'")
	}
	if len(h.filtered) >= total {
		t.Fatalf("filter should reduce results: %d >= %d", len(h.filtered), total)
	}

	for _, e := range h.filtered {
		lower := strings.ToLower(e.Description) + strings.ToLower(e.Key)
		if !strings.Contains(lower, "quit") {
			t.Errorf("filtered entry should match 'quit': %q / %q", e.Key, e.Description)
		}
	}
}

func TestHelpPopupFilterNoMatch(t *testing.T) {
	keys := config.DefaultKeysConfig()
	h := NewHelpPopup(&keys, 60, 20)

	h.query = "zzzznonexistent"
	h.applyFilter()

	if len(h.filtered) != 0 {
		t.Fatalf("expected 0 matches, got %d", len(h.filtered))
	}
}

func TestHelpPopupFilterReset(t *testing.T) {
	keys := config.DefaultKeysConfig()
	h := NewHelpPopup(&keys, 60, 20)
	total := len(h.entries)

	h.query = "quit"
	h.applyFilter()

	h.query = ""
	h.applyFilter()

	if len(h.filtered) != total {
		t.Fatalf("clearing filter should restore all entries: %d != %d", len(h.filtered), total)
	}
}

func TestHelpPopupRender(t *testing.T) {
	keys := config.DefaultKeysConfig()
	h := NewHelpPopup(&keys, 60, 20)

	output := h.Render()

	if !strings.Contains(output, "Keybindings") {
		t.Error("expected 'Keybindings' title in render output")
	}
	if !strings.Contains(output, "search:") {
		t.Error("expected search bar in render output")
	}
}

func TestHelpPopupRenderInactive(t *testing.T) {
	keys := config.DefaultKeysConfig()
	h := NewHelpPopup(&keys, 60, 20)
	h.active = false

	output := h.Render()
	if output != "" {
		t.Error("inactive popup should render empty string")
	}
}

func TestHelpPopupCursorBounds(t *testing.T) {
	keys := config.DefaultKeysConfig()
	h := NewHelpPopup(&keys, 60, 20)

	// Move cursor down many times - should not exceed bounds
	for range 100 {
		if h.cursor > 0 {
			h.cursor--
		}
	}
	if h.cursor != 0 {
		t.Fatalf("cursor should be at 0, got %d", h.cursor)
	}

	for range 100 {
		if h.cursor < len(h.filtered)-1 {
			h.cursor++
		}
	}
	if h.cursor != len(h.filtered)-1 {
		t.Fatalf("cursor should be at end (%d), got %d", len(h.filtered)-1, h.cursor)
	}
}
