package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mdfranz/gcp-ai/internal/gcp"
	"github.com/mdfranz/gcp-ai/internal/tui"
	"github.com/spf13/cobra"
)

var (
	hoursBack int
	daily     bool
	outputFmt string
	services  []string
)

var usageCmd = &cobra.Command{
	Use:   "usage",
	Short: "Show AI API usage metrics from Cloud Monitoring",
	RunE:  runUsage,
}

func init() {
	usageCmd.Flags().IntVar(&hoursBack, "hours", 24, "Look-back window in hours (1-720)")
	usageCmd.Flags().BoolVar(&daily, "daily", false, "Aggregate by day instead of hour")
	usageCmd.Flags().StringVar(&outputFmt, "output", "", "Output format: json, csv, table (default: tui)")
	usageCmd.Flags().StringSliceVar(&services, "services",
		[]string{"aiplatform.googleapis.com", "generativelanguage.googleapis.com"},
		"GCP services to query (comma-separated)")
}

func runUsage(cmd *cobra.Command, args []string) error {
	if hoursBack < 1 || hoursBack > 720 {
		return fmt.Errorf("--hours must be between 1 and 720")
	}

	ctx := context.Background()

	projects, err := resolveProjects(ctx, resolvedProject)
	if err != nil {
		return err
	}

	end := time.Now()
	start := end.Add(-time.Duration(hoursBack) * time.Hour)

	alignPeriod := time.Hour
	if daily {
		alignPeriod = 24 * time.Hour
	}

	switch outputFmt {
	case "", "tui":
		m := tui.NewUsageModel(ctx, projects, start, end, services, alignPeriod)
		p := tea.NewProgram(m)
		if _, err := p.Run(); err != nil {
			return fmt.Errorf("tui error: %w", err)
		}
		return nil
	case "json", "csv", "table":
	default:
		return fmt.Errorf("--output must be one of: json, csv, table")
	}

	var allRows []gcp.UsageRow
	for _, proj := range projects {
		rows, err := gcp.FetchUsageMetrics(ctx, proj, start, end, services, alignPeriod)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: skipping project %s: %v\n", proj, err)
			continue
		}
		allRows = append(allRows, rows...)
	}

	switch outputFmt {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(allRows)
	case "csv":
		return gcp.RenderCSV(allRows, alignPeriod, os.Stdout)
	default:
		gcp.RenderTable(allRows, alignPeriod, os.Stdout)
	}
	return nil
}

func resolveProjects(ctx context.Context, explicit string) ([]string, error) {
	if explicit != "" {
		return []string{explicit}, nil
	}
	if !forceScan && len(globalCfg.Projects) > 0 {
		return globalCfg.Projects, nil
	}
	fmt.Fprintln(os.Stderr, "No project specified — discovering accessible projects...")
	infos, err := gcp.ListAccessibleProjects(ctx)
	if err != nil {
		return nil, fmt.Errorf("discovering projects: %w", err)
	}
	if len(infos) == 0 {
		return nil, fmt.Errorf("no accessible GCP projects found")
	}
	fmt.Fprintf(os.Stderr, "Found %d project(s)\n", len(infos))
	ids := make([]string, len(infos))
	for i, p := range infos {
		ids[i] = p.ID
	}
	return ids, nil
}
