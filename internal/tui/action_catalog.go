package tui

import "github.com/gngeorgiev/am/internal/config"

type actionCatalogEntry struct {
	Action      config.Action
	Description string
}

func actionCatalog() []actionCatalogEntry {
	return []actionCatalogEntry{
		{config.ActionCommandPalette, "Show command palette"},
		{config.ActionEnterSession, "Attach to session (insert mode)"},
		{config.ActionInsertMode, "Attach to session (insert mode)"},
		{config.ActionNewSession, "New session (in worktree or root)"},
		{config.ActionNewRootSession, "New session under root"},
		{config.ActionForkSession, "Fork session (child of cursor)"},
		{config.ActionDeleteSession, "Delete session"},
		{config.ActionRenameSession, "Rename session"},
		{config.ActionNewGroup, "New group"},
		{config.ActionMoveNode, "Move node to group"},
		{config.ActionTogglePin, "Pin/unpin node"},
		{config.ActionCursorUp, "Move cursor up"},
		{config.ActionCursorDown, "Move cursor down"},
		{config.ActionExpand, "Expand node"},
		{config.ActionCollapse, "Collapse node"},
		{config.ActionToggleNode, "Toggle expand/collapse node"},
		{config.ActionToggleTree, "Toggle tree pane"},
		{config.ActionNextSession, "Next session"},
		{config.ActionPrevSession, "Previous session"},
		{config.ActionNextAttention, "Next attention-needed session"},
		{config.ActionMarkRead, "Mark selected session/group read"},
		{config.ActionRestoreSession, "Restore selected session/group"},
		{config.ActionRestoreAll, "Restore all stopped sessions"},
		{config.ActionStopSession, "Stop selected session/group"},
		{config.ActionWorktreeSession, "New worktree (from current branch)"},
		{config.ActionWorktreeRootSession, "New worktree from main under root"},
		{config.ActionOpenProject, "Open project in tmux"},
		{config.ActionQueueMessage, "Queue message for session"},
		{config.ActionCopySelection, "Copy selection to clipboard"},
		{config.ActionScrollUp, "Scroll terminal up"},
		{config.ActionScrollDown, "Scroll terminal down"},
		{config.ActionQuit, "Quit"},
		{config.ActionHelp, "Show this help"},
	}
}
