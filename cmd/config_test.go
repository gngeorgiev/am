package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gngeorgiev/am/internal/config"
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

func TestDefaultConfigTOMLShape(t *testing.T) {
	content, err := defaultConfigTOML()
	if err != nil {
		t.Fatalf("defaultConfigTOML failed: %v", err)
	}
	text := string(content)
	if !strings.HasPrefix(text, "# am configuration\n\n[general]\n") {
		t.Fatal("expected config template to start with comment and [general]")
	}
	if strings.Contains(text, "\n[harnesses]\n") {
		t.Fatal("expected config template to avoid standalone [harnesses] table")
	}
	if !strings.Contains(text, "\n[harnesses.claude]\n") {
		t.Fatal("expected config template to include [harnesses.claude]")
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("write template: %v", err)
	}
	cfg, err := config.LoadFrom(path)
	if err != nil {
		t.Fatalf("template should decode: %v", err)
	}
	if cfg.Harnesses["codex"].AutoNameCmd == "" {
		t.Fatal("expected template codex harness to include auto_name_cmd")
	}
	if cfg.Harnesses["codex"].Provider != "acp" {
		t.Fatalf("expected template codex harness to use acp provider, got %q", cfg.Harnesses["codex"].Provider)
	}
	if cfg.Harnesses["codex"].Command != "npx --yes @zed-industries/codex-acp" {
		t.Fatalf("expected template codex harness to use npx codex-acp, got %q", cfg.Harnesses["codex"].Command)
	}
}

func TestConfigTOMLIncludesEffectiveHarnesses(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Harnesses["codex-yolo"] = config.HarnessConfig{
		Provider: "acp",
		Command:  "npx --yes @zed-industries/codex-acp -c approval_policy=never -c sandbox_mode=danger-full-access",
		Env:      map[string]string{},
	}

	content, err := configTOML(cfg)
	if err != nil {
		t.Fatalf("configTOML failed: %v", err)
	}
	text := string(content)
	if !strings.Contains(text, "[harnesses.codex-yolo]") {
		t.Fatalf("expected codex-yolo harness in config output, got:\n%s", text)
	}
	if !strings.Contains(text, "sandbox_mode=danger-full-access") {
		t.Fatalf("expected codex-yolo command in config output, got:\n%s", text)
	}
}
