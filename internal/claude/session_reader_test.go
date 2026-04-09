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
		// Assistant spawns two agents.
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Agent","id":"agent-1","input":{"description":"Code review"}},{"type":"tool_use","name":"Agent","id":"agent-2","input":{"description":"Security review"}}]}}`,
	}
	os.WriteFile(fp, []byte(strings.Join(lines, "\n")+"\n"), 0o644)

	// Both agents should be active (no results yet).
	agents := DetectActiveAgents(fp)
	if len(agents) != 2 {
		t.Fatalf("expected 2 active agents, got %d", len(agents))
	}

	descs := make(map[string]string)
	for _, a := range agents {
		descs[a.ToolUseID] = a.Description
	}
	if descs["agent-1"] != "Code review" {
		t.Errorf("agent-1 description = %q, want 'Code review'", descs["agent-1"])
	}
	if descs["agent-2"] != "Security review" {
		t.Errorf("agent-2 description = %q, want 'Security review'", descs["agent-2"])
	}
}

func TestDetectActiveAgents_WithResults(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Agent","id":"agent-1","input":{"description":"Code review"}},{"type":"tool_use","name":"Agent","id":"agent-2","input":{"description":"Security review"}}]}}`,
		// agent-1 completed.
		`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"agent-1","content":"done"}]}}`,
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
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Agent","id":"agent-1","input":{"description":"Code review"}}]}}`,
		`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"agent-1","content":"done"}]}}`,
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
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Read","id":"read-1","input":{"file_path":"/foo"}},{"type":"tool_use","name":"Agent","id":"agent-1","input":{"description":"Review"}}]}}`,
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
