package claude

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// SessionMessage represents a parsed message from a Claude session JSONL file.
type SessionMessage struct {
	Type    string // "user", "assistant", "tool_use", "tool_result", "system"
	Text    string // rendered text content
	ToolUse *ToolUseInfo
}

// ToolUseInfo describes a tool invocation.
type ToolUseInfo struct {
	Name        string
	Description string // for Agent tool, the description field
	Input       string // abbreviated input
}

// ReadSession reads a Claude Code JSONL session file and returns
// a formatted string suitable for display in a terminal pane.
func ReadSession(sessionID, workDir string) string {
	fp := SessionFilePath(sessionID, workDir)
	if fp == "" {
		return fmt.Sprintf("  Session file not found for %s", sessionID)
	}
	return ReadSessionFile(fp)
}

// SessionFilePath returns the path to a session's JSONL file.
func SessionFilePath(sessionID, workDir string) string {
	base := claudeProjectsDir()
	if base == "" {
		return ""
	}
	dirName := strings.ReplaceAll(workDir, string(filepath.Separator), "-")
	fp := filepath.Join(base, dirName, sessionID+".jsonl")
	if _, err := os.Stat(fp); err != nil {
		return ""
	}
	return fp
}

// claudeBaseDir overrides the base directory for tests. Empty = use default.
var claudeBaseDir string

func claudeProjectsDir() string {
	if claudeBaseDir != "" {
		return claudeBaseDir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".claude", "projects")
}

// ReadSessionFile reads and formats a JSONL session file.
func ReadSessionFile(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Sprintf("  Error reading session: %v", err)
	}
	defer f.Close()

	var messages []SessionMessage
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024) // 1MB line buffer
	for scanner.Scan() {
		msgs := parseLine(scanner.Bytes())
		messages = append(messages, msgs...)
	}

	if len(messages) == 0 {
		return "  (no messages yet)"
	}

	return renderMessages(messages)
}

// ActiveAgent describes a detected subagent.
type ActiveAgent struct {
	AgentID     string    // directory-level agent ID (e.g. "ab133ab9f41687e7e")
	Description string    // from .meta.json
	JSONLPath   string    // path to the subagent's own .jsonl file
	Active      bool      // true if .jsonl was recently modified
	CreatedAt   time.Time // .meta.json modification time (proxy for creation time)
}

// DetectSubagents finds subagents by scanning the subagents/ directory
// under the session's project dir. Returns all subagents that have both
// a .meta.json and .jsonl file. The Active flag indicates whether the
// .jsonl was modified within the last 10 seconds.
func DetectSubagents(sessionID, workDir string) []ActiveAgent {
	dir := SubagentsDir(sessionID, workDir)
	if dir == "" {
		return nil
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	var result []ActiveAgent
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".meta.json") {
			continue
		}

		agentID := strings.TrimPrefix(strings.TrimSuffix(name, ".meta.json"), "agent-")
		jsonlPath := filepath.Join(dir, "agent-"+agentID+".jsonl")

		jsonlInfo, err := os.Stat(jsonlPath)
		if err != nil {
			continue
		}
		active := time.Since(jsonlInfo.ModTime()) <= 10*time.Second

		metaPath := filepath.Join(dir, name)
		desc := readAgentMeta(metaPath)

		metaInfo, _ := e.Info()
		var createdAt time.Time
		if metaInfo != nil {
			createdAt = metaInfo.ModTime()
		}

		result = append(result, ActiveAgent{
			AgentID:     agentID,
			Description: desc,
			JSONLPath:   jsonlPath,
			Active:      active,
			CreatedAt:   createdAt,
		})
	}
	return result
}

// SubagentsDir returns the subagents directory for a session.
func SubagentsDir(sessionID, workDir string) string {
	base := claudeProjectsDir()
	if base == "" {
		return ""
	}
	dirName := strings.ReplaceAll(workDir, string(filepath.Separator), "-")
	dir := filepath.Join(base, dirName, sessionID, "subagents")
	if _, err := os.Stat(dir); err != nil {
		return ""
	}
	return dir
}

func readAgentMeta(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var meta struct {
		Description string `json:"description"`
	}
	json.Unmarshal(data, &meta)
	return meta.Description
}

// ReadAgentSessionFile reads and renders a subagent's own JSONL conversation file.
func ReadAgentSessionFile(jsonlPath string) string {
	return ReadSessionFile(jsonlPath)
}

// jsonMsg is the raw JSONL line structure.
type jsonMsg struct {
	Type    string          `json:"type"`
	Message json.RawMessage `json:"message"`
}

// msgContent is the message envelope.
type msgContent struct {
	Role    string            `json:"role"`
	Content json.RawMessage   `json:"content"`
}

// contentBlock is a single block within message content.
type contentBlock struct {
	Type        string          `json:"type"`
	Text        string          `json:"text"`
	Name        string          `json:"name"`        // tool_use
	ID          string          `json:"id"`           // tool_use
	Input       json.RawMessage `json:"input"`        // tool_use
	ToolUseID   string          `json:"tool_use_id"`  // tool_result
	Content     json.RawMessage `json:"content"`      // tool_result
}

func parseLine(line []byte) []SessionMessage {
	var raw jsonMsg
	if err := json.Unmarshal(line, &raw); err != nil {
		return nil
	}

	switch raw.Type {
	case "user":
		return parseUserMessage(raw.Message)
	case "assistant":
		return parseAssistantMessage(raw.Message)
	default:
		return nil
	}
}

