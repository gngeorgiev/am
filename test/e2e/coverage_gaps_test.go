package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gngeorgiev/am/internal/daemon"
	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/state"
)

func TestDaemonConfigReloadUpdatesNewSessionHarness(t *testing.T) {
	t.Parallel()
	RequireTmux(t)
	binary := RequireBinary(t)

	absBinary, _ := filepath.Abs(binary)
	projectDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	agentA := writeMarkerAgent(t, configDir, "am-e2e-agent-a", "AM_E2E_AGENT_A_READY", "")
	agentB := writeMarkerAgent(t, configDir, "am-e2e-agent-b", "AM_E2E_AGENT_B_READY", "")
	writeHarnessConfig(t, configDir, agentA)

	sess := NewTmuxSession(t, "am-harness-reload", envPrefix(configDir)+absBinary, projectDir)
	defer sess.Kill()

	if !sess.WaitForContent("NORMAL", 5*time.Second) {
		t.Fatalf("TUI did not render before harness reload, got:\n%s", sess.CapturePane())
	}

	writeHarnessConfig(t, configDir, agentB)
	time.Sleep(2 * time.Second)

	sess.SendKeys("c")
	if !sess.WaitForContent("AM_E2E_AGENT_B_READY", 5*time.Second) {
		t.Fatalf("expected new session to use reloaded harness command, got:\n%s", sess.CapturePane())
	}
	if content := sess.CapturePane(); strings.Contains(content, "AM_E2E_AGENT_A_READY") {
		t.Fatalf("expected reloaded harness to replace old command, got:\n%s", content)
	}
}

func TestInactiveSessionOutputShowsUnreadBadge(t *testing.T) {
	t.Parallel()
	RequireTmux(t)
	binary := RequireBinary(t)

	absBinary, _ := filepath.Abs(binary)
	projectDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	agentPath := writeMarkerAgent(t, configDir, "am-e2e-delayed-agent", "AM_E2E_DELAY_AGENT_READY", "permission required")
	writeHarnessConfig(t, configDir, agentPath)

	sess := NewTmuxSession(t, "am-unread-badge", envPrefix(configDir)+absBinary, projectDir)
	defer sess.Kill()

	if !sess.WaitForContent("NORMAL", 5*time.Second) {
		t.Fatalf("TUI did not render, got:\n%s", sess.CapturePane())
	}
	sess.SendKeys("c")
	if !sess.WaitForContent("AM_E2E_DELAY_AGENT_READY", 5*time.Second) {
		t.Fatalf("first agent did not start, got:\n%s", sess.CapturePane())
	}
	sess.SendSpecialKey("C-Space")
	if !sess.WaitForContent("NORMAL", 3*time.Second) {
		t.Fatalf("expected normal mode after leaving first session, got:\n%s", sess.CapturePane())
	}
	sess.SendKeys("c")
	if !sess.WaitForContent("session-2", 5*time.Second) {
		t.Fatalf("second session did not appear, got:\n%s", sess.CapturePane())
	}

	if !sess.WaitForContent("◉● session-1", 6*time.Second) {
		t.Fatalf("expected inactive first session to show attention/unread badges, got:\n%s", sess.CapturePane())
	}
}

func TestTypingInIdleSessionDoesNotShowRunningIndicator(t *testing.T) {
	t.Parallel()
	RequireTmux(t)
	binary := RequireBinary(t)

	absBinary, _ := filepath.Abs(binary)
	projectDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	writeShellHarnessConfig(t, configDir)

	sess := NewTmuxSession(t, "am-idle-typing", envPrefix(configDir)+absBinary, projectDir)
	defer sess.Kill()

	if !sess.WaitForContent("NORMAL", 5*time.Second) {
		t.Fatalf("TUI did not render, got:\n%s", sess.CapturePane())
	}
	sess.SendKeys("c")
	if !sess.WaitForContent("INSERT", 5*time.Second) {
		t.Fatalf("expected new shell session to enter insert mode, got:\n%s", sess.CapturePane())
	}
	time.Sleep(3 * time.Second)
	sess.SendKeys("abc")
	time.Sleep(500 * time.Millisecond)

	content := sess.CapturePane()
	if strings.Contains(content, "● session-1") || strings.Contains(content, "▶ running") {
		t.Fatalf("typing into an idle session should not show running indicator, got:\n%s", content)
	}
	if !strings.Contains(content, "◌ idle") {
		t.Fatalf("expected session to remain idle while typing, got:\n%s", content)
	}
}

