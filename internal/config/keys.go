package config

// Action represents a bindable action in the TUI.
type Action string

const (
	ActionNewSession    Action = "new_session"
	ActionNewRootSession Action = "new_root_session"
	ActionForkSession   Action = "fork_session"
	ActionDeleteSession Action = "delete_session"
	ActionRenameSession Action = "rename_session"
	ActionEnterSession  Action = "enter_session"
	ActionQuit          Action = "quit"
	ActionCursorUp      Action = "cursor_up"
	ActionCursorDown    Action = "cursor_down"
	ActionExpand        Action = "expand"
	ActionCollapse      Action = "collapse"
	ActionToggleTree    Action = "toggle_tree"
	ActionNextSession   Action = "next_session"
	ActionPrevSession   Action = "prev_session"
	ActionHelp          Action = "help"
)

// KeysConfig holds keybinding configuration.
type KeysConfig struct {
	Prefix   string            `toml:"prefix"`
	Bindings map[string]string `toml:"bindings"`
}

// DefaultKeysConfig returns the default keybinding configuration.
func DefaultKeysConfig() KeysConfig {
	return KeysConfig{
		Prefix: "ctrl+space",
		Bindings: map[string]string{
			string(ActionNewSession):     "c",
		string(ActionNewRootSession): "C",
			string(ActionForkSession):   "f",
			string(ActionDeleteSession): "x",
			string(ActionRenameSession): "r",
			string(ActionEnterSession):  "enter",
			string(ActionQuit):          "q",
			string(ActionCursorUp):      "k",
			string(ActionCursorDown):    "j",
			string(ActionExpand):        "l",
			string(ActionCollapse):      "h",
			string(ActionToggleTree):    "t",
			string(ActionNextSession):   "n",
			string(ActionPrevSession):   "p",
			string(ActionHelp):          "?",
		},
	}
}

// GetBinding returns the key bound to an action, or empty string if unbound.
func (k *KeysConfig) GetBinding(action Action) string {
	if v, ok := k.Bindings[string(action)]; ok {
		return v
	}
	return ""
}
