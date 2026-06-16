package cmd

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/gngeorgiev/am/internal/config"
	"github.com/gngeorgiev/am/internal/state"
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

		created := true
		if _, err := os.Stat(fp); err == nil {
			created = false
			ok, err := confirmReplaceConfig(cmd.InOrStdin(), cmd.OutOrStdout(), fp)
			if err != nil {
				return err
			}
			if !ok {
				fmt.Fprintf(cmd.OutOrStdout(), "Keeping existing config at %s\n", fp)
				return nil
			}
		}

		if err := os.MkdirAll(filepath.Dir(fp), 0o700); err != nil {
			return fmt.Errorf("create config dir: %w", err)
		}

		content, err := defaultConfigTOML()
		if err != nil {
			return fmt.Errorf("encode config: %w", err)
		}
		if err := os.WriteFile(fp, content, 0o600); err != nil {
			return fmt.Errorf("write config: %w", err)
		}

		if created {
			fmt.Fprintf(cmd.OutOrStdout(), "Created %s\n", fp)
		} else {
			fmt.Fprintf(cmd.OutOrStdout(), "Replaced %s\n", fp)
		}
		return nil
	},
}

func confirmReplaceConfig(in io.Reader, out io.Writer, path string) (bool, error) {
	fmt.Fprintf(out, "Config already exists at %s. Replace it? [y/N] ", path)
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && err != io.EOF {
		return false, fmt.Errorf("read confirmation: %w", err)
	}
	answer = strings.TrimSpace(strings.ToLower(answer))
	return answer == "y" || answer == "yes", nil
}

func defaultConfigTOML() ([]byte, error) {
	return configTOML(config.DefaultConfig())
}

func configTOML(cfg *config.Config) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("# am configuration\n\n")
	if err := toml.NewEncoder(&buf).Encode(cfg); err != nil {
		return nil, err
	}
	return []byte(cleanGeneratedTOML(buf.String())), nil
}

func cleanGeneratedTOML(s string) string {
	lines := strings.Split(s, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimLeft(line, " \t")
		if line == "[harnesses]" {
			continue
		}
		if strings.HasPrefix(line, "[") && len(cleaned) > 0 && cleaned[len(cleaned)-1] != "" {
			cleaned = append(cleaned, "")
		}
		cleaned = append(cleaned, line)
	}
	return strings.Join(cleaned, "\n")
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

var configShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Print effective configuration",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}
		content, err := configTOML(cfg)
		if err != nil {
			return fmt.Errorf("encode config: %w", err)
		}
		_, err = cmd.OutOrStdout().Write(content)
		return err
	},
}

func init() {
	configCmd.AddCommand(configInitCmd)
	configCmd.AddCommand(configPathCmd)
	configCmd.AddCommand(configShowCmd)
	rootCmd.AddCommand(configCmd)
}
