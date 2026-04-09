package pty

import (
	"testing"
)

func TestDetectSubagentsFromPS(t *testing.T) {
	psOutput := `  PID  PPID COMMAND
    1     0 /sbin/init
  100     1 /usr/bin/daemon --workdir /home/user/proj
  200   100 /usr/local/bin/claude --dangerously-skip-permissions --session-id aaaa-bbbb
  300   200 npm exec @upstash/context7-mcp
  400   200 /usr/local/bin/claude --dangerously-skip-permissions --session-id cccc-dddd
  500   400 gopls
  600   200 /usr/local/bin/claude --dangerously-skip-permissions --session-id eeee-ffff
  700   100 /usr/local/bin/claude --dangerously-skip-permissions --session-id xxxx-yyyy
  800   700 /usr/local/bin/claude --dangerously-skip-permissions --session-id zzzz-wwww
`

	// Detect subagents of PID 200 (a claude session)
	results := detectSubagentsFromPS(200, psOutput)

	if len(results) != 2 {
		t.Fatalf("expected 2 subagents, got %d", len(results))
	}

	// Should find PIDs 400 and 600 (direct child claude processes)
	foundIDs := make(map[int]string)
	for _, r := range results {
		foundIDs[r.PID] = r.SessionID
	}

	if sid, ok := foundIDs[400]; !ok || sid != "cccc-dddd" {
		t.Errorf("expected subagent pid=400 session=cccc-dddd, got ok=%v sid=%q", ok, sid)
	}
	if sid, ok := foundIDs[600]; !ok || sid != "eeee-ffff" {
		t.Errorf("expected subagent pid=600 session=eeee-ffff, got ok=%v sid=%q", ok, sid)
	}
}

func TestDetectSubagentsMultiFromPS(t *testing.T) {
	psOutput := `  PID  PPID COMMAND
    1     0 /sbin/init
  100     1 /usr/bin/daemon
  200   100 /usr/local/bin/claude --session-id aaaa
  300   200 /usr/local/bin/claude --session-id bbbb
  400   200 gopls
  700   100 /usr/local/bin/claude --session-id cccc
  800   700 /usr/local/bin/claude --session-id dddd
`

	// Detect subagents for both PID 200 and PID 700 in a single pass.
	results := detectSubagentsMultiFromPS([]int{200, 700}, psOutput)

	// PID 200 should have subagent 300.
	if len(results[200]) != 1 {
		t.Fatalf("expected 1 subagent for pid 200, got %d", len(results[200]))
	}
	if results[200][0].PID != 300 || results[200][0].SessionID != "bbbb" {
		t.Errorf("unexpected subagent for 200: %+v", results[200][0])
	}

	// PID 700 should have subagent 800.
	if len(results[700]) != 1 {
		t.Fatalf("expected 1 subagent for pid 700, got %d", len(results[700]))
	}
	if results[700][0].PID != 800 || results[700][0].SessionID != "dddd" {
		t.Errorf("unexpected subagent for 700: %+v", results[700][0])
	}
}

func TestDetectSubagentsNested(t *testing.T) {
	psOutput := `  PID  PPID COMMAND
  100     1 /usr/bin/daemon
  200   100 /usr/local/bin/claude --session-id aaaa
  300   200 /bin/sh -c something
  400   300 /usr/local/bin/claude --session-id bbbb
`

	// PID 400 is a grandchild claude process (via sh wrapper)
	results := detectSubagentsFromPS(200, psOutput)

	if len(results) != 1 {
		t.Fatalf("expected 1 subagent, got %d", len(results))
	}
	if results[0].PID != 400 {
		t.Errorf("expected pid 400, got %d", results[0].PID)
	}
	if results[0].SessionID != "bbbb" {
		t.Errorf("expected session bbbb, got %q", results[0].SessionID)
	}
}

func TestDetectSubagentsNoChildren(t *testing.T) {
	psOutput := `  PID  PPID COMMAND
  100     1 /usr/bin/daemon
  200   100 /usr/local/bin/claude --session-id aaaa
  300   200 gopls
`

	results := detectSubagentsFromPS(200, psOutput)
	if len(results) != 0 {
		t.Fatalf("expected 0 subagents, got %d", len(results))
	}
}

func TestIsClaudeProcess(t *testing.T) {
	tests := []struct {
		cmd  string
		want bool
	}{
		{"/usr/local/bin/claude --session-id foo", true},
		{"claude --session-id foo", true},
		{"/Users/me/.local/bin/claude --dangerously-skip-permissions", true},
		{"npm exec @upstash/context7-mcp", false},
		{"gopls", false},
		{"/bin/sh -c claude", false}, // "claude" is an arg, not the binary
		{"", false},
	}

	for _, tt := range tests {
		got := isClaudeProcess(tt.cmd)
		if got != tt.want {
			t.Errorf("isClaudeProcess(%q) = %v, want %v", tt.cmd, got, tt.want)
		}
	}
}

func TestExtractSessionID(t *testing.T) {
	tests := []struct {
		cmd  string
		want string
	}{
		{"claude --session-id abc-123", "abc-123"},
		{"claude --dangerously-skip-permissions --session-id abc-123", "abc-123"},
		{"claude -r abc-123", ""},
		{"claude", ""},
		{"claude --session-id", ""},
	}

	for _, tt := range tests {
		got := extractSessionID(tt.cmd)
		if got != tt.want {
			t.Errorf("extractSessionID(%q) = %q, want %q", tt.cmd, got, tt.want)
		}
	}
}
