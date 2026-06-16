package harness

import (
	"fmt"

	"github.com/gngeorgiev/am/internal/acpharness"
	"github.com/gngeorgiev/am/internal/claude"
	"github.com/gngeorgiev/am/internal/codex"
	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/generic"
	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/opencode"
	"github.com/gngeorgiev/am/internal/tool"
)

func NewLauncher(cfg config.HarnessConfig) tool.Launcher {
	switch cfg.Provider {
	case model.ProviderClaude:
		return claude.NewLauncher(cfg.Command, cfg.Env)
	case model.ProviderCodex:
		return codex.NewLauncher(cfg.Command, cfg.Env)
	case model.ProviderOpenCode:
		return opencode.NewLauncher(cfg.Command, cfg.Env)
	case model.ProviderACP:
		return acpharness.NewLauncher(cfg.Command, cfg.Env)
	default:
		return generic.NewLauncher(cfg.Command, cfg.Env)
	}
}

func NewLaunchers(cfg *config.Config) map[string]tool.Launcher {
	launchers := make(map[string]tool.Launcher, len(cfg.Harnesses))
	for id, h := range cfg.Harnesses {
		launchers[id] = NewLauncher(h)
	}
	return launchers
}

func LauncherFor(cfg *config.Config, id string) (tool.Launcher, error) {
	h, ok := cfg.Harness(id)
	if !ok {
		return nil, fmt.Errorf("unknown harness %q", id)
	}
	return NewLauncher(h), nil
}
