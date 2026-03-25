package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/gngeorgiev/agen3/internal/model"
	"github.com/gngeorgiev/agen3/internal/state"
	"github.com/spf13/cobra"
)

var listTree bool

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List all sessions",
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

		if listTree {
			return printTree(tree)
		}
		return printFlat(tree)
	},
}

func init() {
	listCmd.Flags().BoolVar(&listTree, "tree", false, "Show as tree view")
}

func printTree(tree *model.Tree) error {
	flat := tree.FlattenVisible(nil)
	for _, fn := range flat {
		indent := strings.Repeat("  ", fn.Depth)
		prefix := ""
		if fn.Depth > 0 {
			if fn.IsLastChild {
				prefix = "└── "
			} else {
				prefix = "├── "
			}
		}

		active := ""
		if fn.Node.ID == tree.Active && !fn.Node.IsRoot {
			active = " *"
		}

		id := ""
		if !fn.Node.IsRoot {
			id = fmt.Sprintf(" [%s]", fn.Node.ID)
		}

		fmt.Printf("%s%s%s%s%s\n", indent, prefix, fn.Node.Name, id, active)
	}
	return nil
}

func printFlat(tree *model.Tree) error {
	sessions := tree.SessionNodes()
	if len(sessions) == 0 {
		fmt.Println("No sessions.")
		return nil
	}
	for _, node := range sessions {
		active := ""
		if node.ID == tree.Active {
			active = " *"
		}
		fmt.Printf("[%s] %s%s\n", node.ID, node.Name, active)
	}
	return nil
}
