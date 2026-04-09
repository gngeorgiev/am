package pty

import (
	"os/exec"
	"strconv"
	"strings"
)

// SubagentInfo describes a detected Claude Code subagent process.
type SubagentInfo struct {
	PID       int    // OS process ID of the subagent
	SessionID string // Claude --session-id value, if found
	ParentPID int    // immediate parent PID
}

// DetectSubagents finds child claude processes of the given PID.
// It recursively walks the process tree looking for processes whose
// command contains "claude" and has "--session-id".
func DetectSubagents(parentPID int) []SubagentInfo {
	result := DetectSubagentsMulti([]int{parentPID})
	return result[parentPID]
}

// DetectSubagentsMulti finds child claude processes for multiple parent PIDs
// using a single ps call. Returns results grouped by parent PID.
func DetectSubagentsMulti(parentPIDs []int) map[int][]SubagentInfo {
	if len(parentPIDs) == 0 {
		return nil
	}

	out, err := exec.Command("ps", "-eo", "pid,ppid,command").Output()
	if err != nil {
		return nil
	}

	return detectSubagentsMultiFromPS(parentPIDs, string(out))
}

// detectSubagentsFromPS parses ps output and finds subagent processes for a single parent.
// Exported for testing with synthetic data.
func detectSubagentsFromPS(parentPID int, psOutput string) []SubagentInfo {
	result := detectSubagentsMultiFromPS([]int{parentPID}, psOutput)
	return result[parentPID]
}

// detectSubagentsMultiFromPS parses ps output and finds subagent processes
// for multiple parent PIDs in a single pass.
func detectSubagentsMultiFromPS(parentPIDs []int, psOutput string) map[int][]SubagentInfo {
	type proc struct {
		pid  int
		ppid int
		cmd  string
	}

	var procs []proc
	children := make(map[int][]int) // ppid -> list of child pids

	for _, line := range strings.Split(psOutput, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		if err1 != nil || err2 != nil {
			continue
		}
		cmd := strings.Join(fields[2:], " ")
		procs = append(procs, proc{pid: pid, ppid: ppid, cmd: cmd})
		children[ppid] = append(children[ppid], pid)
	}

	result := make(map[int][]SubagentInfo)

	for _, parentPID := range parentPIDs {
		// Build a set of all descendant PIDs of parentPID.
		descendants := make(map[int]bool)
		var walk func(pid int)
		walk = func(pid int) {
			for _, child := range children[pid] {
				descendants[child] = true
				walk(child)
			}
		}
		walk(parentPID)

		// Find claude processes among descendants.
		for _, p := range procs {
			if !descendants[p.pid] {
				continue
			}
			if !isClaudeProcess(p.cmd) {
				continue
			}
			sid := extractSessionID(p.cmd)
			result[parentPID] = append(result[parentPID], SubagentInfo{
				PID:       p.pid,
				SessionID: sid,
				ParentPID: p.ppid,
			})
		}
	}

	return result
}

// isClaudeProcess checks if a command line is a claude binary invocation.
func isClaudeProcess(cmd string) bool {
	// Match commands like "/path/to/claude ..." or "claude ..."
	parts := strings.Fields(cmd)
	if len(parts) == 0 {
		return false
	}
	bin := parts[0]
	// Check the basename
	if idx := strings.LastIndex(bin, "/"); idx >= 0 {
		bin = bin[idx+1:]
	}
	return bin == "claude"
}

// extractSessionID finds --session-id value from command-line args.
func extractSessionID(cmd string) string {
	parts := strings.Fields(cmd)
	for i, part := range parts {
		if part == "--session-id" && i+1 < len(parts) {
			return parts[i+1]
		}
	}
	return ""
}
