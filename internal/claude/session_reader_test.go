package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReadSessionFileUserMessage(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"type":"user","message":{"role":"user","content":"hello world"}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	result := ReadSessionFile(fp)
	if !strings.Contains(result, "User:") {
		t.Errorf("expected User: prefix, got %q", result)
	}
	if !strings.Contains(result, "hello world") {
		t.Errorf("expected message text, got %q", result)
	}
}

func TestReadSessionFileAssistantText(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Let me help you."}]}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	result := ReadSessionFile(fp)
	if !strings.Contains(result, "Assistant:") {
		t.Errorf("expected Assistant: prefix, got %q", result)
	}
	if !strings.Contains(result, "Let me help you.") {
		t.Errorf("expected assistant text, got %q", result)
	}
}

func TestReadSessionFileToolUse(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Read","id":"abc","input":{"file_path":"/foo/bar.go"}}]}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	result := ReadSessionFile(fp)
	if !strings.Contains(result, "Read:") {
		t.Errorf("expected Read tool name, got %q", result)
	}
	if !strings.Contains(result, "/foo/bar.go") {
		t.Errorf("expected file path input, got %q", result)
	}
}

func TestReadSessionFileAgentTool(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Agent","id":"abc","input":{"description":"Explore the codebase","prompt":"..."}}]}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	result := ReadSessionFile(fp)
	if !strings.Contains(result, "Agent:") {
		t.Errorf("expected Agent: prefix, got %q", result)
	}
	if !strings.Contains(result, "Explore the codebase") {
		t.Errorf("expected agent description, got %q", result)
	}
}

func TestReadSessionFileSkipsThinking(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"thinking","thinking":"secret thoughts"}]}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	result := ReadSessionFile(fp)
	if strings.Contains(result, "secret thoughts") {
		t.Errorf("thinking blocks should be excluded, got %q", result)
	}
}

func TestReadSessionFileSkipsMetadata(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"type":"permission-mode","permissionMode":"bypassPermissions"}`,
		`{"type":"file-history-snapshot","messageId":"abc"}`,
		`{"type":"system","message":{"content":"system stuff"}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	result := ReadSessionFile(fp)
	if result != "  (no messages yet)" {
		t.Errorf("expected no messages, got %q", result)
	}
}

func TestReadSessionFileToolResultInUser(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"abc","content":"file contents here"}]}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	result := ReadSessionFile(fp)
	// Tool results should be parsed but skipped in render
	if strings.Contains(result, "file contents") {
		t.Errorf("tool results should be skipped in render, got %q", result)
	}
}

func TestReadSessionFileMissing(t *testing.T) {
	result := ReadSessionFile("/nonexistent/path.jsonl")
	if !strings.Contains(result, "Error reading session") {
		t.Errorf("expected error message, got %q", result)
	}
}

func TestTruncateText(t *testing.T) {
	short := "hello"
	if got := truncateText(short, 10); got != "hello" {
		t.Errorf("expected %q, got %q", "hello", got)
	}

	long := strings.Repeat("a", 50)
	got := truncateText(long, 20)
	if len(got) != 20 {
		t.Errorf("expected length 20, got %d", len(got))
	}
	if !strings.HasSuffix(got, "...") {
		t.Errorf("expected ... suffix, got %q", got)
	}
}

func TestSummarizeInput(t *testing.T) {
	tests := []struct {
		tool  string
		input string
		want  string
	}{
		{"Read", `{"file_path":"/foo/bar.go"}`, "/foo/bar.go"},
		{"Bash", `{"command":"ls -la"}`, "ls -la"},
		{"Grep", `{"pattern":"TODO"}`, "TODO"},
		{"Unknown", `{"x":"y"}`, ""},
	}
	for _, tt := range tests {
		got := summarizeInput(tt.tool, []byte(tt.input))
		if got != tt.want {
			t.Errorf("summarizeInput(%q, %q) = %q, want %q", tt.tool, tt.input, got, tt.want)
		}
	}
}

