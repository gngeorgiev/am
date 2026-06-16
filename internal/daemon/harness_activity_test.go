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
