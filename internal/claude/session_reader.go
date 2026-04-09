package claude

import (
	"bufio"
	"bytes"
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
// invocations whose subtrees are still being written to (i.e. still running).
//
// Claude Code writes tool_use and tool_result as a pair, so we can't detect
// active agents by looking for missing results. Instead, we check if the
// last messages in the file are descendants of Agent messages — meaning the
// agent's subtree is still the most recent activity.
//
// The file must have been modified within the last 10 seconds to be
// considered active (otherwise all agents have completed).
func DetectActiveAgents(path string) []ActiveAgent {
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	if time.Since(info.ModTime()) > 10*time.Second {
		return nil // file not actively being written to
	}

	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	type msgHeader struct {
		uuid   string
		parent string
	}

	var msgs []msgHeader
	// agentsByMsg maps message UUID → list of agents in that message.
	agentsByMsg := make(map[string][]ActiveAgent)
	parentOf := make(map[string]string)

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		var hdr struct {
			UUID       string `json:"uuid"`
			ParentUUID string `json:"parentUuid"`
		}
		json.Unmarshal(line, &hdr)
		msgs = append(msgs, msgHeader{uuid: hdr.UUID, parent: hdr.ParentUUID})
		if hdr.ParentUUID != "" {
			parentOf[hdr.UUID] = hdr.ParentUUID
		}

		// Only fully parse lines that might contain Agent tool_uses.
		if !bytes.Contains(line, agentMarker) {
			continue
		}
		var raw struct {
			UUID    string          `json:"uuid"`
			Message json.RawMessage `json:"message"`
		}
		if json.Unmarshal(line, &raw) != nil {
			continue
		}
		var mc msgContent
		if json.Unmarshal(raw.Message, &mc) != nil {
			continue
		}
		var blocks []contentBlock
		if json.Unmarshal(mc.Content, &blocks) != nil {
			continue
		}
		for _, b := range blocks {
			if b.Type == "tool_use" && b.Name == "Agent" {
				agentsByMsg[raw.UUID] = append(agentsByMsg[raw.UUID], ActiveAgent{
					ToolUseID:   b.ID,
					Description: extractAgentDescription(b.Input),
					MessageUUID: raw.UUID,
				})
			}
		}
	}

	if len(agentsByMsg) == 0 || len(msgs) == 0 {
		return nil
	}

	// Walk up the parentUuid chain from the last few messages.
	// If any ancestor is an Agent-containing message, those agents are active.
	// The TUI applies hysteresis (grace period) so false positives here just
	// keep the node visible slightly longer rather than causing flicker.
	active := make(map[string]ActiveAgent)
	checkCount := 10
	if checkCount > len(msgs) {
		checkCount = len(msgs)
	}
	for i := len(msgs) - checkCount; i < len(msgs); i++ {
		uuid := msgs[i].uuid
		visited := make(map[string]bool)
		for uuid != "" && !visited[uuid] {
			visited[uuid] = true
			if agents, ok := agentsByMsg[uuid]; ok {
				for _, a := range agents {
					active[a.ToolUseID] = a
				}
				break
			}
			uuid = parentOf[uuid]
		}
	}

	result := make([]ActiveAgent, 0, len(active))
	for _, a := range active {
		result = append(result, a)
	}
	return result
}

var agentMarker = []byte(`"Agent"`)

// ReadAgentConversation reads a session JSONL file and returns the rendered
// conversation for a specific agent, identified by the message UUID of the
// assistant message that contains the Agent tool_use. It follows the
// parentUuid chain to extract only the agent's subtree.
//
// Uses a two-pass approach to avoid storing all raw JSONL lines in memory:
// pass 1 builds the UUID parent-child tree, pass 2 re-reads and parses only
// the descendant lines.
func ReadAgentConversation(path, agentMsgUUID string) string {
	if path == "" || agentMsgUUID == "" {
		return ""
	}

	// Pass 1: build UUID→children map (lightweight, no raw line storage).
	f, err := os.Open(path)
	if err != nil {
		return ""
	}

	type indexedUUID struct {
		uuid   string
		parent string
	}
	var uuids []indexedUUID
	children := make(map[string][]int) // parentUUID → indices

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	for scanner.Scan() {
		var header struct {
			UUID       string `json:"uuid"`
			ParentUUID string `json:"parentUuid"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &header); err != nil {
			uuids = append(uuids, indexedUUID{})
			continue
		}
		idx := len(uuids)
		uuids = append(uuids, indexedUUID{uuid: header.UUID, parent: header.ParentUUID})
		if header.ParentUUID != "" {
			children[header.ParentUUID] = append(children[header.ParentUUID], idx)
		}
	}
	f.Close()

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
		queue = append(queue, children[uuids[idx].uuid]...)
	}

	if len(descendantSet) == 0 {
		return ""
	}

	// Pass 2: re-read file and parse only descendant lines.
	f2, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f2.Close()

	var messages []SessionMessage
	scanner2 := bufio.NewScanner(f2)
	scanner2.Buffer(make([]byte, 1024*1024), 1024*1024)
	lineIdx := 0
	for scanner2.Scan() {
		if descendantSet[lineIdx] {
			msgs := parseLine(scanner2.Bytes())
			messages = append(messages, msgs...)
		}
		lineIdx++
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
