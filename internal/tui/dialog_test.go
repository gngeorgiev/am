package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestNewConfirmDialog(t *testing.T) {
	d := NewConfirmDialog("Delete?", "Are you sure?")
	if !d.Active() {
		t.Fatal("expected dialog to be active")
	}
	if d.kind != DialogConfirm {
		t.Fatalf("expected DialogConfirm, got %d", d.kind)
	}
	if d.title != "Delete?" {
		t.Fatalf("expected title 'Delete?', got %q", d.title)
	}
	if d.message != "Are you sure?" {
		t.Fatalf("expected message 'Are you sure?', got %q", d.message)
	}
}

func TestNewInputDialog(t *testing.T) {
	d := NewInputDialog("Rename", "old-name")
	if !d.Active() {
		t.Fatal("expected dialog to be active")
	}
	if d.kind != DialogInput {
		t.Fatalf("expected DialogInput, got %d", d.kind)
	}
	if d.input != "old-name" {
		t.Fatalf("expected input 'old-name', got %q", d.input)
	}
	if d.cursor != len("old-name") {
		t.Fatalf("expected cursor at %d, got %d", len("old-name"), d.cursor)
	}
}

func TestNewInputDialog_Empty(t *testing.T) {
	d := NewInputDialog("Name", "")
	if d.input != "" {
		t.Fatalf("expected empty input, got %q", d.input)
	}
	if d.cursor != 0 {
		t.Fatalf("expected cursor at 0, got %d", d.cursor)
	}
}

func TestDialogActiveNil(t *testing.T) {
	var d *Dialog
	if d.Active() {
		t.Fatal("nil dialog should not be active")
	}
}

func TestDialogActiveInactive(t *testing.T) {
	d := NewConfirmDialog("T", "M")
	d.active = false
	if d.Active() {
		t.Fatal("expected inactive dialog")
	}
}

func TestInsertText(t *testing.T) {
	d := NewInputDialog("Title", "")

	d.InsertText("hello")
	if d.input != "hello" {
		t.Fatalf("expected 'hello', got %q", d.input)
	}
	if d.cursor != 5 {
		t.Fatalf("expected cursor at 5, got %d", d.cursor)
	}
}

func TestInsertText_AtCursor(t *testing.T) {
	d := NewInputDialog("Title", "ac")
	d.cursor = 1 // position between 'a' and 'c'

	d.InsertText("b")
	if d.input != "abc" {
		t.Fatalf("expected 'abc', got %q", d.input)
	}
	if d.cursor != 2 {
		t.Fatalf("expected cursor at 2, got %d", d.cursor)
	}
}

func TestInsertText_StripsNewlines(t *testing.T) {
	d := NewInputDialog("Title", "")

	d.InsertText("line1\nline2\r\nline3")
	if d.input != "line1 line2 line3" {
		t.Fatalf("expected newlines stripped, got %q", d.input)
	}
}

func TestInsertText_ConfirmDialogNoop(t *testing.T) {
	d := NewConfirmDialog("Title", "Msg")
	d.InsertText("text")
	// Confirm dialog has no input field — should be a no-op
	if d.input != "" {
		t.Fatalf("expected empty input on confirm dialog, got %q", d.input)
	}
}

func TestInsertText_MultipleInserts(t *testing.T) {
	d := NewInputDialog("Title", "")
	d.InsertText("hello")
	d.InsertText(" world")
	if d.input != "hello world" {
		t.Fatalf("expected 'hello world', got %q", d.input)
	}
}

// makeKeyPress creates a tea.KeyPressMsg for testing.
func makeKeyPress(code rune, text string, mod tea.KeyMod) tea.KeyPressMsg {
	return tea.KeyPressMsg(tea.Key{
		Code: code,
		Text: text,
		Mod:  mod,
	})
}

