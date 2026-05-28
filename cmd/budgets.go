package cmd

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mdfranz/gcp-ai/internal/gcp"
	"github.com/mdfranz/gcp-ai/internal/tui"
	"github.com/spf13/cobra"
)

var budgetsOutputFmt string

var budgetsCmd = &cobra.Command{
	Use:   "budgets",
	Short: "List budgets across all billing accounts",
	RunE:  runBudgets,
}

func init() {
	budgetsCmd.Flags().StringVar(&budgetsOutputFmt, "output", "", "Output format: json, csv, table (default: tui)")
}

func runBudgets(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	fmt.Fprintln(os.Stderr, "Discovering billing accounts...")
	accounts, err := gcp.ListBillingAccounts(ctx)
	if err != nil {
		return err
	}
	if len(accounts) == 0 {
		return fmt.Errorf("no open billing accounts found")
	}
	fmt.Fprintf(os.Stderr, "Found %d billing account(s)\n", len(accounts))

	switch budgetsOutputFmt {
	case "", "tui":
		m := tui.NewBudgetsModel(ctx, accounts)
		p := tea.NewProgram(m)
		if _, err := p.Run(); err != nil {
			return fmt.Errorf("tui error: %w", err)
		}
		return nil
	case "json", "csv", "table":
	default:
		return fmt.Errorf("--output must be one of: json, csv, table")
	}

	var allRows []gcp.BudgetRow
	for _, acct := range accounts {
		rows, err := gcp.ListBudgets(ctx, acct.ID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: skipping %s (%s): %v\n", acct.DisplayName, acct.ID, err)
			continue
		}
		allRows = append(allRows, rows...)
	}

	switch budgetsOutputFmt {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(allRows)
	case "csv":
		return renderBudgetsCSV(allRows, os.Stdout)
	default:
		renderBudgetsTable(allRows, os.Stdout)
	}
	return nil
}

func renderBudgetsTable(rows []gcp.BudgetRow, w io.Writer) {
	if len(rows) == 0 {
		fmt.Fprintln(w, "no budgets found")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "BILLING ACCOUNT\tNAME\tAMOUNT\tPERIOD\tCREDITS\tPROJECTS\tTHRESHOLDS\tNOTIFICATIONS")
	fmt.Fprintln(tw, "---------------\t----\t------\t------\t-------\t--------\t----------\t-------------")
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			r.BillingAccount,
			r.Name,
			budgetAmount(r),
			r.Period,
			r.Credits,
			budgetProjects(r),
			budgetThresholds(r),
			notifySummary(r),
		)
	}
	tw.Flush()
}

func renderBudgetsCSV(rows []gcp.BudgetRow, w io.Writer) error {
	cw := csv.NewWriter(w)
	cw.Write([]string{"billing_account", "name", "amount", "period", "credits", "projects", "thresholds", "notifications"})
	for _, r := range rows {
		cw.Write([]string{
			r.BillingAccount,
			r.Name,
			budgetAmount(r),
			r.Period,
			r.Credits,
			budgetProjects(r),
			budgetThresholds(r),
			notifySummary(r),
		})
	}
	cw.Flush()
	return cw.Error()
}

func budgetAmount(r gcp.BudgetRow) string {
	switch r.AmountType {
	case "specified":
		return fmt.Sprintf("%s %.2f", r.Currency, r.Amount)
	case "last_period":
		return "(last period)"
	}
	return "-"
}

func budgetProjects(r gcp.BudgetRow) string {
	if len(r.Projects) == 0 {
		return "all"
	}
	return strings.Join(r.Projects, ", ")
}

func budgetThresholds(r gcp.BudgetRow) string {
	var parts []string
	for _, t := range r.Thresholds {
		parts = append(parts, fmt.Sprintf("%.0f%%(%s)", t.Percent, t.Basis))
	}
	return strings.Join(parts, " ")
}

func notifySummary(r gcp.BudgetRow) string {
	var parts []string
	if r.PubsubTopic != "" {
		parts = append(parts, "pubsub")
	}
	if len(r.AlertChannels) > 0 {
		parts = append(parts, fmt.Sprintf("%d channel(s)", len(r.AlertChannels)))
	}
	if len(parts) == 0 {
		return "email-only"
	}
	return strings.Join(parts, "+")
}
