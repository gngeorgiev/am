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

func TestDetectActiveAgents_SubtreeActive(t *testing.T) {
	// Agent's subtree messages at the end of the file → agent is active.
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"uuid":"main-1","type":"user","message":{"role":"user","content":"do review"}}`,
		`{"uuid":"agent-msg","parentUuid":"main-1","type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Agent","id":"agent-1","input":{"description":"Code review"}}]}}`,
		// Agent's subtree (these are the last lines → agent is active)
		`{"uuid":"a-1","parentUuid":"agent-msg","type":"user","message":{"role":"user","content":"reviewing"}}`,
		`{"uuid":"a-2","parentUuid":"a-1","type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Read","id":"r1","input":{"file_path":"/main.go"}}]}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	agents := DetectActiveAgents(fp)
	if len(agents) != 1 {
		t.Fatalf("expected 1 active agent, got %d", len(agents))
	}
	if agents[0].ToolUseID != "agent-1" {
		t.Errorf("expected agent-1, got %q", agents[0].ToolUseID)
	}
	if agents[0].Description != "Code review" {
		t.Errorf("expected 'Code review', got %q", agents[0].Description)
	}
	if agents[0].MessageUUID != "agent-msg" {
		t.Errorf("expected MessageUUID 'agent-msg', got %q", agents[0].MessageUUID)
	}
}

