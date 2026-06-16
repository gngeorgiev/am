package cmd

import "testing"

func TestDaemonCommandRejectsUnknownArgs(t *testing.T) {
	if err := daemonCmd.Args(daemonCmd, []string{"stoo"}); err == nil {
		t.Fatal("expected daemon command to reject unknown positional args")
	}
}

func TestDaemonSubcommandsRejectUnknownArgs(t *testing.T) {
	if err := daemonStopCmd.Args(daemonStopCmd, []string{"now"}); err == nil {
		t.Fatal("expected daemon stop to reject unknown positional args")
	}
	if err := daemonStatusCmd.Args(daemonStatusCmd, []string{"verbose"}); err == nil {
		t.Fatal("expected daemon status to reject unknown positional args")
	}
}
