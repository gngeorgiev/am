package cmd

import (
	"fmt"
	"os"

	"encoding/json"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"
	"github.com/gngeorgiev/agen3/internal/claude"
	"github.com/gngeorgiev/agen3/internal/config"
	"github.com/gngeorgiev/agen3/internal/daemon"
	"github.com/gngeorgiev/agen3/internal/model"
	"github.com/gngeorgiev/agen3/internal/state"
	"github.com/gngeorgiev/agen3/internal/tui"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "agen3",
	Short: "Tree-structured Claude Code session manager",
	Long:  "A TUI tool for managing Claude Code sessions in a branching tree structure.",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTUI()
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.AddCommand(newCmd)
	rootCmd.AddCommand(forkCmd)
	rootCmd.AddCommand(listCmd)
	rootCmd.AddCommand(deleteCmd)
	rootCmd.AddCommand(renameCmd)
	rootCmd.AddCommand(attachCmd)
}

func runTUI() error {
	workDir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	store, err := state.NewStore(workDir)
	if err != nil {
		return fmt.Errorf("create store: %w", err)
	}

	tree, err := store.LoadOrCreate()
	if err != nil {
		return fmt.Errorf("load state: %w", err)
	}

	client, err := daemon.EnsureDaemon(workDir)
	if err != nil {
		return fmt.Errorf("connect to daemon: %w", err)
	}

	mgr := daemon.NewRemoteManager(client, workDir)

	// Restore sessions: relaunch any with history that aren't already running.
	// Use actual terminal size so sessions don't start with wrong dimensions.
	initWidth, initHeight := 120, 40
	if w, h, err := getTerminalSize(); err == nil {
		treePaneWidth := cfg.General.TreePaneWidth + 1 // +1 for divider
		initWidth = w - treePaneWidth
		initHeight = h - 1 // status bar
	}
	running := make(map[model.NodeID]bool)
	for _, id := range mgr.RunningIDs() {
		running[id] = true
	}
	launcher := claude.NewLauncher(cfg.General.ClaudeCmd)
	for _, node := range tree.SessionNodes() {
		if node.HasHistory && !running[node.ID] {
			cmd := launcher.ResumeSession(node.SessionID, node.WorkDir)
			mgr.Launch(node.ID, initWidth, initHeight, cmd.Path, cmd.Args[1:], cmd.Dir, nil)
			running[node.ID] = true
		}
	}

	app := tui.NewApp(tree, store, cfg, mgr)

	// Set running indicators.
	for id := range running {
		app.SetRunning(id, true)
	}
	p := tea.NewProgram(app)

	// Forward daemon events to bubbletea.
	go func() {
		for evt := range mgr.Events() {
			switch evt.Type {
			case daemon.EventTitleChanged:
				var d daemon.TitleChangedData
				json.Unmarshal(evt.Data, &d)
				p.Send(tui.TermTitleMsg{NodeID: d.NodeID, Title: d.Title})
			case daemon.EventSessionExited:
				var d daemon.SessionExitedData
				json.Unmarshal(evt.Data, &d)
				p.Send(tui.SessionExitedMsg{NodeID: d.NodeID})
			case daemon.EventSessionInvalid:
				var d daemon.SessionExitedData
				json.Unmarshal(evt.Data, &d)
				p.Send(tui.SessionInvalidMsg{NodeID: d.NodeID})
			}
		}
	}()

	_, err = p.Run()
	return err
}

func getTerminalSize() (int, int, error) {
	return term.GetSize(os.Stdout.Fd())
}
