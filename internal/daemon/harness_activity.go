package daemon

import (
	"strings"
	"sync"
	"time"

	"github.com/gngeorgiev/am/internal/model"
)

type harnessActivityTracker struct {
	mu        sync.Mutex
	lastInput map[string]map[model.NodeID]daemonInputEcho
}

type daemonInputEcho struct {
	text string
	at   time.Time
}

const daemonEchoSuppressWindow = 750 * time.Millisecond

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