func setupSubagentDir(t *testing.T, sessionID string, agents map[string]string, stale bool) string {
	t.Helper()
	base := t.TempDir()
	claudeBaseDir = base
	t.Cleanup(func() { claudeBaseDir = "" })

	dir := filepath.Join(base, "-tmp-test", sessionID, "subagents")
	os.MkdirAll(dir, 0o755)

	for agentID, desc := range agents {
		meta := filepath.Join(dir, "agent-"+agentID+".meta.json")
		os.WriteFile(meta, []byte(`{"description":"`+desc+`"}`), 0o644)

		jsonl := filepath.Join(dir, "agent-"+agentID+".jsonl")
		os.WriteFile(jsonl, []byte(`{"type":"user","message":{"role":"user","content":"working"}}`+"\n"), 0o644)

		if stale {
			old := time.Now().Add(-30 * time.Second)
			os.Chtimes(jsonl, old, old)
		}
	}
	return base
}

func TestDetectSubagents_ActiveSubagents(t *testing.T) {
	setupSubagentDir(t, "session-1", map[string]string{
		"abc123": "Code review",
		"def456": "Security review",
	}, false)

	agents := DetectSubagents("session-1", "/tmp/test")
	if len(agents) != 2 {
		t.Fatalf("expected 2 agents, got %d", len(agents))
	}

	descs := make(map[string]string)
	for _, a := range agents {
		descs[a.AgentID] = a.Description
	}
	if descs["abc123"] != "Code review" {
		t.Errorf("expected 'Code review', got %q", descs["abc123"])
	}
	if descs["def456"] != "Security review" {
		t.Errorf("expected 'Security review', got %q", descs["def456"])
	}
}

func TestDetectSubagents_StaleSubagents(t *testing.T) {
	setupSubagentDir(t, "session-1", map[string]string{
		"abc123": "Code review",
	}, true) // stale = .jsonl is old

	agents := DetectSubagents("session-1", "/tmp/test")
	if len(agents) != 1 {
		t.Fatalf("expected 1 agent (stale but still returned), got %d", len(agents))
	}
	if agents[0].Active {
		t.Error("expected Active=false for stale agent")
	}
}

func TestDetectSubagents_ActiveFlag(t *testing.T) {
	setupSubagentDir(t, "session-1", map[string]string{
		"abc123": "Code review",
	}, false) // fresh

	agents := DetectSubagents("session-1", "/tmp/test")
	if len(agents) != 1 {
		t.Fatalf("expected 1 agent, got %d", len(agents))
	}
	if !agents[0].Active {
		t.Error("expected Active=true for fresh agent")
	}
}

func TestDetectSubagents_NonExistentSession(t *testing.T) {
	agents := DetectSubagents("nonexistent-session", "/tmp/test")
	if agents != nil {
		t.Fatalf("expected nil, got %v", agents)
	}
}

func TestDetectSubagents_JSONLPath(t *testing.T) {
	setupSubagentDir(t, "session-1", map[string]string{
		"abc123": "Review",
	}, false)

	agents := DetectSubagents("session-1", "/tmp/test")
	if len(agents) != 1 {
		t.Fatalf("expected 1 agent, got %d", len(agents))
	}
	if !strings.Contains(agents[0].JSONLPath, "agent-abc123.jsonl") {
		t.Errorf("expected JSONLPath to contain agent filename, got %q", agents[0].JSONLPath)
	}
}

