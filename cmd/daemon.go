package cmd

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/gngeorgiev/agen3/internal/daemon"
	"github.com/spf13/cobra"
)

var daemonCmd = &cobra.Command{
	Use:    "daemon",
	Short:  "Run the session daemon (internal)",
	Hidden: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		workDir, _ := cmd.Flags().GetString("workdir")
		if workDir == "" {
			return fmt.Errorf("--workdir is required")
		}

		log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds)
		log.SetOutput(os.Stderr)

		srv, err := daemon.NewServer(workDir)
		if err != nil {
			return fmt.Errorf("create server: %w", err)
		}

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
		go func() {
			<-sigCh
			cancel()
		}()

		return srv.Run(ctx)
	},
}

var daemonStopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Stop the session daemon for the current directory",
	RunE: func(cmd *cobra.Command, args []string) error {
		workDir, err := os.Getwd()
		if err != nil {
			return err
		}
		if err := daemon.StopDaemon(workDir); err != nil {
			return err
		}
		fmt.Println("Daemon stopped.")
		return nil
	},
}

var daemonStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show daemon status for the current directory",
	RunE: func(cmd *cobra.Command, args []string) error {
		workDir, err := os.Getwd()
		if err != nil {
			return err
		}
		st := daemon.Status(workDir)
		if !st.Running {
			fmt.Println("Daemon: not running")
			return nil
		}
		fmt.Printf("Daemon: running (PID %d)\n", st.PID)
		fmt.Printf("Socket: %s\n", st.SocketPath)
		fmt.Printf("Sessions: %d\n", len(st.Sessions))
		for _, id := range st.Sessions {
			fmt.Printf("  - %s\n", id)
		}
		return nil
	},
}

func init() {
	daemonCmd.Flags().String("workdir", "", "Working directory for this daemon instance")
	daemonCmd.AddCommand(daemonStopCmd)
	daemonCmd.AddCommand(daemonStatusCmd)
	rootCmd.AddCommand(daemonCmd)
}