func TestDialogConfirmYes(t *testing.T) {
	d := NewConfirmDialog("Delete?", "Sure?")

	cmd := d.Update(makeKeyPress('y', "y", 0))
	if d.Active() {
		t.Fatal("dialog should be inactive after 'y'")
	}
	if cmd == nil {
		t.Fatal("expected cmd from confirm")
	}
	msg := cmd()
	result, ok := msg.(dialogResultMsg)
	if !ok {
		t.Fatalf("expected dialogResultMsg, got %T", msg)
	}
	if !result.Confirmed {
		t.Fatal("expected Confirmed=true")
	}
	if result.Kind != DialogConfirm {
		t.Fatalf("expected DialogConfirm kind")
	}
}

func TestDialogConfirmNo(t *testing.T) {
	d := NewConfirmDialog("Delete?", "Sure?")

	cmd := d.Update(makeKeyPress('n', "n", 0))
	if d.Active() {
		t.Fatal("dialog should be inactive after 'n'")
	}
	if cmd == nil {
		t.Fatal("expected cmd from cancel")
	}
	msg := cmd()
	result, ok := msg.(dialogResultMsg)
	if !ok {
		t.Fatalf("expected dialogResultMsg, got %T", msg)
	}
	if result.Confirmed {
		t.Fatal("expected Confirmed=false")
	}
}

func TestDialogConfirmEnter(t *testing.T) {
	d := NewConfirmDialog("Delete?", "Sure?")

	cmd := d.Update(makeKeyPress(tea.KeyEnter, "", 0))
	if d.Active() {
		t.Fatal("dialog should be inactive after enter")
	}
	msg := cmd()
	result := msg.(dialogResultMsg)
	if !result.Confirmed {
		t.Fatal("expected enter to confirm")
	}
}

func TestDialogInputEnter(t *testing.T) {
	d := NewInputDialog("Name", "test-value")

	cmd := d.Update(makeKeyPress(tea.KeyEnter, "", 0))
	if d.Active() {
		t.Fatal("dialog should be inactive after enter")
	}
	if cmd == nil {
		t.Fatal("expected cmd")
	}
	msg := cmd()
	result := msg.(dialogResultMsg)
	if !result.Confirmed {
		t.Fatal("expected Confirmed=true")
	}
	if result.Input != "test-value" {
		t.Fatalf("expected input 'test-value', got %q", result.Input)
	}
}

func TestDialogInputEscape(t *testing.T) {
	d := NewInputDialog("Name", "test")

	cmd := d.Update(makeKeyPress(tea.KeyEscape, "", 0))
	if d.Active() {
		t.Fatal("dialog should be inactive after escape")
	}
	msg := cmd()
	result := msg.(dialogResultMsg)
	if result.Confirmed {
		t.Fatal("expected Confirmed=false on escape")
	}
}

func TestDialogInputBackspace(t *testing.T) {
	d := NewInputDialog("Name", "abc")
	// cursor is at end (3)

	d.Update(makeKeyPress(tea.KeyBackspace, "", 0))
	if d.input != "ab" {
		t.Fatalf("expected 'ab' after backspace, got %q", d.input)
	}
	if d.cursor != 2 {
		t.Fatalf("expected cursor at 2, got %d", d.cursor)
	}
}

func TestDialogInputBackspace_AtStart(t *testing.T) {
	d := NewInputDialog("Name", "abc")
	d.cursor = 0

	d.Update(makeKeyPress(tea.KeyBackspace, "", 0))
	if d.input != "abc" {
		t.Fatalf("expected 'abc' unchanged, got %q", d.input)
	}
	if d.cursor != 0 {
		t.Fatalf("expected cursor at 0, got %d", d.cursor)
	}
}

func TestDialogInputLeftRight(t *testing.T) {
	d := NewInputDialog("Name", "abc")
	// cursor starts at 3

	d.Update(makeKeyPress(tea.KeyLeft, "", 0))
	if d.cursor != 2 {
		t.Fatalf("expected cursor at 2 after left, got %d", d.cursor)
	}

	d.Update(makeKeyPress(tea.KeyLeft, "", 0))
	if d.cursor != 1 {
		t.Fatalf("expected cursor at 1 after second left, got %d", d.cursor)
	}

	d.Update(makeKeyPress(tea.KeyRight, "", 0))
	if d.cursor != 2 {
		t.Fatalf("expected cursor at 2 after right, got %d", d.cursor)
	}
}

