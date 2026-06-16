package daemon

import (
	"context"
	"testing"

	"github.com/gngeorgiev/am/internal/config"
)

func TestServerNotifyUsesConfiguredCommand(t *testing.T) {
	srv, client := startTestServer(t)
	cfg := config.DefaultConfig()
	cfg.Notifications.Command = "am-notify --urgency low"
	cfg.Notifications.OnUnread = true
	cfg.Notifications.CooldownSeconds = 0
	srv.cfgMu.Lock()
	srv.cfg = cfg
	srv.cfgMu.Unlock()

	var gotName string
	var gotArgs []string
	oldRunner := runNotificationCommand
	runNotificationCommand = func(ctx context.Context, name string, args ...string) error {
		gotName = name
		gotArgs = append([]string(nil), args...)
		return nil
	}
	t.Cleanup(func() { runNotificationCommand = oldRunner })

	_, err := client.Call(MethodNotify, NotificationParams{
		WorkDir: srv.workDir,
		NodeID:  "node-1",
		Kind:    "unread",
		Title:   "am: node",
		Body:    "new output",
	})
	if err != nil {
		t.Fatalf("notify: %v", err)
	}

	if gotName != "am-notify" {
		t.Fatalf("expected am-notify command, got %q", gotName)
	}
	want := []string{"--urgency", "low", "am: node", "new output"}
	if len(gotArgs) != len(want) {
		t.Fatalf("expected args %v, got %v", want, gotArgs)
	}
	for i := range want {
		if gotArgs[i] != want[i] {
			t.Fatalf("expected args %v, got %v", want, gotArgs)
		}
	}
}

func TestServerNotifyAppliesCooldown(t *testing.T) {
	srv, client := startTestServer(t)
	cfg := config.DefaultConfig()
	cfg.Notifications.Command = "am-notify"
	cfg.Notifications.OnUnread = true
	cfg.Notifications.CooldownSeconds = 60
	srv.cfgMu.Lock()
	srv.cfg = cfg
	srv.cfgMu.Unlock()

	calls := 0
	oldRunner := runNotificationCommand
	runNotificationCommand = func(ctx context.Context, name string, args ...string) error {
		calls++
		return nil
	}
	t.Cleanup(func() { runNotificationCommand = oldRunner })

	params := NotificationParams{
		WorkDir: srv.workDir,
		NodeID:  "node-1",
		Kind:    "unread",
		Title:   "am: node",
		Body:    "new output",
	}
	if _, err := client.Call(MethodNotify, params); err != nil {
		t.Fatalf("notify first: %v", err)
	}
	if _, err := client.Call(MethodNotify, params); err != nil {
		t.Fatalf("notify second: %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected one notification within cooldown, got %d", calls)
	}
}
