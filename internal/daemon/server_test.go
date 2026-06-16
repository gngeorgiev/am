package daemon

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/pty"
	"github.com/gngeorgiev/am/internal/version"
)

func startTestServer(t *testing.T) (*Server, *Client) {
	t.Helper()
	dir := t.TempDir()
	workDir := filepath.Join(dir, "project")
	os.MkdirAll(workDir, 0o755)

	// Override paths to use temp dir
	sockPath := filepath.Join(dir, "test.sock")
	pidPath := filepath.Join(dir, "test.pid")

	srv := &Server{
		managers:   map[string]*pty.Manager{workDir: newTestManager()},
		socketPath: sockPath,
		pidPath:    pidPath,
		workDir:    workDir,
		clients:    make(map[*clientConn]bool),
	}

	listener, err := listenUnix(sockPath)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv.listener = listener
	os.WriteFile(pidPath, []byte("99999"), 0o644)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		srv.listener.Close()
		os.Remove(sockPath)
		os.Remove(pidPath)
	})

	go srv.Run(ctx)
	waitForSocket(t, sockPath)

	client, err := Dial(sockPath)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { client.Close() })

	return srv, client
}

func TestServerPing(t *testing.T) {
	t.Parallel()
	_, client := startTestServer(t)

	data, err := client.Call(MethodPing, nil)
	if err != nil {
		t.Fatalf("ping: %v", err)
	}

	var result BoolData
	json.Unmarshal(data, &result)
	if !result.Result {
		t.Fatal("expected ping to return true")
	}
}

func TestServerRunExitsOnContextCancel(t *testing.T) {
	dir := t.TempDir()
	workDir := filepath.Join(dir, "project")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatalf("mkdir workdir: %v", err)
	}
	sockPath := filepath.Join(dir, "test.sock")
	pidPath := filepath.Join(dir, "test.pid")
	listener, err := listenUnix(sockPath)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv := &Server{
		managers:   map[string]*pty.Manager{workDir: newTestManager()},
		socketPath: sockPath,
		pidPath:    pidPath,
		workDir:    workDir,
		listener:   listener,
		clients:    make(map[*clientConn]bool),
	}
	if err := os.WriteFile(pidPath, []byte("99999"), 0o644); err != nil {
		t.Fatalf("write pid: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Run(ctx) }()
	waitForSocket(t, sockPath)

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("server did not exit after context cancel")
	}
}

func TestServerRunningIDsEmpty(t *testing.T) {
	t.Parallel()
	_, client := startTestServer(t)

	data, err := client.Call(MethodRunningIDs, nil)
	if err != nil {
		t.Fatalf("running_ids: %v", err)
	}

	var result RunningIDsData
	json.Unmarshal(data, &result)
	if len(result.IDs) != 0 {
		t.Fatalf("expected 0 running IDs, got %d", len(result.IDs))
	}
}

func TestServerIsRunningFalse(t *testing.T) {
	t.Parallel()
	_, client := startTestServer(t)

	data, err := client.Call(MethodIsRunning, NodeIDParam{NodeID: "nonexistent"})
	if err != nil {
		t.Fatalf("is_running: %v", err)
	}

	var result BoolData
	json.Unmarshal(data, &result)
	if result.Result {
		t.Fatal("expected nonexistent session to not be running")
	}
}

func TestServerHasEverRunFalse(t *testing.T) {
	t.Parallel()
	_, client := startTestServer(t)

	data, err := client.Call(MethodHasEverRun, NodeIDParam{NodeID: "nonexistent"})
	if err != nil {
		t.Fatalf("has_ever_run: %v", err)
	}

	var result BoolData
	json.Unmarshal(data, &result)
	if result.Result {
		t.Fatal("expected nonexistent session to never have run")
	}
}

func TestServerGetCachedNotFound(t *testing.T) {
	t.Parallel()
	_, client := startTestServer(t)

	data, err := client.Call(MethodGetCached, NodeIDParam{NodeID: "nonexistent"})
	if err != nil {
		t.Fatalf("get_cached: %v", err)
	}

	var result CachedContentData
	json.Unmarshal(data, &result)
	if result.Found {
		t.Fatal("expected not found for nonexistent session")
	}
}

