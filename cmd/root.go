package cmd

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/gngeorgiev/agen3/internal/config"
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

	app := tui.NewApp(tree, store, cfg)
	p := tea.NewProgram(app)

	_, err = p.Run()
	return err
}
