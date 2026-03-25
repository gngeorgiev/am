package cmd

import (
	"fmt"
	"os"

	"github.com/gngeorgiev/agen3/internal/model"
	"github.com/gngeorgiev/agen3/internal/state"
	"github.com/spf13/cobra"
)

var deleteCmd = &cobra.Command{
	Use:   "delete <node-id>",
	Short: "Delete a session and its children",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		nodeID := model.NodeID(args[0])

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

		node, ok := tree.Find(nodeID)
		if !ok {
			return fmt.Errorf("node %q not found", nodeID)
		}

		name := node.Name
		if err := tree.Remove(nodeID); err != nil {
			return err
		}

		if err := store.Save(tree); err != nil {
			return err
		}

		fmt.Printf("Deleted session %q [%s]\n", name, nodeID)
		return nil
	},
}
