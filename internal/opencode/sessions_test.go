package opencode

import (
	"context"
	"reflect"
	"testing"
)

func TestExtractSessionIDs(t *testing.T) {
	data := []byte(`[
		{"id":"ses_36a097a42ffepWYz5H1l6jJKOY","title":"one"},
		{"session":{"id":"ses_36a341e68ffe2PEYbaF2Yqe7sW"}},
		{"id":"not-a-session"},
		{"id":"ses_36a097a42ffepWYz5H1l6jJKOY"}
	]`)

	ids := extractSessionIDs(data)
	want := []string{"ses_36a097a42ffepWYz5H1l6jJKOY", "ses_36a341e68ffe2PEYbaF2Yqe7sW"}
	if len(ids) != len(want) {
		t.Fatalf("expected %d ids, got %d: %v", len(want), len(ids), ids)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("id[%d]: expected %q, got %q", i, want[i], ids[i])
		}
	}
}

func TestDetectLatestSessionUsesBinaryAndEnv(t *testing.T) {
	old := runCommand
	defer func() { runCommand = old }()

	var gotName string
	var gotArgs []string
	var gotEnv map[string]string
	runCommand = func(ctx context.Context, name string, args []string, env map[string]string) ([]byte, error) {
		gotName = name
		gotArgs = args
		gotEnv = env
		return []byte(`[{"id":"ses_latest"}]`), nil
	}

	id := DetectLatestSession("opencode --model anthropic/claude-sonnet-4-5", map[string]string{"OPENCODE_CONFIG_DIR": "/tmp/oc"})
	if id != "ses_latest" {
		t.Fatalf("expected latest session, got %q", id)
	}
	if gotName != "opencode --model anthropic/claude-sonnet-4-5" {
		t.Fatalf("expected original command passed through, got %q", gotName)
	}
	wantArgs := []string{"session", "list", "--format", "json", "--max-count", "20"}
	if !reflect.DeepEqual(gotArgs, wantArgs) {
		t.Fatalf("expected args %v, got %v", wantArgs, gotArgs)
	}
	if gotEnv["OPENCODE_CONFIG_DIR"] != "/tmp/oc" {
		t.Fatalf("expected env to be passed through, got %v", gotEnv)
	}
}
