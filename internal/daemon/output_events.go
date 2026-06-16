package daemon

import (
	"strings"

	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/model"
)

func sessionOutputEvent(workDir string, nodeID model.NodeID, text string, cfg *config.Config, harnessStatus string) SessionOutputData {
	kind := "output"
	if outputMatchesAttentionPattern(text, cfg) {
		kind = "attention"
	}
	harnessActive := harnessStatus == HarnessStatusActive
	return SessionOutputData{
		WorkDir:       workDir,
		NodeID:        nodeID,
		Text:          text,
		EventKind:     kind,
		EventText:     outputEventSummary(text),
		HarnessStatus: harnessStatus,
		HarnessActive: harnessActive,
	}
}

func outputMatchesAttentionPattern(text string, cfg *config.Config) bool {
	if cfg == nil {
		cfg = config.DefaultConfig()
	}
	lower := strings.ToLower(text)
	for _, pattern := range cfg.Notifications.AttentionPatterns {
		if pattern == "" {
			continue
		}
		if strings.Contains(lower, strings.ToLower(pattern)) {
			return true
		}
	}
	return false
}

func outputEventSummary(text string) string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r", "\n"))
	if text == "" {
		return ""
	}
	line := strings.TrimSpace(strings.Split(text, "\n")[0])
	const maxRunes = 48
	runes := []rune(line)
	if len(runes) > maxRunes {
		line = string(runes[:maxRunes-1]) + "…"
	}
	return line
}
