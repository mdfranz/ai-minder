package cmd

import (
	"fmt"
	"os"

	"github.com/mdfranz/gcp-ai/internal/gcp"
	"github.com/spf13/cobra"
)


var (
	projectID       string
	jsonOutput      bool
	resolvedProject string
	globalCfg       gcp.Config
	forceScan       bool
)

var rootCmd = &cobra.Command{
	Use:           "gcp-ai",
	Short:         "CLI tools for inspecting GCP resource usage",
	SilenceUsage:  true,
	SilenceErrors: true,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		var err error
		globalCfg, _, err = gcp.LoadConfig()
		if err != nil {
			// Fail silently or fallback if no config exists
			globalCfg = gcp.Config{}
		}
		resolvedProject = resolveProject(projectID)
		return nil
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVarP(&projectID, "project", "p", "", "GCP project ID")
	rootCmd.PersistentFlags().BoolVar(&jsonOutput, "json", false, "Output as JSON")
	rootCmd.PersistentFlags().BoolVar(&forceScan, "scan", false, "Force API-based scanning of GCP projects instead of using config defaults")
	rootCmd.AddCommand(usageCmd)
}

func resolveProject(flagValue string) string {
	if flagValue != "" {
		return flagValue
	}
	for _, env := range []string{"GOOGLE_CLOUD_PROJECT", "CLOUDSDK_CORE_PROJECT", "GCLOUD_PROJECT"} {
		if v := os.Getenv(env); v != "" {
			return v
		}
	}
	return ""
}