func TestDialogInputLeft_AtStart(t *testing.T) {
	d := NewInputDialog("Name", "abc")
	d.cursor = 0

	d.Update(makeKeyPress(tea.KeyLeft, "", 0))
	if d.cursor != 0 {
		t.Fatalf("expected cursor at 0, got %d", d.cursor)
	}
}

func TestDialogInputRight_AtEnd(t *testing.T) {
	d := NewInputDialog("Name", "abc")
	// cursor at 3 (end)

	d.Update(makeKeyPress(tea.KeyRight, "", 0))
	if d.cursor != 3 {
		t.Fatalf("expected cursor at 3, got %d", d.cursor)
	}
}

func TestDialogInputSpace(t *testing.T) {
	d := NewInputDialog("Name", "")
	d.Update(makeKeyPress(0, "a", 0))
	d.Update(makeKeyPress(0, "b", 0))

	d.Update(makeKeyPress(tea.KeySpace, "", 0))
	if d.input != "ab " {
		t.Fatalf("expected 'ab ', got %q", d.input)
	}
	if d.cursor != 3 {
		t.Fatalf("expected cursor at 3, got %d", d.cursor)
	}
}

func TestDialogInputCharacterTyping(t *testing.T) {
	d := NewInputDialog("Name", "")

	// Type characters
	d.Update(makeKeyPress('h', "h", 0))
	d.Update(makeKeyPress('i', "i", 0))

	if d.input != "hi" {
		t.Fatalf("expected 'hi', got %q", d.input)
	}
	if d.cursor != 2 {
		t.Fatalf("expected cursor at 2, got %d", d.cursor)
	}
}

func TestDialogRender_Inactive(t *testing.T) {
	d := NewConfirmDialog("Title", "Msg")
	d.active = false
	if out := d.Render(); out != "" {
		t.Fatalf("expected empty render for inactive dialog, got %q", out)
	}
}

func TestDialogRender_Confirm(t *testing.T) {
	d := NewConfirmDialog("Title", "Msg")
	d.SetWidth(60)
	out := d.Render()
	if out == "" {
		t.Fatal("expected non-empty render")
	}
}

func TestDialogRender_Input(t *testing.T) {
	d := NewInputDialog("Enter name", "default")
	d.SetWidth(60)
	out := d.Render()
	if out == "" {
		t.Fatal("expected non-empty render")
	}
}

func TestDialogSetWidth(t *testing.T) {
	d := NewConfirmDialog("T", "M")
	d.SetWidth(100)
	if d.width != 100 {
		t.Fatalf("expected width 100, got %d", d.width)
	}
}

func TestDialogRender_NarrowWidth(t *testing.T) {
	d := NewConfirmDialog("T", "M")
	d.SetWidth(25) // narrower than default 50
	out := d.Render()
	if out == "" {
		t.Fatal("expected non-empty render even at narrow width")
	}
}

func TestDialogRender_VeryNarrowWidth(t *testing.T) {
	d := NewConfirmDialog("T", "M")
	d.SetWidth(10) // triggers the w < 20 guard
	out := d.Render()
	if out == "" {
		t.Fatal("expected non-empty render at very narrow width")
	}
}

// --- DialogSelect tests ---

func TestNewSelectDialog(t *testing.T) {
	d := NewSelectDialog("Pick", []string{"a", "b", "c"})
	if !d.Active() {
		t.Fatal("expected active")
	}
	if d.kind != DialogSelect {
		t.Fatalf("expected DialogSelect, got %d", d.kind)
	}
	if len(d.options) != 3 {
		t.Fatalf("expected 3 options, got %d", len(d.options))
	}
	if len(d.filtered) != 3 {
		t.Fatalf("expected 3 filtered, got %d", len(d.filtered))
	}
	if d.selected != 0 {
		t.Fatalf("expected selected=0, got %d", d.selected)
	}
}

