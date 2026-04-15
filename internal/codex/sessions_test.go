package codex

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDetectLatestSessionEmpty(t *testing.T) {
	dir := t.TempDir()
	SetBaseDir(dir)
	t.Cleanup(func() { SetBaseDir("") })

	got := DetectLatestSession()
	if got != "" {
		t.Fatalf("expected empty string for empty dir, got %q", got)
	}
}

func TestDetectLatestSessionFlat(t *testing.T) {
	dir := t.TempDir()
	SetBaseDir(dir)
	t.Cleanup(func() { SetBaseDir("") })

	// Create two session files with different timestamps.
	older := filepath.Join(dir, "rollout-2026-01-01T00-00-00-aaaa1111-2222-3333-4444-555566667777.jsonl")
	newer := filepath.Join(dir, "rollout-2026-01-02T00-00-00-bbbb1111-2222-3333-4444-555566667777.jsonl")

	os.WriteFile(older, []byte("{}"), 0o644)
	time.Sleep(50 * time.Millisecond)
	os.WriteFile(newer, []byte("{}"), 0o644)

	got := DetectLatestSession()
	if got != "bbbb1111-2222-3333-4444-555566667777" {
		t.Fatalf("expected UUID from newer file, got %q", got)
	}
}

func TestDetectLatestSessionNested(t *testing.T) {
	dir := t.TempDir()
	SetBaseDir(dir)
	t.Cleanup(func() { SetBaseDir("") })

	// Create nested directory structure like real Codex.
	dayDir := filepath.Join(dir, "2026", "04", "15")
	os.MkdirAll(dayDir, 0o755)

	older := filepath.Join(dayDir, "rollout-2026-04-15T10-00-00-aaaa1111-2222-3333-4444-555566660001.jsonl")
	newer := filepath.Join(dayDir, "rollout-2026-04-15T11-00-00-bbbb2222-3333-4444-5555-666677778888.jsonl")

	os.WriteFile(older, []byte("{}"), 0o644)
	time.Sleep(50 * time.Millisecond)
	os.WriteFile(newer, []byte("{}"), 0o644)

	got := DetectLatestSession()
	if got != "bbbb2222-3333-4444-5555-666677778888" {
		t.Fatalf("expected UUID from nested newer file, got %q", got)
	}
}

func TestDetectLatestSessionSkipsNonJsonl(t *testing.T) {
	dir := t.TempDir()
	SetBaseDir(dir)
	t.Cleanup(func() { SetBaseDir("") })

	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("hello"), 0o644)

	got := DetectLatestSession()
	if got != "" {
		t.Fatalf("expected empty for non-jsonl files, got %q", got)
	}
}

func TestExtractSessionID(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		want     string
	}{
		{
			name:     "standard codex filename",
			filename: "rollout-2026-03-09T10-13-18-019cd1a8-6034-7530-b4eb-883982aa7d4d.jsonl",
			want:     "019cd1a8-6034-7530-b4eb-883982aa7d4d",
		},
		{
			name:     "plain uuid filename",
			filename: "abcd1234-5678-9abc-def0-123456789abc.jsonl",
			want:     "abcd1234-5678-9abc-def0-123456789abc",
		},
		{
			name:     "no uuid fallback",
			filename: "session-data.jsonl",
			want:     "session-data",
		},
		{
			name:     "no extension no uuid",
			filename: "plain-name",
			want:     "plain-name",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractSessionID(tt.filename)
			if got != tt.want {
				t.Errorf("extractSessionID(%q) = %q, want %q", tt.filename, got, tt.want)
			}
		})
	}
}

func TestSessionsDirDefault(t *testing.T) {
	SetBaseDir("")
	dir := SessionsDir()
	home, _ := os.UserHomeDir()
	expected := filepath.Join(home, ".codex", "sessions")
	if dir != expected {
		t.Fatalf("expected %q, got %q", expected, dir)
	}
}
