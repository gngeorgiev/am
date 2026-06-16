package tui

import (
	"strings"
	"testing"

	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/model"
)

func testConfig() *config.Config {
	return config.DefaultConfig()
}

func TestStatusBarNormalMode(t *testing.T) {
	cfg := testConfig()
	sb := NewStatusBar(cfg)
	sb.SetWidth(120)

	node := &model.TreeNode{
		ID:        "abc123",
		Name:      "my-session",
		SessionID: "uuid-1234",
		WorkDir:   "/tmp/test",
	}

	result := sb.Render(ModeNormal, node, "ctrl+space", false)

	if !strings.Contains(result, "my-session") {
		t.Errorf("expected session name in output, got: %s", result)
	}
	if !strings.Contains(result, "nav") {
		t.Errorf("expected 'nav' hint in normal mode, got: %s", result)
	}
	for _, want := range []string{"q:queue", "g:group", "P:pin", "a:attention", "u:read", "R:restore", "S:stop", "t:tree", "ctrl+p:cmds"} {
		if !strings.Contains(result, want) {
			t.Errorf("expected expanded normal hint %q, got: %s", want, result)
		}
	}
}

func TestStatusBarInsertMode(t *testing.T) {
	cfg := testConfig()
	sb := NewStatusBar(cfg)
	sb.SetWidth(120)

	node := &model.TreeNode{
		ID:   "abc123",
		Name: "my-session",
	}

	result := sb.Render(ModeInsert, node, "ctrl+space", false)

	if !strings.Contains(result, "my-session") {
		t.Errorf("expected session name in insert mode, got: %s", result)
	}
	if !strings.Contains(result, "detach") {
		t.Errorf("expected 'detach' hint in insert mode, got: %s", result)
	}
	if !strings.Contains(result, "q:queue") {
		t.Errorf("expected queue hint in insert mode, got: %s", result)
	}
}

func TestStatusBarPrefixMode(t *testing.T) {
	cfg := testConfig()
	sb := NewStatusBar(cfg)
	sb.SetWidth(120)

	node := &model.TreeNode{
		ID:   "abc123",
		Name: "my-session",
	}

	result := sb.Render(ModePrefix, node, "ctrl+space", false)

	if !strings.Contains(result, "new") {
		t.Errorf("expected 'new' shortcut in prefix mode, got: %s", result)
	}
	if !strings.Contains(result, "fork") {
		t.Errorf("expected 'fork' shortcut in prefix mode, got: %s", result)
	}
	if !strings.Contains(result, "quit") {
		t.Errorf("expected 'quit' shortcut in prefix mode, got: %s", result)
	}
	for _, want := range []string{"C:root", "q:queue", "g:group", "m:move", "P:pin", "R:restore", "A:restore-all", "S:stop"} {
		if !strings.Contains(result, want) {
			t.Errorf("expected expanded prefix hint %q, got: %s", want, result)
		}
	}
}

func TestStatusBarKeyExpansion(t *testing.T) {
	cfg := testConfig()
	sb := NewStatusBar(cfg)
	sb.SetWidth(200)

	// Override template to test expansion explicitly
	cfg.Style.StatusBar.Normal = "{key:new_session} {bind:quit} {key:bogus}"

	node := &model.TreeNode{ID: "x", Name: "test"}
	result := sb.Render(ModeNormal, node, "ctrl+space", false)

	// {key:new_session} should expand to "c"
	if !strings.Contains(result, "c") {
		t.Errorf("expected 'c' from key expansion, got: %s", result)
	}
	// {bind:quit} should expand to "ctrl+space → Q"
	if !strings.Contains(result, "ctrl+space → Q") {
		t.Errorf("expected 'ctrl+space → Q' from bind expansion, got: %s", result)
	}
}

func TestStatusBarVariableExpansion(t *testing.T) {
	cfg := testConfig()
	cfg.Style.StatusBar.Normal = "{mode} | {name} | {id} | {prefix}"
	sb := NewStatusBar(cfg)
	sb.SetWidth(200)

	node := &model.TreeNode{
		ID:   "node42",
		Name: "test-session",
	}

	result := sb.Render(ModeNormal, node, "ctrl+b", false)

	if !strings.Contains(result, "NORMAL") {
		t.Errorf("expected NORMAL mode, got: %s", result)
	}
	if !strings.Contains(result, "test-session") {
		t.Errorf("expected session name, got: %s", result)
	}
	if !strings.Contains(result, "node42") {
		t.Errorf("expected node ID, got: %s", result)
	}
	if !strings.Contains(result, "ctrl+b") {
		t.Errorf("expected prefix key, got: %s", result)
	}
}

func TestStatusBarNoActiveNode(t *testing.T) {
	cfg := testConfig()
	sb := NewStatusBar(cfg)
	sb.SetWidth(120)

	// nil node should not panic
	result := sb.Render(ModeNormal, nil, "ctrl+space", false)
	if result == "" {
		t.Error("expected non-empty status bar even with nil node")
	}
}

func TestStatusBarRootNode(t *testing.T) {
	cfg := testConfig()
	cfg.Style.StatusBar.Normal = "name={name} id={id}"
	sb := NewStatusBar(cfg)
	sb.SetWidth(120)

	node := &model.TreeNode{
		ID:     "root",
		Name:   "Root",
		IsRoot: true,
	}

	result := sb.Render(ModeNormal, node, "ctrl+space", false)

	// Root node should show empty name/id
	if strings.Contains(result, "Root") {
		t.Errorf("root node name should not appear in status bar, got: %s", result)
	}
}