func TestQueueMessageBoxListsQueuedMessagesAndEscapesInTwoSteps(t *testing.T) {
	t.Parallel()
	RequireTmux(t)
	binary := RequireBinary(t)

	absBinary, _ := filepath.Abs(binary)
	projectDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	agentPath := writeMarkerAgent(t, configDir, "am-e2e-queue-agent", "AM_E2E_QUEUE_AGENT_READY", "")
	writeQueueHoldConfig(t, configDir, agentPath)

	sess := NewTmuxSession(t, "am-queue-box", envPrefix(configDir)+absBinary, projectDir)
	defer sess.Kill()

	if !sess.WaitForContent("NORMAL", 5*time.Second) {
		t.Fatalf("TUI did not render, got:\n%s", sess.CapturePane())
	}
	sess.SendKeys("c")
	if !sess.WaitForContent("AM_E2E_QUEUE_AGENT_READY", 5*time.Second) {
		t.Fatalf("agent did not start, got:\n%s", sess.CapturePane())
	}
	sess.SendSpecialKey("C-Space")
	if !sess.WaitForContent("NORMAL", 3*time.Second) {
		t.Fatalf("expected normal mode before queue flow, got:\n%s", sess.CapturePane())
	}

	sess.SendKeys("q")
	if !sess.WaitForContent("Queue Messages", 3*time.Second) {
		t.Fatalf("queue box did not open, got:\n%s", sess.CapturePane())
	}
	sess.SendKeys("queued draft")
	sess.SendSpecialKey("Enter")
	time.Sleep(500 * time.Millisecond)
	content := sess.CapturePane()
	if strings.Contains(content, "AM_E2E_AGENT_ECHO: queued draft") {
		t.Fatalf("queue_prompt_pattern should hold queued message, got:\n%s", content)
	}
	if !strings.Contains(content, "Queued messages (q to edit)") || !strings.Contains(content, "session-1: queued draft") {
		t.Fatalf("expected bottom queue preview with edit hint, got:\n%s", content)
	}

	sess.SendKeys("q")
	if !sess.WaitForContent("queued draft", 3*time.Second) {
		t.Fatalf("expected queue box to list existing queued message, got:\n%s", sess.CapturePane())
	}
	sess.SendSpecialKey("Escape")
	if !sess.WaitForContent("Enter: edit/open  n/i: new  Esc: close", 3*time.Second) {
		t.Fatalf("expected first escape to focus queued-message list, got:\n%s", sess.CapturePane())
	}
	if content := sess.CapturePane(); !strings.Contains(content, "Queue Messages") {
		t.Fatalf("expected queue box to remain open after first escape, got:\n%s", content)
	}
	sess.SendSpecialKey("Escape")
	time.Sleep(300 * time.Millisecond)
	if content := sess.CapturePane(); strings.Contains(content, "Queue Messages") {
		t.Fatalf("expected second escape to close queue box, got:\n%s", content)
	}
}

