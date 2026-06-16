package cmd

import (
	"context"

	"github.com/gngeorgiev/am/internal/acprunner"
	"github.com/spf13/cobra"
)

var acpRunOpts acprunner.Options

var acpRunCmd = &cobra.Command{
	Use:    "acp-run -- <agent-command> [args...]",
	Short:  "Run an ACP agent through am's terminal bridge",
	Hidden: true,
	Args:   cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		opts := acpRunOpts
		opts.AgentCommand = args
		return acprunner.Run(context.Background(), opts)
	},
}

func init() {
	acpRunCmd.Flags().StringVar(&acpRunOpts.Mode, "mode", "new", "session open mode: new or resume")
	acpRunCmd.Flags().StringVar(&acpRunOpts.SessionID, "session-id", "", "ACP session ID to resume")
	acpRunCmd.Flags().StringVar(&acpRunOpts.ParentSessionID, "parent-session-id", "", "ACP session ID to fork from")
	acpRunCmd.Flags().StringVar(&acpRunOpts.Cwd, "cwd", "", "ACP session working directory")
	rootCmd.AddCommand(acpRunCmd)
}