func TestServerLaunchUsesProjectAndProcessDirsSeparately(t *testing.T) {
	srv, client := startTestServer(t)
	projectDir := srv.workDir
	processDir := filepath.Join(filepath.Dir(projectDir), "worktree")
	if err := os.MkdirAll(processDir, 0o755); err != nil {
		t.Fatalf("mkdir process dir: %v", err)
	}

	_, err := client.Call(MethodLaunch, LaunchParams{
		NodeID:     "node-1",
		Width:      80,
		Height:     24,
		Command:    "pwd",
		WorkDir:    projectDir,
		ProcessDir: processDir,
	})
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	t.Cleanup(func() {
		if mgr := srv.managerIfExists(projectDir); mgr != nil {
			mgr.Close("node-1")
		}
	})

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		content, ok := srv.managerFor(projectDir).GetCachedContent("node-1")
		if ok && content != "" {
			if !strings.Contains(content, processDir) {
				t.Fatalf("expected process to run in %q, content: %q", processDir, content)
			}
			if srv.managerIfExists(processDir) != nil {
				t.Fatalf("expected no daemon manager for process dir %q", processDir)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for launched process output")
}

func TestServerQueuesMessagesAndBroadcastsChanges(t *testing.T) {
	srv, client := startTestServer(t)
	workDir := srv.workDir

	_, err := client.Call(MethodQueueMessage, QueueMessageParams{
		WorkDir: workDir,
		NodeID:  "node-1",
		Message: " queued work ",
	})
	if err != nil {
		t.Fatalf("queue message: %v", err)
	}

	data, err := client.Call(MethodQueuedMessages, ProjectParam{WorkDir: workDir})
	if err != nil {
		t.Fatalf("queued messages: %v", err)
	}
	var queued QueuedMessagesData
	if err := json.Unmarshal(data, &queued); err != nil {
		t.Fatalf("unmarshal queued messages: %v", err)
	}
	if got := queued.Messages["node-1"]; got != "queued work" {
		t.Fatalf("expected trimmed queued message, got %q", got)
	}

	evt := waitForQueueChangedEvent(t, client.Events())
	if got := evt.Messages["node-1"]; got != "queued work" {
		t.Fatalf("expected queue_changed message, got %q", got)
	}
}

func TestServerDeliversQueuedMessageWhenPromptReady(t *testing.T) {
	srv, client := startTestServer(t)
	workDir := srv.workDir
	nodeID := model.NodeID("node-1")
	script := writeQueuePromptScript(t, workDir)

	_, err := client.Call(MethodLaunch, LaunchParams{
		NodeID:     nodeID,
		Width:      80,
		Height:     24,
		Command:    script,
		WorkDir:    workDir,
		ProcessDir: workDir,
	})
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	t.Cleanup(func() { srv.managerFor(workDir).Close(nodeID) })

	waitForCachedContent(t, srv, workDir, nodeID, "ready ❯")
	_, err = client.Call(MethodQueueMessage, QueueMessageParams{WorkDir: workDir, NodeID: nodeID, Message: "queued work"})
	if err != nil {
		t.Fatalf("queue message: %v", err)
	}

	waitForCachedContent(t, srv, workDir, nodeID, "got:queued work")
	data, err := client.Call(MethodQueuedMessages, ProjectParam{WorkDir: workDir})
	if err != nil {
		t.Fatalf("queued messages: %v", err)
	}
	var queued QueuedMessagesData
	if err := json.Unmarshal(data, &queued); err != nil {
		t.Fatalf("unmarshal queued messages: %v", err)
	}
	if _, ok := queued.Messages[nodeID]; ok {
		t.Fatal("expected delivered queued message to be cleared")
	}
}

func TestServerDeliversQueuedGroupMessageToReadyDescendant(t *testing.T) {
	srv, client := startTestServer(t)
	workDir := srv.workDir
	tree := model.NewTree(workDir)
	group, _ := tree.AddManualGroup(tree.Root, "Inbox", workDir)
	first, _ := tree.AddChild(group.ID, "first", "sid-1", workDir)
	nested, _ := tree.AddGroup(group.ID, "worktree", filepath.Join(workDir, "wt"))
	second, _ := tree.AddChild(nested.ID, "second", "sid-2", nested.WorkDir)
	script := writeQueuePromptScript(t, workDir)

	_, err := client.Call(MethodLaunch, LaunchParams{
		NodeID:     second.ID,
		Width:      80,
		Height:     24,
		Command:    script,
		WorkDir:    workDir,
		ProcessDir: workDir,
	})
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	t.Cleanup(func() { srv.managerFor(workDir).Close(second.ID) })
	waitForCachedContent(t, srv, workDir, second.ID, "ready ❯")

	if _, err := client.Call(MethodQueueTree, QueueTreeParams{WorkDir: workDir, Tree: tree}); err != nil {
		t.Fatalf("queue tree: %v", err)
	}
	if _, err := client.Call(MethodQueueMessage, QueueMessageParams{WorkDir: workDir, NodeID: group.ID, Message: "group work"}); err != nil {
		t.Fatalf("queue message: %v", err)
	}

	waitForCachedContent(t, srv, workDir, second.ID, "got:group work")
	if content, ok := srv.managerFor(workDir).GetCachedContent(first.ID); ok && strings.Contains(content, "got:group work") {
		t.Fatalf("expected non-ready first child not to claim group message, content: %q", content)
	}
	data, err := client.Call(MethodQueuedMessages, ProjectParam{WorkDir: workDir})
	if err != nil {
		t.Fatalf("queued messages: %v", err)
	}
	var queued QueuedMessagesData
	if err := json.Unmarshal(data, &queued); err != nil {
		t.Fatalf("unmarshal queued messages: %v", err)
	}
	if _, ok := queued.Messages[group.ID]; ok {
		t.Fatal("expected delivered group queued message to be cleared")
	}
}

func TestServerQueuePauseDefersDeliveryUntilResume(t *testing.T) {
	srv, client := startTestServer(t)
	workDir := srv.workDir
	nodeID := model.NodeID("node-1")
	script := writeQueuePromptScript(t, workDir)

	_, err := client.Call(MethodLaunch, LaunchParams{
		NodeID:     nodeID,
		Width:      80,
		Height:     24,
		Command:    script,
		WorkDir:    workDir,
		ProcessDir: workDir,
	})
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	t.Cleanup(func() { srv.managerFor(workDir).Close(nodeID) })
	waitForCachedContent(t, srv, workDir, nodeID, "ready ❯")

	if _, err := client.Call(MethodQueuePause, QueuePauseParams{WorkDir: workDir, Paused: true}); err != nil {
		t.Fatalf("pause queue: %v", err)
	}
	if _, err := client.Call(MethodQueueMessage, QueueMessageParams{WorkDir: workDir, NodeID: nodeID, Message: "queued work"}); err != nil {
		t.Fatalf("queue message: %v", err)
	}
	if content, _ := srv.managerFor(workDir).GetCachedContent(nodeID); strings.Contains(content, "got:queued work") {
		t.Fatalf("expected paused queue not to deliver, content: %q", content)
	}

	if _, err := client.Call(MethodQueuePause, QueuePauseParams{WorkDir: workDir, Paused: false}); err != nil {
		t.Fatalf("resume queue: %v", err)
	}
	waitForCachedContent(t, srv, workDir, nodeID, "got:queued work")
}

func TestServerPromptOutputMarksHarnessIdle(t *testing.T) {
	srv, _ := startTestServer(t)

	status := srv.updateHarnessStatusForOutput(srv.workDir, "node-1", "ready ❯")

	if status != HarnessStatusIdle {
		t.Fatalf("expected prompt output to mark idle, got %q", status)
	}
	if got := srv.sessionStatuses(srv.workDir)["node-1"]; got != HarnessStatusIdle {
		t.Fatalf("expected status snapshot idle, got %q", got)
	}
}

func TestServerActiveStatusBlocksQueuedDeliveryUntilIdle(t *testing.T) {
	srv, client := startTestServer(t)
	workDir := srv.workDir
	nodeID := model.NodeID("node-1")
	script := writeQueuePromptScript(t, workDir)

	_, err := client.Call(MethodLaunch, LaunchParams{
		NodeID:     nodeID,
		Width:      80,
		Height:     24,
		Command:    script,
		WorkDir:    workDir,
		ProcessDir: workDir,
	})
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	t.Cleanup(func() { srv.managerFor(workDir).Close(nodeID) })
	waitForCachedContent(t, srv, workDir, nodeID, "ready ❯")
	srv.setHarnessStatus(workDir, nodeID, HarnessStatusActive)

	if _, err := client.Call(MethodQueueMessage, QueueMessageParams{WorkDir: workDir, NodeID: nodeID, Message: "queued work"}); err != nil {
		t.Fatalf("queue message: %v", err)
	}
	if content, _ := srv.managerFor(workDir).GetCachedContent(nodeID); strings.Contains(content, "got:queued work") {
		t.Fatalf("expected active harness not to receive queued message, content: %q", content)
	}

	srv.setHarnessStatus(workDir, nodeID, HarnessStatusIdle)
	srv.tryDeliverQueuedMessage(workDir, nodeID)
	waitForCachedContent(t, srv, workDir, nodeID, "got:queued work")
}

func TestServerUnknownMethod(t *testing.T) {
	t.Parallel()
	_, client := startTestServer(t)

	_, err := client.Call("bogus_method", nil)
	if err == nil {
		t.Fatal("expected error for unknown method")
	}
}

func TestServerGetCommit(t *testing.T) {
	_, client := startTestServer(t)

	// Set a known commit value.
	old := version.Commit
	version.Commit = "abc1234"
	t.Cleanup(func() { version.Commit = old })

	data, err := client.Call(MethodGetCommit, nil)
	if err != nil {
		t.Fatalf("get_commit: %v", err)
	}

	var result TextData
	json.Unmarshal(data, &result)
	if result.Text != "abc1234" {
		t.Fatalf("expected commit %q, got %q", "abc1234", result.Text)
	}
}

func TestServerGetCommitEmpty(t *testing.T) {
	_, client := startTestServer(t)

	old := version.Commit
	version.Commit = ""
	t.Cleanup(func() { version.Commit = old })

	data, err := client.Call(MethodGetCommit, nil)
	if err != nil {
		t.Fatalf("get_commit: %v", err)
	}

	var result TextData
	json.Unmarshal(data, &result)
	if result.Text != "" {
		t.Fatalf("expected empty commit, got %q", result.Text)
	}
}

func TestServerGetConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	configDir := filepath.Join(dir, "am")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatalf("mkdir config dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "config.toml"), []byte(`
[general]
tree_pane_width = 48
default_harness = "codex"
`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	workDir := filepath.Join(dir, "project")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatalf("mkdir workdir: %v", err)
	}
	srv, err := NewServer(workDir)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		srv.listener.Close()
	})
	go srv.Run(ctx)
	waitForSocket(t, srv.socketPath)

	client, err := Dial(srv.socketPath)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { client.Close() })

	cfg, err := client.GetConfig()
	if err != nil {
		t.Fatalf("get config: %v", err)
	}
	if cfg.General.TreePaneWidth != 48 {
		t.Fatalf("expected tree pane width 48, got %d", cfg.General.TreePaneWidth)
	}
	if cfg.General.DefaultHarness != "codex" {
		t.Fatalf("expected default harness codex, got %q", cfg.General.DefaultHarness)
	}
}

func TestServerBroadcastsConfigChanged(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	configDir := filepath.Join(dir, "am")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatalf("mkdir config dir: %v", err)
	}
	configPath := filepath.Join(configDir, "config.toml")
	if err := os.WriteFile(configPath, []byte(`
[general]
tree_pane_width = 36
default_harness = "claude"
`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	oldInterval := configWatchInterval
	configWatchInterval = 20 * time.Millisecond
	t.Cleanup(func() { configWatchInterval = oldInterval })

	workDir := filepath.Join(dir, "project")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatalf("mkdir workdir: %v", err)
	}
	srv, err := NewServer(workDir)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		srv.listener.Close()
	})
	go srv.Run(ctx)
	waitForSocket(t, srv.socketPath)

	client, err := Dial(srv.socketPath)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { client.Close() })

	if err := os.WriteFile(configPath, []byte(`
[general]
tree_pane_width = 52
default_harness = "opencode"
`), 0o600); err != nil {
		t.Fatalf("rewrite config: %v", err)
	}

	deadline := time.After(2 * time.Second)
	for {
		select {
		case evt := <-client.Events():
			if evt.Type != EventConfigChanged {
				continue
			}
			var data ConfigChangedData
			if err := json.Unmarshal(evt.Data, &data); err != nil {
				t.Fatalf("unmarshal config event: %v", err)
			}
			if data.Config == nil {
				t.Fatal("expected config in event")
			}
			if data.Config.General.TreePaneWidth != 52 {
				t.Fatalf("expected tree pane width 52, got %d", data.Config.General.TreePaneWidth)
			}
			if data.Config.General.DefaultHarness != "opencode" {
				t.Fatalf("expected default harness opencode, got %q", data.Config.General.DefaultHarness)
			}
			return
		case <-deadline:
			t.Fatal("timed out waiting for config_changed event")
		}
	}
}

func TestServerConfigDeletionBroadcastsDefaults(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	configDir := filepath.Join(dir, "am")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatalf("mkdir config dir: %v", err)
	}
	configPath := filepath.Join(configDir, "config.toml")
	if err := os.WriteFile(configPath, []byte(`
[general]
tree_pane_width = 49
default_harness = "codex"
`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	workDir := filepath.Join(dir, "project")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatalf("mkdir workdir: %v", err)
	}
	srv, err := NewServer(workDir)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		srv.listener.Close()
	})
	go srv.Run(ctx)
	waitForSocket(t, srv.socketPath)

	client, err := Dial(srv.socketPath)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { client.Close() })

	if err := os.Remove(configPath); err != nil {
		t.Fatalf("remove config: %v", err)
	}
	srv.reloadConfigIfChanged()

	select {
	case evt := <-client.Events():
		if evt.Type != EventConfigChanged {
			t.Fatalf("expected config_changed event, got %q", evt.Type)
		}
		var data ConfigChangedData
		if err := json.Unmarshal(evt.Data, &data); err != nil {
			t.Fatalf("unmarshal config event: %v", err)
		}
		if data.Config.General.TreePaneWidth != 44 {
			t.Fatalf("expected default tree pane width 44, got %d", data.Config.General.TreePaneWidth)
		}
		if data.Config.General.DefaultHarness != "claude" {
			t.Fatalf("expected default harness claude, got %q", data.Config.General.DefaultHarness)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for config_changed event")
	}
}

func TestServerInvalidConfigKeepsPreviousConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	configDir := filepath.Join(dir, "am")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatalf("mkdir config dir: %v", err)
	}
	configPath := filepath.Join(configDir, "config.toml")
	if err := os.WriteFile(configPath, []byte(`
[general]
tree_pane_width = 47
default_harness = "codex"
`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	workDir := filepath.Join(dir, "project")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatalf("mkdir workdir: %v", err)
	}
	srv, err := NewServer(workDir)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		srv.listener.Close()
	})
	go srv.Run(ctx)
	waitForSocket(t, srv.socketPath)

	client, err := Dial(srv.socketPath)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { client.Close() })

	if err := os.WriteFile(configPath, []byte(`not valid toml = [`), 0o600); err != nil {
		t.Fatalf("write invalid config: %v", err)
	}

	cfg, err := client.GetConfig()
	if err != nil {
		t.Fatalf("get config: %v", err)
	}
	if cfg.General.TreePaneWidth != 47 {
		t.Fatalf("expected previous tree pane width 47, got %d", cfg.General.TreePaneWidth)
	}
	if cfg.General.DefaultHarness != "codex" {
		t.Fatalf("expected previous default harness codex, got %q", cfg.General.DefaultHarness)
	}
}

func TestServerSubscribeAndEvents(t *testing.T) {
	t.Parallel()
	srv, client := startTestServer(t)

	// Subscribe is called automatically in Dial, verify events channel works
	evt := Event{
		Type: EventTitleChanged,
		Data: mustMarshal(TitleChangedData{NodeID: "n1", Title: "test title"}),
	}

	go srv.broadcastEvent(evt)

	select {
	case got := <-client.Events():
		if got.Type != EventTitleChanged {
			t.Fatalf("expected title_changed event, got %q", got.Type)
		}
		var data TitleChangedData
		json.Unmarshal(got.Data, &data)
		if data.Title != "test title" {
			t.Fatalf("expected title 'test title', got %q", data.Title)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for event")
	}
}

func writeQueuePromptScript(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "queue-prompt.sh")
	body := "#!/bin/sh\nprintf 'ready ❯\\n'\nIFS= read -r line\nprintf 'got:%s\\n' \"$line\"\nsleep 1\n"
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatalf("write queue prompt script: %v", err)
	}
	return path
}

func waitForCachedContent(t *testing.T, srv *Server, workDir string, nodeID model.NodeID, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		content, ok := srv.managerFor(workDir).GetCachedContent(nodeID)
		if ok && strings.Contains(content, want) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	content, _ := srv.managerFor(workDir).GetCachedContent(nodeID)
	t.Fatalf("timed out waiting for %q in cached content:\n%s", want, content)
}

func waitForQueueChangedEvent(t *testing.T, events <-chan Event) QueueChangedData {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case evt := <-events:
			if evt.Type != EventQueueChanged {
				continue
			}
			var data QueueChangedData
			if err := json.Unmarshal(evt.Data, &data); err != nil {
				t.Fatalf("unmarshal queue event: %v", err)
			}
			return data
		case <-deadline:
			t.Fatal("timed out waiting for queue_changed event")
		}
	}
}
