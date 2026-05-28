package cmd

import (
	"context"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mdfranz/gcp-ai/internal/gcp"
	"github.com/mdfranz/gcp-ai/internal/tui"
	"github.com/spf13/cobra"
)

var browseCmd = &cobra.Command{
	Use:   "browse",
	Short: "Browse metrics, keys, and budgets interactively",
	RunE:  runBrowse,
}

func init() {
	rootCmd.AddCommand(browseCmd)
}

func runBrowse(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	fmt.Fprintln(os.Stderr, "Discovering accessible projects and billing accounts...")

	// 1. Resolve projects for Usage TUI
	projects, err := resolveProjects(ctx, resolvedProject)
	if err != nil {
		return fmt.Errorf("resolving projects: %w", err)
	}

	// 2. Resolve billing accounts for Budgets TUI
	accounts, err := gcp.ListBillingAccounts(ctx)
	if err != nil {
		// Budgets might fail if billing permissions are missing; we warn but proceed
		fmt.Fprintf(os.Stderr, "Warning: could not list billing accounts (budgets will be empty): %v\n", err)
	}

	// 3. Resolve project infos for Keys TUI
	projInfos, err := resolveProjectInfos(ctx, resolvedProject)
	if err != nil {
		return fmt.Errorf("resolving project infos: %w", err)
	}

	// Launch Browse TUI
	m := tui.NewBrowseModel(ctx, projects, accounts, projInfos)
	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		return fmt.Errorf("browse tui error: %w", err)
	}

	return nil
}
