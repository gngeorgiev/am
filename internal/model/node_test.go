package model

import (
	"encoding/json"
	"testing"
)

func TestToolOrDefault_Empty(t *testing.T) {
	n := &TreeNode{}
	if got := n.ToolOrDefault(); got != ToolClaude {
		t.Errorf("expected %q for empty Tool, got %q", ToolClaude, got)
	}
}

func TestToolOrDefault_Claude(t *testing.T) {
	n := &TreeNode{Tool: ToolClaude}
	if got := n.ToolOrDefault(); got != ToolClaude {
		t.Errorf("expected %q, got %q", ToolClaude, got)
	}
}

func TestToolOrDefault_Codex(t *testing.T) {
	n := &TreeNode{Tool: ToolCodex}
	if got := n.ToolOrDefault(); got != ToolCodex {
		t.Errorf("expected %q, got %q", ToolCodex, got)
	}
}

func TestToolOrDefault_OpenCode(t *testing.T) {
	n := &TreeNode{Tool: ToolOpenCode}
	if got := n.ToolOrDefault(); got != ToolOpenCode {
		t.Errorf("expected %q, got %q", ToolOpenCode, got)
	}
}

func TestToolOrDefault_Unknown(t *testing.T) {
	n := &TreeNode{Tool: "unknown"}
	if got := n.ToolOrDefault(); got != "unknown" {
		t.Errorf("expected passthrough %q, got %q", "unknown", got)
	}
}

func TestValidTools(t *testing.T) {
	if !ValidTools[ToolClaude] {
		t.Error("expected ValidTools to contain claude")
	}
	if !ValidTools[ToolCodex] {
		t.Error("expected ValidTools to contain codex")
	}
	if !ValidTools[ToolOpenCode] {
		t.Error("expected ValidTools to contain opencode")
	}
	if ValidTools["invalid"] {
		t.Error("expected ValidTools to not contain 'invalid'")
	}
	if ValidTools[""] {
		t.Error("expected ValidTools to not contain empty string")
	}
}

func TestToolConstants(t *testing.T) {
	if ToolClaude != "claude" {
		t.Errorf("expected ToolClaude=%q, got %q", "claude", ToolClaude)
	}
	if ToolCodex != "codex" {
		t.Errorf("expected ToolCodex=%q, got %q", "codex", ToolCodex)
	}
	if ToolOpenCode != "opencode" {
		t.Errorf("expected ToolOpenCode=%q, got %q", "opencode", ToolOpenCode)
	}
}

func TestToolOmitEmptyJSON(t *testing.T) {
	// Empty Tool should be omitted from JSON (backward compat).
	n := &TreeNode{ID: "test", Tool: ""}
	data, err := json.Marshal(n)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	json.Unmarshal(data, &m)
	if _, ok := m["tool"]; ok {
		t.Error("expected 'tool' field to be omitted when empty")
	}
}

func TestToolPresentInJSON(t *testing.T) {
	n := &TreeNode{ID: "test", Tool: "codex"}
	data, err := json.Marshal(n)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	json.Unmarshal(data, &m)
	if m["tool"] != "codex" {
		t.Errorf("expected tool=%q in JSON, got %v", "codex", m["tool"])
	}
}

func TestToolBackwardCompatDeserialization(t *testing.T) {
	// Old state files have no "tool" field.
	data := `{"id":"abc","name":"session-1","session_id":"uuid-1"}`
	var n TreeNode
	if err := json.Unmarshal([]byte(data), &n); err != nil {
		t.Fatal(err)
	}
	if n.Tool != "" {
		t.Errorf("expected empty Tool from old JSON, got %q", n.Tool)
	}
	if got := n.ToolOrDefault(); got != ToolClaude {
		t.Errorf("expected ToolOrDefault=%q for old JSON, got %q", ToolClaude, got)
	}
}
