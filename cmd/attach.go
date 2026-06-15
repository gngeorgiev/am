package cmd

import (
	"fmt"
	"os"
	"syscall"

	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/harness"
	"github.com/gngeorgiev/am/internal/model"
	"github.com/gngeorgiev/am/internal/state"
	"github.com/spf13/cobra"
)

var attachCmd = &cobra.Command{
	Use:   "attach <node-id>",
	Short: "Attach directly to a session (bypasses TUI)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		nodeID := model.NodeID(args[0])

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

		node, ok := tree.Find(nodeID)
		if !ok {
			return fmt.Errorf("node %q not found", nodeID)
		}
		if node.IsRoot {
			return fmt.Errorf("cannot attach to root node")
		}
		if node.SessionID == "" {
			return fmt.Errorf("node %q has no session ID", nodeID)
		}

		launcher, err := harness.LauncherFor(cfg, node.ToolOrDefault())
		if err != nil {
			return err
		}

		c := launcher.ResumeSession(node.SessionID, node.WorkDir)

		binPath, err := launcher.BinPath()
		if err != nil {
			return fmt.Errorf("find %s binary: %w", node.ToolOrDefault(), err)
		}

		env := c.Env
		if len(env) == 0 {
			env = os.Environ()
		}
		return syscall.Exec(binPath, c.Args, env)
	},
}