func parseUserMessage(data json.RawMessage) []SessionMessage {
	var mc msgContent
	if err := json.Unmarshal(data, &mc); err != nil {
		return nil
	}

	// Content can be a string or array.
	var text string
	if err := json.Unmarshal(mc.Content, &text); err == nil {
		if text != "" {
			return []SessionMessage{{Type: "user", Text: text}}
		}
		return nil
	}

	// Array of content blocks — look for text and tool_result.
	var blocks []contentBlock
	if err := json.Unmarshal(mc.Content, &blocks); err != nil {
		return nil
	}

	var msgs []SessionMessage
	for _, b := range blocks {
		switch b.Type {
		case "text":
			if b.Text != "" {
				msgs = append(msgs, SessionMessage{Type: "user", Text: b.Text})
			}
		case "tool_result":
			summary := summarizeToolResult(b.Content)
			msgs = append(msgs, SessionMessage{Type: "tool_result", Text: summary})
		}
	}
	return msgs
}

func parseAssistantMessage(data json.RawMessage) []SessionMessage {
	var mc msgContent
	if err := json.Unmarshal(data, &mc); err != nil {
		return nil
	}

	var blocks []contentBlock
	if err := json.Unmarshal(mc.Content, &blocks); err != nil {
		return nil
	}

	var msgs []SessionMessage
	for _, b := range blocks {
		switch b.Type {
		case "text":
			if b.Text != "" {
				msgs = append(msgs, SessionMessage{Type: "assistant", Text: b.Text})
			}
		case "tool_use":
			info := &ToolUseInfo{Name: b.Name}
			if b.Name == "Agent" {
				info.Description = extractAgentDescription(b.Input)
			} else {
				info.Input = summarizeInput(b.Name, b.Input)
			}
			msgs = append(msgs, SessionMessage{
				Type:    "tool_use",
				ToolUse: info,
			})
		}
	}
	return msgs
}

func extractAgentDescription(input json.RawMessage) string {
	var obj struct {
		Description string `json:"description"`
	}
	json.Unmarshal(input, &obj)
	return obj.Description
}

func summarizeInput(toolName string, input json.RawMessage) string {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(input, &obj); err != nil {
		return ""
	}

	switch toolName {
	case "Read":
		var fp string
		json.Unmarshal(obj["file_path"], &fp)
		return fp
	case "Write":
		var fp string
		json.Unmarshal(obj["file_path"], &fp)
		return fp
	case "Edit":
		var fp string
		json.Unmarshal(obj["file_path"], &fp)
		return fp
	case "Glob":
		var pat string
		json.Unmarshal(obj["pattern"], &pat)
		return pat
	case "Grep":
		var pat string
		json.Unmarshal(obj["pattern"], &pat)
		return pat
	case "Bash":
		var cmd string
		json.Unmarshal(obj["command"], &cmd)
		if len(cmd) > 60 {
			cmd = cmd[:57] + "..."
		}
		return cmd
	default:
		return ""
	}
}

func summarizeToolResult(content json.RawMessage) string {
	// Tool results can be a string or array of blocks.
	var text string
	if err := json.Unmarshal(content, &text); err == nil {
		lines := strings.Split(text, "\n")
		if len(lines) > 3 {
			return strings.Join(lines[:3], "\n") + fmt.Sprintf("\n  ... (%d more lines)", len(lines)-3)
		}
		return text
	}

	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(content, &blocks); err == nil {
		for _, b := range blocks {
			if b.Type == "text" && b.Text != "" {
				lines := strings.Split(b.Text, "\n")
				if len(lines) > 3 {
					return strings.Join(lines[:3], "\n") + fmt.Sprintf("\n  ... (%d more lines)", len(lines)-3)
				}
				return b.Text
			}
		}
	}

	return "(result)"
}

// renderMessages formats parsed messages for terminal display.
func renderMessages(messages []SessionMessage) string {
	var b strings.Builder

	for _, msg := range messages {
		switch msg.Type {
		case "user":
			b.WriteString("\033[1;34m❯ User:\033[0m ")
			b.WriteString(truncateText(msg.Text, 200))
			b.WriteString("\n\n")
		case "assistant":
			b.WriteString("\033[1;32m⚡ Assistant:\033[0m\n")
			// Indent and truncate
			text := msg.Text
			if utf8.RuneCountInString(text) > 500 {
				text = string([]rune(text)[:497]) + "..."
			}
			for _, line := range strings.Split(text, "\n") {
				b.WriteString("  ")
				b.WriteString(line)
				b.WriteString("\n")
			}
			b.WriteString("\n")
		case "tool_use":
			tu := msg.ToolUse
			if tu.Name == "Agent" {
				b.WriteString(fmt.Sprintf("\033[1;33m⚙ Agent:\033[0m %s\n", tu.Description))
			} else if tu.Input != "" {
				b.WriteString(fmt.Sprintf("\033[1;33m⚙ %s:\033[0m %s\n", tu.Name, tu.Input))
			} else {
				b.WriteString(fmt.Sprintf("\033[1;33m⚙ %s\033[0m\n", tu.Name))
			}
		case "tool_result":
			// Skip tool results in the summary view to reduce noise.
		}
	}

	return b.String()
}

func truncateText(s string, maxLen int) string {
	if utf8.RuneCountInString(s) <= maxLen {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxLen-3]) + "..."
}