func TestDialogSelect_Navigation(t *testing.T) {
	d := NewSelectDialog("Pick", []string{"a", "b", "c"})

	// Move down
	d.Update(makeKeyPress('j', "j", 0))
	if d.selected != 1 {
		t.Fatalf("expected selected=1 after j, got %d", d.selected)
	}

	// Move down again
	d.Update(makeKeyPress('j', "j", 0))
	if d.selected != 2 {
		t.Fatalf("expected selected=2 after second j, got %d", d.selected)
	}

	// Can't go past end
	d.Update(makeKeyPress('j', "j", 0))
	if d.selected != 2 {
		t.Fatalf("expected selected=2 (clamped), got %d", d.selected)
	}

	// Move up
	d.Update(makeKeyPress('k', "k", 0))
	if d.selected != 1 {
		t.Fatalf("expected selected=1 after k, got %d", d.selected)
	}
}

func TestDialogSelect_Enter(t *testing.T) {
	d := NewSelectDialog("Pick", []string{"alpha", "beta"})
	d.Update(makeKeyPress('j', "j", 0)) // select "beta"

	cmd := d.Update(makeKeyPress(tea.KeyEnter, "", 0))
	if d.Active() {
		t.Fatal("expected inactive after enter")
	}
	msg := cmd()
	result := msg.(dialogResultMsg)
	if !result.Confirmed {
		t.Fatal("expected confirmed")
	}
	if result.Input != "beta" {
		t.Fatalf("expected 'beta', got %q", result.Input)
	}
	if result.SelectedIdx != 1 {
		t.Fatalf("expected SelectedIdx=1, got %d", result.SelectedIdx)
	}
}

func TestDialogSelect_Escape(t *testing.T) {
	d := NewSelectDialog("Pick", []string{"a"})
	cmd := d.Update(makeKeyPress(tea.KeyEscape, "", 0))
	if d.Active() {
		t.Fatal("expected inactive after escape")
	}
	msg := cmd()
	result := msg.(dialogResultMsg)
	if result.Confirmed {
		t.Fatal("expected not confirmed")
	}
}

func TestDialogSelect_FilterASCII(t *testing.T) {
	d := NewSelectDialog("Pick", []string{"apple", "banana", "cherry"})

	// Type "an" to filter
	d.Update(makeKeyPress('a', "a", 0))
	d.Update(makeKeyPress('n', "n", 0))

	if d.filter != "an" {
		t.Fatalf("expected filter 'an', got %q", d.filter)
	}
	if len(d.filtered) != 1 {
		t.Fatalf("expected 1 filtered result, got %d", len(d.filtered))
	}
	if d.SelectedOption() != "banana" {
		t.Fatalf("expected 'banana', got %q", d.SelectedOption())
	}
}

func TestDialogSelect_FilterBackspace(t *testing.T) {
	d := NewSelectDialog("Pick", []string{"apple", "banana"})

	d.Update(makeKeyPress('b', "b", 0)) // filter="b" → banana
	if len(d.filtered) != 1 {
		t.Fatalf("expected 1 match, got %d", len(d.filtered))
	}

	d.Update(makeKeyPress(tea.KeyBackspace, "", 0)) // filter="" → all
	if len(d.filtered) != 2 {
		t.Fatalf("expected 2 matches after backspace, got %d", len(d.filtered))
	}
}

func TestDialogSelect_FilterMultiByteBackspace(t *testing.T) {
	d := NewSelectDialog("Pick", []string{"café", "test"})

	// Type "caf" then "é" — but "é" is multi-byte and len([]rune("é"))==1
	d.Update(makeKeyPress('c', "c", 0))
	d.Update(makeKeyPress('a', "a", 0))
	d.Update(makeKeyPress('f', "f", 0))

	if d.filter != "caf" {
		t.Fatalf("expected filter 'caf', got %q", d.filter)
	}

	// Backspace should remove one rune 'f', not a byte
	d.Update(makeKeyPress(tea.KeyBackspace, "", 0))
	if d.filter != "ca" {
		t.Fatalf("expected filter 'ca' after backspace, got %q", d.filter)
	}
}