func TestDetectActiveAgents_NoRecentActivity(t *testing.T) {
	// Last lines are NOT descendants of any agent → no active agents.
	// We need enough non-agent lines to push the agent subtree out of the check window.
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"uuid":"main-1","type":"user","message":{"role":"user","content":"hello"}}`,
		`{"uuid":"agent-msg","parentUuid":"main-1","type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Agent","id":"agent-1","input":{"description":"Review"}}]}}`,
		// Agent subtree
		`{"uuid":"a-1","parentUuid":"agent-msg","type":"user","message":{"role":"user","content":"done"}}`,
		// Main conversation continues with enough lines to push agent out of window
		`{"uuid":"main-2","parentUuid":"main-1","type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"all done"}]}}`,
		`{"uuid":"main-3","parentUuid":"main-2","type":"user","message":{"role":"user","content":"thanks"}}`,
		`{"uuid":"main-4","parentUuid":"main-3","type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"welcome"}]}}`,
		`{"uuid":"main-5","parentUuid":"main-4","type":"user","message":{"role":"user","content":"bye"}}`,
		`{"uuid":"main-6","parentUuid":"main-5","type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"goodbye"}]}}`,
		`{"uuid":"main-7","parentUuid":"main-6","type":"user","message":{"role":"user","content":"more"}}`,
		`{"uuid":"main-8","parentUuid":"main-7","type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"still going"}]}}`,
		`{"uuid":"main-9","parentUuid":"main-8","type":"user","message":{"role":"user","content":"and more"}}`,
		`{"uuid":"main-10","parentUuid":"main-9","type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"yep"}]}}`,
		`{"uuid":"main-11","parentUuid":"main-10","type":"user","message":{"role":"user","content":"end"}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	agents := DetectActiveAgents(fp)
	if len(agents) != 0 {
		t.Fatalf("expected 0 active agents (main conversation resumed), got %d", len(agents))
	}
}

func TestDetectActiveAgents_OldFile(t *testing.T) {
	// File not recently modified → no active agents.
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"uuid":"main-1","type":"user","message":{"role":"user","content":"hello"}}`,
		`{"uuid":"agent-msg","parentUuid":"main-1","type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Agent","id":"agent-1","input":{"description":"Review"}}]}}`,
		`{"uuid":"a-1","parentUuid":"agent-msg","type":"user","message":{"role":"user","content":"working"}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
	// Backdate the file
	old := time.Now().Add(-30 * time.Second)
	os.Chtimes(fp, old, old)

	agents := DetectActiveAgents(fp)
	if len(agents) != 0 {
		t.Fatalf("expected 0 agents for old file, got %d", len(agents))
	}
}

func TestDetectActiveAgents_TwoParallelAgents(t *testing.T) {
	// Two agents with interleaved subtree messages at the end.
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"uuid":"main-1","type":"user","message":{"role":"user","content":"review"}}`,
		`{"uuid":"agent-msg","parentUuid":"main-1","type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Agent","id":"agent-1","input":{"description":"Code review"}},{"type":"tool_use","name":"Agent","id":"agent-2","input":{"description":"Security review"}}]}}`,
		// Interleaved subtree messages from both agents
		`{"uuid":"a1-1","parentUuid":"agent-msg","type":"user","message":{"role":"user","content":"code work"}}`,
		`{"uuid":"a2-1","parentUuid":"agent-msg","type":"user","message":{"role":"user","content":"security work"}}`,
		`{"uuid":"a1-2","parentUuid":"a1-1","type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"reading code"}]}}`,
		`{"uuid":"a2-2","parentUuid":"a2-1","type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"checking security"}]}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	agents := DetectActiveAgents(fp)
	if len(agents) != 2 {
		t.Fatalf("expected 2 active agents, got %d", len(agents))
	}
	descs := make(map[string]bool)
	for _, a := range agents {
		descs[a.Description] = true
	}
	if !descs["Code review"] || !descs["Security review"] {
		t.Errorf("expected both agents, got %v", descs)
	}
}

func TestReadAgentConversation(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		// Main conversation
		`{"uuid":"main-1","type":"user","message":{"role":"user","content":"do a review"}}`,
		// Assistant spawns agent
		`{"uuid":"main-2","parentUuid":"main-1","type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Agent","id":"agent-1","input":{"description":"Code review"}}]}}`,
		// Agent's own conversation (descendants of main-2)
		`{"uuid":"agent-1-1","parentUuid":"main-2","type":"user","message":{"role":"user","content":"review the code"}}`,
		`{"uuid":"agent-1-2","parentUuid":"agent-1-1","type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Read","id":"read-1","input":{"file_path":"/src/main.go"}}]}}`,
		`{"uuid":"agent-1-3","parentUuid":"agent-1-2","type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"read-1","content":"package main"}]}}`,
		`{"uuid":"agent-1-4","parentUuid":"agent-1-3","type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"The code looks good."}]}}`,
		// Back to main conversation
		`{"uuid":"main-3","parentUuid":"main-2","type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"agent-1","content":"review complete"}]}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	content := ReadAgentConversation(fp, "main-2")
	if content == "" {
		t.Fatal("expected non-empty agent conversation")
	}
	// Should contain the agent's tool use and response
	if !strings.Contains(content, "Read:") {
		t.Errorf("expected Read tool in agent conversation, got %q", content)
	}
	if !strings.Contains(content, "The code looks good.") {
		t.Errorf("expected agent response text, got %q", content)
	}
	// Should NOT contain the main user's prompt
	if strings.Contains(content, "do a review") {
		t.Error("agent conversation should not contain main user prompt")
	}
}

func TestReadAgentConversation_EmptyPath(t *testing.T) {
	result := ReadAgentConversation("", "some-uuid")
	if result != "" {
		t.Errorf("expected empty string for empty path, got %q", result)
	}
}

func TestReadAgentConversation_EmptyUUID(t *testing.T) {
	result := ReadAgentConversation("/some/path.jsonl", "")
	if result != "" {
		t.Errorf("expected empty string for empty UUID, got %q", result)
	}
}

func TestReadAgentConversation_NonExistentFile(t *testing.T) {
	result := ReadAgentConversation("/nonexistent/file.jsonl", "some-uuid")
	if result != "" {
		t.Errorf("expected empty string for non-existent file, got %q", result)
	}
}

func TestReadAgentConversation_NoDescendants(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"uuid":"main-1","type":"user","message":{"role":"user","content":"hello"}}`,
		`{"uuid":"main-2","parentUuid":"main-1","type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"hi"}]}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	// No messages descend from "nonexistent-uuid"
	result := ReadAgentConversation(fp, "nonexistent-uuid")
	if result != "" {
		t.Errorf("expected empty string when no descendants found, got %q", result)
	}
}

func TestReadAgentConversation_NestedBFS(t *testing.T) {
	// Test that BFS collects deeply nested descendants (agent→child→grandchild).
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"uuid":"root","type":"user","message":{"role":"user","content":"start"}}`,
		`{"uuid":"agent-msg","parentUuid":"root","type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Agent","id":"a1","input":{"description":"deep agent"}}]}}`,
		`{"uuid":"child-1","parentUuid":"agent-msg","type":"user","message":{"role":"user","content":"level 1"}}`,
		`{"uuid":"child-2","parentUuid":"child-1","type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"level 2 response"}]}}`,
		`{"uuid":"child-3","parentUuid":"child-2","type":"user","message":{"role":"user","content":"level 3"}}`,
		`{"uuid":"child-4","parentUuid":"child-3","type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"level 4 deep"}]}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	content := ReadAgentConversation(fp, "agent-msg")
	if content == "" {
		t.Fatal("expected non-empty result for nested agent")
	}
	if !strings.Contains(content, "level 1") {
		t.Error("expected level 1 user message")
	}
	if !strings.Contains(content, "level 2 response") {
		t.Error("expected level 2 assistant message")
	}
	if !strings.Contains(content, "level 4 deep") {
		t.Error("expected level 4 deeply nested message")
	}
	// Root message should not appear
	if strings.Contains(content, "start") {
		t.Error("root message should not appear in agent conversation")
	}
}

func TestReadAgentConversation_TwoAgentsSameFile(t *testing.T) {
	// Two agents spawned from the same parent — each should see only its own subtree.
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"uuid":"user-1","type":"user","message":{"role":"user","content":"original prompt"}}`,
		`{"uuid":"asst-1","parentUuid":"user-1","type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Agent","id":"a1","input":{"description":"agent A"}},{"type":"tool_use","name":"Agent","id":"a2","input":{"description":"agent B"}}]}}`,
		// Agent A subtree
		`{"uuid":"a-child-1","parentUuid":"asst-1","type":"user","message":{"role":"user","content":"agent A work"}}`,
		`{"uuid":"a-child-2","parentUuid":"a-child-1","type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"agent A result"}]}}`,
		// Agent B subtree (also descends from asst-1)
		`{"uuid":"b-child-1","parentUuid":"asst-1","type":"user","message":{"role":"user","content":"agent B work"}}`,
		`{"uuid":"b-child-2","parentUuid":"b-child-1","type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"agent B result"}]}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	// Both agents share the same parent message UUID (asst-1), so ReadAgentConversation
	// for asst-1 should include both subtrees (since they are descendants).
	content := ReadAgentConversation(fp, "asst-1")
	if !strings.Contains(content, "agent A work") {
		t.Error("expected agent A work in combined conversation")
	}
	if !strings.Contains(content, "agent B result") {
		t.Error("expected agent B result in combined conversation")
	}
	// Original prompt should NOT appear
	if strings.Contains(content, "original prompt") {
		t.Error("original prompt should not appear in agent conversation")
	}
}

func TestReadAgentConversation_MalformedLines(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"uuid":"root","type":"user","message":{"role":"user","content":"start"}}`,
		`not valid json at all`,
		`{"uuid":"agent-msg","parentUuid":"root","type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Agent","id":"a1","input":{"description":"test"}}]}}`,
		`{"uuid":"child-1","parentUuid":"agent-msg","type":"user","message":{"role":"user","content":"agent task"}}`,
		`{"uuid":"child-2","parentUuid":"child-1","type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"agent done"}]}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	// Should handle malformed lines gracefully
	content := ReadAgentConversation(fp, "agent-msg")
	if content == "" {
		t.Fatal("expected non-empty result despite malformed lines")
	}
	if !strings.Contains(content, "agent done") {
		t.Errorf("expected agent response, got %q", content)
	}
}

func TestDetectActiveAgents_EmptyFile(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "empty.jsonl")
	os.WriteFile(fp, []byte(""), 0o644)

	agents := DetectActiveAgents(fp)
	if len(agents) != 0 {
		t.Fatalf("expected 0 agents for empty file, got %d", len(agents))
	}
}

func TestDetectActiveAgents_NonExistentFile(t *testing.T) {
	agents := DetectActiveAgents("/nonexistent/path.jsonl")
	if agents != nil {
		t.Fatalf("expected nil for non-existent file, got %v", agents)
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
