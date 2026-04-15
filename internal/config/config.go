package config

import (
	"errors"
	"os"

	"github.com/BurntSushi/toml"
	"github.com/gngeorgiev/am/internal/state"
)

// Config is the top-level configuration structure.
type Config struct {
	General GeneralConfig `toml:"general"`
	Keys    KeysConfig    `toml:"keys"`
	Style   StyleConfig   `toml:"style"`
}

// GeneralConfig holds general application settings.
type GeneralConfig struct {
	TreePaneWidth   int    `toml:"tree_pane_width"`
	TickRateMs      int    `toml:"tick_rate_ms"`
	ClaudeCmd       string `toml:"claude_cmd"`
	CodexCmd        string `toml:"codex_cmd"`
	// DefaultTool is the coding assistant used for new sessions: "claude" or "codex".
	DefaultTool     string `toml:"default_tool"`
	PrefixTimeoutMs int    `toml:"prefix_timeout_ms"`
	// AutoNameCmd is a shell command that generates a short session name from
	// the first user message. The message is passed via stdin. The command
	// should print the name to stdout. Set to "" to disable.
	// Default uses Claude haiku to summarize the message into a short label.
	AutoNameCmd string `toml:"auto_name_cmd"`
	// AutoNameFor controls which session types run auto_name_cmd.
	// "fork" (default): only forked sessions. "all": all new sessions. "none": disabled.
	AutoNameFor string `toml:"auto_name_for"`
	// QueuePromptPattern is a string that appears in the terminal when Claude
	// Code is ready for input. Used to detect when to send queued messages.
	QueuePromptPattern string `toml:"queue_prompt_pattern"`
	// AutoAttach controls whether moving the cursor to a session automatically
	// shows its terminal output (attaches) without pressing Enter.
	// When true (default), navigating the tree updates the active session.
	// When false, Enter is required to switch the active session.
	AutoAttach bool `toml:"auto_attach"`
	// JumpModifier is the modifier key for session shortcuts beyond 1-9.
	// Sessions 1-9 use plain number keys. Additional sessions use this
	// modifier + a/b/c/... (e.g. "ctrl+a" for session 10).
	// Supported values: "ctrl", "alt".
	JumpModifier string `toml:"jump_modifier"`
	// JumpAlphabet is the sequence of letters used for session shortcuts beyond 1-9.
	// Reorder or remove letters to avoid conflicts with your modifier keys (e.g. tmux).
	JumpAlphabet string `toml:"jump_alphabet"`
	// WorktreeDir is the base directory for git worktrees.
	// Leave empty to auto-detect: {repo-parent}/{repo-name}-worktrees/{branch}.
	WorktreeDir string `toml:"worktree_dir,omitempty"`
}

// ColorPair defines foreground and background colors.
type ColorPair struct {
	Fg   string `toml:"fg"`
	Bg   string `toml:"bg,omitempty"`
	Bold bool   `toml:"bold,omitempty"`
}

// StatusBarConfig holds per-mode status bar format templates and colors.
// Available variables:
//
//	{mode}       - current mode name (NORMAL, INSERT, PREFIX, DIALOG)
//	{name}       - active session name
//	{id}         - active session node ID
//	{session_id} - active session's claude session UUID
//	{prefix}     - prefix key (e.g. ctrl+space)
//	{workdir}    - session working directory
//	{key:ACTION} - bound key for ACTION (e.g. {key:new_session} → "c")
//	{bind:ACTION} - prefix+key for ACTION (e.g. {bind:new_session} → "ctrl+space → c")
type StatusBarConfig struct {
	Normal string `toml:"normal"`
	Insert string `toml:"insert"`
	Prefix string `toml:"prefix"`
	Dialog string `toml:"dialog"`

	// Colors
	BarColors    ColorPair `toml:"bar_colors"`
	NormalColors ColorPair `toml:"normal_colors"`
	InsertColors ColorPair `toml:"insert_colors"`
	PrefixColors ColorPair `toml:"prefix_colors"`
	DialogColors ColorPair `toml:"dialog_colors"`
}

// NodeFormatConfig holds per-state node label templates.
// Available variables:
//
//	{name}       - node display name
//	{id}         - node short ID
//	{session_id} - claude session UUID
//	{workdir}    - node working directory
//	{running}    - running indicator (active_indicator or empty)
//	{expand}     - expand/collapse indicator ("▼"/"▶"/empty)
type NodeFormatConfig struct {
	Default  string `toml:"default"`
	Running  string `toml:"running"`
	Root     string `toml:"root"`
	Group    string `toml:"group"`
	Project  string `toml:"project"` // project group in global mode (top-level)
	Subagent string `toml:"subagent"`
}

// TreeColors holds configurable colors for the tree view.
type TreeColors struct {
	Cursor      ColorPair `toml:"cursor"`
	Running     ColorPair `toml:"running"`
	Stopped     ColorPair `toml:"stopped"`
	Group       ColorPair `toml:"group"`
	Project     ColorPair `toml:"project"` // project group in global mode
	Subagent    ColorPair `toml:"subagent"`
	Dim         ColorPair `toml:"dim"`
	Divider     string    `toml:"divider"`
	Placeholder string    `toml:"placeholder"`
}