func TestDialogSelect_FilterNoMatches(t *testing.T) {
	d := NewSelectDialog("Pick", []string{"apple", "banana"})

	d.Update(makeKeyPress('z', "z", 0))
	if len(d.filtered) != 0 {
		t.Fatalf("expected 0 matches, got %d", len(d.filtered))
	}
	if d.SelectedOriginalIdx() != -1 {
		t.Fatalf("expected SelectedOriginalIdx=-1, got %d", d.SelectedOriginalIdx())
	}
}

func TestDialogSelect_SelectedOriginalIdx(t *testing.T) {
	d := NewSelectDialog("Pick", []string{"apple", "banana", "cherry"})

	// Filter to "an" → only "banana" (original index 1)
	d.Update(makeKeyPress('a', "a", 0))
	d.Update(makeKeyPress('n', "n", 0))

	if d.SelectedOriginalIdx() != 1 {
		t.Fatalf("expected original index 1 (banana), got %d", d.SelectedOriginalIdx())
	}
}

func TestDialogSelect_Render(t *testing.T) {
	d := NewSelectDialog("Pick one", []string{"a", "b"})
	d.SetWidth(80)
	out := d.Render()
	if out == "" {
		t.Fatal("expected non-empty render")
	}
}

func TestDialogSelect_RenderTruncatesLongOptions(t *testing.T) {
	longOpt := "this is a very long option that should be truncated to fit the dialog width"
	d := NewSelectDialog("Pick", []string{longOpt})
	d.SetWidth(40)
	out := d.Render()
	if out == "" {
		t.Fatal("expected non-empty render")
	}
	// The output should contain the ellipsis character
	if !strings.Contains(out, "…") {
		t.Error("expected truncated option to contain ellipsis")
	}
}

func TestDialogSelect_EmptyOptions(t *testing.T) {
	d := NewSelectDialog("Pick", []string{})
	if d.SelectedOriginalIdx() != -1 {
		t.Fatalf("expected -1, got %d", d.SelectedOriginalIdx())
	}
	out := d.Render()
	if out == "" {
		t.Fatal("expected non-empty render even with no options")
	}
}

func TestNewInputSelectDialog(t *testing.T) {
	d := NewInputSelectDialog("Branch", "main", []string{"main", "develop", "feature-x"})
	if d.kind != DialogInputSelect {
		t.Fatalf("expected DialogInputSelect, got %d", d.kind)
	}
	if d.input != "main" {
		t.Fatalf("expected input 'main', got %q", d.input)
	}
	if len(d.options) != 3 {
		t.Fatalf("expected 3 options, got %d", len(d.options))
	}
	if !d.selectAll {
		t.Fatal("expected selectAll=true for non-empty default")
	}
}

func TestInputSelectDialog_TypeFilters(t *testing.T) {
	d := NewInputSelectDialog("Branch", "", []string{"main", "develop", "feature-x"})

	// Type "dev" — should filter to "develop".
	d.Update(tea.KeyPressMsg{Code: 'd'})
	d.Update(tea.KeyPressMsg{Code: 'e'})
	d.Update(tea.KeyPressMsg{Code: 'v'})

	if d.input != "dev" {
		t.Fatalf("expected input 'dev', got %q", d.input)
	}
	if len(d.filtered) != 1 {
		t.Fatalf("expected 1 filtered option, got %d", len(d.filtered))
	}
	if d.options[d.filtered[0]] != "develop" {
		t.Fatalf("expected filtered option 'develop', got %q", d.options[d.filtered[0]])
	}
}

func TestInputSelectDialog_EnterSelectsHighlighted(t *testing.T) {
	d := NewInputSelectDialog("Branch", "", []string{"main", "develop"})

	// Type "m" — filters to "main".
	d.Update(tea.KeyPressMsg{Code: 'm'})
	cmd := d.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected command from enter")
	}
	msg := cmd().(dialogResultMsg)
	if !msg.Confirmed {
		t.Fatal("expected confirmed")
	}
	// "main" is the highlighted match.
	if msg.Input != "main" {
		t.Fatalf("expected 'main', got %q", msg.Input)
	}
}

