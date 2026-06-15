package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gngeorgiev/am/internal/daemon"
	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/state"
)

func TestSessionCreationAndInteraction(t *testing.T) {
	t.Parallel()
	RequireTmux(t)
	binary := RequireBinary(t)

	absBinary, _ := filepath.Abs(binary)
	configDir := setupIsolatedConfig(t)
	agentPath := writeE2EAgent(t, configDir)
	writeE2EAgentConfig(t, configDir, agentPath)

	// Use the project root as workDir so the app runs in a realistic workspace.
	projectDir, _ := filepath.Abs("../..")

	cmd := envPrefix(configDir) + absBinary
	sess := NewTmuxSession(t, "am-agent-test", cmd, projectDir)
	defer sess.Kill()

	// Step 1: Verify TUI renders
	t.Log("Step 1: Waiting for TUI to render...")
	if !sess.WaitForContent("NORMAL", 5*time.Second) {
		content := sess.CapturePane()
		t.Fatalf("TUI did not render. Pane:\n%s", content)
	}
	t.Log("  OK: TUI rendered")

	// Step 2: Create a new session via 'c' key in NORMAL mode
	t.Log("Step 2: Creating new session (c key)...")
	time.Sleep(500 * time.Millisecond)
	sess.SendKeys("c")

	// Step 3: Verify session was created and we're in INSERT mode.
	t.Log("Step 3: Checking session created and attached...")
	if !sess.WaitForContent("INSERT", 5*time.Second) {
		content := sess.CapturePane()
		t.Fatalf("Did not switch to INSERT mode. Pane content:\n%s", content)
	}
	t.Log("  OK: session created and in INSERT mode")

	// Step 4: Wait for the deterministic test agent to start rendering.
	t.Log("Step 4: Waiting for test agent to render...")
	agentStarted := sess.WaitForContent("AM_E2E_AGENT_READY", 20*time.Second)
	if !agentStarted {
		content := sess.CapturePane()
		t.Fatalf("test agent did not render within 20s. Pane content:\n%s", content)
	}
	t.Log("  OK: test agent is rendering in the terminal pane")

	// Step 5: Send a simple prompt to the test agent and wait for response.
	t.Log("Step 5: Sending prompt to test agent...")
	time.Sleep(500 * time.Millisecond)

	sess.SendKeys("reply to AM_E2E_TRIGGER")
	time.Sleep(500 * time.Millisecond)
	sess.SendSpecialKey("Enter")

	// Step 6: Wait for response
	t.Log("Step 6: Waiting for test agent response...")
	gotResponse := sess.WaitForContent("AM_E2E_AGENT_RESPONSE: AGEN3_TEST_OK", 60*time.Second)
	if !gotResponse {
		content := sess.CapturePane()
		t.Fatalf("test agent did not respond with expected text within 60s. Pane content:\n%s", content)
	}
	t.Log("  OK: test agent responded with AGEN3_TEST_OK")

	// Step 7: Escape to normal mode
	t.Log("Step 7: Escaping to NORMAL mode...")
	sess.SendSpecialKey("C-Space")
	time.Sleep(500 * time.Millisecond)

	if !sess.WaitForContent("NORMAL", 3*time.Second) {
		content := sess.CapturePane()
		t.Fatalf("Did not return to NORMAL mode. Pane content:\n%s", content)
	}
	t.Log("  OK: Back in NORMAL mode")

	// Step 8: Quit cleanly
	t.Log("Step 8: Quitting...")
	sess.SendKeys("q")
	time.Sleep(1 * time.Second)

	t.Log("PASS: Full session lifecycle works end-to-end")
}

func writeE2EAgent(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "am-e2e-agent")
	script := `#!/bin/sh
count_file="${AM_E2E_COUNT_FILE:-}"
count=1
if [ -n "$count_file" ]; then
	if [ -f "$count_file" ]; then
		count="$(cat "$count_file")"
		count=$((count + 1))
	fi
	printf '%s\n' "$count" > "$count_file"
fi
printf 'AM_E2E_AGENT_READY\n'
printf 'AM_E2E_AGENT_LAUNCH_%s\n' "$count"
while IFS= read -r line; do
	case "$line" in
		*AM_E2E_TRIGGER*) printf 'AM_E2E_AGENT_RESPONSE: AGEN3_TEST_OK\n' ;;
		*) printf 'AM_E2E_AGENT_ECHO: %s\n' "$line" ;;
	esac
done
`
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatalf("write e2e agent: %v", err)
	}
	return path
}

func writeE2EAgentConfig(t *testing.T, configDir, agentPath string) {
	t.Helper()
	amDir := filepath.Join(configDir, "am")
	if err := os.MkdirAll(amDir, 0o700); err != nil {
		t.Fatalf("create e2e config dir: %v", err)
	}
	content := fmt.Sprintf(`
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
`, agentPath)
	if err := os.WriteFile(filepath.Join(amDir, "config.toml"), []byte(content), 0o600); err != nil {
		t.Fatalf("write e2e config: %v", err)
	}
}

