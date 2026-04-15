package cmd

import (
	"fmt"
	"os"

	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/state"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
)

var newName string
var newTool string

var newCmd = &cobra.Command{
	Use:   "new",
	Short: "Create a new session under root",
	RunE: func(cmd *cobra.Command, args []string) error {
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
			return err
		}
		tree, err := store.LoadOrCreate()
		if err != nil {
			return err
		}

		sessionID := uuid.New().String()
		name := newName
		if name == "" {
			name = fmt.Sprintf("session-%d", len(tree.Children(tree.Root))+1)
		}

		node, err := tree.AddChild(tree.Root, name, sessionID, workDir)
		if err != nil {
			return err
		}

		toolName := newTool
		if toolName == "" {
			toolName = cfg.General.DefaultTool
		}
		if !model.ValidTools[toolName] {
			return fmt.Errorf("unsupported tool %q: must be %q or %q", toolName, model.ToolClaude, model.ToolCodex)
		}
		node.Tool = toolName

		if err := store.Save(tree); err != nil {
			return err
		}

		fmt.Printf("Created %s session %q [%s]\n", node.ToolOrDefault(), node.Name, node.ID)
		return nil
	},
}

func init() {
	newCmd.Flags().StringVarP(&newName, "name", "n", "", "Session display name")
	newCmd.Flags().StringVarP(&newTool, "tool", "t", "", "Coding assistant: claude or codex (default from config)")
}