func TestGroupQueuedMessageIsClaimedByChildHarness(t *testing.T) {
	t.Parallel()
	RequireTmux(t)
	binary := RequireBinary(t)

	absBinary, _ := filepath.Abs(binary)
	projectDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	agentPath := writeMarkerAgent(t, configDir, "am-e2e-group-queue-agent", "AM_E2E_GROUP_QUEUE_READY ❯", "")
	writeQueueReadyConfig(t, configDir, agentPath, "❯")

	sess := NewTmuxSession(t, "am-group-queue", envPrefix(configDir)+absBinary, projectDir)
	defer sess.Kill()

	if !sess.WaitForContent("NORMAL", 5*time.Second) {
		t.Fatalf("TUI did not render, got:\n%s", sess.CapturePane())
	}
	sess.SendKeys("c")
	if !sess.WaitForContent("AM_E2E_GROUP_QUEUE_READY", 5*time.Second) {
		t.Fatalf("agent did not start, got:\n%s", sess.CapturePane())
	}
	sess.SendSpecialKey("C-Space")
	if !sess.WaitForContent("NORMAL", 3*time.Second) {
		t.Fatalf("expected normal mode before group queue flow, got:\n%s", sess.CapturePane())
	}

	sess.SendKeys("g")
	if !sess.WaitForContent("New group", 3*time.Second) {
		t.Fatalf("new group dialog did not open, got:\n%s", sess.CapturePane())
	}
	sess.SendKeys("Inbox")
	sess.SendSpecialKey("Enter")
	if !sess.WaitForContent("Inbox", 3*time.Second) {
		t.Fatalf("group did not render, got:\n%s", sess.CapturePane())
	}

	sess.SendKeys("k")
	sess.SendKeys("m")
	if !sess.WaitForContent("Move to", 3*time.Second) {
		t.Fatalf("move dialog did not open, got:\n%s", sess.CapturePane())
	}
	sess.SendSpecialKey("Enter")
	time.Sleep(300 * time.Millisecond)
	sess.SendKeys("k")

	sess.SendKeys("q")
	if !sess.WaitForContent("Queue Messages", 3*time.Second) {
		t.Fatalf("group queue box did not open, got:\n%s", sess.CapturePane())
	}
	sess.SendKeys("group queued")
	sess.SendSpecialKey("Enter")
	time.Sleep(500 * time.Millisecond)
	sess.SendKeys("j")
	sess.SendSpecialKey("Enter")
	if !sess.WaitForContent("AM_E2E_AGENT_ECHO: group queued", 5*time.Second) {
		t.Fatalf("expected child harness to receive group queued prompt, got:\n%s", sess.CapturePane())
	}

	sess.SendSpecialKey("C-Space")
	if !sess.WaitForContent("NORMAL", 3*time.Second) {
		t.Fatalf("expected normal mode before opening claim list, got:\n%s", sess.CapturePane())
	}
	sess.SendKeys("k")
	sess.SendKeys("q")
	if !sess.WaitForContent("picked by session-1", 3*time.Second) {
		t.Fatalf("expected group queue list to show claiming harness, got:\n%s", sess.CapturePane())
	}
}

func TestGroupsPinningKeyboardFlowPersists(t *testing.T) {
	t.Parallel()
	RequireTmux(t)
	binary := RequireBinary(t)

	absBinary, _ := filepath.Abs(binary)
	projectDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	agentPath := writeE2EAgent(t, configDir)
	writeE2EAgentConfig(t, configDir, agentPath)

	sess := NewTmuxSession(t, "am-groups-pinning", envPrefix(configDir)+absBinary, projectDir)
	defer sess.Kill()

	if !sess.WaitForContent("NORMAL", 5*time.Second) {
		t.Fatalf("TUI did not render, got:\n%s", sess.CapturePane())
	}
	sess.SendKeys("c")
	if !sess.WaitForContent("AM_E2E_AGENT_READY", 5*time.Second) {
		t.Fatalf("agent did not start, got:\n%s", sess.CapturePane())
	}
	sess.SendSpecialKey("C-Space")
	if !sess.WaitForContent("NORMAL", 3*time.Second) {
		t.Fatalf("expected normal mode before group flow, got:\n%s", sess.CapturePane())
	}

	sess.SendKeys("g")
	if !sess.WaitForContent("New group", 3*time.Second) {
		t.Fatalf("new group dialog did not open, got:\n%s", sess.CapturePane())
	}
	sess.SendKeys("Inbox")
	sess.SendSpecialKey("Enter")
	if !sess.WaitForContent("Inbox", 3*time.Second) {
		t.Fatalf("group did not render, got:\n%s", sess.CapturePane())
	}

	sess.SendKeys("k")
	sess.SendKeys("m")
	if !sess.WaitForContent("Move to", 3*time.Second) {
		t.Fatalf("move dialog did not open, got:\n%s", sess.CapturePane())
	}
	sess.SendSpecialKey("Enter")
	time.Sleep(300 * time.Millisecond)
	sess.SendKeys("P")
	if !sess.WaitForContent("◆ session-1", 3*time.Second) {
		t.Fatalf("pinned moved session did not render, got:\n%s", sess.CapturePane())
	}

	waitForPersistedState(t, configDir, projectDir, func(tree *model.Tree) bool {
		session := findPersistedNode(tree, "session-1")
		group := findPersistedNode(tree, "Inbox")
		return session != nil && group != nil && group.IsManualGroup && session.ParentID == group.ID && session.Pinned
	})
}

