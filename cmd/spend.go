package cmd

import (
	"context"
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/mdfranz/gcp-ai/internal/gcp"
	"github.com/spf13/cobra"
)

var (
	spendProject string
	spendDataset string
)

var spendCmd = &cobra.Command{
	Use:   "spend",
	Short: "Show actual daily spend from BigQuery billing export",
	RunE:  runSpend,
}

func init() {
	spendCmd.Flags().StringVar(&spendProject, "billing-project", "", "Billing BigQuery project ID (overrides config)")
	spendCmd.Flags().StringVar(&spendDataset, "billing-dataset", "", "Billing BigQuery dataset name (overrides config)")
	billingCmd.AddCommand(spendCmd)
}

func runSpend(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	// Resolve billing project and dataset
	bp := spendProject
	if bp == "" {
		bp = globalCfg.BillingProject
	}
	bd := spendDataset
	if bd == "" {
		bd = globalCfg.BillingDataset
	}

	if bp == "" || bd == "" {
		return fmt.Errorf("billing project and dataset must be configured (run 'gcp-ai config init') or specified via --billing-project and --billing-dataset")
	}

	fmt.Fprintf(os.Stderr, "Querying actual daily spend from BigQuery %s.%s...\n", bp, bd)

	rows, err := gcp.QueryDailySpend(ctx, bp, bd)
	if err != nil {
		// Handle the standard 24-48h initial empty setup error gracefully
		if isNotFoundError(err) {
			fmt.Printf("\nNo billing export tables found yet in %s.%s.\n", bp, bd)
			fmt.Println("Note: Google Cloud billing export takes 24 to 48 hours to start delivering the first tables after enablement.")
			return nil
		}
		return fmt.Errorf("querying spend: %w", err)
	}

	if len(rows) == 0 {
		fmt.Println("No spend data found for the last 30 days.")
		return nil
	}

	fmt.Println()
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "DATE\tPROJECT\tSERVICE\tSPEND")
	fmt.Fprintln(tw, "----\t-------\t-------\t-----")
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s %.2f\n",
			r.UsageDate,
			r.ProjectID,
			r.Service,
			r.Currency,
			r.Cost,
		)
	}
	tw.Flush()

	return nil
}

func isNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return containsAny(msg, "Not found", "not found", "Table not found", "404", "does not match any table")
}

func containsAny(s string, substrings ...string) bool {
	for _, sub := range substrings {
		if len(s) >= len(sub) && (s == sub || (len(sub) > 0 && (s[0] == sub[0] || s[len(s)-1] == sub[len(sub)-1]))) { // cheap checks or standard strings.Contains
			if contains(s, sub) {
				return true
			}
		}
	}
	return false
}

func contains(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
