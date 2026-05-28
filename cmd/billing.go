package cmd

import "github.com/spf13/cobra"

var billingCmd = &cobra.Command{
	Use:   "billing",
	Short: "Commands for GCP billing data",
}

func init() {
	billingCmd.AddCommand(budgetsCmd)
	billingCmd.AddCommand(skusCmd)
	rootCmd.AddCommand(billingCmd)
}
