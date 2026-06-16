package daemon

import (
	"strings"
	"testing"

	"github.com/gngeorgiev/am/internal/config"
)

func TestSessionOutputEventClassifiesAttentionFromConfig(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Notifications.AttentionPatterns = []string{"custom approval"}

	event := sessionOutputEvent("/tmp/project", "node-1", "needs CUSTOM APPROVAL now", cfg, HarnessStatusActive)

	if event.EventKind != "attention" {
		t.Fatalf("expected attention event, got %q", event.EventKind)
	}
	if event.EventText != "needs CUSTOM APPROVAL now" {
		t.Fatalf("expected summarized event text, got %q", event.EventText)
	}
	if !event.HarnessActive || event.HarnessStatus != HarnessStatusActive {
		t.Fatalf("expected active harness status, active=%v status=%q", event.HarnessActive, event.HarnessStatus)
	}
}

func TestSessionOutputEventSummarizesFirstLine(t *testing.T) {
	text := strings.Repeat("x", 80) + "\nsecond line"

	event := sessionOutputEvent("/tmp/project", "node-1", text, config.DefaultConfig(), HarnessStatusIdle)

	if event.EventKind != "output" {
		t.Fatalf("expected output event, got %q", event.EventKind)
	}
	if len([]rune(event.EventText)) != 48 {
		t.Fatalf("expected 48-rune summary, got %d: %q", len([]rune(event.EventText)), event.EventText)
	}
	if !strings.HasSuffix(event.EventText, "…") {
		t.Fatalf("expected ellipsis suffix, got %q", event.EventText)
	}
}
