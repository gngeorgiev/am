package config

// Action represents a bindable action in the TUI.
type Action string

const (
	ActionNewSession          Action = "new_session"
	ActionNewRootSession      Action = "new_root_session"
	ActionForkSession         Action = "fork_session"
	ActionDeleteSession       Action = "delete_session"
	ActionRenameSession       Action = "rename_session"
	ActionNewGroup            Action = "new_group"
	ActionMoveNode            Action = "move_node"
	ActionTogglePin           Action = "toggle_pin"
	ActionEnterSession        Action = "enter_session"
	ActionQuit                Action = "quit"
	ActionCursorUp            Action = "cursor_up"
	ActionCursorDown          Action = "cursor_down"
	ActionExpand              Action = "expand"
	ActionCollapse            Action = "collapse"
	ActionToggleTree          Action = "toggle_tree"
	ActionNextSession         Action = "next_session"
	ActionPrevSession         Action = "prev_session"
	ActionNextAttention       Action = "next_attention"
	ActionMarkRead            Action = "mark_read"
	ActionRestoreSession      Action = "restore_session"
	ActionRestoreAll          Action = "restore_all"
	ActionStopSession         Action = "stop_session"
	ActionHelp                Action = "help"
	ActionQueueMessage        Action = "queue_message"
	ActionScrollUp            Action = "scroll_up"
	ActionScrollDown          Action = "scroll_down"
	ActionWorktreeSession     Action = "worktree_session"
	ActionWorktreeRootSession Action = "worktree_root_session"
	ActionCopySelection       Action = "copy_selection"
	ActionInsertMode          Action = "insert_mode"
	ActionToggleNode          Action = "toggle_node"
	ActionOpenProject         Action = "open_project"
	ActionCommandPalette      Action = "command_palette"
)

// KeysConfig holds keybinding configuration.
type KeysConfig struct {
	Prefix     string            `toml:"prefix"`
	HoldPrefix string            `toml:"hold_prefix,omitempty"`
	Bindings   map[string]string `toml:"bindings"`
	Aliases    map[string]string `toml:"-"` // non-configurable alternate key→action mappings
}

// DefaultAliases returns non-configurable alternate key→action mappings.
// These provide intuitive arrow-key and tab navigation alongside vim keys.
func DefaultAliases() map[string]string {
	return map[string]string{
		"up":    string(ActionCursorUp),
		"down":  string(ActionCursorDown),
		"left":  string(ActionCollapse),
		"right": string(ActionExpand),
		"tab":   string(ActionToggleNode),
	}
}

// DefaultKeysConfig returns the default keybinding configuration.
// All actions are available in normal mode via their bound keys.
// The prefix key (ctrl+space) exits insert mode back to normal mode.
func DefaultKeysConfig() KeysConfig {
	return KeysConfig{
		Prefix:  "ctrl+space",
		Aliases: DefaultAliases(),
		Bindings: map[string]string{
			string(ActionCursorUp):            "k",
			string(ActionCursorDown):          "j",
			string(ActionExpand):              "l",
			string(ActionCollapse):            "h",
			string(ActionEnterSession):        "enter",
			string(ActionNewSession):          "c",
			string(ActionNewRootSession):      "C",
			string(ActionForkSession):         "f",
			string(ActionDeleteSession):       "x",
			string(ActionRenameSession):       "r",
			string(ActionNewGroup):            "g",
			string(ActionMoveNode):            "m",
			string(ActionTogglePin):           "P",
			string(ActionToggleTree):          "t",
			string(ActionNextSession):         "n",
			string(ActionPrevSession):         "N",
			string(ActionNextAttention):       "a",
			string(ActionMarkRead):            "u",
			string(ActionRestoreSession):      "R",
			string(ActionRestoreAll):          "A",
			string(ActionStopSession):         "s",
			string(ActionOpenProject):         "p",
			string(ActionCommandPalette):      "ctrl+p",
			string(ActionHelp):                "?",
			string(ActionQueueMessage):        "q",
			string(ActionScrollUp):            "ctrl+u",
			string(ActionScrollDown):          "ctrl+d",
			string(ActionWorktreeSession):     "w",
			string(ActionWorktreeRootSession): "W",
			string(ActionCopySelection):       "y",
			string(ActionInsertMode):          "i",
			string(ActionQuit):                "Q",
		},
	}
}

// GetBinding returns the key bound to an action, or empty string if unbound.
// It checks configured bindings first, then non-configurable aliases.
func (k *KeysConfig) GetBinding(action Action) string {
	if v, ok := k.Bindings[string(action)]; ok {
		return v
	}
	// Check aliases (key→action); reverse-lookup to find key for action.
	for key, actionStr := range k.Aliases {
		if actionStr == string(action) {
			return key
		}
	}
	return ""
}
