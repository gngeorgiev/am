package cmd

import (
	"fmt"
	"os"

	"github.com/gngeorgiev/agen3/internal/model"
	"github.com/gngeorgiev/agen3/internal/state"
	"github.com/spf13/cobra"
)

var renameCmd = &cobra.Command{
	Use:   "rename <node-id> <new-name>",
	Short: "Rename a session",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		nodeID := model.NodeID(args[0])
		newName := args[1]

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

		if err := tree.Rename(nodeID, newName); err != nil {
			return err
		}

		if err := store.Save(tree); err != nil {
			return err
		}

		fmt.Printf("Renamed [%s] to %q\n", nodeID, newName)
		return nil
	},
}