func TestRestoresExistingDaemonSessionWithoutRelaunch(t *testing.T) {
	t.Parallel()
	RequireTmux(t)
	binary := RequireBinary(t)

	absBinary, _ := filepath.Abs(binary)
	projectDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	agentPath := writeE2EAgent(t, configDir)
	countFile := filepath.Join(configDir, "launch-count")
	writeE2EAgentConfigWithCount(t, configDir, agentPath, countFile)
	writeRestorableState(t, configDir, projectDir)

	prefix := envPrefix(configDir)
	first := NewTmuxSession(t, "am-restore-running-1", prefix+absBinary, projectDir)
	defer first.Kill()

	if !first.WaitForContent("AM_E2E_AGENT_LAUNCH_1", 5*time.Second) {
		t.Fatalf("expected initial restore launch, got:\n%s", first.CapturePane())
	}

	second := NewTmuxSession(t, "am-restore-running-2", prefix+absBinary, projectDir)
	defer second.Kill()

	if !second.WaitForContent("AM_E2E_AGENT_LAUNCH_1", 5*time.Second) {
		t.Fatalf("expected existing daemon session to be attached, got:\n%s", second.CapturePane())
	}
	time.Sleep(500 * time.Millisecond)
	if content := second.CapturePane(); strings.Contains(content, "AM_E2E_AGENT_LAUNCH_2") {
		t.Fatalf("expected no relaunch while daemon session is running, got:\n%s", content)
	}
	assertLaunchCount(t, countFile, "1")
}

func TestRestoresSessionAfterDaemonRestart(t *testing.T) {
	t.Parallel()
	RequireTmux(t)
	binary := RequireBinary(t)

	absBinary, _ := filepath.Abs(binary)
	projectDir := t.TempDir()
	configDir := setupIsolatedConfig(t)
	agentPath := writeE2EAgent(t, configDir)
	countFile := filepath.Join(configDir, "launch-count")
	writeE2EAgentConfigWithCount(t, configDir, agentPath, countFile)
	writeRestorableState(t, configDir, projectDir)

	prefix := envPrefix(configDir)
	first := NewTmuxSession(t, "am-restore-restart-1", prefix+absBinary, projectDir)
	defer first.Kill()

	if !first.WaitForContent("AM_E2E_AGENT_LAUNCH_1", 5*time.Second) {
		t.Fatalf("expected initial restore launch, got:\n%s", first.CapturePane())
	}
	first.Kill()
	stopDaemon(t, absBinary, configDir, projectDir)

	second := NewTmuxSession(t, "am-restore-restart-2", prefix+absBinary, projectDir)
	defer second.Kill()

	if !second.WaitForContent("AM_E2E_AGENT_LAUNCH_2", 5*time.Second) {
		t.Fatalf("expected restored session to relaunch after daemon restart, got:\n%s", second.CapturePane())
	}
	assertLaunchCount(t, countFile, "2")
}

func writeE2EAgentConfigWithCount(t *testing.T, configDir, agentPath, countFile string) {
	t.Helper()
	amDir := filepath.Join(configDir, "am")
	if err := os.MkdirAll(amDir, 0o700); err != nil {
		t.Fatalf("create e2e config dir: %v", err)
	}
	content := fmt.Sprintf(`
[general]
default_harness = "e2e"

[harnesses.e2e]
provider = "generic"
command = %q
env = { AM_E2E_COUNT_FILE = %q }

[harnesses.claude]
provider = "claude"
command = "__am_e2e_missing_claude__"

[harnesses.codex]
provider = "codex"
command = "__am_e2e_missing_codex__"

[harnesses.opencode]
provider = "opencode"
command = "__am_e2e_missing_opencode__"
`, agentPath, countFile)
	if err := os.WriteFile(filepath.Join(amDir, "config.toml"), []byte(content), 0o600); err != nil {
		t.Fatalf("write e2e config: %v", err)
	}
}

func writeRestorableState(t *testing.T, configDir, projectDir string) {
	t.Helper()
	tree := model.NewTree(projectDir)
	node, err := tree.AddChild(tree.Root, "restored-session", "restored-session-id", projectDir)
	if err != nil {
		t.Fatalf("add restorable node: %v", err)
	}
	node.Tool = "e2e"
	node.HasHistory = true
	tree.SetActive(node.ID)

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

func stopDaemon(t *testing.T, binary, configDir, workDir string) {
	t.Helper()
	cmd := exec.Command(binary, "daemon", "stop")
	cmd.Dir = workDir
	cmd.Env = append(os.Environ(), "XDG_CONFIG_HOME="+configDir)
	if err := cmd.Run(); err != nil {
		t.Fatalf("stop daemon: %v", err)
	}
}

func assertLaunchCount(t *testing.T, countFile, want string) {
	t.Helper()
	data, err := os.ReadFile(countFile)
	if err != nil {
		t.Fatalf("read launch count: %v", err)
	}
	if got := strings.TrimSpace(string(data)); got != want {
		t.Fatalf("expected launch count %s, got %s", want, got)
	}
}