func TestInputSelectDialog_EnterCreatesNew(t *testing.T) {
	d := NewInputSelectDialog("Branch", "", []string{"main", "develop"})

	// Type "newbranch" — no match.
	for _, ch := range "newbranch" {
		d.Update(tea.KeyPressMsg{Code: ch})
	}
	cmd := d.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	msg := cmd().(dialogResultMsg)
	if !msg.Confirmed {
		t.Fatal("expected confirmed")
	}
	if msg.Input != "newbranch" {
		t.Fatalf("expected 'newbranch', got %q", msg.Input)
	}
}

func TestInputSelectDialog_Navigation(t *testing.T) {
	d := NewInputSelectDialog("Branch", "", []string{"aaa", "bbb", "ccc"})

	if d.selected != 0 {
		t.Fatalf("expected selected=0, got %d", d.selected)
	}
	d.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if d.selected != 1 {
		t.Fatalf("expected selected=1, got %d", d.selected)
	}
	d.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if d.selected != 0 {
		t.Fatalf("expected selected=0, got %d", d.selected)
	}
}

func TestInputSelectDialog_Escape(t *testing.T) {
	d := NewInputSelectDialog("Branch", "", []string{"main"})
	cmd := d.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if cmd == nil {
		t.Fatal("expected command from escape")
	}
	msg := cmd().(dialogResultMsg)
	if msg.Confirmed {
		t.Fatal("expected not confirmed on escape")
	}
}

func TestInputSelectDialog_Backspace(t *testing.T) {
	d := NewInputSelectDialog("Branch", "", []string{"main", "develop"})

	// Type "dev" then backspace — should show "de" and refilter.
	d.Update(tea.KeyPressMsg{Code: 'd'})
	d.Update(tea.KeyPressMsg{Code: 'e'})
	d.Update(tea.KeyPressMsg{Code: 'v'})
	d.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})

	if d.input != "de" {
		t.Fatalf("expected input 'de', got %q", d.input)
	}
	// "de" matches "develop"
	if len(d.filtered) != 1 {
		t.Fatalf("expected 1 filtered after backspace, got %d", len(d.filtered))
	}
}

func TestInputSelectDialog_Render(t *testing.T) {
	d := NewInputSelectDialog("Branch", "", []string{"main", "develop"})
	d.SetWidth(80)
	out := d.Render()
	if !strings.Contains(out, "Branch") {
		t.Error("expected title in render")
	}
	if !strings.Contains(out, "main") {
		t.Error("expected 'main' option in render")
	}
	if !strings.Contains(out, "develop") {
		t.Error("expected 'develop' option in render")
	}
	if !strings.Contains(out, "↑/↓") {
		t.Error("expected navigation hint in render")
	}
}

func TestInputSelectDialog_SelectAllReplace(t *testing.T) {
	d := NewInputSelectDialog("Branch", "main", []string{"main", "develop"})

	// First keystroke should replace the entire default value.
	d.Update(tea.KeyPressMsg{Code: 'f'})
	if d.input != "f" {
		t.Fatalf("expected input 'f' after selectAll replace, got %q", d.input)
	}
	if d.selectAll {
		t.Fatal("expected selectAll=false after first keystroke")
	}
}

// TestInputSelectDialog_PartialMatchNoNavigate verifies that typing a partial
// match and pressing Enter WITHOUT navigating (no down/up arrow) returns the
// raw input text, not the highlighted option, when multiple options match.
func TestInputSelectDialog_PartialMatchNoNavigate(t *testing.T) {
	d := NewInputSelectDialog("Branch", "", []string{"feature-a", "feature-b", "main"})

	// Type "feature" which matches both feature-a and feature-b.
	for _, ch := range "feature" {
		d.Update(tea.KeyPressMsg{Code: ch})
	}

	if len(d.filtered) != 2 {
		t.Fatalf("expected 2 filtered options, got %d", len(d.filtered))
	}
	if d.userNavigated {
		t.Fatal("expected userNavigated=false before any arrow keys")
	}

	// Press Enter without navigating. Should return raw input "feature".
	cmd := d.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected command from enter")
	}
	msg := cmd().(dialogResultMsg)
	if !msg.Confirmed {
		t.Fatal("expected confirmed")
	}
	if msg.Input != "feature" {
		t.Fatalf("expected raw input 'feature' (no navigation), got %q", msg.Input)
	}
}

