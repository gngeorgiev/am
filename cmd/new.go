package cmd

import (
	"fmt"
	"os"

	"github.com/gngeorgiev/agen3/internal/state"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
)

var newName string

var newCmd = &cobra.Command{
	Use:   "new",
	Short: "Create a new session under root",
	RunE: func(cmd *cobra.Command, args []string) error {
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

		sessionID := uuid.New().String()
		name := newName
		if name == "" {
			name = fmt.Sprintf("session-%d", len(tree.Children(tree.Root))+1)
		}

		node, err := tree.AddChild(tree.Root, name, sessionID, workDir)
		if err != nil {
			return err
		}

		if err := store.Save(tree); err != nil {
			return err
		}

		fmt.Printf("Created session %q [%s]\n", node.Name, node.ID)
		return nil
	},
}

func init() {
	newCmd.Flags().StringVarP(&newName, "name", "n", "", "Session display name")
}
