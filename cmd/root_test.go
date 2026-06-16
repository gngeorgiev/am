package cmd

import (
	"encoding/json"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/daemon"
	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/pty"
	"github.com/gngeorgiev/am/internal/tui"
)

type captureSender struct {
	msgs []tea.Msg
}

func (s *captureSender) Send(msg tea.Msg) {
	s.msgs = append(s.msgs, msg)
}

func TestForwardDaemonConfigChangedEvent(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.General.TreePaneWidth = 51
	sender := &captureSender{}

	forwardDaemonEvent(sender, daemon.Event{
		Type: daemon.EventConfigChanged,
		Data: mustEventData(t, daemon.ConfigChangedData{Config: cfg}),
	})

	if len(sender.msgs) != 1 {
		t.Fatalf("expected one message, got %d", len(sender.msgs))
	}
	msg, ok := sender.msgs[0].(tui.ConfigChangedMsg)
	if !ok {
		t.Fatalf("expected ConfigChangedMsg, got %T", sender.msgs[0])
	}
	if msg.Config == nil || msg.Config.General.TreePaneWidth != 51 {
		t.Fatalf("expected forwarded config width 51, got %#v", msg.Config)
	}
}

func TestForwardGlobalConfigEventOnlyForConfigChanges(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.General.TickRateMs = 99
	sender := &captureSender{}

	forwardGlobalConfigEvent(sender, daemon.Event{
		Type: daemon.EventSessionOutput,
		Data: mustEventData(t, daemon.SessionOutputData{NodeID: "n1", Text: "ignored"}),
	})
	forwardGlobalConfigEvent(sender, daemon.Event{
		Type: daemon.EventConfigChanged,
		Data: mustEventData(t, daemon.ConfigChangedData{Config: cfg}),
	})

	if len(sender.msgs) != 1 {
		t.Fatalf("expected only config event to forward, got %d messages", len(sender.msgs))
	}
	msg, ok := sender.msgs[0].(tui.ConfigChangedMsg)
	if !ok {
		t.Fatalf("expected ConfigChangedMsg, got %T", sender.msgs[0])
	}
	if msg.Config == nil || msg.Config.General.TickRateMs != 99 {
		t.Fatalf("expected forwarded config tick 99, got %#v", msg.Config)
	}
}

func TestForwardGlobalProjectEventPrefixesSessionIDs(t *testing.T) {
	sender := &captureSender{}

	forwardGlobalProjectEvent(sender, "abc123", daemon.Event{
		Type: daemon.EventSessionOutput,
		Data: mustEventData(t, daemon.SessionOutputData{NodeID: "n1", Text: "hello"}),
	})

	if len(sender.msgs) != 1 {
		t.Fatalf("expected one message, got %d", len(sender.msgs))
	}
	msg, ok := sender.msgs[0].(tui.SessionOutputMsg)
	if !ok {
		t.Fatalf("expected SessionOutputMsg, got %T", sender.msgs[0])
	}
	if msg.NodeID != model.NodeID("abc123_n1") {
		t.Fatalf("expected prefixed node id abc123_n1, got %s", msg.NodeID)
	}
	if msg.Text != "hello" {
		t.Fatalf("expected text hello, got %q", msg.Text)
	}
}

type restoreRecordingManager struct {
	tui.NoopSessionManager
	launched []model.NodeID
}

func (m *restoreRecordingManager) Launch(nodeID model.NodeID, width, height int, command string, args []string, workDir string, opts *pty.LaunchOptions) error {
	m.launched = append(m.launched, nodeID)
	return nil
}

func TestStartupRestoreTargets(t *testing.T) {
	tree := model.NewTree(t.TempDir())
	first, _ := tree.AddChild(tree.Root, "first", "sid-1", tree.Nodes[tree.Root].WorkDir)
	second, _ := tree.AddChild(tree.Root, "second", "sid-2", tree.Nodes[tree.Root].WorkDir)
	tree.SetActive(second.ID)

	if got := startupRestoreTargets(config.RestoreOnStartupNone, tree); len(got) != 0 {
		t.Fatalf("expected none mode to restore no sessions, got %d", len(got))
	}
	got := startupRestoreTargets(config.RestoreOnStartupActive, tree)
	if len(got) != 1 || got[0].ID != second.ID {
		t.Fatalf("expected active mode to restore %s, got %#v", second.ID, got)
	}
	got = startupRestoreTargets(config.RestoreOnStartupAll, tree)
	if len(got) != 2 || got[0].ID != first.ID || got[1].ID != second.ID {
		t.Fatalf("expected all mode to restore sessions in tree order, got %#v", got)
	}
}

func TestRestoreStartupSessionsSkipsManualStoppedNodes(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.General.DefaultHarness = "e2e"
	cfg.Harnesses["e2e"] = config.HarnessConfig{Provider: model.ProviderGeneric, Command: "echo"}
	tree := model.NewTree(t.TempDir())
	manualStopped, _ := tree.AddChild(tree.Root, "stopped", "sid-1", tree.Nodes[tree.Root].WorkDir)
	manualStopped.Tool = "e2e"
	manualStopped.HasHistory = true
	manualStopped.ManualStopped = true
	restorable, _ := tree.AddChild(tree.Root, "restorable", "sid-2", tree.Nodes[tree.Root].WorkDir)
	restorable.Tool = "e2e"
	restorable.HasHistory = true
	mgr := &restoreRecordingManager{}
	running := make(map[model.NodeID]bool)

	restoreStartupSessions(cfg, tree, mgr, running, 80, 24)

	if len(mgr.launched) != 1 || mgr.launched[0] != restorable.ID {
		t.Fatalf("expected only restorable node launched, got %v", mgr.launched)
	}
	if running[manualStopped.ID] {
		t.Fatal("expected manually stopped node to remain stopped")
	}
	if !running[restorable.ID] {
		t.Fatal("expected restored node marked running")
	}
}

func mustEventData(t *testing.T, v any) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal event data: %v", err)
	}
	return data
}
