package cmd

import (
	"strings"
	"testing"
)

func TestConfirmReplaceConfigYes(t *testing.T) {
	var out strings.Builder
	ok, err := confirmReplaceConfig(strings.NewReader("yes\n"), &out, "/tmp/config.toml")
	if err != nil {
		t.Fatalf("confirmReplaceConfig failed: %v", err)
	}
	if !ok {
		t.Fatal("expected yes to confirm replacement")
	}
}

func TestConfirmReplaceConfigDefaultNo(t *testing.T) {
	var out strings.Builder
	ok, err := confirmReplaceConfig(strings.NewReader("\n"), &out, "/tmp/config.toml")
	if err != nil {
		t.Fatalf("confirmReplaceConfig failed: %v", err)
	}
	if ok {
		t.Fatal("expected empty answer to keep existing config")
	}
}