func TestDaemonConfigReloadUpdatesTreeVisualRows(t *testing.T) {
	t.Parallel()
	RequireTmux(t)
	binary := RequireBinary(t)

	absBinary, _ := filepath.Abs(binary)
	projectDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	agentPath := writeE2EAgent(t, configDir)
	writeE2EAgentConfig(t, configDir, agentPath)
	writeVisualState(t, configDir, projectDir)

	sess := NewTmuxSession(t, "am-visual-reload", envPrefix(configDir)+absBinary, projectDir)
	defer sess.Kill()

	if !sess.WaitForContent("visual-node", 5*time.Second) {
		t.Fatalf("saved visual node did not render, got:\n%s", sess.CapturePane())
	}

	writeVisualReloadConfig(t, configDir, agentPath)
	if !sess.WaitForContent("VISUAL_RELOADED", 5*time.Second) {
		t.Fatalf("expected reloaded tree row format to render, got:\n%s", sess.CapturePane())
	}
}

func TestDoesNotRestoreSessionWithoutHistory(t *testing.T) {
	t.Parallel()
	RequireTmux(t)
	binary := RequireBinary(t)

	absBinary, _ := filepath.Abs(binary)
	projectDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	agentPath := writeE2EAgent(t, configDir)
	countFile := filepath.Join(configDir, "launch-count")
	writeE2EAgentConfigWithCount(t, configDir, agentPath, countFile)
	writeRestorableStateWithHistory(t, configDir, projectDir, false)

	sess := NewTmuxSession(t, "am-restore-no-history", envPrefix(configDir)+absBinary, projectDir)
	defer sess.Kill()

	if !sess.WaitForContent("restored-session", 5*time.Second) {
		t.Fatalf("expected saved session to render, got:\n%s", sess.CapturePane())
	}
	time.Sleep(1500 * time.Millisecond)
	if content := sess.CapturePane(); strings.Contains(content, "AM_E2E_AGENT_LAUNCH_") {
		t.Fatalf("expected HasHistory=false session not to relaunch, got:\n%s", content)
	}
	if _, err := os.Stat(countFile); err == nil {
		t.Fatalf("expected no launch count file for HasHistory=false session")
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat launch count: %v", err)
	}
}

func writeMarkerAgent(t *testing.T, dir, name, readyMarker, delayedOutput string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	delayed := ""
	if delayedOutput != "" {
		delayed = fmt.Sprintf("(sleep 3; printf '%s\\n') &\n", shellSingleQuote(delayedOutput))
	}
	script := fmt.Sprintf(`#!/bin/sh
printf '%s\n'
%swhile IFS= read -r line; do
	printf 'AM_E2E_AGENT_ECHO: %%s\n' "$line"
done
`, readyMarker, delayed)
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatalf("write marker agent: %v", err)
	}
	return path
}

func writeHarnessConfig(t *testing.T, configDir, agentPath string) {
	t.Helper()
	writeConfig(t, configDir, fmt.Sprintf(`
[general]
default_harness = "e2e"

[harnesses.e2e]
provider = "generic"
command = %q

[harnesses.claude]
provider = "claude"
command = "__am_e2e_missing_claude__"

[harnesses.codex]
provider = "codex"
command = "__am_e2e_missing_codex__"

[harnesses.opencode]
provider = "opencode"
command = "__am_e2e_missing_opencode__"
`, agentPath))
}

func writeShellHarnessConfig(t *testing.T, configDir string) {
	t.Helper()
	writeConfig(t, configDir, `
[general]
default_harness = "shell"

[harnesses.shell]
provider = "generic"
command = "/bin/sh"

[harnesses.claude]
provider = "claude"
command = "__am_e2e_missing_claude__"

[harnesses.codex]
provider = "codex"
command = "__am_e2e_missing_codex__"

[harnesses.opencode]
provider = "opencode"
command = "__am_e2e_missing_opencode__"
`)
}

