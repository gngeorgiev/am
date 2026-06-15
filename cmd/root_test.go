package cmd

import (
	"encoding/json"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/daemon"
	"github.com/gngeorgiev/am/internal/model"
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

func mustEventData(t *testing.T, v any) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal event data: %v", err)
	}
	return data
}
