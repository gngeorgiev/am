package cmd

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
	"github.com/gngeorgiev/agen3/internal/config"
	"github.com/gngeorgiev/agen3/internal/state"
	"github.com/spf13/cobra"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage configuration",
}

var configInitCmd = &cobra.Command{
	Use:   "init",
	Short: "Create config file with all defaults",
	RunE: func(cmd *cobra.Command, args []string) error {
		fp, err := state.ConfigFilePath()
		if err != nil {
			return fmt.Errorf("get config path: %w", err)
		}

		if _, err := os.Stat(fp); err == nil {
			return fmt.Errorf("config already exists at %s", fp)
		}

		if err := os.MkdirAll(filepath.Dir(fp), 0o700); err != nil {
			return fmt.Errorf("create config dir: %w", err)
		}

		var buf bytes.Buffer
		buf.WriteString("# agen3 configuration\n\n")
		enc := toml.NewEncoder(&buf)
		if err := enc.Encode(config.DefaultConfig()); err != nil {
			return fmt.Errorf("encode config: %w", err)
		}

		if err := os.WriteFile(fp, buf.Bytes(), 0o600); err != nil {
			return fmt.Errorf("write config: %w", err)
		}

		fmt.Printf("Created %s\n", fp)
		return nil
	},
}

var configPathCmd = &cobra.Command{
	Use:   "path",
	Short: "Print config file path",
	RunE: func(cmd *cobra.Command, args []string) error {
		fp, err := state.ConfigFilePath()
		if err != nil {
			return err
		}
		fmt.Println(fp)
		return nil
	},
}

func init() {
	configCmd.AddCommand(configInitCmd)
	configCmd.AddCommand(configPathCmd)
	rootCmd.AddCommand(configCmd)
}
