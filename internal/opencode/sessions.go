package opencode

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/gngeorgiev/am/internal/tool"
)

var sessionIDRe = regexp.MustCompile(`^ses_[A-Za-z0-9]+$`)

type commandRunner func(context.Context, string, []string, map[string]string) ([]byte, error)

var runCommand commandRunner = runOpenCodeCommand

func DetectLatestSession(command string, env map[string]string) string {
	out, err := runCommand(context.Background(), command, []string{"session", "list", "--format", "json", "--max-count", "20"}, env)
	if err != nil {
		return ""
	}
	ids := extractSessionIDs(out)
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}

func SessionExists(command, sessionID string, env map[string]string) bool {
	if sessionID == "" {
		return false
	}
	out, err := runCommand(context.Background(), command, []string{"session", "list", "--format", "json", "--max-count", "200"}, env)
	if err != nil {
		return false
	}
	for _, id := range extractSessionIDs(out) {
		if id == sessionID {
			return true
		}
	}
	return false
}

func runOpenCodeCommand(ctx context.Context, command string, args []string, env map[string]string) ([]byte, error) {
	parts := strings.Fields(command)
	if len(parts) == 0 {
		parts = []string{"opencode"}
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, parts[0], args...)
	if len(env) > 0 {
		cmd.Env = tool.MergeEnv(os.Environ(), env)
	}
	return cmd.Output()
}

func extractSessionIDs(data []byte) []string {
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil
	}
	var ids []string
	walkJSON(v, &ids)
	return uniqueIDs(ids)
}

func walkJSON(v any, ids *[]string) {
	switch x := v.(type) {
	case map[string]any:
		if id, ok := x["id"].(string); ok && sessionIDRe.MatchString(id) {
			*ids = append(*ids, id)
		}
		for _, child := range x {
			walkJSON(child, ids)
		}
	case []any:
		for _, child := range x {
			walkJSON(child, ids)
		}
	}
}

func uniqueIDs(ids []string) []string {
	if len(ids) < 2 {
		return ids
	}
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}