func TestReadAgentSessionFile(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"type":"user","message":{"role":"user","content":"review this code"}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Read","id":"r1","input":{"file_path":"/main.go"}}]}}`,
		`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"r1","content":"package main"}]}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"The code looks good."}]}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	content := ReadAgentSessionFile(fp)
	if content == "" {
		t.Fatal("expected non-empty content")
	}
	if !strings.Contains(content, "Read:") {
		t.Errorf("expected Read tool, got %q", content)
	}
	if !strings.Contains(content, "The code looks good.") {
		t.Errorf("expected assistant text, got %q", content)
	}
}

func TestTruncateText_UTF8(t *testing.T) {
	// Test with multi-byte UTF-8 characters (e.g. emoji, CJK)
	tests := []struct {
		name   string
		input  string
		maxLen int
		want   string
	}{
		{
			name:   "ascii within limit",
			input:  "hello",
			maxLen: 10,
			want:   "hello",
		},
		{
			name:   "ascii truncated",
			input:  "hello world",
			maxLen: 8,
			want:   "hello...",
		},
		{
			name:   "emoji within limit",
			input:  "🔥🚀✨",
			maxLen: 10,
			want:   "🔥🚀✨",
		},
		{
			name:   "emoji truncated",
			input:  "🔥🚀✨🎉💡🌟",
			maxLen: 5,
			want:   "🔥🚀...",
		},
		{
			name:   "CJK characters truncated",
			input:  "你好世界测试",
			maxLen: 5,
			want:   "你好...",
		},
		{
			name:   "exact boundary",
			input:  "abcde",
			maxLen: 5,
			want:   "abcde",
		},
		{
			name:   "one over boundary",
			input:  "abcdef",
			maxLen: 5,
			want:   "ab...",
		},
		{
			name:   "mixed ASCII and UTF8",
			input:  "hi🔥world",
			maxLen: 6,
			want:   "hi🔥...",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := truncateText(tt.input, tt.maxLen)
			if got != tt.want {
				t.Errorf("truncateText(%q, %d) = %q, want %q", tt.input, tt.maxLen, got, tt.want)
			}
		})
	}
}

func TestSummarizeInput_BashTruncation(t *testing.T) {
	// Bash commands over 60 chars should be truncated to 57 + "..."
	longCmd := strings.Repeat("x", 80)
	input := `{"command":"` + longCmd + `"}`
	got := summarizeInput("Bash", []byte(input))
	if len(got) != 60 {
		t.Errorf("expected length 60, got %d", len(got))
	}
	if !strings.HasSuffix(got, "...") {
		t.Errorf("expected ... suffix, got %q", got)
	}
}

func TestSummarizeInput_AllToolTypes(t *testing.T) {
	tests := []struct {
		tool  string
		input string
		want  string
	}{
		{"Read", `{"file_path":"/a/b.go"}`, "/a/b.go"},
		{"Write", `{"file_path":"/c/d.go"}`, "/c/d.go"},
		{"Edit", `{"file_path":"/e/f.go"}`, "/e/f.go"},
		{"Glob", `{"pattern":"**/*.go"}`, "**/*.go"},
		{"Grep", `{"pattern":"func main"}`, "func main"},
		{"Bash", `{"command":"echo hi"}`, "echo hi"},
		{"Unknown", `{"x":"y"}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.tool, func(t *testing.T) {
			got := summarizeInput(tt.tool, []byte(tt.input))
			if got != tt.want {
				t.Errorf("summarizeInput(%q) = %q, want %q", tt.tool, got, tt.want)
			}
		})
	}
}

func TestSummarizeInput_InvalidJSON(t *testing.T) {
	got := summarizeInput("Read", []byte(`not json`))
	if got != "" {
		t.Errorf("expected empty for invalid JSON, got %q", got)
	}
}

func TestReadSessionFile_EmptyFile(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "empty.jsonl")
	os.WriteFile(fp, []byte(""), 0o644)

	result := ReadSessionFile(fp)
	if result != "  (no messages yet)" {
		t.Errorf("expected no messages for empty file, got %q", result)
	}
}

func TestReadSessionFile_MalformedJSON(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "bad.jsonl")
	os.WriteFile(fp, []byte("not json\nalso bad\n"), 0o644)

	result := ReadSessionFile(fp)
	if result != "  (no messages yet)" {
		t.Errorf("expected no messages for malformed file, got %q", result)
	}
}

func TestReadSessionFile_LongAssistantTextTruncated(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	longText := strings.Repeat("a", 600)
	lines := []string{
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"` + longText + `"}]}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	result := ReadSessionFile(fp)
	// The renderMessages function truncates assistant text to 500 runes
	if strings.Contains(result, longText) {
		t.Error("expected long assistant text to be truncated")
	}
	if !strings.Contains(result, "...") {
		t.Error("expected truncation indicator '...'")
	}
}

func TestSummarizeToolResult_ShortText(t *testing.T) {
	got := summarizeToolResult([]byte(`"short result"`))
	if got != "short result" {
		t.Errorf("expected 'short result', got %q", got)
	}
}

