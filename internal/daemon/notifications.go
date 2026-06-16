package daemon

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/model"
)

var runNotificationCommand = func(ctx context.Context, name string, args ...string) error {
	return exec.CommandContext(ctx, name, args...).Run()
}

type notificationLimiter struct {
	mu   sync.Mutex
	last map[string]map[model.NodeID]time.Time
}

func (l *notificationLimiter) ready(workDir string, nodeID model.NodeID, cooldown time.Duration) bool {
	if cooldown <= 0 {
		l.record(workDir, nodeID)
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.last == nil {
		l.last = make(map[string]map[model.NodeID]time.Time)
	}
	if l.last[workDir] == nil {
		l.last[workDir] = make(map[model.NodeID]time.Time)
	}
	now := time.Now()
	if last, ok := l.last[workDir][nodeID]; ok && now.Sub(last) < cooldown {
		return false
	}
	l.last[workDir][nodeID] = now
	return true
}

func (l *notificationLimiter) record(workDir string, nodeID model.NodeID) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.last == nil {
		l.last = make(map[string]map[model.NodeID]time.Time)
	}
	if l.last[workDir] == nil {
		l.last[workDir] = make(map[model.NodeID]time.Time)
	}
	l.last[workDir][nodeID] = time.Now()
}

func shouldSendNotification(cfg *config.Config, kind string) bool {
	if cfg == nil {
		cfg = config.DefaultConfig()
	}
	if !cfg.Notifications.Enabled || !cfg.Notifications.Desktop {
		return false
	}
	switch kind {
	case "attention":
		return cfg.Notifications.OnAttention
	case "unread":
		return cfg.Notifications.OnUnread
	default:
		return true
	}
}

func sendDesktopNotification(command, title, body string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if command != "" {
		parts := strings.Fields(command)
		if len(parts) == 0 {
			return
		}
		args := append(parts[1:], title, body)
		_ = runNotificationCommand(ctx, parts[0], args...)
		return
	}

	switch runtime.GOOS {
	case "darwin":
		script := `display notification ` + appleScriptQuote(body) + ` with title ` + appleScriptQuote(title)
		_ = runNotificationCommand(ctx, "osascript", "-e", script)
	case "linux":
		_ = runNotificationCommand(ctx, "notify-send", title, body)
	}
}

func appleScriptQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}
