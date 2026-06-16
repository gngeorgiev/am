package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/model"
)

func TestCommandPaletteFiltersByTitleActionAndKey(t *testing.T) {
	cfg := config.DefaultConfig()
	p := NewCommandPalette(&cfg.Keys, 80, 30)

	sendPaletteKey(p, "group")

	if len(p.filtered) == 0 {
		t.Fatal("expected group query to match commands")
	}
	for _, idx := range p.filtered {
		entry := p.entries[idx]
		if !commandPaletteMatches(entry, "group") {
			t.Fatalf("filtered entry should match group: %#v", entry)
		}
	}

	p = NewCommandPalette(&cfg.Keys, 80, 30)
	sendPaletteKey(p, "ctrl+p")
	if len(p.filtered) != 1 || p.entries[p.filtered[0]].Action != config.ActionCommandPalette {
		t.Fatalf("expected ctrl+p to find command palette action, got %#v", p.filtered)
	}

	p = NewCommandPalette(&cfg.Keys, 80, 30)
	sendPaletteKey(p, "new_group")
	if len(p.filtered) != 1 || p.entries[p.filtered[0]].Action != config.ActionNewGroup {
		t.Fatalf("expected action id search to find new_group, got %#v", p.filtered)
	}
}

func TestCommandPaletteEnterRunsHighlightedAction(t *testing.T) {
	cfg := config.DefaultConfig()
	p := NewCommandPalette(&cfg.Keys, 80, 30)
	sendPaletteKey(p, "pin")

	cmd := p.Update(keyMsg("enter"))
	if cmd == nil {
		t.Fatal("expected enter to return result command")
	}
	msg := cmd().(commandPaletteResultMsg)
	if !msg.Confirmed || msg.Action != config.ActionTogglePin {
		t.Fatalf("expected toggle_pin result, got %#v", msg)
	}
	if p.Active() {
		t.Fatal("expected palette to close after enter")
	}
}

func TestCommandPaletteEscapeCancels(t *testing.T) {
	cfg := config.DefaultConfig()
	p := NewCommandPalette(&cfg.Keys, 80, 30)

	cmd := p.Update(keyMsg("escape"))
	if cmd == nil {
		t.Fatal("expected escape to return result command")
	}
	msg := cmd().(commandPaletteResultMsg)
	if msg.Confirmed || msg.Action != "" {
		t.Fatalf("expected canceled result, got %#v", msg)
	}
	if p.Active() {
		t.Fatal("expected palette to close after escape")
	}
}

func TestCommandPaletteNavigationSelectsSecondMatch(t *testing.T) {
	cfg := config.DefaultConfig()
	p := NewCommandPalette(&cfg.Keys, 80, 30)
	sendPaletteKey(p, "session")

	if len(p.filtered) < 2 {
		t.Fatalf("expected multiple session matches, got %d", len(p.filtered))
	}
	want := p.entries[p.filtered[1]].Action
	p.Update(keyMsg("down"))
	cmd := p.Update(keyMsg("enter"))

	msg := cmd().(commandPaletteResultMsg)
	if msg.Action != want {
		t.Fatalf("expected second filtered action %q, got %q", want, msg.Action)
	}
}

func TestAppCommandPaletteExecutesAction(t *testing.T) {
	cfg := config.DefaultConfig()
	tree := model.NewTree(t.TempDir())
	app := NewApp(tree, nil, cfg, &NoopSessionManager{})
	app.width = 100
	app.height = 30
	app.recalculateLayout()

	app.executeAction(config.ActionCommandPalette)
	if !app.commandPaletteActive() {
		t.Fatal("expected command palette to open")
	}
	sendPaletteKey(app.palette, "new group")
	modelAfter, cmd := app.Update(keyMsg("enter"))
	app = modelAfter.(*App)
	if cmd == nil {
		t.Fatal("expected palette enter to emit command")
	}
	modelAfter, cmd = app.Update(cmd())
	app = modelAfter.(*App)
	if cmd != nil {
		t.Fatal("expected new group action to open dialog without command")
	}
	if app.commandPaletteActive() {
		t.Fatal("expected palette to close")
	}
	if app.dialog == nil || !app.dialog.Active() || app.dialog.title != "New group" {
		t.Fatalf("expected New group dialog, got %#v", app.dialog)
	}
}

func TestAppCommandPaletteUsesReloadedKeyBindings(t *testing.T) {
	cfg := config.DefaultConfig()
	app := NewApp(model.NewTree(t.TempDir()), nil, cfg, &NoopSessionManager{})
	app.width = 100
	app.height = 30
	app.recalculateLayout()
	app.executeAction(config.ActionCommandPalette)

	next := config.DefaultConfig()
	next.Keys.Bindings[string(config.ActionCommandPalette)] = "ctrl+o"
	app.applyConfig(next)

	out := app.palette.Render()
	if !strings.Contains(out, "ctrl+o") {
		t.Fatalf("expected palette to render reloaded ctrl+o binding, got: %s", out)
	}
	if strings.Contains(out, "ctrl+p") {
		t.Fatalf("expected old ctrl+p binding to be replaced, got: %s", out)
	}
}

func sendPaletteKey(p *CommandPalette, text string) {
	for _, r := range text {
		if r == ' ' {
			p.Update(keyMsg("space"))
			continue
		}
		p.Update(tea.KeyPressMsg{Code: r})
	}
}

func keyMsg(key string) tea.KeyPressMsg {
	switch key {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "escape":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "space":
		return tea.KeyPressMsg{Code: ' '}
	default:
		runes := []rune(key)
		if len(runes) == 1 {
			return tea.KeyPressMsg{Code: runes[0]}
		}
		return tea.KeyPressMsg{Text: key}
	}
}