func TestSummarizeToolResult_LongText(t *testing.T) {
	// JSON string with escaped newlines
	got := summarizeToolResult([]byte(`"line1\nline2\nline3\nline4\nline5"`))
	if !strings.Contains(got, "line1") {
		t.Errorf("expected first line, got %q", got)
	}
	if !strings.Contains(got, "2 more lines") {
		t.Errorf("expected '2 more lines', got %q", got)
	}
}

func TestSummarizeToolResult_BlockArray(t *testing.T) {
	input := `[{"type":"text","text":"block text"}]`
	got := summarizeToolResult([]byte(input))
	if got != "block text" {
		t.Errorf("expected 'block text', got %q", got)
	}
}

func TestSummarizeToolResult_EmptyBlockArray(t *testing.T) {
	input := `[{"type":"image","url":"http://example.com"}]`
	got := summarizeToolResult([]byte(input))
	if got != "(result)" {
		t.Errorf("expected '(result)' for non-text blocks, got %q", got)
	}
}

func TestSummarizeToolResult_InvalidJSON(t *testing.T) {
	got := summarizeToolResult([]byte(`not json`))
	if got != "(result)" {
		t.Errorf("expected '(result)' for invalid JSON, got %q", got)
	}
}

func TestDetectSubagents_CreatedAtPopulated(t *testing.T) {
	// Verify that DetectSubagents sets CreatedAt from the .meta.json mod time.
	base := setupSubagentDir(t, "session-1", map[string]string{
		"abc123": "test agent",
	}, false)

	// Set a known mod time on the .meta.json file.
	metaPath := filepath.Join(base, "-tmp-test", "session-1", "subagents", "agent-abc123.meta.json")
	knownTime := time.Date(2025, 6, 15, 12, 0, 0, 0, time.UTC)
	if err := os.Chtimes(metaPath, knownTime, knownTime); err != nil {
		t.Fatalf("failed to set mod time: %v", err)
	}

	agents := DetectSubagents("session-1", "/tmp/test")
	if len(agents) != 1 {
		t.Fatalf("expected 1 agent, got %d", len(agents))
	}

	if agents[0].CreatedAt.IsZero() {
		t.Fatal("expected CreatedAt to be populated, got zero time")
	}
	if !agents[0].CreatedAt.Equal(knownTime) {
		t.Errorf("expected CreatedAt=%v, got %v", knownTime, agents[0].CreatedAt)
	}
}

func TestDetectSubagents_CreatedAtZeroWhenMetaInfoFails(t *testing.T) {
	// When multiple agents exist, each should have its own CreatedAt
	// based on its own .meta.json file, not shared.
	base := setupSubagentDir(t, "session-2", map[string]string{
		"agent-a": "first",
		"agent-b": "second",
	}, false)

	// Set different times for each meta file.
	timeA := time.Date(2025, 1, 1, 10, 0, 0, 0, time.UTC)
	timeB := time.Date(2025, 6, 1, 10, 0, 0, 0, time.UTC)

	metaA := filepath.Join(base, "-tmp-test", "session-2", "subagents", "agent-agent-a.meta.json")
	metaB := filepath.Join(base, "-tmp-test", "session-2", "subagents", "agent-agent-b.meta.json")
	os.Chtimes(metaA, timeA, timeA)
	os.Chtimes(metaB, timeB, timeB)

	agents := DetectSubagents("session-2", "/tmp/test")
	if len(agents) != 2 {
		t.Fatalf("expected 2 agents, got %d", len(agents))
	}

	byID := make(map[string]ActiveAgent)
	for _, a := range agents {
		byID[a.AgentID] = a
	}

	if !byID["agent-a"].CreatedAt.Equal(timeA) {
		t.Errorf("agent-a CreatedAt: expected %v, got %v", timeA, byID["agent-a"].CreatedAt)
	}
	if !byID["agent-b"].CreatedAt.Equal(timeB) {
		t.Errorf("agent-b CreatedAt: expected %v, got %v", timeB, byID["agent-b"].CreatedAt)
	}
}