func writeQueueHoldConfig(t *testing.T, configDir, agentPath string) {
	t.Helper()
	writeConfig(t, configDir, fmt.Sprintf(`
[general]
default_harness = "e2e"
queue_prompt_pattern = "__AM_E2E_NEVER_READY__"

[harnesses.e2e]
provider = "generic"
command = %q

[harnesses.claude]
provider = "claude"
command = "__am_e2e_missing_claude__"

[harnesses.codex]
provider = "codex"
command = "__am_e2e_missing_codex__"

[harnesses.opencode]
provider = "opencode"
command = "__am_e2e_missing_opencode__"
`, agentPath))
}

func writeQueueReadyConfig(t *testing.T, configDir, agentPath, promptPattern string) {
	t.Helper()
	writeConfig(t, configDir, fmt.Sprintf(`
[general]
default_harness = "e2e"
queue_prompt_pattern = %q

[harnesses.e2e]
provider = "generic"
command = %q

[harnesses.claude]
provider = "claude"
command = "__am_e2e_missing_claude__"

[harnesses.codex]
provider = "codex"
command = "__am_e2e_missing_codex__"

[harnesses.opencode]
provider = "opencode"
command = "__am_e2e_missing_opencode__"
`, promptPattern, agentPath))
}

func writeVisualReloadConfig(t *testing.T, configDir, agentPath string) {
	t.Helper()
	writeConfig(t, configDir, fmt.Sprintf(`
[general]
default_harness = "e2e"

[[style.tree_rows]]
format = "{label} VISUAL_RELOADED"

[harnesses.e2e]
provider = "generic"
command = %q

[harnesses.claude]
provider = "claude"
command = "__am_e2e_missing_claude__"

[harnesses.codex]
provider = "codex"
command = "__am_e2e_missing_codex__"

[harnesses.opencode]
provider = "opencode"
command = "__am_e2e_missing_opencode__"
`, agentPath))
}

func writeConfig(t *testing.T, configDir, content string) {
	t.Helper()
	amDir := filepath.Join(configDir, "am")
	if err := os.MkdirAll(amDir, 0o700); err != nil {
		t.Fatalf("create config dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(amDir, "config.toml"), []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
}

func writeVisualState(t *testing.T, configDir, projectDir string) {
	t.Helper()
	tree := model.NewTree(projectDir)
	node, err := tree.AddChild(tree.Root, "visual-node", "visual-session-id", projectDir)
	if err != nil {
		t.Fatalf("add visual node: %v", err)
	}
	node.Tool = "e2e"
	tree.SetActive(node.ID)
	writeStateTree(t, configDir, projectDir, tree)
}

func waitForPersistedState(t *testing.T, configDir, projectDir string, pred func(*model.Tree) bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var last *model.Tree
	for time.Now().Before(deadline) {
		tree := readStateTree(t, configDir, projectDir)
		last = tree
		if tree != nil && pred(tree) {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	if last == nil {
		t.Fatal("timed out waiting for persisted state; state file was not readable")
	}
	data, _ := json.MarshalIndent(last, "", "  ")
	t.Fatalf("timed out waiting for expected persisted state, last tree:\n%s", data)
}

func readStateTree(t *testing.T, configDir, projectDir string) *model.Tree {
	t.Helper()
	path := filepath.Join(configDir, "am", "states", daemon.HashForWorkDir(projectDir)+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var payload state.PersistedState
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("unmarshal state %s: %v", path, err)
	}
	return payload.Tree
}

func writeStateTree(t *testing.T, configDir, projectDir string, tree *model.Tree) {
	t.Helper()
	hash := daemon.HashForWorkDir(projectDir)
	stateDir := filepath.Join(configDir, "am", "states")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatalf("create state dir: %v", err)
	}
	payload := state.PersistedState{
		Version:   1,
		WorkDir:   projectDir,
		Tree:      tree,
		CreatedAt: time.Now().Unix(),
		UpdatedAt: time.Now().Unix(),
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, hash+".json"), data, 0o644); err != nil {
		t.Fatalf("write state: %v", err)
	}
}

func findPersistedNode(tree *model.Tree, name string) *model.TreeNode {
	for _, node := range tree.Nodes {
		if node.Name == name {
			return node
		}
	}
	return nil
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}
