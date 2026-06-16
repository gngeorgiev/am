package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestQueueBoxStartsWithInputFocusedAndSavesMessage(t *testing.T) {
	box := NewQueueBox("n1", "session-1", nil, 80, 24)

	box.Update(queueKey('h', "h"))
	box.Update(queueKey('i', "i"))
	cmd := box.Update(queueSpecial(tea.KeyEnter))

	if box.Active() {
		t.Fatal("expected queue box to close after saving")
	}
	msg := cmd().(queueBoxResultMsg)
	if msg.Kind != queueBoxResultSave || msg.NodeID != "n1" || msg.Message != "hi" {
		t.Fatalf("unexpected save result: %#v", msg)
	}
}

func TestQueueBoxEscapeMovesFromInputToListThenCloses(t *testing.T) {
	box := NewQueueBox("n1", "session-1", []queueBoxEntry{
		{NodeID: "n2", Name: "session-2", Message: "queued"},
	}, 80, 24)

	if cmd := box.Update(queueSpecial(tea.KeyEscape)); cmd != nil {
		t.Fatal("expected first escape to only leave input mode")
	}
	if box.mode != queueBoxModeList || !box.Active() {
		t.Fatalf("expected list mode active after first escape, mode=%v active=%v", box.mode, box.Active())
	}

	cmd := box.Update(queueSpecial(tea.KeyEscape))
	if box.Active() {
		t.Fatal("expected second escape to close queue box")
	}
	msg := cmd().(queueBoxResultMsg)
	if msg.Kind != queueBoxResultCancel {
		t.Fatalf("expected cancel result, got %#v", msg)
	}
}

func TestQueueBoxListSelectionLoadsQueuedMessageForEdit(t *testing.T) {
	box := NewQueueBox("n1", "session-1", []queueBoxEntry{
		{NodeID: "n2", Name: "session-2", Message: "old message"},
	}, 80, 24)
	box.Update(queueSpecial(tea.KeyEscape))

	box.Update(queueSpecial(tea.KeyEnter))

	if box.mode != queueBoxModeInput {
		t.Fatalf("expected input mode after selecting queued entry, got %v", box.mode)
	}
	if box.editingID != "n2" || box.input != "old message" {
		t.Fatalf("expected selected queue loaded for edit, id=%s input=%q", box.editingID, box.input)
	}
}

func TestQueueBoxEnterOnClaimedEntryJumpsToHarness(t *testing.T) {
	box := NewQueueBox("group", "Inbox", []queueBoxEntry{
		{NodeID: "group", Name: "Inbox", Message: "old message", ClaimedByID: "child", ClaimedBy: "session-1", ClaimedAt: 10},
	}, 80, 24)

	box.Update(queueSpecial(tea.KeyEscape))
	cmd := box.Update(queueSpecial(tea.KeyEnter))

	if cmd == nil {
		t.Fatal("expected jump command")
	}
	msg := cmd().(queueBoxResultMsg)
	if msg.Kind != queueBoxResultJump || msg.NodeID != "child" {
		t.Fatalf("expected jump to child, got %#v", msg)
	}
}

func TestQueueBoxRenderShowsQueuedMessagesAndModeHints(t *testing.T) {
	box := NewQueueBox("n1", "session-1", []queueBoxEntry{
		{NodeID: "n2", Name: "session-2", Message: "review this"},
	}, 80, 24)

	rendered := box.Render()
	for _, want := range []string{"Queue Messages", "Message for session-1", "session-2", "review this", "Enter: queue  Esc: list"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("expected render to contain %q, got:\n%s", want, rendered)
		}
	}
}

func TestQueueBoxRenderShowsClaimedHarness(t *testing.T) {
	box := NewQueueBox("group", "Inbox", []queueBoxEntry{
		{NodeID: "group", Name: "Inbox", Message: "review this", ClaimedByID: "child", ClaimedBy: "session-1", ClaimedAt: 10},
	}, 80, 24)
	box.Update(queueSpecial(tea.KeyEscape))

	rendered := box.Render()

	for _, want := range []string{"Inbox", "picked by session-1", "review this", "Enter: edit/open"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("expected render to contain %q, got:\n%s", want, rendered)
		}
	}
}

func queueKey(code rune, text string) tea.KeyPressMsg {
	return tea.KeyPressMsg(tea.Key{Code: code, Text: text})
}

func queueSpecial(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg(tea.Key{Code: code})
}
