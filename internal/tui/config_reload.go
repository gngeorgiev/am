package tui

import (
	"errors"
	"os"
	"time"

	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/state"
)

var configReloadCheckInterval = time.Second

func (a *App) initConfigReload() {
	path, err := state.ConfigFilePath()
	if err != nil {
		return
	}
	a.configPath = path
	a.recordConfigFileState()
}

func (a *App) recordConfigFileState() {
	if a.configPath == "" {
		return
	}
	info, err := os.Stat(a.configPath)
	if err != nil {
		a.configExists = false
		a.configModTime = time.Time{}
		a.configSize = 0
		return
	}
	a.configExists = true
	a.configModTime = info.ModTime()
	a.configSize = info.Size()
}

func (a *App) reloadConfigIfChanged(now time.Time) {
	if a.configPath == "" {
		return
	}
	if !a.lastConfigCheck.IsZero() && now.Sub(a.lastConfigCheck) < configReloadCheckInterval {
		return
	}
	a.lastConfigCheck = now

	changed, exists, modTime, size := a.configFileChanged()
	if !changed {
		return
	}

	cfg, err := config.LoadFrom(a.configPath)
	if err != nil {
		return
	}
	a.applyConfig(cfg)
	a.configExists = exists
	a.configModTime = modTime
	a.configSize = size
}

func (a *App) configFileChanged() (changed bool, exists bool, modTime time.Time, size int64) {
	info, err := os.Stat(a.configPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return a.configExists, false, time.Time{}, 0
		}
		return false, a.configExists, a.configModTime, a.configSize
	}
	exists = true
	modTime = info.ModTime()
	size = info.Size()
	changed = !a.configExists || !modTime.Equal(a.configModTime) || size != a.configSize
	return changed, exists, modTime, size
}

func (a *App) applyConfig(cfg *config.Config) {
	a.cfg = cfg
	a.keymap = NewKeymap(&cfg.Keys)
	a.launchers = buildLaunchers(cfg)

	if a.treeView != nil {
		a.treeView.cfg = cfg
		a.treeView.Refresh()
	}
	if a.statusBar != nil {
		a.statusBar.cfg = cfg
		a.statusBar.SetWidth(a.layout.TotalWidth)
	}
	if a.dialog != nil && a.dialog.Active() {
		a.dialog.SetConfig(&cfg.Style.Dialog)
	}
	if a.helpPopup != nil && a.helpPopup.Active() {
		a.helpPopup.entries = buildHelpEntries(&cfg.Keys)
		a.helpPopup.applyFilter()
	}
	if a.width > 0 || a.height > 0 {
		a.recalculateLayout()
	}
}
