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