// TestInputSelectDialog_PartialMatchWithNavigate verifies that typing a
// partial match then pressing Down arrow and Enter returns the highlighted
// option, not the raw input text.
func TestInputSelectDialog_PartialMatchWithNavigate(t *testing.T) {
	d := NewInputSelectDialog("Branch", "", []string{"feature-a", "feature-b", "main"})

	// Type "feature" which matches both feature-a and feature-b.
	for _, ch := range "feature" {
		d.Update(tea.KeyPressMsg{Code: ch})
	}

	if len(d.filtered) != 2 {
		t.Fatalf("expected 2 filtered options, got %d", len(d.filtered))
	}

	// Navigate down to highlight "feature-b".
	d.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if !d.userNavigated {
		t.Fatal("expected userNavigated=true after down arrow")
	}
	if d.selected != 1 {
		t.Fatalf("expected selected=1, got %d", d.selected)
	}

	cmd := d.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	msg := cmd().(dialogResultMsg)
	if !msg.Confirmed {
		t.Fatal("expected confirmed")
	}
	if msg.Input != "feature-b" {
		t.Fatalf("expected highlighted 'feature-b' (navigated), got %q", msg.Input)
	}
}

// TestInputSelectDialog_SingleMatchNoNavigate verifies that when typing
// narrows to exactly one match, Enter returns that match even without
// navigation (the code special-cases len(filtered)==1).
func TestInputSelectDialog_SingleMatchNoNavigate(t *testing.T) {
	d := NewInputSelectDialog("Branch", "", []string{"feature-a", "feature-b", "main"})

	// Type "main" which matches exactly one option.
	for _, ch := range "main" {
		d.Update(tea.KeyPressMsg{Code: ch})
	}

	if len(d.filtered) != 1 {
		t.Fatalf("expected 1 filtered option, got %d", len(d.filtered))
	}
	if d.userNavigated {
		t.Fatal("expected userNavigated=false")
	}

	cmd := d.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	msg := cmd().(dialogResultMsg)
	if msg.Input != "main" {
		t.Fatalf("expected 'main' (single match), got %q", msg.Input)
	}
}

// TestInputSelectDialog_NoMatchReturnsRawInput verifies that when no options
// match the typed text, Enter returns the raw input.
func TestInputSelectDialog_NoMatchReturnsRawInput(t *testing.T) {
	d := NewInputSelectDialog("Branch", "", []string{"main", "develop"})

	for _, ch := range "newbranch" {
		d.Update(tea.KeyPressMsg{Code: ch})
	}

	if len(d.filtered) != 0 {
		t.Fatalf("expected 0 filtered options, got %d", len(d.filtered))
	}

	cmd := d.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	msg := cmd().(dialogResultMsg)
	if msg.Input != "newbranch" {
		t.Fatalf("expected 'newbranch', got %q", msg.Input)
	}
}

// TestInputSelectDialog_UpSetsUserNavigated verifies that pressing Up also
// sets the userNavigated flag.
func TestInputSelectDialog_UpSetsUserNavigated(t *testing.T) {
	d := NewInputSelectDialog("Branch", "", []string{"aaa", "bbb", "ccc"})

	// Move down first, then up.
	d.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	d.Update(tea.KeyPressMsg{Code: tea.KeyUp})

	if !d.userNavigated {
		t.Fatal("expected userNavigated=true after up arrow")
	}
	if d.selected != 0 {
		t.Fatalf("expected selected=0, got %d", d.selected)
	}
}

// TestInputSelectDialog_NavigateThenEnterReturnsHighlighted verifies the
// full flow: type nothing, just navigate and press Enter.
func TestInputSelectDialog_NavigateThenEnterReturnsHighlighted(t *testing.T) {
	d := NewInputSelectDialog("Branch", "", []string{"alpha", "beta", "gamma"})

	d.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // select "beta"
	d.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // select "gamma"

	cmd := d.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	msg := cmd().(dialogResultMsg)
	if msg.Input != "gamma" {
		t.Fatalf("expected 'gamma' after navigating, got %q", msg.Input)
	}
}
