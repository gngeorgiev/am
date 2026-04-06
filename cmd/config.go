package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/gngeorgiev/agen3/internal/state"
	"github.com/spf13/cobra"
)

const defaultConfigTOML = `# agen3 configuration
# See defaults inline — uncomment and edit to customize.

[general]
# tree_pane_width = 30
# tick_rate_ms = 33
# claude_cmd = "claude"
# prefix_timeout_ms = 3000
# auto_name_for = "fork"        # "fork", "all", or "none"
# queue_prompt_pattern = "❯"
# auto_attach = true             # cursor movement updates active session

[keys]
# prefix = "ctrl+space"

# [keys.bindings]
# cursor_up = "k"
# cursor_down = "j"
# expand = "l"
# collapse = "h"
# enter_session = "enter"
# new_session = "c"
# new_root_session = "C"
# fork_session = "f"
# delete_session = "x"
# rename_session = "r"
# toggle_tree = "t"
# scroll_up = "ctrl+u"
# scroll_down = "ctrl+d"
# queue_message = "q"
# help = "?"
# quit = "Q"

[style]
# active_indicator = "●"
# help_width = 60
# help_height = 20

# [style.tree]
# divider = "#444444"
# placeholder = "#666666"
#
# [style.tree.cursor]
# fg = "#FFFFFF"
# bg = "#5555FF"
# bold = true
#
# [style.tree.running]
# fg = "#CCCCCC"
#
# [style.tree.stopped]
# fg = "#FFAA00"
#
# [style.tree.dim]
# fg = "#666666"

# [style.node_format]
# default = "{name}"
# running = "{name} {running}"
# root = "{name}"

# [style.status_bar]
# normal = "{mode}  {name}  {key:cursor_up}/{key:cursor_down}:nav  ..."
# insert = "{mode}  {name}  {prefix}:detach  {queue}"
# prefix = "{mode}  {name}  ..."
# dialog = "{mode}  {name}"
`

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage configuration",
}

var configInitCmd = &cobra.Command{
	Use:   "init",
	Short: "Create config file with documented defaults",
	RunE: func(cmd *cobra.Command, args []string) error {
		fp, err := state.ConfigFilePath()
		if err != nil {
			return fmt.Errorf("get config path: %w", err)
		}

		if _, err := os.Stat(fp); err == nil {
			return fmt.Errorf("config already exists at %s", fp)
		}

		if err := os.MkdirAll(filepath.Dir(fp), 0o755); err != nil {
			return fmt.Errorf("create config dir: %w", err)
		}

		if err := os.WriteFile(fp, []byte(defaultConfigTOML), 0o644); err != nil {
			return fmt.Errorf("write config: %w", err)
		}

		fmt.Printf("Created %s\n", fp)
		return nil
	},
}

var configPathCmd = &cobra.Command{
	Use:   "path",
	Short: "Print config file path",
	RunE: func(cmd *cobra.Command, args []string) error {
		fp, err := state.ConfigFilePath()
		if err != nil {
			return err
		}
		fmt.Println(fp)
		return nil
	},
}

func init() {
	configCmd.AddCommand(configInitCmd)
	configCmd.AddCommand(configPathCmd)
	rootCmd.AddCommand(configCmd)
}