// DialogConfig holds dialog appearance settings.
type DialogConfig struct {
	Width       int    `toml:"width"`        // default width for input/confirm dialogs
	SelectWidth int    `toml:"select_width"` // default width for select dialogs
	SelectHeight int   `toml:"select_height"` // visible item count for select dialogs
	Border      string `toml:"border"`       // border color
	Title       string `toml:"title"`        // title text color
	SelectFg    string `toml:"select_fg"`    // selected item foreground
	SelectBg    string `toml:"select_bg"`    // selected item background
}

// StyleConfig holds visual styling settings.
type StyleConfig struct {
	ActiveIndicator string           `toml:"active_indicator"`
	BorderColor     string           `toml:"border_color"`
	HelpWidth       int              `toml:"help_width"`
	HelpHeight      int              `toml:"help_height"`
	StatusBar       StatusBarConfig  `toml:"status_bar"`
	NodeFormat      NodeFormatConfig `toml:"node_format"`
	Tree            TreeColors       `toml:"tree"`
	Dialog          DialogConfig     `toml:"dialog"`
}

// DefaultConfig returns the default configuration.
func DefaultConfig() *Config {
	return &Config{
		General: GeneralConfig{
			TreePaneWidth:   30,
			TickRateMs:      33,
			ClaudeCmd:       "claude",
			CodexCmd:        "codex",
			DefaultTool:     "claude",
			PrefixTimeoutMs: 3000,
			AutoNameCmd:     `claude -p --model haiku "Summarize this task in 3-5 words for a tab label. Output ONLY the label, nothing else:" --no-session-persistence`,
			AutoNameFor:        "fork",
			QueuePromptPattern: "❯",
			AutoAttach:         true,
			JumpModifier:      "ctrl",
			JumpAlphabet:      "bcdefghijklmnopqrstuvwxyz",
		},
		Keys: DefaultKeysConfig(),
		Style: StyleConfig{
			ActiveIndicator: "●",
			BorderColor:     "#666666",
			HelpWidth:       60,
			HelpHeight:      20,
			Tree: TreeColors{
				Cursor:      ColorPair{Fg: "#FFFFFF", Bg: "#5555FF", Bold: true},
				Running:     ColorPair{Fg: "#CCCCCC"},
				Stopped:     ColorPair{Fg: "#FFAA00"},
				Group:       ColorPair{Fg: "#55AAFF", Bold: true},
				Project:     ColorPair{Fg: "#55FFAA", Bold: true},
				Subagent:    ColorPair{Fg: "#AA55FF"},
				Dim:         ColorPair{Fg: "#666666"},
				Divider:     "#444444",
				Placeholder: "#666666",
			},
			NodeFormat: NodeFormatConfig{
				Default: "{name}",
				Running: "{name} {running}",
				Root:    "{name}",
				Group:    "⎇ {name} ({workdir})",
				Project:  "▪ {name} ({workdir})",
				Subagent: "⚡ {name} {running}",
			},
			StatusBar: StatusBarConfig{
				Normal: "{mode}  {name}  {key:cursor_up}/{key:cursor_down}:nav  {key:enter_session}:attach  {key:new_session}:new  {key:fork_session}:fork  {key:delete_session}:del  {key:help}:help  {key:quit}:quit",
				Insert: "{mode}  {name}  {prefix}:detach  {queue}",
				Prefix: "{mode}  {name}  {key:new_session}:new  {key:fork_session}:fork  {key:delete_session}:del  {key:rename_session}:rename  {key:quit}:quit",
				Dialog: "{mode}  {name}",

				BarColors:    ColorPair{Fg: "#CCCCCC", Bg: "#333333"},
				NormalColors: ColorPair{Fg: "#FFFFFF", Bg: "#5555FF"},
				InsertColors: ColorPair{Fg: "#FFFFFF", Bg: "#00AA00"},
				PrefixColors: ColorPair{Fg: "#FFFFFF", Bg: "#FF8800"},
				DialogColors: ColorPair{Fg: "#FFFFFF", Bg: "#5555FF"},
			},
			Dialog: DialogConfig{
				Width:        50,
				SelectWidth:  70,
				SelectHeight: 10,
				Border:       "#5555FF",
				Title:        "#FFFFFF",
				SelectFg:     "#FFFFFF",
				SelectBg:     "#5555FF",
			},
		},
	}
}

// Load reads the config from the standard config path.
// Returns default config if the file doesn't exist.
func Load() (*Config, error) {
	fp, err := state.ConfigFilePath()
	if err != nil {
		return DefaultConfig(), nil
	}
	return LoadFrom(fp)
}

// LoadFrom reads config from a specific path.
// Returns default config merged with file contents.
func LoadFrom(path string) (*Config, error) {
	cfg := DefaultConfig()

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return nil, err
	}

	// Decode over defaults so unset fields keep their defaults
	if _, err := toml.Decode(string(data), cfg); err != nil {
		return nil, err
	}

	// Merge default bindings for any actions not specified in config
	defaults := DefaultKeysConfig()
	if cfg.Keys.Bindings == nil {
		cfg.Keys.Bindings = defaults.Bindings
	} else {
		for k, v := range defaults.Bindings {
			if _, ok := cfg.Keys.Bindings[k]; !ok {
				cfg.Keys.Bindings[k] = v
			}
		}
	}

	// Aliases are non-configurable; always set from defaults.
	cfg.Keys.Aliases = DefaultAliases()

	return cfg, nil
}
