package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"github.com/gngeorgiev/agen3/internal/claude"
	"github.com/gngeorgiev/agen3/internal/config"
	"github.com/gngeorgiev/agen3/internal/model"
	"github.com/gngeorgiev/agen3/internal/state"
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

		launcher := claude.NewLauncher(cfg.General.ClaudeCmd)
		c := launcher.ResumeSession(node.SessionID, node.WorkDir)

		// Exec replaces this process with claude
		claudePath, err := exec.LookPath(cfg.General.ClaudeCmd)
		if err != nil {
			return fmt.Errorf("find claude binary: %w", err)
		}

		return syscall.Exec(claudePath, c.Args, os.Environ())
	},
}
