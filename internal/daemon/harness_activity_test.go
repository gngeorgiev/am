package daemon

import "testing"

func TestHarnessActivitySuppressesLocalEcho(t *testing.T) {
	var tracker harnessActivityTracker
	tracker.recordInput("/tmp/project", "node-1", "h")

	if tracker.outputActive("/tmp/project", "node-1", "h") {
		t.Fatal("expected single-character local echo to not be active harness output")
	}

	if !tracker.outputActive("/tmp/project", "node-1", "assistant output\n") {
		t.Fatal("expected non-echo output to mark harness active")
	}
}

func TestHarnessActivityEnterClearsEchoSuppression(t *testing.T) {
	var tracker harnessActivityTracker
	tracker.recordInput("/tmp/project", "node-1", "hello")
	tracker.recordInput("/tmp/project", "node-1", "\r")

	if !tracker.outputActive("/tmp/project", "node-1", "hello\r\n") {
		t.Fatal("expected output after submitted input to mark harness active")
	}
}

func TestHarnessActivityStatusesSnapshot(t *testing.T) {
	var tracker harnessActivityTracker
	changed, _ := tracker.setStatus("/tmp/project", "node-1", HarnessStatusIdle)
	if !changed {
		t.Fatal("expected initial status change")
	}
	changed, _ = tracker.setStatus("/tmp/project", "node-1", HarnessStatusIdle)
	if changed {
		t.Fatal("expected repeated status to be unchanged")
	}
	tracker.setStatus("/tmp/project", "node-2", HarnessStatusActive)

	statuses := tracker.statusesFor("/tmp/project")
	if statuses["node-1"] != HarnessStatusIdle || statuses["node-2"] != HarnessStatusActive {
		t.Fatalf("unexpected statuses: %#v", statuses)
	}
}
