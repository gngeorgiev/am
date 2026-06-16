package config

import (
	"errors"
	"os"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/state"
)

// Config is the top-level configuration structure.
type Config struct {
	General           GeneralConfig            `toml:"general"`
	Notifications     NotificationsConfig      `toml:"notifications"`
	Harnesses         map[string]HarnessConfig `toml:"harnesses"`
	Keys              KeysConfig               `toml:"keys"`
	Style             StyleConfig              `toml:"style"`
	ExplicitHarnesses map[string]bool          `toml:"-" json:"explicit_harnesses,omitempty"`
}

// GeneralConfig holds general application settings.
type GeneralConfig struct {
	TreePaneWidth int `toml:"tree_pane_width"`
	TickRateMs    int `toml:"tick_rate_ms"`
	// DefaultHarness is the harness used for new sessions.
	DefaultHarness  string `toml:"default_harness"`
	PrefixTimeoutMs int    `toml:"prefix_timeout_ms"`
	// RestoreOnStartup controls which saved sessions are relaunched when the
	// TUI connects to the daemon. Values: "all", "active", "none".
	RestoreOnStartup string `toml:"restore_on_startup"`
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

const (
	RestoreOnStartupAll    = "all"
	RestoreOnStartupActive = "active"
	RestoreOnStartupNone   = "none"
)

// HarnessConfig describes one selectable coding-assistant harness.
type HarnessConfig struct {
	// Provider controls session semantics. Built-ins: "claude", "codex",
	// "opencode", "acp", "generic". Unknown providers use generic command semantics.
	Provider    string            `toml:"provider"`
	Command     string            `toml:"command"`
	Env         map[string]string `toml:"env,omitempty"`
	AutoNameCmd string            `toml:"auto_name_cmd,omitempty"`
	// AutoNameFor controls which session types run auto_name_cmd.
	// "fork": only forked sessions. "all": all new sessions. "none": disabled.
	AutoNameFor string `toml:"auto_name_for,omitempty"`
}

// NotificationsConfig controls unread/attention detection and desktop notifications.
type NotificationsConfig struct {
	Enabled           bool     `toml:"enabled"`
	Desktop           bool     `toml:"desktop"`
	OnUnread          bool     `toml:"on_unread"`
	OnAttention       bool     `toml:"on_attention"`
	Command           string   `toml:"command,omitempty"`
	CooldownSeconds   int      `toml:"cooldown_seconds"`
	AttentionPatterns []string `toml:"attention_patterns"`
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
	Default string `toml:"default"`
	Running string `toml:"running"`
	Root    string `toml:"root"`
	Group   string `toml:"group"`
	Project string `toml:"project"` // project group in global mode (top-level)
}

// TreeRowConfig defines one rendered row for each visible tree node.
// Rows are evaluated in order, so users can add any number of metadata rows.
// Available variables include all node_format variables plus:
//
//	{label}           - node label selected from node_format
//	{shortcut}        - jump shortcut for session nodes
//	{tool}            - harness ID
//	{provider}        - harness provider
//	{status}          - running, queued, stopped, new, group, project, root
//	{type}            - session, group, project, root
//	{status_icon}     - configured icon for the current status
//	{type_icon}       - configured icon for the current node type
//	{branch_icon}     - configured branch icon
//	{context_icon}    - configured context/workdir icon
//	{notification_icon} - configured notification icon
//	{history}         - "history" when the session has history
//	{manual_stopped}  - "manual_stopped" when the user stopped the session
//	{queued}          - "queued" when the session has a queued message
//	{unread}          - unread indicator when the session has unseen output
//	{attention}       - attention indicator when the session needs user action
//	{badges}          - combined attention/unread indicators
//	{pin}             - pin indicator when the node is pinned
//	{pinned}          - "pinned" when the node is pinned
//	{manual_group}    - "manual" when the node is a user-managed group
//	{last_event_kind} - last event kind recorded on the node
//	{last_event_text} - latest notification/output snippet recorded on the node
//	{last_event_age}  - relative age since the last event, such as "2m" or "3h"
//	{notification}    - latest event text, falling back to last_event_kind
//	{branch}          - enclosing group/worktree branch, falling back to git branch
//	{group_branch}    - enclosing group/worktree branch only
//	{git_branch}      - current git branch for the node workdir, when available
//	{context}         - branch when present, otherwise workdir_base
//	{meta}            - compact cmux-style summary: status/branch/context/notification
//	{age}             - relative age since node creation, such as "2m" or "3h"
//	{workdir_base}    - base name of workdir
//	{parent_name}     - parent node name
//	{children_count}  - number of direct children
//	{depth}           - visible tree depth
//	{expand}          - expand/collapse indicator ("▼"/"▶"/empty)
//	{tree_prefix}     - branch prefix characters
//	{indent}          - spaces matching the main row prefix
type TreeRowConfig struct {
	Format string `toml:"format"`
}

// TreeColors holds configurable colors for the tree view.
type TreeColors struct {
	Cursor      ColorPair `toml:"cursor"`
	Running     ColorPair `toml:"running"`
	Stopped     ColorPair `toml:"stopped"`
	Group       ColorPair `toml:"group"`
	Project     ColorPair `toml:"project"` // project group in global mode
	Dim         ColorPair `toml:"dim"`
	Divider     string    `toml:"divider"`
	Placeholder string    `toml:"placeholder"`
}

// IconConfig holds configurable symbols used by default tree metadata.
// Set any value to an empty string to disable that icon.
type IconConfig struct {
	Running      string `toml:"running"`
	Idle         string `toml:"idle"`
	Attention    string `toml:"attention"`
	Unread       string `toml:"unread"`
	Queued       string `toml:"queued"`
	Stopped      string `toml:"stopped"`
	New          string `toml:"new"`
	Default      string `toml:"default"`
	Project      string `toml:"project"`
	Group        string `toml:"group"`
	ManualGroup  string `toml:"manual_group"`
	Branch       string `toml:"branch"`
	Context      string `toml:"context"`
	Notification string `toml:"notification"`
}

// DialogConfig holds dialog appearance settings.
type DialogConfig struct {
	Width        int    `toml:"width"`         // default width for input/confirm dialogs
	SelectWidth  int    `toml:"select_width"`  // default width for select dialogs
	SelectHeight int    `toml:"select_height"` // visible item count for select dialogs
	Border       string `toml:"border"`        // border color
	Title        string `toml:"title"`         // title text color
	SelectFg     string `toml:"select_fg"`     // selected item foreground
	SelectBg     string `toml:"select_bg"`     // selected item background
}

// StyleConfig holds visual styling settings.
type StyleConfig struct {
	ActiveIndicator    string           `toml:"active_indicator"`
	PinIndicator       string           `toml:"pin_indicator"`
	UnreadIndicator    string           `toml:"unread_indicator"`
	AttentionIndicator string           `toml:"attention_indicator"`
	BorderColor        string           `toml:"border_color"`
	HelpWidth          int              `toml:"help_width"`
	HelpHeight         int              `toml:"help_height"`
	StatusBar          StatusBarConfig  `toml:"status_bar"`
	NodeFormat         NodeFormatConfig `toml:"node_format"`
	TreeRows           []TreeRowConfig  `toml:"tree_rows"`
	Tree               TreeColors       `toml:"tree"`
	Icons              IconConfig       `toml:"icons"`
	Dialog             DialogConfig     `toml:"dialog"`
}

// DefaultConfig returns the default configuration.
func DefaultConfig() *Config {
	cfg := &Config{
		General: GeneralConfig{
			TreePaneWidth:      44,
			TickRateMs:         33,
			DefaultHarness:     model.ToolClaude,
			PrefixTimeoutMs:    3000,
			RestoreOnStartup:   RestoreOnStartupAll,
			QueuePromptPattern: "❯",
			AutoAttach:         true,
			JumpModifier:       "ctrl",
			JumpAlphabet:       "bcdefghijklmnoqrstuvwxyz",
		},
		Notifications: NotificationsConfig{
			Enabled:         true,
			Desktop:         true,
			OnUnread:        false,
			OnAttention:     true,
			CooldownSeconds: 30,
			AttentionPatterns: []string{
				"approve?",
				"approval",
				"permission",
				"continue?",
				"waiting for your input",
				"needs your input",
				"error:",
				"failed",
			},
		},
		Keys: DefaultKeysConfig(),
		Style: StyleConfig{
			ActiveIndicator:    "●",
			PinIndicator:       "◆",
			UnreadIndicator:    "●",
			AttentionIndicator: "◉",
			BorderColor:        "#2A2D26",
			HelpWidth:          60,
			HelpHeight:         20,
			Tree: TreeColors{
				Cursor:      ColorPair{Fg: "#E8ECE2", Bg: "#0A84FF", Bold: true},
				Running:     ColorPair{Fg: "#D8DCCF"},
				Stopped:     ColorPair{Fg: "#9A9F90"},
				Group:       ColorPair{Fg: "#8AB4F8", Bold: true},
				Project:     ColorPair{Fg: "#E8ECE2", Bold: true},
				Dim:         ColorPair{Fg: "#6F7468"},
				Divider:     "#30342C",
				Placeholder: "#6F7468",
			},
			Icons: IconConfig{
				Running:      "▶",
				Idle:         "◌",
				Attention:    "!",
				Unread:       "•",
				Queued:       "…",
				Stopped:      "■",
				New:          "+",
				Default:      "•",
				Project:      "󰉋",
				Group:        "▸",
				ManualGroup:  "▸",
				Branch:       "",
				Context:      "",
				Notification: "",
			},
			NodeFormat: NodeFormatConfig{
				Default: "{name}",
				Running: "{running} {name}",
				Root:    "{name}",
				Group:   "{name}",
				Project: "{name}",
			},
			TreeRows: []TreeRowConfig{
				{Format: "{shortcut}{tree_prefix}{expand}{pin}{badges}{label}"},
				{Format: "{indent}{meta} · {age}"},
			},
			StatusBar: StatusBarConfig{
				Normal: "{mode}  {name}  {key:cursor_up}/{key:cursor_down}:nav  {key:enter_session}:attach  {key:new_session}:new  {key:fork_session}:fork  {key:queue_message}:queue  {key:new_group}:group  {key:toggle_pin}:pin  {key:next_attention}:attention  {key:mark_read}:read  {key:restore_session}:restore  {key:stop_session}:stop  {key:toggle_tree}:tree  {key:command_palette}:cmds  {key:help}:help  {key:quit}:quit",
				Insert: "{mode}  {name}  {prefix}:detach  {key:queue_message}:queue  {queue}",
				Prefix: "{mode}  {name}  {key:new_session}:new  {key:new_root_session}:root  {key:fork_session}:fork  {key:queue_message}:queue  {key:new_group}:group  {key:move_node}:move  {key:toggle_pin}:pin  {key:rename_session}:rename  {key:restore_session}:restore  {key:restore_all}:restore-all  {key:stop_session}:stop  {key:delete_session}:del  {key:quit}:quit",
				Dialog: "{mode}  {name}",

				BarColors:    ColorPair{Fg: "#D8DCCF", Bg: "#20231D"},
				NormalColors: ColorPair{Fg: "#E8ECE2", Bg: "#0A84FF"},
				InsertColors: ColorPair{Fg: "#10140F", Bg: "#A6E3A1"},
				PrefixColors: ColorPair{Fg: "#10140F", Bg: "#F9E2AF"},
				DialogColors: ColorPair{Fg: "#E8ECE2", Bg: "#0A84FF"},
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
	cfg.Harnesses = DefaultHarnesses()
	return cfg
}

func DefaultHarnesses() map[string]HarnessConfig {
	return map[string]HarnessConfig{
		model.ToolClaude: {
			Provider:    model.ProviderClaude,
			Command:     "claude",
			Env:         map[string]string{},
			AutoNameCmd: `claude -p --model haiku "Summarize this task in 3-5 words for a tab label. Output ONLY the label, nothing else:" --no-session-persistence`,
			AutoNameFor: "fork",
		},
		model.ToolCodex: {
			Provider:    model.ProviderACP,
			Command:     "npx --yes @zed-industries/codex-acp",
			Env:         map[string]string{},
			AutoNameCmd: `codex exec "Summarize this task in 3-5 words for a tab label. Output ONLY the label, nothing else:"`,
			AutoNameFor: "fork",
		},
		model.ToolOpenCode: {
			Provider:    model.ProviderOpenCode,
			Command:     "opencode",
			Env:         map[string]string{},
			AutoNameCmd: `opencode run "Summarize this task in 3-5 words for a tab label. Output ONLY the label, nothing else:"`,
			AutoNameFor: "fork",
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
	var raw struct {
		Harnesses map[string]HarnessConfig `toml:"harnesses"`
	}
	if _, err := toml.Decode(string(data), &raw); err == nil && raw.Harnesses != nil {
		cfg.ExplicitHarnesses = make(map[string]bool, len(raw.Harnesses))
		for id := range raw.Harnesses {
			cfg.ExplicitHarnesses[id] = true
		}
	}

	cfg.NormalizeHarnesses()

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

// NormalizeHarnesses fills defaults and normalizes each configured harness.
func (c *Config) NormalizeHarnesses() {
	if c.Harnesses == nil {
		c.Harnesses = map[string]HarnessConfig{}
	}

	for id, h := range DefaultHarnesses() {
		if _, ok := c.Harnesses[id]; !ok {
			c.Harnesses[id] = h
		}
	}

	if c.General.DefaultHarness == "" {
		c.General.DefaultHarness = model.ToolClaude
	}

	for id, h := range c.Harnesses {
		h.Provider = NormalizeProvider(id, h.Provider)
		if h.Command == "" {
			h.Command = h.Provider
		}
		if h.Env == nil {
			h.Env = map[string]string{}
		}
		if h.AutoNameFor == "" {
			h.AutoNameFor = "none"
		}
		c.Harnesses[id] = h
	}
}

func (c *Config) Harness(id string) (HarnessConfig, bool) {
	h, ok := c.Harnesses[id]
	return h, ok
}

func (c *Config) HarnessProvider(id string) string {
	if c == nil {
		return NormalizeProvider(id, "")
	}
	if h, ok := c.Harness(id); ok {
		return h.Provider
	}
	return NormalizeProvider(id, "")
}

func (c *Config) HasHarness(id string) bool {
	_, ok := c.Harnesses[id]
	return ok
}

func NormalizeProvider(id, provider string) string {
	if provider != "" {
		return strings.ToLower(provider)
	}
	switch {
	case id == model.ToolClaude || strings.HasPrefix(id, "claude"):
		return model.ProviderClaude
	case id == model.ToolCodex || strings.HasPrefix(id, "codex"):
		return model.ProviderACP
	case id == model.ToolOpenCode || strings.HasPrefix(id, "opencode"):
		return model.ProviderOpenCode
	case id == model.ProviderACP || strings.HasPrefix(id, "acp"):
		return model.ProviderACP
	default:
		return model.ProviderGeneric
	}
}
