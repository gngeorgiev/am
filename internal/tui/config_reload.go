package tui

import "github.com/gngeorgiev/am/internal/config"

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
	if a.palette != nil && a.palette.Active() {
		a.palette.SetEntries(&cfg.Keys)
	}
	if a.width > 0 || a.height > 0 {
		a.recalculateLayout()
		a.resizeRunningPTYs()
	}
}
