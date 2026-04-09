package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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

func TestDetectActiveAgents(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"uuid":"msg-1","type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Agent","id":"agent-1","input":{"description":"Code review"}},{"type":"tool_use","name":"Agent","id":"agent-2","input":{"description":"Security review"}}]}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	agents := DetectActiveAgents(fp)
	if len(agents) != 2 {
		t.Fatalf("expected 2 active agents, got %d", len(agents))
	}

	descs := make(map[string]string)
	uuids := make(map[string]string)
	for _, a := range agents {
		descs[a.ToolUseID] = a.Description
		uuids[a.ToolUseID] = a.MessageUUID
	}
	if descs["agent-1"] != "Code review" {
		t.Errorf("agent-1 description = %q, want 'Code review'", descs["agent-1"])
	}
	if uuids["agent-1"] != "msg-1" {
		t.Errorf("agent-1 MessageUUID = %q, want 'msg-1'", uuids["agent-1"])
	}
}

func TestDetectActiveAgents_WithResults(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"uuid":"msg-1","type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Agent","id":"agent-1","input":{"description":"Code review"}},{"type":"tool_use","name":"Agent","id":"agent-2","input":{"description":"Security review"}}]}}`,
		`{"uuid":"msg-2","parentUuid":"msg-1","type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"agent-1","content":"done"}]}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	agents := DetectActiveAgents(fp)
	if len(agents) != 1 {
		t.Fatalf("expected 1 active agent, got %d", len(agents))
	}
	if agents[0].ToolUseID != "agent-2" {
		t.Errorf("expected agent-2, got %q", agents[0].ToolUseID)
	}
}

func TestDetectActiveAgents_AllCompleted(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"uuid":"msg-1","type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Agent","id":"agent-1","input":{"description":"Code review"}}]}}`,
		`{"uuid":"msg-2","parentUuid":"msg-1","type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"agent-1","content":"done"}]}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	agents := DetectActiveAgents(fp)
	if len(agents) != 0 {
		t.Fatalf("expected 0 active agents, got %d", len(agents))
	}
}

func TestDetectActiveAgents_IgnoresNonAgentTools(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"uuid":"msg-1","type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Read","id":"read-1","input":{"file_path":"/foo"}},{"type":"tool_use","name":"Agent","id":"agent-1","input":{"description":"Review"}}]}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	agents := DetectActiveAgents(fp)
	if len(agents) != 1 {
		t.Fatalf("expected 1 active agent (Agent only), got %d", len(agents))
	}
	if agents[0].ToolUseID != "agent-1" {
		t.Errorf("expected agent-1, got %q", agents[0].ToolUseID)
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
