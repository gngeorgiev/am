package claude

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

func claudeProjectsDir() string {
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

// ActiveAgent describes an Agent tool invocation that hasn't completed yet.
type ActiveAgent struct {
	ToolUseID   string // the tool_use block's id
	Description string // Agent tool's description field
	MessageUUID string // UUID of the JSONL message containing the tool_use
}

// DetectActiveAgents parses a session JSONL file and returns Agent tool
// invocations that have no corresponding tool_result (i.e. still running).
func DetectActiveAgents(path string) []ActiveAgent {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	// Track Agent tool_use IDs → info.
	agents := make(map[string]agentStatusInfo)
	// Track completed tool_result IDs.
	completed := make(map[string]bool)

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	for scanner.Scan() {
		parseAgentStatus(scanner.Bytes(), agents, completed)
	}

	var active []ActiveAgent
	for id, info := range agents {
		if !completed[id] {
			active = append(active, ActiveAgent{
				ToolUseID:   id,
				Description: info.desc,
				MessageUUID: info.messageUUID,
			})
		}
	}
	return active
}

// agentStatusInfo is used internally by parseAgentStatus.
type agentStatusInfo struct {
	desc        string
	messageUUID string
}

func parseAgentStatus(line []byte, agents map[string]agentStatusInfo, completed map[string]bool) {
	var raw struct {
		UUID    string          `json:"uuid"`
		Type    string          `json:"type"`
		Message json.RawMessage `json:"message"`
	}
	if err := json.Unmarshal(line, &raw); err != nil {
		return
	}

	var mc msgContent
	if err := json.Unmarshal(raw.Message, &mc); err != nil {
		return
	}

	var blocks []contentBlock
	if err := json.Unmarshal(mc.Content, &blocks); err != nil {
		return
	}

	for _, b := range blocks {
		switch b.Type {
		case "tool_use":
			if b.Name == "Agent" {
				agents[b.ID] = agentStatusInfo{
					desc:        extractAgentDescription(b.Input),
					messageUUID: raw.UUID,
				}
			}
		case "tool_result":
			completed[b.ToolUseID] = true
		}
	}
}

// ReadAgentConversation reads a session JSONL file and returns the rendered
// conversation for a specific agent, identified by the message UUID of the
// assistant message that contains the Agent tool_use. It follows the
// parentUuid chain to extract only the agent's subtree.
func ReadAgentConversation(path, agentMsgUUID string) string {
	if path == "" || agentMsgUUID == "" {
		return ""
	}

	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	// First pass: collect all message UUIDs and their parentUUIDs to build the tree.
	type msgEntry struct {
		uuid    string
		parent  string
		rawLine []byte
	}
	var entries []msgEntry
	children := make(map[string][]int) // parentUUID → indices

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	for scanner.Scan() {
		raw := make([]byte, len(scanner.Bytes()))
		copy(raw, scanner.Bytes())

		var header struct {
			UUID       string `json:"uuid"`
			ParentUUID string `json:"parentUuid"`
		}
		json.Unmarshal(raw, &header)

		idx := len(entries)
		entries = append(entries, msgEntry{
			uuid:    header.UUID,
			parent:  header.ParentUUID,
			rawLine: raw,
		})
		if header.ParentUUID != "" {
			children[header.ParentUUID] = append(children[header.ParentUUID], idx)
		}
	}

	// BFS to collect all descendant indices of agentMsgUUID.
	descendantSet := make(map[int]bool)
	queue := children[agentMsgUUID]
	for len(queue) > 0 {
		idx := queue[0]
		queue = queue[1:]
		if descendantSet[idx] {
			continue
		}
		descendantSet[idx] = true
		queue = append(queue, children[entries[idx].uuid]...)
	}

	if len(descendantSet) == 0 {
		return ""
	}

	// Parse only descendant messages, in file order.
	var messages []SessionMessage
	for i, e := range entries {
		if !descendantSet[i] {
			continue
		}
		msgs := parseLine(e.rawLine)
		messages = append(messages, msgs...)
	}

	if len(messages) == 0 {
		return ""
	}

	return renderMessages(messages)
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
			if len(text) > 500 {
				text = text[:497] + "..."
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
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}
