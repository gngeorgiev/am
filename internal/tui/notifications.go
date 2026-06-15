package tui

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

var runNotificationCommand = func(ctx context.Context, name string, args ...string) error {
	return exec.CommandContext(ctx, name, args...).Run()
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
