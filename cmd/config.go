package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/mdfranz/gcp-ai/internal/gcp"
	"github.com/spf13/cobra"
)

var (
	localConfig bool
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage local configuration for gcp-ai",
}

var configInitCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialize a local configuration file with discovered defaults",
	RunE:  runConfigInit,
}

func init() {
	configInitCmd.Flags().BoolVar(&localConfig, "local", false, "Save to current directory (.gcp-ai.json) instead of home (~/.gcp-ai.json)")
	configCmd.AddCommand(configInitCmd)
	rootCmd.AddCommand(configCmd)
}

func runConfigInit(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	fmt.Fprintln(os.Stderr, "Scanning GCP for accessible projects...")
	infos, err := gcp.ListAccessibleProjects(ctx)
	if err != nil {
		return fmt.Errorf("scanning projects: %w", err)
	}

	var projects []string
	for _, p := range infos {
		projects = append(projects, p.ID)
	}

	cfg := gcp.Config{
		Projects: projects,
	}

	// Preset billing default if we recognize our current target project
	for _, p := range projects {
		if p == "another-gemini-project-486521" {
			cfg.BillingProject = p
			cfg.BillingDataset = "billingdata"
			break
		}
	}

	// Fallback billing project to current default if not found
	if cfg.BillingProject == "" && len(projects) > 0 {
		cfg.BillingProject = projects[0]
		cfg.BillingDataset = "billingdata"
	}

	path, err := gcp.SaveConfig(cfg, localConfig)
	if err != nil {
		return fmt.Errorf("saving config: %w", err)
	}

	fmt.Printf("Successfully initialized configuration at %s\n", path)
	fmt.Printf("Default projects configured: %v\n", projects)
	if cfg.BillingProject != "" {
		fmt.Printf("Default billing project: %s (dataset: %s)\n", cfg.BillingProject, cfg.BillingDataset)
	}

	return nil
}
