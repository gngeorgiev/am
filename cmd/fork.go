package cmd

import (
	"fmt"
	"os"

	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/state"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
)

var forkName string

var forkCmd = &cobra.Command{
	Use:   "fork <node-id>",
	Short: "Fork a session from an existing parent",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		parentID := model.NodeID(args[0])

		workDir, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("get working directory: %w", err)
		}

		store, err := state.NewStore(workDir)
		if err != nil {
			return err
		}
		tree, err := store.LoadOrCreate()
		if err != nil {
			return err
		}

		parent, ok := tree.Find(parentID)
		if !ok {
			return fmt.Errorf("node %q not found", parentID)
		}
		if parent.IsRoot {
			return fmt.Errorf("cannot fork from root; use 'am new' instead")
		}

		sessionID := uuid.New().String()
		name := forkName
		if name == "" {
			name = fmt.Sprintf("%s-fork-%d", parent.Name, len(tree.Children(parentID))+1)
		}

		node, err := tree.AddChild(parentID, name, sessionID, workDir)
		if err != nil {
			return err
		}
		// Inherit the parent's tool.
		node.Tool = parent.ToolOrDefault()

		if err := store.Save(tree); err != nil {
			return err
		}

		fmt.Printf("Forked %s session %q [%s] from %q\n", node.ToolOrDefault(), node.Name, node.ID, parent.Name)
		return nil
	},
}

func init() {
	forkCmd.Flags().StringVarP(&forkName, "name", "n", "", "Session display name")
}
