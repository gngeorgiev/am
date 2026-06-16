package daemon

import (
	"strings"
	"sync"
	"time"

	"github.com/gngeorgiev/am/internal/model"
)

const (
	HarnessStatusActive  = "active"
	HarnessStatusIdle    = "idle"
	HarnessStatusStopped = "stopped"
)

type harnessActivityTracker struct {
	mu        sync.Mutex
	lastInput map[string]map[model.NodeID]daemonInputEcho
	statuses  map[string]map[model.NodeID]string
	versions  map[string]map[model.NodeID]int64
}

type daemonInputEcho struct {
	text string
	at   time.Time
}

const daemonEchoSuppressWindow = 750 * time.Millisecond

const daemonActiveDuration = 2 * time.Second

func (t *harnessActivityTracker) recordInput(workDir string, nodeID model.NodeID, input string) {
	if nodeID == "" || input == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.lastInput == nil {
		t.lastInput = make(map[string]map[model.NodeID]daemonInputEcho)
	}
	if strings.ContainsAny(input, "\r\n") {
		if t.lastInput[workDir] != nil {
			delete(t.lastInput[workDir], nodeID)
		}
		return
	}
	if t.lastInput[workDir] == nil {
		t.lastInput[workDir] = make(map[model.NodeID]daemonInputEcho)
	}
	t.lastInput[workDir][nodeID] = daemonInputEcho{text: input, at: time.Now()}
}

func (t *harnessActivityTracker) outputActive(workDir string, nodeID model.NodeID, text string) bool {
	t.mu.Lock()
	echo, ok := t.lastInput[workDir][nodeID]
	t.mu.Unlock()
	if !ok || time.Since(echo.at) > daemonEchoSuppressWindow {
		return true
	}
	if !strings.ContainsAny(text, "\r\n") {
		return false
	}
	return !looksLikeLocalEcho(text, echo.text)
}

func (t *harnessActivityTracker) setStatus(workDir string, nodeID model.NodeID, status string) (changed bool, version int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ensureStatusMaps(workDir)
	if t.statuses[workDir][nodeID] == status {
		return false, t.versions[workDir][nodeID]
	}
	t.statuses[workDir][nodeID] = status
	t.versions[workDir][nodeID]++
	return true, t.versions[workDir][nodeID]
}

func (t *harnessActivityTracker) status(workDir string, nodeID model.NodeID) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.statuses[workDir] == nil {
		return HarnessStatusStopped
	}
	if status := t.statuses[workDir][nodeID]; status != "" {
		return status
	}
	return HarnessStatusStopped
}

func (t *harnessActivityTracker) statusesFor(workDir string) map[model.NodeID]string {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make(map[model.NodeID]string, len(t.statuses[workDir]))
	for nodeID, status := range t.statuses[workDir] {
		out[nodeID] = status
	}
	return out
}

func (t *harnessActivityTracker) version(workDir string, nodeID model.NodeID) int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.versions[workDir] == nil {
		return 0
	}
	return t.versions[workDir][nodeID]
}

func (t *harnessActivityTracker) ensureStatusMaps(workDir string) {
	if t.statuses == nil {
		t.statuses = make(map[string]map[model.NodeID]string)
	}
	if t.versions == nil {
		t.versions = make(map[string]map[model.NodeID]int64)
	}
	if t.statuses[workDir] == nil {
		t.statuses[workDir] = make(map[model.NodeID]string)
	}
	if t.versions[workDir] == nil {
		t.versions[workDir] = make(map[model.NodeID]int64)
	}
}

func looksLikeLocalEcho(output, input string) bool {
	out := normalizeEchoText(output)
	in := normalizeEchoText(input)
	if out == "" || in == "" {
		return false
	}
	return out == in || strings.Contains(in, out) || strings.Contains(out, in)
}

func normalizeEchoText(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\n", "")
	s = strings.ReplaceAll(s, "\x1b[?2004h", "")
	s = strings.ReplaceAll(s, "\x1b[?2004l", "")
	return strings.TrimSpace(s)
}
